package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// The names crush gives its files, and the model slots it selects from.
const (
	crushFileName   = "crush.json"
	crushHiddenName = ".crush.json"
	crushSystemPath = "/etc/crush/crush.json"
	crushFolder     = "crush"
	largeSlot       = "large"
	smallSlot       = "small"
	ollamaPort      = "11434" // defined: the port Ollama listens on
	gitFolder       = ".git"
)

// crushFile is the part of one crush configuration file that rash reads.
// Every other field, an API key above all, is left undecoded, so it is
// never held, printed or sent.
type crushFile struct {
	Providers map[string]crushProvider `json:"providers"`
	Models    map[string]crushChoice   `json:"models"`
	Hooks     map[string][]crushHook   `json:"hooks"`
}

// crushProvider is the part of a provider that rash reads: where it is,
// its type, and the models it lists.
type crushProvider struct {
	BaseURL string       `json:"base_url"`
	Type    string       `json:"type"`
	Disable bool         `json:"disable"`
	Models  []crushModel `json:"models"`
}

// crushHook is one hook entry of crush's configuration.
type crushHook struct {
	Name    string `json:"name"`
	Matcher string `json:"matcher"`
	Command string `json:"command"`
	// Timeout is in seconds; zero means the default.
	Timeout int `json:"timeout"`
}

// displayName is the hook's name, or its command when it has none.
func (hook crushHook) displayName() string {
	if hook.Name != "" {
		return hook.Name
	}
	return hook.Command
}

// crushModel is one model a provider lists, by its identifier.
type crushModel struct {
	ID string `json:"id"`
}

// crushChoice is a selected model: which provider and which model.
type crushChoice struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// rashTarget identifies the server and model. Its zero service is local.
type rashTarget struct {
	service              rashProvider
	provider             string
	endpoint             string
	model                string
	ollama               bool
	contextTokens        int
	outputTokens         int
	replySchema          map[string]any
	rememberLocalRequest func([]byte)
	// standalone targets work without a Crush provider or startup hook.
	standalone bool
	// hooks are the PreModelUse hooks crush would run before using this
	// model, in the configuration's order.
	hooks []crushHook
}

// crushPaths is crush's configuration files, lowest priority first: the
// system file, the user's file, the data file, then the project files
// from the outermost folder of the checkout to the working folder, a
// hidden file over a plain one. The order is crush's own.
func crushPaths(cwd, home string, lookup func(string) string) []string {
	paths := []string{crushSystemPath, userCrush(home, lookup),
		dataCrush(home, lookup)}
	dirs := boundedDirs(cwd)
	slices.Reverse(dirs)
	for _, dir := range dirs {
		paths = append(paths, filepath.Join(dir, crushFileName),
			filepath.Join(dir, crushHiddenName))
	}
	return paths
}

// userCrush is where crush looks for the user's configuration.
func userCrush(home string, lookup func(string) string) string {
	if dir := lookup("CRUSH_GLOBAL_CONFIG"); dir != "" {
		return filepath.Join(dir, crushFileName)
	}
	config := lookup("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, crushFolder, crushFileName)
}

// dataCrush is where crush keeps configuration it writes itself.
func dataCrush(home string, lookup func(string) string) string {
	if dir := lookup("CRUSH_GLOBAL_DATA"); dir != "" {
		return filepath.Join(dir, crushFileName)
	}
	data := lookup("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, crushFolder, crushFileName)
}

// boundedDirs is the folders from cwd up to the one that holds .git,
// nearest first. With no .git above, it is cwd alone.
func boundedDirs(cwd string) []string {
	var dirs []string
	for dir := cwd; ; dir = filepath.Dir(dir) {
		dirs = append(dirs, dir)
		if _, err := os.Stat(filepath.Join(dir, gitFolder)); err == nil {
			return dirs
		}
		if filepath.Dir(dir) == dir {
			return []string{cwd}
		}
	}
}

// loadCrush reads the files that exist and lays each over the ones
// before it. A file that cannot be read or is not JSON is refused by its
// path, without saying what was in it.
func loadCrush(paths []string) (crushFile, error) {
	merged := crushFile{Providers: map[string]crushProvider{},
		Models: map[string]crushChoice{},
		Hooks:  map[string][]crushHook{}}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return merged, fmt.Errorf("cannot read %s", path)
		}
		var one crushFile
		if json.Unmarshal(raw, &one) != nil {
			return merged, fmt.Errorf("%s is not JSON crush can read", path)
		}
		merged.lay(one)
	}
	return merged, nil
}

// lay puts later over the file: a model slot replaces, and a provider
// replaces each field it gives.
func (file *crushFile) lay(later crushFile) {
	for name, choice := range later.Models {
		file.Models[name] = choice
	}
	for event, hooks := range later.Hooks {
		file.Hooks[normalEvent(event)] = hooks
	}
	for name, provider := range later.Providers {
		held := file.Providers[name]
		if provider.BaseURL != "" {
			held.BaseURL = provider.BaseURL
		}
		if provider.Type != "" {
			held.Type = provider.Type
		}
		if len(provider.Models) > nothing {
			held.Models = provider.Models
		}
		held.Disable = provider.Disable
		file.Providers[name] = held
	}
}

// isLocal accepts a credential-free HTTP endpoint on loopback.
func isLocal(base string) bool {
	parsed, err := url.Parse(base)
	if err != nil || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || parsed.ForceQuery {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// target is the local server and model to use: the large model crush
// selects, then the small one, when its provider is local, else the
// first local provider (by name) that lists a model. Providers on any
// other host are never chosen.
func (file crushFile) target() (rashTarget, bool) {
	for _, slot := range []string{largeSlot, smallSlot} {
		choice := file.Models[slot]
		if found, ok := file.local(choice.Provider, choice.Model); ok {
			return found, true
		}
	}
	names := make([]string, nothing, len(file.Providers))
	for name := range file.Providers {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if found, ok := file.local(name, ""); ok {
			return found, true
		}
	}
	return rashTarget{}, false
}

// local is the target for a provider by name and a model by identifier,
// where the model is the provider's first when none is given. It is not
// found when the provider is disabled, elsewhere, or has no model.
func (file crushFile) local(name, model string) (rashTarget, bool) {
	provider, found := file.Providers[name]
	if !found || provider.Disable || !isLocal(provider.BaseURL) {
		return rashTarget{}, false
	}
	if model == "" && len(provider.Models) > nothing {
		model = provider.Models[nothing].ID
	}
	if model == "" {
		return rashTarget{}, false
	}
	// The parse cannot fail: local returned above unless isLocal parsed
	// this same address without error.
	parsed, _ := url.Parse(provider.BaseURL)
	ollama := parsed.Port() == ollamaPort || provider.Type == "ollama" ||
		strings.Contains(strings.ToLower(name), "ollama")
	return rashTarget{provider: name, model: model, ollama: ollama,
		endpoint: strings.TrimRight(provider.BaseURL, "/"),
		hooks:    file.preModelHooks(name, model)}, true
}

// normalEvent is a hook event's name as crush matches it: without case or
// underscores.
func normalEvent(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", ""))
}

// preModelEvent is the PreModelUse event, normalised.
const preModelEvent = "premodeluse"

// preModelHooks are the PreModelUse hooks crush runs for a provider and a
// model: those whose matcher, a regular expression tested against
// provider/model, accepts it or is empty, each command once.
func (file crushFile) preModelHooks(provider, model string) []crushHook {
	var matched []crushHook
	seen := map[string]bool{}
	for _, hook := range file.Hooks[preModelEvent] {
		if seen[hook.Command] || hook.Command == "" {
			continue
		}
		if hook.Matcher != "" {
			pattern, err := regexp.Compile(hook.Matcher)
			if err != nil || !pattern.MatchString(provider+"/"+model) {
				continue
			}
		}
		seen[hook.Command] = true
		matched = append(matched, hook)
	}
	return matched
}

// crushTarget is the local server and model to use. When slayer's
// settings name a crush file (rash-crush-config), it is the only file
// read; otherwise crush's own lookup from dir is followed.
func crushTarget(dir string) (rashTarget, error) {
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return rashTarget{}, fmt.Errorf("rash: %w", err)
	}
	return configuredCrushTarget(dir, settings)
}

// configuredCrushTarget reads Crush and selects the requested local model,
// or uses Crush's existing local model order.
func configuredCrushTarget(dir string, settings slayerconfig.Settings) (rashTarget, error) {
	if settings.RashLocalEndpoint != "" || len(settings.RashLocalModel) == 1 {
		return standaloneTarget(settings)
	}
	home, _ := os.UserHomeDir()
	paths := crushPaths(dir, home, os.Getenv)
	where := userCrush(home, os.Getenv)
	if named := settings.RashCrushConfig; named != "" {
		if _, err := os.Stat(named); err != nil {
			return rashTarget{}, fmt.Errorf("rash: rash-crush-config "+
				"names %s, which cannot be read", named)
		}
		paths, where = []string{named}, named
	}
	file, err := loadCrush(paths)
	if err != nil {
		return rashTarget{}, fmt.Errorf("rash: %w", err)
	}
	return selectLocalModel(file, settings, where)
}

// selectLocalModel preserves configured Crush targets and uses standalone
// Ollama when implicit discovery finds no local model.
func selectLocalModel(file crushFile, settings slayerconfig.Settings,
	where string) (rashTarget, error) {
	const invalidLocal = "rash: rash-local-model needs an enabled loopback Crush provider and a model ID"
	names := settings.RashLocalModel
	if len(names) > nothing {
		if len(names) != 2 || names[1] == "" {
			return rashTarget{}, errors.New(invalidLocal)
		}
		target, found := file.local(names[nothing], names[1])
		if !found {
			return rashTarget{}, errors.New(invalidLocal)
		}
		return target, nil
	}
	target, found := file.target()
	if found {
		return target, nil
	}
	if settings.RashCrushConfig != "" {
		return rashTarget{}, noLocalProvider(where)
	}
	return standaloneTarget(settings)
}

// noLocalProvider is what rash says when crush names no local provider:
// where crush looks, and what to put there.
func noLocalProvider(user string) error {
	return fmt.Errorf("rash: crush has no provider on 127.0.0.1, localhost "+
		"or ::1 with a model; add one to %s, or to %s or %s in the "+
		"checkout", user, crushFileName, crushHiddenName)
}

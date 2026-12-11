package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/slayer-engine/scrith/slayerconfig"
)

// rashProvider is the service a whole-set authoring turn selects.
type rashProvider string

// The empty provider is the default local route.
const (
	rashLocal     rashProvider = "local"
	rashMLX       rashProvider = "mlx"
	rashOpenAI    rashProvider = "openai"
	rashAnthropic rashProvider = "anthropic"
)

// authorOptions are the provider and words the shell gave Rash.
type authorOptions struct {
	provider rashProvider
	words    []string
}

// The provider option, credential environment names and direct APIs.
const (
	providerFlag      = "provider"
	providerWord      = "--" + providerFlag
	providerFlagHelp  = "choose local, mlx (native scene adapter), anthropic or openai"
	openAIKey         = "OPENAI_API_KEY"
	anthropicKey      = "ANTHROPIC_API_KEY"
	openAIEndpoint    = "https://api.openai.com/v1/chat/completions"
	anthropicEndpoint = "https://api.anthropic.com/v1/messages"
)

// spellsProvider is the separate or joined spelling of the provider flag.
func spellsProvider(word string) bool {
	return word == providerWord || strings.HasPrefix(word, providerWord+"=")
}

// parseAuthorOptions leaves existing prose intact and uses Puzzlemouth
// to parse an explicit provider selection preceding the prose.
func parseAuthorOptions(args []string, out io.Writer) (authorOptions, error) {
	options := authorOptions{provider: rashLocal, words: args}
	if len(args) == nothing {
		return options, nil
	}
	if args[nothing] == "--" {
		options.words = args[1:]
		return options, nil
	}
	if !spellsProvider(args[nothing]) {
		return options, nil
	}
	return explicitAuthorOptions(args, out)
}

// explicitAuthorOptions parses the paid-provider opt-in as a pzm value.
func explicitAuthorOptions(args []string, out io.Writer) (authorOptions, error) {
	const author = "author"
	var options authorOptions
	var problem bytes.Buffer
	tool := pzm.New(rashCommand, "author a scene for a still render",
		pzm.Build(build), pzm.Built(built), pzm.Who(who), pzm.Sessions(sessions))
	decode := func(call pzm.Call) error {
		provider, err := readAuthorProvider(call)
		if err != nil {
			return err
		}
		options = authorOptions{provider: provider, words: call.Args()}
		return nil
	}
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine,
		verb.NoOne, verb.Light)
	tool.Verb(author, verb.NoShort, "author a scene", "Select one provider.",
		"Example_rashAuthor", facts, decode,
		pzm.Value(providerFlag, verb.NoShort, providerFlagHelp))
	words := append([]string{author}, authorProse(args)...)
	if tool.RunWith(words, nil, out, &problem) != 0 {
		return options, errors.New(strings.TrimSpace(problem.String()))
	}
	if options.provider == "" {
		return options, errors.New("rash: --provider needs local, mlx, anthropic or openai")
	}
	return options, nil
}

// readAuthorProvider makes local the default and validates any explicit choice.
func readAuthorProvider(call pzm.Call) (rashProvider, error) {
	if !call.Given(providerFlag) {
		return rashLocal, nil
	}
	provider := rashProvider(call.Value(providerFlag))
	switch provider {
	case rashLocal, rashMLX, rashOpenAI, rashAnthropic:
		return provider, nil
	default:
		return "", errors.New("--provider needs local, mlx, anthropic or openai")
	}
}

// authorProse marks the start of a render description, so signed values
// and flag-looking words farther into it are passed as prose.
func authorProse(args []string) []string {
	first := 1
	if args[nothing] == providerWord {
		first++
	}
	if len(args) <= first || strings.HasPrefix(args[first], "--") {
		return args
	}
	return slices.Concat(args[:first], []string{"--"}, args[first:])
}

// authorTarget resolves one chosen service. Local is the sole default.
func authorTarget(dir string, provider rashProvider,
	settings slayerconfig.Settings) (rashTarget, error) {
	switch provider {
	case "", rashLocal:
		target, err := configuredCrushTarget(dir, settings)
		target.contextTokens = settings.RashOllamaContext
		return target, err
	case rashOpenAI:
		return cloudTarget(provider, settings.RashOpenAIModel,
			"rash-openai-model", openAIKey)
	case rashAnthropic:
		return cloudTarget(provider, settings.RashAnthropicModel,
			"rash-anthropic-model", anthropicKey)
	default:
		return rashTarget{}, fmt.Errorf("rash: unknown provider %q", provider)
	}
}

// cloudTarget verifies that an explicit provider can be used without ever
// retaining the credential in the target.
func cloudTarget(provider rashProvider, model, setting, key string) (rashTarget, error) {
	if strings.TrimSpace(model) == "" {
		return rashTarget{}, fmt.Errorf("rash: configure %s first", setting)
	}
	if strings.TrimSpace(os.Getenv(key)) == "" {
		return rashTarget{}, fmt.Errorf("rash: set %s for %s", key, provider)
	}
	return rashTarget{service: provider, provider: string(provider), model: model}, nil
}

// remote reports whether the target needs per-turn cloud handling.
func (target rashTarget) remote() bool {
	return target.service == rashOpenAI || target.service == rashAnthropic
}

// rashChildEnvironment keeps provider credentials out of startup hooks
// and the renderer. Only the selected client's request uses its key.
func rashChildEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == openAIKey || name == anthropicKey
	})
}

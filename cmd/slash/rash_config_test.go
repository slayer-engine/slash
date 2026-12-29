package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// fixtureSecrets are the keys in the fixture configs; none may ever be
// held or said.
var fixtureSecrets = []string{"sk-fixture-secret-never-print",
	"sk-fixture-local-secret-never-print"}

// noSecrets fails when text holds a fixture key.
func noSecrets(t *testing.T, text string) {
	t.Helper()
	for _, secret := range fixtureSecrets {
		if strings.Contains(text, secret) {
			t.Errorf("a key reached the output: %q", text)
		}
	}
}

// namedConfig points slayer's settings at a crush file by the
// rash-crush-config key.
func namedConfig(t *testing.T, crush string) {
	t.Helper()
	path, err := filepath.Abs(crush)
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(t.TempDir(), "config")
	text := "rash-crush-config " + path + "\n"
	if err = os.WriteFile(settings, []byte(text), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
}

// lookupOf is an environment lookup that answers from a map.
func lookupOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// TestTheNamedCrushFileIsTheOnlyOneRead
//
//	tests: crushTarget, configuredCrushTarget
//	behaviour: with a crush file named in the settings, only that file is read, whatever else is set
//	added: 2026-12-09
func TestTheNamedCrushFileIsTheOnlyOneRead(t *testing.T) {
	namedConfig(t, "testdata/crush-hook.json")
	t.Setenv("CRUSH_GLOBAL_CONFIG", t.TempDir())
	target, err := crushTarget(t.TempDir())
	if err != nil || target.model != "bonsai-fixture" ||
		target.provider != "bonsai" {
		t.Errorf("got %+v, %v", target, err)
	}
}

// TestANamedCrushFileThatIsMissingIsSaidByPath
//
//	tests: crushTarget, configuredCrushTarget
//	behaviour: a crush file named in the settings that is not there is refused, naming its path
//	added: 2026-12-09
//	anti-test of: TestTheNamedCrushFileIsTheOnlyOneRead
func TestANamedCrushFileThatIsMissingIsSaidByPath(t *testing.T) {
	// A loader that skips a named file that is missing passes the
	// positive and fails here.
	namedConfig(t, "testdata/none.json")
	_, err := crushTarget(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "none.json") {
		t.Errorf("got %v, want the path", err)
	}
}

// TestANamedFileWithOnlyRemoteProvidersSaysSoAndNeverItsKey
//
//	tests: crushTarget, noLocalProvider
//	behaviour: a named crush file with only remote providers is refused, says where to look, and holds no key
//	added: 2026-12-09
func TestANamedFileWithOnlyRemoteProvidersSaysSoAndNeverItsKey(t *testing.T) {
	namedConfig(t, "testdata/crush-remote-only.json")
	_, err := crushTarget(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("got %v", err)
	}
	noSecrets(t, err.Error())
}

// TestOnlyARemoteProviderMeansNoTargetAndASayingOfWhereToLook
//
//	tests: crushFile.target, noLocalProvider, loadCrush
//	behaviour: a file with only a remote provider loads, gives no target, and the saying names where to look
//	added: 2026-12-09
//	anti-test of: TestANamedFileWithOnlyRemoteProvidersSaysSoAndNeverItsKey
func TestOnlyARemoteProviderMeansNoTargetAndASayingOfWhereToLook(t *testing.T) {
	// A loader that refuses a remote-only file, or a target that picks a
	// remote provider, passes the positive and fails here.
	file, err := loadCrush([]string{"testdata/crush-remote-only.json"})
	if err != nil {
		t.Fatal(err)
	}
	if target, found := file.target(); found {
		t.Fatalf("a remote provider was chosen: %+v", target)
	}
	said := noLocalProvider("config/crush/crush.json").Error()
	for _, want := range []string{"127.0.0.1", "localhost",
		"config/crush/crush.json", ".crush.json"} {
		if !strings.Contains(said, want) {
			t.Errorf("message lacks %q: %s", want, said)
		}
	}
	noSecrets(t, said)
}

// TestLocalProvidersAreReadFromCrushsFile
//
//	tests: loadCrush, crushFile.target
//	behaviour: the large model crush selects is the target, and Ollama's port marks it as Ollama
//	added: 2026-12-09
func TestLocalProvidersAreReadFromCrushsFile(t *testing.T) {
	file, err := loadCrush([]string{"testdata/crush-local.json"})
	if err != nil {
		t.Fatal(err)
	}
	target, found := file.target()
	if !found || target.model != "qwen-fixture" || !target.ollama ||
		target.endpoint != "http://localhost:11434/v1" {
		t.Errorf("got %+v, %v", target, found)
	}
}

// TestARemoteProviderAndItsKeyAreIgnored
//
//	tests: crushFile.target, crushFile.local
//	behaviour: a selected remote provider is passed over for a local one, and its key is never held
//	added: 2026-12-09
//	anti-test of: TestLocalProvidersAreReadFromCrushsFile
func TestARemoteProviderAndItsKeyAreIgnored(t *testing.T) {
	// A target that follows the selected model whatever its host passes
	// the positive and fails here.
	file, err := loadCrush([]string{"testdata/crush-remote.json"})
	if err != nil {
		t.Fatal(err)
	}
	target, found := file.target()
	if !found || target.model != "bonsai-fixture" || target.ollama {
		t.Errorf("the selected remote model was used: %+v", target)
	}
	noSecrets(t, fmt.Sprintf("%+v %#v", target, file))
}

// TestAFileThatIsNotJSONIsRefusedByPathWithoutItsContent
//
//	tests: loadCrush
//	behaviour: a crush file that is not JSON is refused by its path, and none of its content is said
//	added: 2026-12-09
func TestAFileThatIsNotJSONIsRefusedByPathWithoutItsContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), crushFileName)
	secret := fixtureSecrets[0]
	if err := os.WriteFile(path, []byte(`{"api_key": "`+secret+`" oops`),
		fileMode); err != nil {
		t.Fatal(err)
	}
	_, err := loadCrush([]string{path})
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("got %v, want the path", err)
	}
	noSecrets(t, err.Error())
}

// TestMissingFilesAreSkipped
//
//	tests: loadCrush
//	behaviour: a crush file that is not there is skipped and loads as nothing
//	added: 2026-12-09
//	anti-test of: TestAFileThatIsNotJSONIsRefusedByPathWithoutItsContent
func TestMissingFilesAreSkipped(t *testing.T) {
	// A loader that refuses every bad path passes the positive and fails
	// here.
	file, err := loadCrush([]string{filepath.Join(t.TempDir(), "none.json")})
	if err != nil || len(file.Providers) != nothing {
		t.Errorf("got %+v, %v", file, err)
	}
}

// TestProjectFileLaysOverTheUsersAndHiddenOverPlain
//
//	tests: crushPaths, loadCrush, crushFile.lay, boundedDirs
//	behaviour: a project file lays over the user's, a hidden one over a plain one, a field at a time
//	added: 2026-12-09
func TestProjectFileLaysOverTheUsersAndHiddenOverPlain(t *testing.T) {
	root := t.TempDir()
	put(t, root, gitFolder+"/HEAD", "ref: refs/heads/x\n")
	put(t, root, "crush.json", `{"providers":{"a":`+
		`{"base_url":"http://127.0.0.1:1/v1","models":[{"id":"plain"}]}}}`)
	put(t, root, ".crush.json", `{"providers":{"a":`+
		`{"models":[{"id":"hidden"}]}}}`)
	lookup := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return filepath.Join(root, "config")
		}
		return ""
	}
	paths := crushPaths(filepath.Join(root, "sub"), root, lookup)
	put(t, root, "config/crush/crush.json", `{"providers":{"a":`+
		`{"base_url":"http://127.0.0.1:9/v1","models":[{"id":"user"}]}}}`)
	file, err := loadCrush(paths)
	if err != nil {
		t.Fatal(err)
	}
	target, found := file.target()
	if !found || target.model != "hidden" ||
		target.endpoint != "http://127.0.0.1:1/v1" {
		t.Errorf("got %+v, %v", target, found)
	}
	if paths[1] != filepath.Join(root, "config", "crush", crushFileName) {
		t.Errorf("the user's file is %q", paths[1])
	}
}

// TestAFileThatNamesNothingLeavesTheEarlierOnesAlone
//
//	tests: loadCrush, crushFile.lay
//	behaviour: a later file with no providers or models changes nothing of what the earlier one gave
//	added: 2026-12-11
//	anti-test of: TestProjectFileLaysOverTheUsersAndHiddenOverPlain
func TestAFileThatNamesNothingLeavesTheEarlierOnesAlone(t *testing.T) {
	// A loader that replaces the earlier file whole passes the positive
	// and fails here.
	root := t.TempDir()
	put(t, root, "empty.json", "{}")
	file, err := loadCrush([]string{"testdata/crush-local.json", filepath.Join(root, "empty.json")})
	target, found := file.target()
	if err != nil || !found || target.model != "qwen-fixture" {
		t.Errorf("got %+v, %v, %v", target, found, err)
	}
}

// TestAHookIsNamedByItsNameOrElseItsCommand
//
//	tests: crushHook.displayName
//	behaviour: a hook with a name shows the name
//	added: 2026-12-11
func TestAHookIsNamedByItsNameOrElseItsCommand(t *testing.T) {
	hook := crushHook{Name: "start bonsai", Command: "/fixture/start.sh"}
	if got := hook.displayName(); got != "start bonsai" {
		t.Errorf("got %q", got)
	}
}

// TestAHookWithNoNameIsShownByItsCommand
//
//	tests: crushHook.displayName
//	behaviour: a hook with no name shows its command
//	added: 2026-12-11
//	anti-test of: TestAHookIsNamedByItsNameOrElseItsCommand
func TestAHookWithNoNameIsShownByItsCommand(t *testing.T) {
	// A display that always shows the command passes the positive only
	// if the name is ignored, and fails here when it is not.
	if got := (crushHook{Command: "/fixture/start.sh"}).displayName(); got != "/fixture/start.sh" {
		t.Errorf("got %q", got)
	}
}

// TestTheUsersAndTheDataFilesFollowTheirOverrides
//
//	tests: userCrush, dataCrush
//	behaviour: the global config and data folders, or the XDG ones, decide where crush's files are
//	added: 2026-12-11
func TestTheUsersAndTheDataFilesFollowTheirOverrides(t *testing.T) {
	lookup := lookupOf(map[string]string{"CRUSH_GLOBAL_CONFIG": "/g/config", "CRUSH_GLOBAL_DATA": "/g/data"})
	root := t.TempDir()
	if got := userCrush(root, lookup); got != "/g/config/crush.json" {
		t.Errorf("user file %q", got)
	}
	if got := dataCrush(root, lookup); got != "/g/data/crush.json" {
		t.Errorf("data file %q", got)
	}
	xdg := lookupOf(map[string]string{"XDG_CONFIG_HOME": "/x/config", "XDG_DATA_HOME": "/x/data"})
	if got := dataCrush(root, xdg); got != "/x/data/crush/crush.json" {
		t.Errorf("data file %q", got)
	}
}

// TestWithNoOverridesCrushsFilesAreUnderTheHome
//
//	tests: userCrush, dataCrush
//	behaviour: with no overrides the files are under .config and .local/share in the home folder
//	added: 2026-12-11
//	anti-test of: TestTheUsersAndTheDataFilesFollowTheirOverrides
func TestWithNoOverridesCrushsFilesAreUnderTheHome(t *testing.T) {
	// A lookup that trusts the environment over the home passes the
	// positive and fails here, where the environment is empty.
	none := lookupOf(nil)
	root := t.TempDir()
	if got := userCrush(root, none); got != filepath.Join(root, ".config", "crush", "crush.json") {
		t.Errorf("user file %q", got)
	}
	if got := dataCrush(root, none); got != filepath.Join(root, ".local", "share", "crush", "crush.json") {
		t.Errorf("data file %q", got)
	}
}

// TestAFileThatCannotBeReadIsRefusedByPath
//
//	tests: loadCrush
//	behaviour: a path that exists but cannot be read as a file is refused by path, not skipped
//	added: 2026-12-11
func TestAFileThatCannotBeReadIsRefusedByPath(t *testing.T) {
	folder := t.TempDir()
	_, err := loadCrush([]string{folder})
	failWith(t, err, "cannot read "+folder)
}

// TestAFileWithNoProvidersLoadsAsNothing
//
//	tests: loadCrush
//	behaviour: a file that reads and holds no providers loads without a refusal
//	added: 2026-12-11
//	anti-test of: TestAFileThatCannotBeReadIsRefusedByPath
func TestAFileWithNoProvidersLoadsAsNothing(t *testing.T) {
	// A loader that refuses every file passes the positive and fails
	// here.
	root := t.TempDir()
	put(t, root, "empty.json", "{}")
	file, err := loadCrush([]string{filepath.Join(root, "empty.json")})
	if err != nil || len(file.Providers) != nothing {
		t.Errorf("got %+v, %v", file, err)
	}
}

// TestOnlyACredentialFreeLoopbackAddressIsLocal
//
//	tests: isLocal
//	behaviour: loopback hosts over http or https, with a port or not, are local
//	added: 2026-12-11
func TestOnlyACredentialFreeLoopbackAddressIsLocal(t *testing.T) {
	for _, base := range []string{"http://127.0.0.1:1/v1", "https://localhost", "http://[::1]:2/v1", "http://LOCALHOST/"} {
		if !isLocal(base) {
			t.Errorf("%q was not local", base)
		}
	}
}

// TestAnAddressWithACredentialAQueryAnotherHostOrSchemeIsNotLocal
//
//	tests: isLocal
//	behaviour: a user, query, fragment, other scheme or other host, or an address that is not a URL, is not local
//	added: 2026-12-11
//	anti-test of: TestOnlyACredentialFreeLoopbackAddressIsLocal
func TestAnAddressWithACredentialAQueryAnotherHostOrSchemeIsNotLocal(t *testing.T) {
	// A check that looks only at the host passes the positive and fails
	// on most lines here.
	for _, base := range []string{"http://user:pass@127.0.0.1/", "http://127.0.0.1/?key=1",
		"http://127.0.0.1/#x", "http://127.0.0.1/?", "ftp://127.0.0.1/", "http://example.com/", "http://%zz"} {
		if isLocal(base) {
			t.Errorf("%q was local", base)
		}
	}
}

// TestAProviderIsOllamaByItsPortItsTypeOrItsName
//
//	tests: crushFile.local
//	behaviour: a local provider is Ollama by port 11434, by type ollama, or by an ollama name
//	added: 2026-12-11
func TestAProviderIsOllamaByItsPortItsTypeOrItsName(t *testing.T) {
	file := crushFile{Providers: map[string]crushProvider{
		"port":      {BaseURL: "http://127.0.0.1:11434/v1", Models: []crushModel{{ID: "m"}}},
		"typed":     {BaseURL: "http://127.0.0.1:1/v1", Type: "ollama", Models: []crushModel{{ID: "m"}}},
		"My-Ollama": {BaseURL: "http://127.0.0.1:2/v1", Models: []crushModel{{ID: "m"}}},
		"plain":     {BaseURL: "http://127.0.0.1:3/v1", Models: []crushModel{{ID: "m"}}},
	}}
	for name, want := range map[string]bool{"port": true, "typed": true, "My-Ollama": true, "plain": false} {
		target, found := file.local(name, "")
		if !found || target.ollama != want || target.model != "m" {
			t.Errorf("%s: got %+v, %v", name, target, found)
		}
	}
}

// TestADisabledRemoteOrModellessProviderIsNotChosen
//
//	tests: crushFile.local
//	behaviour: a provider that is disabled, not on loopback, absent, or has no model is not found
//	added: 2026-12-11
//	anti-test of: TestAProviderIsOllamaByItsPortItsTypeOrItsName
func TestADisabledRemoteOrModellessProviderIsNotChosen(t *testing.T) {
	// A chooser that takes any provider named passes the positive and
	// fails here.
	models := []crushModel{{ID: "m"}}
	file := crushFile{Providers: map[string]crushProvider{
		"off":    {BaseURL: "http://127.0.0.1:1/v1", Disable: true, Models: models},
		"remote": {BaseURL: "https://example.com/v1", Models: models},
		"empty":  {BaseURL: "http://127.0.0.1:2/v1"},
	}}
	for _, name := range []string{"off", "remote", "empty", "absent"} {
		if target, found := file.local(name, ""); found {
			t.Errorf("%s was chosen: %+v", name, target)
		}
	}
}

// TestHooksThatMatchTheModelAreRunOnceEach
//
//	tests: crushFile.preModelHooks
//	behaviour: hooks with no matcher or a matching one are kept, each command once, in order
//	added: 2026-12-11
func TestHooksThatMatchTheModelAreRunOnceEach(t *testing.T) {
	file := crushFile{Hooks: map[string][]crushHook{preModelEvent: {
		{Command: "/start/all"},
		{Command: "/start/all", Name: "again"},
		{Command: "/start/bonsai", Matcher: "^bonsai/"},
	}}}
	got := file.preModelHooks("bonsai", "m")
	if len(got) != 2 || got[0].Command != "/start/all" || got[1].Command != "/start/bonsai" {
		t.Errorf("got %+v", got)
	}
}

// TestHooksThatNameNoCommandOrAMatcherThatFailsAreLeftOut
//
//	tests: crushFile.preModelHooks
//	behaviour: a hook with no command, a matcher that is not a pattern, or one that does not match is dropped
//	added: 2026-12-11
//	anti-test of: TestHooksThatMatchTheModelAreRunOnceEach
func TestHooksThatNameNoCommandOrAMatcherThatFailsAreLeftOut(t *testing.T) {
	// A filter that keeps every hook passes the positive and fails here.
	file := crushFile{Hooks: map[string][]crushHook{preModelEvent: {
		{Matcher: "^bonsai/"},
		{Command: "/start/broken", Matcher: "("},
		{Command: "/start/cloud", Matcher: "^cloud/"},
	}}}
	if got := file.preModelHooks("bonsai", "m"); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

// TestSettingsThatCannotBePlacedAreRefusedByTheCrushTarget
//
//	tests: crushTarget
//	behaviour: a settings path that is not absolute is refused with the rash prefix before crush is read
//	added: 2026-12-11
func TestSettingsThatCannotBePlacedAreRefusedByTheCrushTarget(t *testing.T) {
	t.Setenv("SLAYER_CONFIG", "relative/config")
	_, err := crushTarget(t.TempDir())
	failWith(t, err, "rash: SLAYER_CONFIG")
}

// TestAStandaloneEndpointIsUsedWithoutReadingCrush
//
//	tests: configuredCrushTarget
//	behaviour: a local endpoint in the settings gives a standalone target and no crush file is read
//	added: 2026-12-11
//	anti-test of: TestSettingsThatCannotBePlacedAreRefusedByTheCrushTarget
func TestAStandaloneEndpointIsUsedWithoutReadingCrush(t *testing.T) {
	// A target that always reads crush passes the positive and fails
	// here, where the named crush file is not there.
	settings := slayerconfig.Settings{RashLocalEndpoint: "http://127.0.0.1:8081/v1",
		RashCrushConfig: filepath.Join(t.TempDir(), "none.json")}
	target, err := configuredCrushTarget(t.TempDir(), settings)
	if err != nil || !target.standalone || target.endpoint != "http://127.0.0.1:8081/v1" {
		t.Errorf("got %+v, %v", target, err)
	}
}

// TestANamedCrushFileThatIsNotJSONIsRefusedByTheConfiguredTarget
//
//	tests: configuredCrushTarget
//	behaviour: a named crush file that is not JSON is refused with the rash prefix and its path
//	added: 2026-12-11
func TestANamedCrushFileThatIsNotJSONIsRefusedByTheConfiguredTarget(t *testing.T) {
	root := t.TempDir()
	put(t, root, "crush.json", "not json")
	named := filepath.Join(root, "crush.json")
	_, err := configuredCrushTarget(root, slayerconfig.Settings{RashCrushConfig: named})
	failWith(t, err, "rash: "+named)
}

// TestANamedCrushFileThatIsValidIsReadByTheConfiguredTarget
//
//	tests: configuredCrushTarget
//	behaviour: a named crush file that is valid gives its local model as the target
//	added: 2026-12-11
//	anti-test of: TestANamedCrushFileThatIsNotJSONIsRefusedByTheConfiguredTarget
func TestANamedCrushFileThatIsValidIsReadByTheConfiguredTarget(t *testing.T) {
	// A target that refuses every named file passes the positive and
	// fails here.
	named, err := filepath.Abs("testdata/crush-hook.json")
	if err != nil {
		t.Fatal(err)
	}
	target, err := configuredCrushTarget(t.TempDir(), slayerconfig.Settings{RashCrushConfig: named})
	if err != nil || target.provider != "bonsai" {
		t.Errorf("got %+v, %v", target, err)
	}
}

// TestANamedLocalModelThatCrushHasIsTheTarget
//
//	tests: selectLocalModel, crushFile.local
//	behaviour: a named provider and model that crush has are the target; with none named crush's own order is used
//	added: 2026-12-11
func TestANamedLocalModelThatCrushHasIsTheTarget(t *testing.T) {
	file, err := loadCrush([]string{"testdata/crush-local.json"})
	if err != nil {
		t.Fatal(err)
	}
	named, err := selectLocalModel(file, slayerconfig.Settings{RashLocalModel: []string{"llama", "bonsai-fixture"}}, "where")
	if err != nil || named.provider != "llama" {
		t.Errorf("named: got %+v, %v", named, err)
	}
	chosen, err := selectLocalModel(file, slayerconfig.Settings{}, "where")
	if err != nil || chosen.model != "qwen-fixture" {
		t.Errorf("chosen: got %+v, %v", chosen, err)
	}
	standalone, err := selectLocalModel(crushFile{}, slayerconfig.Settings{}, "where")
	if err != nil || !standalone.standalone {
		t.Errorf("standalone: got %+v, %v", standalone, err)
	}
}

// TestALocalModelNameThatCrushCannotMeetIsRefused
//
//	tests: selectLocalModel, noLocalProvider
//	behaviour: three names, an empty model, an unknown provider, or a named crush with no local one is refused
//	added: 2026-12-11
//	anti-test of: TestANamedLocalModelThatCrushHasIsTheTarget
func TestALocalModelNameThatCrushCannotMeetIsRefused(t *testing.T) {
	// A selector that falls back to the standalone model whatever was
	// asked passes the positive and fails here.
	file, err := loadCrush([]string{"testdata/crush-local.json"})
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"llama", "m", "x"}, {"llama", ""}, {"nowhere", "m"}} {
		_, err := selectLocalModel(file, slayerconfig.Settings{RashLocalModel: names}, "where")
		failWith(t, err, "rash-local-model needs an enabled loopback Crush provider")
	}
	_, err = selectLocalModel(crushFile{}, slayerconfig.Settings{RashCrushConfig: "/named/crush.json"}, "/named/crush.json")
	failWith(t, err, "/named/crush.json")
}

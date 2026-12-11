package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestTheNamedCrushFileIsTheOnlyOneRead(t *testing.T) {
	namedConfig(t, "testdata/crush-hook.json")
	t.Setenv("CRUSH_GLOBAL_CONFIG", t.TempDir())
	target, err := crushTarget(t.TempDir())
	if err != nil || target.model != "bonsai-fixture" ||
		target.provider != "bonsai" {
		t.Errorf("got %+v, %v", target, err)
	}
}

func TestANamedCrushFileThatIsMissingIsSaidByPath(t *testing.T) {
	namedConfig(t, "testdata/none.json")
	_, err := crushTarget(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "none.json") {
		t.Errorf("got %v, want the path", err)
	}
}

func TestANamedFileWithOnlyRemoteProvidersSaysSoAndNeverItsKey(t *testing.T) {
	namedConfig(t, "testdata/crush-remote-only.json")
	_, err := crushTarget(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("got %v", err)
	}
	noSecrets(t, err.Error())
}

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

func TestARemoteProviderAndItsKeyAreIgnored(t *testing.T) {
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

func TestOnlyARemoteProviderMeansNoTargetAndASayingOfWhereToLook(t *testing.T) {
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

func TestMissingFilesAreSkipped(t *testing.T) {
	file, err := loadCrush([]string{filepath.Join(t.TempDir(), "none.json")})
	if err != nil || len(file.Providers) != nothing {
		t.Errorf("got %+v, %v", file, err)
	}
}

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

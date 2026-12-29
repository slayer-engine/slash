package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/expand"
)

// TestTurtleUtilityWinsOverPATHAndUnknownNameFallsThrough
//
//	tests: turtleCommands
//	behaviour: turtle's own utility runs in place of one on PATH and a name it lacks falls through
//	added: 2026-12-09
func TestTurtleUtilityWinsOverPATHAndUnknownNameFallsThrough(t *testing.T) {
	root := smallCheckout(t)
	testBin := t.TempDir()
	executable(t, testBin, "cat", "#!/bin/sh\nprintf 'system cat ran\\n'\n")
	executable(t, testBin, "shell-probe", "#!/bin/sh\nprintf 'external fallback ran\\n'\n")
	t.Setenv("PATH", testBin)
	put(t, root, "signal.txt", "from Turtle cat\n")
	out := session(t, root, "cat signal.txt\nshell-probe\nmissing-command 2>&1\necho status=$?\n")
	requireTranscript(t, out, "\nfrom Turtle cat\n", "\nexternal fallback ran\n", "\nstatus=127\n")
	if strings.Contains(out, "system cat ran") {
		t.Fatalf("PATH shadow ran: %q", out)
	}
}

// TestTurtlePipelinesForwardStreamsAndPreserveFailure
//
//	tests: turtleCommands
//	behaviour: pipelines pass input and both output streams on and keep the last command's failure
//	added: 2026-12-09
func TestTurtlePipelinesForwardStreamsAndPreserveFailure(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nIFS= read -r input\n"+
		"printf 'got=%s\\n' \"$input\"\nprintf 'error-marker\\n' >&2\nexit 7\n")
	out := session(t, root, "printf 'ball\\n' | tee saved | pre-flight > received 2> diagnostics\n"+
		"echo pipeline=$?\ncat saved received diagnostics\n"+
		"grep hit absent 2>&1\necho grep=$?\n")
	requireTranscript(t, out, "\npipeline=7\n", "\nball\ngot=ball\nerror-marker\n", "\ngrep=2\n")
	for name, want := range map[string]string{"saved": "ball\n", "received": "got=ball\n", "diagnostics": "error-marker\n"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(raw) != want {
			t.Errorf("%s = %q, %v", name, raw, err)
		}
	}
}

// TestNestedTurtleCommandsUseTheSameCheckoutHandoff
//
//	tests: turtleCommands
//	behaviour: env, xargs and find hand pre-flight to the checkout slayer with the right environment
//	added: 2026-12-09
func TestNestedTurtleCommandsUseTheSameCheckoutHandoff(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'checkout|%s|%s|%s\\n' \"$1\" \"$2\" \"${SHADE-unset}\"\n")
	other := t.TempDir()
	executable(t, other, "pre-flight", "#!/bin/sh\nprintf 'PATH pre-flight ran\\n'\n")
	t.Setenv("PATH", other)
	t.Setenv("SHADE", "inherited")
	out := session(t, root, "unset SHADE\n"+
		"env SHADE=blue pre-flight blue-arg 2>&1\necho env=$?\n"+
		"printf 'xarg\\n' | xargs pre-flight 2>&1\necho xargs=$?\n"+
		"find plain -name notes.txt -exec pre-flight '{}' ';' 2>&1\necho find=$?\n")
	requireTranscript(t, out, "\ncheckout|pre-flight|blue-arg|blue\n", "\nenv=0\n",
		"\ncheckout|pre-flight|xarg|unset\n", "\nxargs=0\n",
		"\ncheckout|pre-flight|plain/notes.txt|unset\n", "\nfind=0\n")
	if strings.Contains(out, "PATH pre-flight ran") {
		t.Fatalf("nested command ran a PATH homonym: %q", out)
	}
}

// TestTurtleFileOperationsUseShellDirectory
//
//	tests: turtleCommands
//	behaviour: cp, mv, cat and rm act in the shell's folder and leave other folders alone
//	added: 2026-12-09
func TestTurtleFileOperationsUseShellDirectory(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "keep.txt", "outside the subdirectory\n")
	out := session(t, root, "cd plain\ncp notes.txt copy.txt\nmv copy.txt moved.txt\n"+
		"cat moved.txt\nrm moved.txt\nrm nonexistent 2>&1\necho missing=$?\n")
	requireTranscript(t, out, "\nno code here\n", "\nmissing=1\n")
	raw, err := os.ReadFile(filepath.Join(root, "keep.txt"))
	if err != nil || string(raw) != "outside the subdirectory\n" {
		t.Fatalf("unrelated file changed: %q, %v", raw, err)
	}
	for _, name := range []string{"plain/copy.txt", "plain/moved.txt", "copy.txt", "moved.txt"} {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected file %s: %v", name, err)
		}
	}
}

func executable(t *testing.T, root, relative, text string) {
	t.Helper()
	put(t, root, relative, text)
	if err := os.Chmod(filepath.Join(root, relative), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestNestedTurtleDirectoryChangeKeepsSlayerInTheCheckout
//
//	tests: turtleCommands
//	behaviour: find execdir runs the slayer from a folder in the checkout and refuses one above its root
//	added: 2026-12-09
func TestNestedTurtleDirectoryChangeKeepsSlayerInTheCheckout(t *testing.T) {
	root, outside := smallCheckout(t), t.TempDir()
	put(t, outside, "outside.txt", "outside\n")
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'child leaf=%s\\n' \"${PWD##*/}\"\n")
	out := session(t, root, "find plain -name notes.txt -execdir pre-flight '{}' ';'\necho inside=$?\n"+
		"find '"+outside+"' -name outside.txt -execdir pre-flight '{}' ';' 2>&1\necho outside-find=$?\n")
	requireTranscript(t, out, "\nchild leaf=plain\n", "\ninside=0\n",
		"will not run Slayer above the checkout root", "\noutside-find=0\n")
	if strings.Count(out, "\nchild leaf=") != 1 {
		t.Fatalf("handoff ran outside: %q", out)
	}
}

// TestEffectiveEnvironmentEachCanStopAtTheFirstEntry
//
//	tests: effectiveEnvironment.Each
//	behaviour: Each visits every variable once and stops when the visitor says stop
//	added: 2026-12-09
func TestEffectiveEnvironmentEachCanStopAtTheFirstEntry(t *testing.T) {
	env := effectiveEnvironment{expand.ListEnviron("ONE=first", "TWO=second")}
	seen := make(map[string]string)
	env.Each(func(name string, value expand.Variable) bool {
		seen[name] = value.String()
		return true
	})
	if len(seen) != 2 || seen["ONE"] != "first" || seen["TWO"] != "second" {
		t.Fatalf("environment: %v", seen)
	}
	calls := 0
	env.Each(func(string, expand.Variable) bool {
		calls++
		return false
	})
	if calls != 1 {
		t.Fatalf("stop callback called %d times", calls)
	}
}

// TestTurtleNestedProgramsPreserveExitAndRefuseMissingCommands
//
//	tests: turtleCommands
//	behaviour: nested programs pass on their exit status and a missing command exits 127
//	added: 2026-12-09
func TestTurtleNestedProgramsPreserveExitAndRefuseMissingCommands(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'shade=%s\\n' \"${SHADE-unset}\"\nexit 7\n")
	t.Setenv("SHADE", "inherited")
	out := session(t, root, "env -i slayer pre-flight\necho child=$?\n"+
		"printf 'item\\n' | xargs pre-flight\necho xargs=$?\n"+
		"env no-such-slash-probe 2>&1\necho missing=$?\n")
	requireTranscript(t, out, "\nshade=unset\n", "\nchild=7\n",
		"\nshade=inherited\n", "\nxargs=123\n", "\nmissing=127\n")
}

// TestTurtleKeepsTheShellBuiltinsAndHandlesNestedUtilityInput
//
//	tests: turtleCommands
//	behaviour: a program on PATH named like a shell builtin does not replace the builtin
//	added: 2026-12-09
//	anti-test of: TestTurtleUtilityWinsOverPATHAndUnknownNameFallsThrough
func TestTurtleKeepsTheShellBuiltinsAndHandlesNestedUtilityInput(t *testing.T) {
	// A handler that let PATH win over every name, builtins included,
	// passes the positive, whose PATH cat is no builtin, and fails here.
	root := smallCheckout(t)
	other := t.TempDir()
	executable(t, other, "pwd", "#!/bin/sh\nprintf 'PATH pwd ran\\n'\n")
	executable(t, other, "printf", "#!/bin/sh\nprintf 'PATH printf ran\\n'\n")
	t.Setenv("PATH", other)
	out := session(t, root, "cd plain\npwd\nprintf 'abc\\n' | env tr a-z A-Z\n")
	requireTranscript(t, out, "/plain\n", "\nABC\n")
	if strings.Contains(out, "PATH pwd ran") || strings.Contains(out, "PATH printf ran") {
		t.Fatalf("a builtin was replaced by a program on PATH: %q", out)
	}
}

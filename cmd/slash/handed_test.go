package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/slayer-engine/slayer/sets"
)

// spin stands in for heavy work in another process: a shell loop that
// holds a core for a moment in a child of its own, as game's tests and a
// script's commands do.
const spin = `i=0; while [ "$i" -lt 100000 ]; do i=$((i+1)); done`

// handedWorkloads are the measured runs of the verbs whose heavy work is
// another process's, in a small checkout made the working directory: rash
// at its prompt, sketch through a loopback model and a stand-in queue,
// code with a stand-in game, and script running a busy child.
func handedWorkloads(t *testing.T) []pzm.CPUWorkload {
	t.Helper()
	root := smallCheckout(t)
	put(t, root, "original.yaml", string(sets.ClayBall()))
	candidate := clayBall(t)
	candidate["scene"].(map[string]any)["name"] = "new showing"
	fixtureSketchFollowup(t, root, answerJSON(t, candidate, []string{}))
	put(t, root, "tools/game", "#!/bin/sh\n"+spin+"\n")
	if err := os.Chmod(filepath.Join(root, "tools", "game"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, root, "busy.slash", "sh -c '"+spin+"'\n")
	t.Setenv("PATH", filepath.Join(root, "tools")+
		string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(root)
	return []pzm.CPUWorkload{handed("rash", "help\nexit\n"),
		handed("sketch", "", "--from", "original.yaml", "Brighten the picture"),
		handed("code", "", "status"), handed("script", "", "busy.slash")}
}

// aloneVariable marks the process a test runs alone in.
const aloneVariable = "SLASH_TEST_ALONE"

// alone is whether this is the process the named test runs alone in. If
// it is not, it runs the test in one, says what that process said, and
// fails when it failed.
func alone(t *testing.T, name string) bool {
	t.Helper()
	if os.Getenv(aloneVariable) == name {
		return true
	}
	command := exec.CommandContext(t.Context(), os.Args[0],
		"-test.run=^"+name+"$", "-test.count=1")
	command.Env = append(os.Environ(), aloneVariable+"="+name)
	said, err := command.CombinedOutput()
	t.Logf("%s alone:\n%s", name, said)
	if err != nil {
		t.Fatalf("%s alone: %v", name, err)
	}
	return false
}

// handed is one verb's measured run: its input given, its output put
// aside, and what was measured said on the test's error stream.
func handed(name verb.Name, input string, args ...string) pzm.CPUWorkload {
	return pzm.NewCPUWorkload(name, args...).
		WithStreams(strings.NewReader(input), io.Discard).
		WithReport(os.Stderr)
}

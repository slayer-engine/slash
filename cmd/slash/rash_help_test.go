package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefineHelpAnswersBeforeTakingATurn(t *testing.T) {
	rig := newRig(t)
	before := rig.loop.session.Document().Hash()
	for _, words := range []string{"help", "?", "What can I do here?", "  HOW  DO I USE THIS? "} {
		t.Run(words, func(t *testing.T) {
			rig.loop.command(t.Context(), words)
			text := rig.out.String()
			rig.out.Reset()
			wants(t, text, "Refine this set", "Add 7 degrees to the field of view.",
				"show", "undo", "redo", "keep", "log", "exit")
			if len(rig.loop.session.Turns()) != 0 || rig.loop.session.Document().Hash() != before {
				t.Fatal("help changed the working set or recorded a turn")
			}
		})
	}
}

func TestRefineHelpLeavesAnEditBeginningWithHelpOnTheEditRoute(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), "Help me adjust the exposure.")
	text := rig.out.String()
	if strings.Contains(text, "Refine this set") || !strings.Contains(text, "no recorded reply") {
		t.Fatalf("edit route replied %q", text)
	}
}

func TestRefineScriptStartsWithoutTheTerminalGuide(t *testing.T) {
	rig := newRig(t)
	read := scripted(strings.NewReader("exit\n"), rig.out)
	rig.loop.prompts(t.Context(), read)
	if got := rig.out.String(); got != "rash> exit\n" {
		t.Fatalf("script transcript %q", got)
	}
}

func TestRefineAtATerminalShowsTheGuideBeforeReading(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	copied(t, humanFixture, root)
	copied(t, replayFixture, root)
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	refine := []string{"refine", "human.set.yaml", "--replay", "rash-replay.jsonl"}
	for _, entry := range []string{"direct", "shell"} {
		t.Run(entry, func(t *testing.T) {
			args, leave := refine, "exit\r"
			if entry == "shell" {
				args, leave = []string{"shell"}, "exit\rexit\r"
			}
			term := inTerminal(t, root, args...)
			if entry == "shell" {
				term.readUntil(t, "slash (slayer")
				term.typeKeys(t, "refine human.set.yaml --replay rash-replay.jsonl\r")
			}
			text := term.readUntil(t, "rash> ")
			wants(t, text, "Working set", "Describe one change", "Add 7 degrees to the field of view.", "Type help")
			term.typeKeys(t, "what can I do here?\r")
			term.readUntil(t, "Mark the latest edit as kept")
			term.finish(t, leave)
		})
	}
}

func TestRefineHelpIsDiscoverableFromSlash(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"refine", "--help"}} {
		var out, errs bytes.Buffer
		status := tool().RunWith(args, strings.NewReader(""), &out, &errs)
		if status != 0 || errs.Len() != 0 {
			t.Fatalf("%v exited %d, stderr %s", args, status, &errs)
		}
		wants(t, out.String(), "refine", "FILE", "describe", "help")
	}
}

func TestRefineStatusPreservesThePendingChoice(t *testing.T) {
	rig := newRig(t)
	rig.loop.awaitSketchSubject = true
	before := rig.loop.session.Document().Hash()
	rig.loop.command(t.Context(), "status")
	if !rig.loop.awaitSketchSubject || len(rig.loop.session.Turns()) != 0 ||
		rig.loop.session.Document().Hash() != before {
		t.Fatal("status changed the scene or prompt state")
	}
	wants(t, rig.out.String(), "Working set", "Describe your new scene", "Recorded turns 0")
}

func TestRefineShowOpensTheConsoleOnTheWorkingCopy(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nprintf 'Slayer %s\\n' \"$@\"\n")
	if err := os.Chmod(filepath.Join(root, "bin/slayer"), 0o755); err != nil {
		t.Fatal(err)
	}
	copied(t, humanFixture, root)
	copied(t, replayFixture, root)
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	term := inTerminal(t, root, "refine", "human.set.yaml", "--replay", "rash-replay.jsonl")
	term.readUntil(t, "rash> ")
	term.typeKeys(t, "show\r")
	text := term.readUntil(t, "Slayer --source-path")
	wants(t, text, "Slayer watch", "Slayer --console", "scene.set.yaml")
	term.finish(t, "exit\r")
}

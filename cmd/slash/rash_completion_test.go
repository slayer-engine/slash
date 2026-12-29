package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/slayer-engine/slayer/sets"
)

const clearRashLine = "\x01\x0b" // Control-A, Control-K

func rashTabCheckout(t *testing.T) string {
	t.Helper()
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	put(t, root, "clay-ball.yaml", string(sets.ClayBall()))
	put(t, root, setSchemaFile, "{}")
	put(t, root, "no-settings-file", "rash-local-model rash-tab-fixture\nrash-local-endpoint http://127.0.0.1:1\n")
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")
	return root
}

func rashTabOutput(t *testing.T, terminal *terminalSession, keys string, wants ...string) string {
	t.Helper()
	start := len(terminal.text())
	terminal.typeKeys(t, keys)
	deadline := time.Now().Add(childPatience)
	for time.Now().Before(deadline) {
		text := ansi.Strip(terminal.text()[start:])
		rest := text
		all := true
		for _, want := range wants {
			_, after, found := strings.Cut(rest, want)
			all = all && found
			rest = after
		}
		if all {
			return text
		}
		time.Sleep(pollEvery)
	}
	t.Fatalf("Rash did not show %q after keys %q, output: %q", wants, keys, terminal.text()[start:])
	return ""
}

// TestRashTabDirectRefineCompletesWithoutSubmitting
//
//	tests: rashCompleter.complete, rashCompleter.words
//	behaviour: Tab in a direct refine prompt fills a phrase or specimen and does not submit it
//	added: 2026-12-09
func TestRashTabDirectRefineCompletesWithoutSubmitting(t *testing.T) {
	terminal := inTerminal(t, rashTabCheckout(t), "refine", "clay-ball.yaml")
	terminal.readUntil(t, "rash> ")
	text := rashTabOutput(t, terminal, "list tur\t", "rash> list turbines")
	if strings.Contains(text, "Choose one authored specimen") {
		t.Fatal("Tab submitted the catalog request")
	}
	rashTabOutput(t, terminal, "\r", "Choose one authored specimen", "rash> ")
	rashTabOutput(t, terminal, "\t", "allison-t56")
	// No Enter: even a unique exact specimen stays in the line editor.
	text = rashTabOutput(t, terminal, clearRashLine+"ge-genx-2\t", "rash> ge-genx-2b-display")
	if strings.Contains(text, "Previous working set") {
		t.Fatal("Tab opened a different scene")
	}
	terminal.finish(t, clearRashLine+"exit\r")
}

// TestRashTabListsAmbiguousPhrasesAndEngineChoices
//
//	tests: rashCompleter.complete, rashCompleter.words
//	behaviour: Tab lists the phrases that share a prefix and offers inline or turbine when asked
//	added: 2026-12-09
func TestRashTabListsAmbiguousPhrasesAndEngineChoices(t *testing.T) {
	terminal := inTerminal(t, rashTabCheckout(t), "refine", "clay-ball.yaml")
	terminal.readUntil(t, "rash> ")
	text := rashTabOutput(t, terminal, "\t", "new sketch")
	wants(t, text, "gadget catalog", "list turbines")
	text = rashTabOutput(t, terminal, clearRashLine+"list \t", "list turbines")
	wants(t, text, "list rotary engines", "list radial engines")
	if strings.Contains(text, "Choose one authored specimen") {
		t.Fatal("ambiguous Tab submitted a catalog request")
	}
	rashTabOutput(t, terminal, clearRashLine+"design a new engine\r", "Reply inline or turbine.", "rash> ")
	text = rashTabOutput(t, terminal, "\t", "turbine")
	wants(t, text, "inline")
	text = rashTabOutput(t, terminal, clearRashLine+"tur\t", "rash> turbine")
	if strings.Contains(text, "Previous working set") {
		t.Fatal("Tab submitted the engine choice")
	}
	terminal.finish(t, clearRashLine+"exit\r")
}

// TestRashTabUsesWorkingSetExamplesAndNewSketchChoices
//
//	tests: rashCompleter.complete, rashCompleter.words
//	behaviour: Tab offers the working set's example questions and the specimens after new sketch
//	added: 2026-12-09
func TestRashTabUsesWorkingSetExamplesAndNewSketchChoices(t *testing.T) {
	root := rashTabCheckout(t)
	scene, err := saveEmbeddedGadget(t.TempDir(), "planetary gearbox", embeddedGearbox)
	if err != nil {
		t.Fatal(err)
	}
	terminal := inTerminal(t, root, "refine", scene)
	start := terminal.readUntil(t, "rash> ")
	wants(t, start, "Press Tab to complete a phrase. Press Enter to send it.",
		"What views does specimen have?")
	text := rashTabOutput(t, terminal, "what views does spec\t", "rash> what views does specimen have?")
	if strings.Contains(text, "Authored views") {
		t.Fatal("Tab ran the current-set question")
	}
	rashTabOutput(t, terminal, "\r", "Authored views", "rash> ")
	rashTabOutput(t, terminal, "help\r", "Press Tab to complete a phrase.", "rash> ")
	rashTabOutput(t, terminal, "new sketch turbine\r", "Gas turbine displays (38)", "rash> ")
	rashTabOutput(t, terminal, "\t", "allison-t56")
	terminal.finish(t, clearRashLine+"exit\r")
}

// TestRashTabNestedPromptsAndOuterFileCompletion
//
//	tests: rashCompleter.complete
//	behaviour: Tab works in each nested prompt, filling before the cursor and keeping the suffix
//	added: 2026-12-09
func TestRashTabNestedPromptsAndOuterFileCompletion(t *testing.T) {
	terminal := inTerminal(t, rashTabCheckout(t), "shell")
	terminal.readUntil(t, "slash (slayer")
	for _, open := range []struct{ line, prompt string }{
		{"refine clay-ball.yaml", "rash> "},
		{"rash --scene clay-ball.yaml", "rash> "},
		{"rash", "rash ("},
	} {
		rashTabOutput(t, terminal, open.line+"\r", open.prompt)
		// Tab fills just the missing text before the cursor, retaining
		// the original suffix. This works in both nested editors.
		text := rashTabOutput(t, terminal, "gad catalog\x01\x06\x06\x06\t", "gadget catalog")
		if strings.Contains(text, "Gadget specimens (") {
			t.Fatal("Tab submitted the catalog request")
		}
		rashTabOutput(t, terminal, "X", "gadgetX catalog")
		rashTabOutput(t, terminal, "\x7f\r", "Gadget specimens (", open.prompt)
		rashTabOutput(t, terminal, "exit\r", "slash (slayer")
	}
	rashTabOutput(t, terminal, "cat plain/no\t\r", "no code here")
	terminal.finish(t, "exit\r")
}

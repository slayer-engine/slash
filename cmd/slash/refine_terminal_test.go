package main

import (
	"bytes"
	"strings"
	"testing"
)

// refineAtATerminal runs one recorded refine turn in theme with a terminal
// for its input and output, and gives what the terminal was asked.
func refineAtATerminal(t *testing.T, theme string) string {
	t.Helper()
	refineFixture(t)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	master, slave := terminalPair(t)
	session := &terminalSession{master: master}
	go session.pump()
	var errs bytes.Buffer
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	code := made.RunWith([]string{"refine", "human.set.yaml", "--replay",
		"rash-replay.jsonl", "--theme", theme, "Set the hip breadth " +
			"multiplier to 1.04, keeping shoulder breadth unchanged."},
		slave, slave, &errs)
	if code != 0 {
		t.Fatalf("exit %d, errors %q", code, errs.String())
	}
	return session.text()
}

// TestRefineAtATerminalAsksForItsGround
//
//	tests: workflow.refineTheme
//	behaviour: refine at a terminal in the roles theme asks the terminal for its background colour
//	added: 2026-12-11
func TestRefineAtATerminalAsksForItsGround(t *testing.T) {
	if shown := refineAtATerminal(t, rolesTheme); !strings.Contains(shown,
		askBackground) {
		t.Errorf("the terminal was not asked for its background: %q", shown)
	}
}

// TestRefineInThePlainThemeAsksNoGround
//
//	tests: workflow.refineTheme
//	behaviour: refine at a terminal in the plain theme never asks the terminal for its background
//	added: 2026-12-11
//	anti-test of: TestRefineAtATerminalAsksForItsGround
func TestRefineInThePlainThemeAsksNoGround(t *testing.T) {
	// A refine that asked in every theme passes the positive and fails
	// here.
	if shown := refineAtATerminal(t, plainTheme); strings.Contains(shown,
		askBackground) {
		t.Errorf("the terminal was asked for its background: %q", shown)
	}
}

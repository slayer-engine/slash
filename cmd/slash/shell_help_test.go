package main

import (
	"strings"
	"testing"
)

// TestSlashArtistHelpAtTheOuterTerminal
//
//	tests: shell.workflowHelp, shell.loop
//	behaviour: at a terminal help and ? print the guide for making a scene and help cd still works
//	added: 2026-12-09
func TestSlashArtistHelpAtTheOuterTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	term := inTerminal(t, smallCheckout(t), "shell")
	term.readUntil(t, "slash (slayer")
	term.typeKeys(t, "help\r")
	text := term.readUntil(t, "Use help cd for help with shell commands.")
	wants(t, text, "sketch a small clay ball under soft light", "refine FILE",
		"Describe a change in your own words", "render FILE", "final FILE")
	term.typeKeys(t, "?\rhelp cd\r")
	text = term.readUntil(t, "Change the shell working directory.")
	if got := strings.Count(text, "Make a scene in Slash"); got != 2 {
		t.Fatalf("expected the guide for help and ?: %s", text)
	}
	term.typeKeys(t, "help > shell-help.txt; grep -q 'defined internally' shell-help.txt && echo redirect-ok\r")
	term.readUntil(t, "redirect-ok\r\n")
	term.typeKeys(t, "help | grep 'defined internally'\r")
	term.readUntil(t, "A shell built on mvdan.cc/sh/v3.")
	term.finish(t, "exit\r")
}

// TestSlashHelpInAScriptStaysWithTheShell
//
//	tests: shell.workflowHelp, shell.loop
//	behaviour: in a script help is the shell's own and the guide for making a scene is not printed
//	added: 2026-12-09
//	anti-test of: TestSlashArtistHelpAtTheOuterTerminal
func TestSlashHelpInAScriptStaysWithTheShell(t *testing.T) {
	text := session(t, smallCheckout(t), "help\nhelp cd\n")
	wants(t, text, "These shell commands are defined internally.",
		"Change the shell working directory.")
	if strings.Contains(text, "Make a scene in Slash") {
		t.Fatalf("script printed the interactive guide: %s", text)
	}
}

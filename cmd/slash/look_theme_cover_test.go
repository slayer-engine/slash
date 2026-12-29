package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestEveryThemeNameIsKnown
//
//	tests: namedTheme
//	behaviour: the dark, light, plain and roles theme names and the empty name are all accepted
//	added: 2026-12-11
//	anti-test of: TestUnknownThemeIsRefused
func TestEveryThemeNameIsKnown(t *testing.T) {
	for _, name := range []string{"", darkTheme, lightTheme, plainTheme,
		rolesTheme} {
		if _, err := namedTheme(name); err != nil {
			t.Errorf("theme %q: %v", name, err)
		}
	}
}

// TestAGroundThemeIsNotTheDefaultTheme
//
//	tests: namedTheme
//	behaviour: a ground theme is coloured and is not the roles theme the empty name gives
//	added: 2026-12-11
//	anti-test of: TestRolesIsTheDefaultTheme
func TestAGroundThemeIsNotTheDefaultTheme(t *testing.T) {
	dark, err := namedTheme(darkTheme)
	if err != nil || dark.roles || !dark.coloured {
		t.Errorf("dark is %+v, %v", dark, err)
	}
}

// TestTheRolesThemeIsAskedItsGroundOnceAtAColourTerminal
//
//	tests: shellTheme.terminalPainter
//	behaviour: the roles theme at a colour terminal asks the ground exactly once
//	added: 2026-12-11
//	anti-test of: TestPlainThemeIsNotAskedItsGround
func TestTheRolesThemeIsAskedItsGroundOnceAtAColourTerminal(t *testing.T) {
	forceColour(t)
	roles, _ := namedTheme(rolesTheme)
	asked := 0
	roles.terminalPainter(&bytes.Buffer{}, func() ground {
		asked++
		return darkGround
	})
	if asked != 1 {
		t.Errorf("the terminal was asked %d times", asked)
	}
}

// TestPlainNamesOneInkAndRolesNameManyKeys
//
//	tests: shellTheme.keyName
//	behaviour: plain names one ink for every role and ground, the roles theme a key that differs
//	added: 2026-12-11
//	anti-test of: TestKeyNamesSayWhatPaintsARole
func TestPlainNamesOneInkAndRolesNameManyKeys(t *testing.T) {
	roles, _ := namedTheme(rolesTheme)
	plain, _ := namedTheme(plainTheme)
	names := map[string]bool{}
	for kind := range roleCount {
		for _, under := range []ground{darkGround, lightGround} {
			if got := plain.keyName(kind, under); got != "the terminal's own ink" {
				t.Errorf("plain names %q for %s", got, kind)
			}
			names[roles.keyName(kind, under)] = true
		}
	}
	if len(names) < int(roleCount) {
		t.Errorf("the roles theme names only %d keys", len(names))
	}
}

// TestColoursAcceptsAKnownThemeAndNoArguments
//
//	tests: showColours
//	behaviour: the verb given a known theme and no arguments succeeds and prints one line per role
//	added: 2026-12-11
//	anti-test of: TestColoursRefusesWhatItWasNotAsked
func TestColoursAcceptsAKnownThemeAndNoArguments(t *testing.T) {
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"colours", "--theme", lightTheme}, nil,
		&out, &errs)
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if status != 0 || errs.Len() != 0 || len(lines) != int(roleCount) {
		t.Errorf("status %d, %d lines, errors %q", status, len(lines),
			errs.String())
	}
}

// TestColoursAtATerminalWithThePlainThemeIsNotPainted
//
//	tests: showColours, shellTheme.terminalPainter
//	behaviour: at a terminal that answers white the plain theme samples carry no escape byte
//	added: 2026-12-11
//	anti-test of: TestColoursAtATerminalPaintsForItsGround
func TestColoursAtATerminalWithThePlainThemeIsNotPainted(t *testing.T) {
	forceColour(t)
	master, slave := terminalPair(t)
	go func() {
		tool().RunWith([]string{"colours", "--theme", plainTheme}, slave,
			slave, slave)
	}()
	seen := make(chan string, 1)
	go func() { seen <- answerAndRead(master, "not run") }()
	select {
	case text := <-seen:
		if strings.Contains(text, "\x1b[") {
			t.Errorf("plain samples were painted: %q", text)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the terminal did not show the samples")
	}
}

// TestColoursWithoutTheProfileFlagNamesNoProfile
//
//	tests: showColours
//	behaviour: without --profile the verb prints its role lines and no libreadme profile line
//	added: 2026-12-11
//	anti-test of: TestColoursCanNameTheCurrentLibreadmeProfile
func TestColoursWithoutTheProfileFlagNamesNoProfile(t *testing.T) {
	// A verb that printed the profile line every time passes the positive
	// and fails here.
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"colours"}, nil, &out, &errs)
	if status != 0 || strings.Contains(out.String(), "accents") ||
		out.Len() == 0 {
		t.Errorf("status %d, output %q, errors %q", status, out.String(),
			errs.String())
	}
}

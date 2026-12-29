package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// TestCharmtoneThemesSetAndResetPromptColours
//
//	tests: shellTheme.style, namedTheme
//	behaviour: the ground themes set ink and ground at 256 and true colour and reset after the text
//	added: 2026-12-09
func TestCharmtoneThemesSetAndResetPromptColours(t *testing.T) {
	for _, name := range []string{darkTheme, lightTheme} {
		theme, err := namedTheme(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, profile := range []colorprofile.Profile{colorprofile.ANSI256, colorprofile.TrueColor} {
			output := theme.style(profile).Styled("> ")
			if !strings.HasPrefix(output, "\x1b[38;") ||
				!strings.Contains(output, ";48;") ||
				!strings.HasSuffix(output, "m> \x1b[m") {
				t.Errorf("%s on %s: %q", name, profile, output)
			}
		}
	}
}

// TestPlainAndLimitedTerminalsKeepAnUnstyledPrompt
//
//	tests: shellTheme.style, namedTheme
//	behaviour: the plain theme, and a profile below 256 colours, give the prompt no style
//	added: 2026-12-09
//	anti-test of: TestCharmtoneThemesSetAndResetPromptColours
func TestPlainAndLimitedTerminalsKeepAnUnstyledPrompt(t *testing.T) {
	plain, _ := namedTheme(plainTheme)
	dark, _ := namedTheme(darkTheme)
	if got := plain.style(colorprofile.TrueColor).Styled("> "); got != "> " {
		t.Errorf("plain theme: %q", got)
	}
	for _, profile := range []colorprofile.Profile{colorprofile.NoTTY, colorprofile.ASCII, colorprofile.ANSI} {
		if got := dark.style(profile).Styled("> "); got != "> " {
			t.Errorf("theme on %s: %q", profile, got)
		}
	}
}

// TestThemeDoesNotColourAScript
//
//	tests: keep, shellTheme.terminalPainter
//	behaviour: a ground theme given a script on a pipe leaves the transcript without colour
//	added: 2026-12-09
func TestThemeDoesNotColourAScript(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell", "--theme", "charmtone-dark"},
		strings.NewReader("echo ready\n"), &out, &errs)
	if status != 0 || out.String() != "slash (slayer rc-v0.1.10) > echo ready\nready\n" {
		t.Fatalf("status %d, output %q, errors %q", status, out.String(), errs.String())
	}
}

// TestUnknownThemeIsRefused
//
//	tests: namedTheme
//	behaviour: a theme name that is not one is refused, naming the themes there are
//	added: 2026-12-09
func TestUnknownThemeIsRefused(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell", "--theme", "unknown"},
		strings.NewReader("echo unexpected\n"), &out, &errs)
	if status != 1 || out.Len() != 0 ||
		!strings.Contains(errs.String(), "unknown theme") ||
		!strings.Contains(errs.String(), rolesTheme) {
		t.Fatalf("status %d, output %q, errors %q", status, out.String(), errs.String())
	}
}

// TestNonemptyNoColorDisablesTheTheme
//
//	tests: shellTheme.terminalPainter
//	behaviour: NO_COLOR set to anything stops a ground theme painting even at a colour terminal
//	added: 2026-12-09
func TestNonemptyNoColorDisablesTheTheme(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "enabled")
	dark, _ := namedTheme(darkTheme)
	look, _ := dark.terminalPainter(&bytes.Buffer{}, nothingAsked)
	if got := look.plain("> "); got != "> " {
		t.Errorf("NO_COLOR: %q", got)
	}
}

// nothingAsked is the ground of a terminal that is never asked.
func nothingAsked() ground { return darkGround }

// TestAGroundThemeIsPaintedWhenNoColorIsEmpty
//
//	tests: shellTheme.terminalPainter
//	behaviour: the same theme and terminal with NO_COLOR empty is painted with its ground
//	added: 2026-12-09
//	anti-test of: TestNonemptyNoColorDisablesTheTheme
func TestAGroundThemeIsPaintedWhenNoColorIsEmpty(t *testing.T) {
	forceColour(t)
	dark, _ := namedTheme(darkTheme)
	look, _ := dark.terminalPainter(&bytes.Buffer{}, nothingAsked)
	if got := look.plain("> "); !strings.Contains(got, ";48;") {
		t.Errorf("empty NO_COLOR: %q", got)
	}
}

// TestAPipeIsNotPainted
//
//	tests: shellTheme.terminalPainter
//	behaviour: an output that is no terminal is plain and is never asked its ground
//	added: 2026-12-09
//	anti-test of: TestAGroundThemeIsPaintedWhenNoColorIsEmpty
func TestAPipeIsNotPainted(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("CLICOLOR_FORCE", "0")
	t.Setenv("NO_COLOR", "")
	roles, _ := namedTheme(rolesTheme)
	look, _ := roles.terminalPainter(&bytes.Buffer{}, func() ground {
		t.Error("a pipe was asked its ground")
		return darkGround
	})
	if got := look.line(rolePlace, "x"); got != "x" {
		t.Errorf("a pipe was painted: %q", got)
	}
}

// TestRolesIsTheDefaultTheme
//
//	tests: namedTheme
//	behaviour: no name and the roles name are the roles theme, and plain is the theme that paints nothing
//	added: 2026-12-09
//
// TestRolesIsTheDefaultTheme: no name is the roles theme, as its own
// name is; plain is the one that paints nothing.
func TestRolesIsTheDefaultTheme(t *testing.T) {
	for _, name := range []string{"", rolesTheme} {
		theme, err := namedTheme(name)
		if err != nil || !theme.roles || theme.coloured {
			t.Errorf("theme %q is %+v, %v", name, theme, err)
		}
	}
	plain, err := namedTheme(plainTheme)
	if err != nil || plain.roles || plain.coloured {
		t.Errorf("plain is %+v, %v", plain, err)
	}
}

// TestPlainThemeIsNotAskedItsGround
//
//	tests: shellTheme.terminalPainter
//	behaviour: a theme that paints nothing never has the terminal asked its ground
//	added: 2026-12-09
//
// TestPlainThemeIsNotAskedItsGround: a theme that paints nothing never
// has the terminal asked, even where there is colour.
func TestPlainThemeIsNotAskedItsGround(t *testing.T) {
	forceColour(t)
	plain, _ := namedTheme(plainTheme)
	look, _ := plain.terminalPainter(&bytes.Buffer{}, func() ground {
		t.Error("the terminal was asked for a theme that paints nothing")
		return darkGround
	})
	if got := look.line(rolePlace, "x"); got != "x" {
		t.Errorf("plain painted %q", got)
	}
}

// TestKeyNamesSayWhatPaintsARole
//
//	tests: shellTheme.keyName
//	behaviour: roles name a key and weight, a ground theme its ink on ground, plain the terminal's own
//	added: 2026-12-09
//
// TestKeyNamesSayWhatPaintsARole: the roles theme names a key and its
// weight, a ground theme its ink on its ground, plain the terminal's own.
func TestKeyNamesSayWhatPaintsARole(t *testing.T) {
	roles, _ := namedTheme(rolesTheme)
	dark, _ := namedTheme(darkTheme)
	plain, _ := namedTheme(plainTheme)
	for _, entry := range []struct {
		theme shellTheme
		kind  role
		under ground
		want  string
	}{
		{roles, rolePlace, darkGround, "Malibu bold"},
		{roles, roleBranch, darkGround, "Julep"},
		{roles, rolePlace, lightGround, "Sapphire bold"},
		{dark, roleError, darkGround, "Ice on BBQ"},
		{plain, roleError, darkGround, "the terminal's own ink"},
	} {
		if got := entry.theme.keyName(entry.kind, entry.under); got != entry.want {
			t.Errorf("%v %s: %q, want %q", entry.theme, entry.kind, got,
				entry.want)
		}
	}
}

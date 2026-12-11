package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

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
func TestThemeDoesNotColourAScript(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell", "--theme", "charmtone-dark"},
		strings.NewReader("echo ready\n"), &out, &errs)
	if status != 0 || out.String() != "slash (slayer rc-v0.1.10) > echo ready\nready\n" {
		t.Fatalf("status %d, output %q, errors %q", status, out.String(), errs.String())
	}
}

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

// TestAGroundThemeIsPaintedWhenNoColorIsEmpty is the anti-test of the
// one above: the same theme and terminal, and NO_COLOR empty.
func TestAGroundThemeIsPaintedWhenNoColorIsEmpty(t *testing.T) {
	forceColour(t)
	dark, _ := namedTheme(darkTheme)
	look, _ := dark.terminalPainter(&bytes.Buffer{}, nothingAsked)
	if got := look.plain("> "); !strings.Contains(got, ";48;") {
		t.Errorf("empty NO_COLOR: %q", got)
	}
}

// TestAPipeIsNotPainted is the anti-test of the forced colour: the same
// theme and an empty NO_COLOR, to an output that is no terminal, is plain
// and is not asked its ground.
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

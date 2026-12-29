package main

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/tone"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/slayer-engine/slayer/sets"
)

// TestNamedRashThemesRetainGroundAndCalibratedAccents
//
//	tests: painter.rashRoles, painter.rashSpan, painter.rashThemeName
//	behaviour: each named theme keeps its ink and ground, names itself and gives distinct readable accents
//	added: 2026-12-09
func TestNamedRashThemesRetainGroundAndCalibratedAccents(t *testing.T) {
	for _, name := range []string{darkTheme, lightTheme} {
		for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256} {
			theme, err := namedTheme(name)
			if err != nil {
				t.Fatal(err)
			}
			base := theme.painter(profile, darkGround)
			look := base.rashRoles()
			plain := look.rashSpan(roleCount, "prose")
			if plain != base.plain("prose") || look.rashThemeName() != name {
				t.Fatalf("%s changed its ordinary ink, ground or name", name)
			}
			seen := map[string]bool{}
			for _, kind := range []role{rolePlace, roleMarker, roleError} {
				accent := look.rashSpan(kind, "sample")
				if seen[accent] || !strings.Contains(accent, "48;") || ansi.Strip(accent) != "sample" {
					t.Fatalf("%s has a duplicate or incomplete %s accent: %q", name, kind, accent)
				}
				seen[accent] = true
			}
		}
	}
	dark, _ := namedTheme(darkTheme)
	look := dark.painter(colorprofile.TrueColor, darkGround).rashRoles()
	want := ansi.NewStyle().ForegroundColor(tone.Mustard).BackgroundColor(tone.BBQ).Bold().Styled("help")
	if got := look.rashSpan(roleMarker, "help"); got != want || rashContrast(tone.Mustard, tone.BBQ) < accentFloor(t) {
		t.Fatalf("dark command colour %q, expected the readable CharmTone accent %q", got, want)
	}
}

// TestRashRefineNamedThemesPaintActualTerminalOutput
//
//	tests: painter.rashSpan, painter.rashPrompt, painter.rashHints
//	behaviour: at a terminal each named theme paints the prompt, the hints and the errors
//	added: 2026-12-09
func TestRashRefineNamedThemesPaintActualTerminalOutput(t *testing.T) {
	forceColour(t)
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	put(t, root, "clay-ball.yaml", string(sets.ClayBall()))
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	for _, name := range []string{darkTheme, lightTheme} {
		t.Run(name, func(t *testing.T) {
			theme, _ := namedTheme(name)
			look := theme.painter(colorprofile.TrueColor, darkGround).rashRoles()
			term := inTerminal(t, root, "refine", "--theme", name, "clay-ball.yaml")
			term.readUntil(t, look.rashSpan(roleStatus, "Theme "+name))
			text := term.readUntil(t, look.rashPrompt(""))
			wants(t, text, look.rashSpan(rolePlace, "Refine this set"), look.rashSpan(roleMarker, "help"))
			term.typeKeys(t, "gadget catalog\r")
			text = term.readUntil(t, look.rashSpan(roleMarker, "'list all gadget specimens'"))
			wants(t, text, look.rashSpan(rolePlace, "Gadget specimens ("), look.rashSpan(roleMarker, "'list turbines'"))
			term.typeKeys(t, "design a new engine\r")
			text = term.readUntil(t, look.rashSpan(roleMarker, "turbine"))
			wants(t, text, look.rashSpan(roleMarker, "inline"), "Which would you like to design")
			term.typeKeys(t, "show only reduction/example of gearbox\r")
			term.readUntil(t, look.rashSpan(roleError, "This set has no placed file-backed gadget assembly to inspect or change."))
			term.finish(t, "exit\r")
		})
	}
}

// TestRashRefineScriptsAndNoColorStayPlain
//
//	tests: painter.rashSpan, painter.rashThemeName
//	behaviour: a script and a NO_COLOR terminal get no colour escapes and the plain theme name
//	added: 2026-12-09
//	anti-test of: TestRashRefineNamedThemesPaintActualTerminalOutput
func TestRashRefineScriptsAndNoColorStayPlain(t *testing.T) {
	forceColour(t)
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	put(t, root, "clay-ball.yaml", string(sets.ClayBall()))
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	noSettings(t)
	t.Chdir(root)
	var out, errs bytes.Buffer
	args := []string{"refine", "--theme", darkTheme, "clay-ball.yaml"}
	if status := tool().RunWith(args, strings.NewReader("gadget catalog\nexit\n"), &out, &errs); status != 0 || strings.Contains(out.String(), "\x1b") {
		t.Fatalf("script exit %d, stdout %q, stderr %q", status, &out, &errs)
	}
	wants(t, out.String(), "rash> gadget catalog", "'list turbines'")
	t.Setenv("NO_COLOR", "1")
	term := inTerminal(t, root, args...)
	text := term.readUntil(t, "rash> ")
	wants(t, text, "Theme plain", "Refine this set")
	if strings.Contains(text, "\x1b[38;") || strings.Contains(text, "\x1b[48;") {
		t.Fatalf("NO_COLOR printed theme colours: %q", text)
	}
	term.finish(t, "exit\r")
}

// TestRashSanitizesDynamicTextBeforeApplyingTheme
//
//	tests: painter.rashSpan
//	behaviour: terminal controls in dynamic text are removed before the theme paints it
//	added: 2026-12-09
func TestRashSanitizesDynamicTextBeforeApplyingTheme(t *testing.T) {
	look := rolePainter(colorprofile.TrueColor, darkGround)
	text := look.rashSpan(roleItem, "Mazda\x1b]0;different title\x07")
	if strings.Contains(text, "\x1b]") || strings.ContainsRune(text, '\a') || !strings.Contains(ansi.Strip(text), "Mazda") {
		t.Fatalf("unsafe terminal controls in %q", text)
	}
}

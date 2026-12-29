package main

import (
	"fmt"
	"image/color"
	"io"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/janearc/libreadme/colour"
	"github.com/janearc/libreadme/profile"
)

// rashPainterFor keeps the selected shell theme on its own live terminal.
func (inside *shell) rashPainterFor(in io.Reader, out io.Writer) painter {
	if _, live := terminalOf(in, out); !live || out != inside.out {
		return painter{}
	}
	return inside.paint.rashRoles()
}

// rashRoles uses the calibrated accent floor on the named theme's actual
// ground, including the colours a 256-colour terminal can display.
func (look painter) rashRoles() painter {
	if !look.theme.coloured {
		return look
	}
	// Current reads only the library's embedded files, takes no argument
	// and consults no environment, so it cannot fail in a built binary.
	personal, _ := profile.Current()
	under := darkGround
	if look.theme.name == lightTheme {
		under = lightGround
	}
	choices := rolesOn(under)
	ground := profileColor(look.profile, look.theme.ground)
	prose := profileColor(look.profile, look.theme.ink)
	for kind, choice := range choices {
		ink := profileColor(look.profile, choice.key)
		if rashContrast(ink, ground) < personal.Contrast.ChipMin {
			ink = prose
			if role(kind) == roleMarker {
				accent := profileColor(look.profile, choices[roleUnverified].key)
				if rashContrast(accent, ground) >= personal.Contrast.ChipMin {
					ink = accent
				}
			}
		}
		style := ansi.NewStyle().ForegroundColor(ink).BackgroundColor(ground)
		if choice.bold {
			style = style.Bold()
		}
		look.roles[kind] = style
	}
	return look
}

// rashContrast measures text contrast against the shell’s current background.
func rashContrast(ink, ground color.Color) float64 {
	return colour.Contrast(rashRGB(ink), rashRGB(ground))
}

// rashRGB converts a display colour into the components used by the theme.
func rashRGB(c color.Color) colour.RGB {
	r, g, b, _ := c.RGBA()
	const toEightBit = 257
	return colour.RGB{R: float64(r) / toEightBit, G: float64(g) / toEightBit, B: float64(b) / toEightBit}
}

// rashThemeName formats the active colour theme name for the shell.
func (look painter) rashThemeName() string {
	switch look.theme.name {
	case rolesTheme:
		if look.under == lightGround {
			return "roles (CharmTone light)"
		}
		return "roles (CharmTone dark)"
	case darkTheme, lightTheme:
		return look.theme.name
	default:
		return plainTheme
	}
}

// rashSpan sanitizes data before painting. roleCount means ordinary prose.
func (look painter) rashSpan(kind role, text string) string {
	text = safeRashText(text, false)
	if kind == roleCount {
		return look.plain(text)
	}
	return look.line(kind, text)
}

// rashPrompt builds the prompt label and its optional state detail.
func (look painter) rashPrompt(detail string) string {
	text := look.rashSpan(rolePlace, "rash")
	if detail != "" {
		text += look.rashSpan(roleCount, " (") + look.rashSpan(roleBranch, detail) + look.rashSpan(roleCount, ")")
	}
	return text + look.rashSpan(roleMarker, ">") + look.rashSpan(roleCount, " ")
}

var rashHintSyntax = regexp.MustCompile(`“[^”]+”|'[^']+'|\b[0-9]+(?:\.[0-9]+)?\b`)

// rashHints highlights quoted commands and numbers without changing their text.
func (look painter) rashHints(text string, base role) string {
	var shown strings.Builder
	at := 0
	for _, token := range rashHintSyntax.FindAllStringIndex(text, -1) {
		shown.WriteString(look.rashSpan(base, text[at:token[0]]))
		value := text[token[0]:token[1]]
		kind := roleCounts
		if strings.HasPrefix(value, "'") || strings.HasPrefix(value, "“") {
			kind = roleMarker
		}
		shown.WriteString(look.rashSpan(kind, value))
		at = token[1]
	}
	shown.WriteString(look.rashSpan(base, text[at:]))
	return shown.String()
}

// rashMessage writes a message in the chosen shell colour role.
func (loop *rashLoop) rashMessage(kind role, text string) {
	fmt.Fprintln(loop.out, loop.paint.rashSpan(kind, text))
}

// rashLines applies the requested colour role separately to each line.
func (loop *rashLoop) rashLines(kind role, text string) {
	for _, line := range strings.Split(text, "\n") {
		loop.rashMessage(kind, line)
	}
}

// rashWorkingSet prints the active set label and path using their shell roles.
func (loop *rashLoop) rashWorkingSet(label, path string) {
	look := loop.paint
	fmt.Fprintln(loop.out, look.rashSpan(roleStatus, label)+look.rashSpan(roleCount, " ")+look.rashSpan(roleFolder, path))
}

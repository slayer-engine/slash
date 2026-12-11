package main

import (
	"fmt"
	"image/color"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"charm.land/tone"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// The themes. roles, the default, paints the roles of roles.go in the
// foreground only; plain paints nothing; the two Charmtone themes paint
// one ink on one ground, as they always did.
const (
	rolesTheme = "roles"
	plainTheme = "plain"
	darkTheme  = "charmtone-dark"
	lightTheme = "charmtone-light"
)

// shellTheme is what a theme paints: the roles, or one ink on one
// ground, or nothing.
type shellTheme struct {
	name        string
	ink, ground tone.Key
	coloured    bool
	roles       bool
}

// namedTheme returns the shell theme with the given name.
func namedTheme(name string) (shellTheme, error) {
	switch name {
	case "", rolesTheme:
		return shellTheme{name: rolesTheme, roles: true}, nil
	case plainTheme:
		return shellTheme{}, nil
	case darkTheme:
		return shellTheme{name: darkTheme, ink: tone.Ice, ground: tone.BBQ, coloured: true}, nil
	case lightTheme:
		return shellTheme{name: lightTheme, ink: tone.BBQ, ground: tone.Sash, coloured: true}, nil
	default:
		return shellTheme{}, fmt.Errorf("unknown theme %q; choose %s, %s, %s "+
			"or %s", name, rolesTheme, plainTheme, darkTheme, lightTheme)
	}
}

// terminalPainter is the painter of a theme for output to out. It paints
// nothing when the theme paints nothing, when NO_COLOR is set to anything,
// or when out has fewer than 256 colours. Only when it will paint does it
// ask the terminal's ground, with ask, which it gives back with the painter.
func (theme shellTheme) terminalPainter(out io.Writer,
	ask func() ground) (painter, ground) {
	if !theme.coloured && !theme.roles || os.Getenv("NO_COLOR") != "" {
		return painter{}, darkGround
	}
	profile := colorprofile.Detect(out, os.Environ())
	if profile < colorprofile.ANSI256 {
		return painter{}, darkGround
	}
	under := darkGround
	if theme.roles {
		under = ask()
	}
	return theme.painter(profile, under), under
}

// painter is the painter of a theme at a colour profile, on a ground.
func (theme shellTheme) painter(profile colorprofile.Profile,
	under ground) painter {
	switch {
	case profile < colorprofile.ANSI256:
		return painter{}
	case theme.roles:
		look := rolePainter(profile, under)
		look.theme, look.profile, look.under = theme, profile, under
		return look
	}
	return painter{text: theme.style(profile), theme: theme, profile: profile}
}

// keyName is the words for what paints a role: the Charmtone key and its
// weight in the roles theme, the ink and ground of a ground theme, and
// the terminal's own ink for plain.
func (theme shellTheme) keyName(kind role, under ground) string {
	switch {
	case theme.roles:
		choice := rolesOn(under)[kind]
		if choice.bold {
			return choice.key.String() + " bold"
		}
		return choice.key.String()
	case theme.coloured:
		return theme.ink.String() + " on " + theme.ground.String()
	}
	return "the terminal's own ink"
}

// groundOfTerminal asks the terminal whether its background is dark or
// light, the way lipgloss does: with a query it answers, and a short wait.
// A terminal that does not answer, a file that is not one, and an output
// that is not a file, are taken as dark.
func groundOfTerminal(in *os.File, out io.Writer) ground {
	file, isFile := out.(*os.File)
	if !isFile || lipgloss.HasDarkBackground(in, file) {
		return darkGround
	}
	return lightGround
}

// style is the one style a ground theme paints everything in: its ink on
// its ground, at a profile with at least 256 colours.
func (theme shellTheme) style(profile colorprofile.Profile) ansi.Style {
	if !theme.coloured || profile < colorprofile.ANSI256 {
		return nil
	}
	return ansi.NewStyle().ForegroundColor(profileColor(profile, theme.ink)).
		BackgroundColor(profileColor(profile, theme.ground))
}

// The xterm grey ramp's entry 236 is #303030, which keeps BBQ neutral.
// Automatic conversion picks a dark blue that puts both themes over
// the legibility contrast ceiling.
const indexedBBQ = ansi.IndexedColor(236)

// profileColor returns the colour of a key as the terminal profile shows it.
func profileColor(profile colorprofile.Profile, key tone.Key) color.Color {
	if profile == colorprofile.ANSI256 && key == tone.BBQ {
		return indexedBBQ
	}
	return profile.Convert(key)
}

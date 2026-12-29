package main

// The colours verb: `slash colours` prints one line for each role of the
// shell's highlighting, in the theme in force, so the theme can be seen in
// the terminal it will be lived in before it is chosen. Each line says the
// role, the Charmtone key that paints it, and a sample in that colour. It
// prints and exits: it runs nothing and writes nothing.

import (
	"fmt"

	"github.com/janearc/libreadme/profile"
	"github.com/janearc/puzzlemouth/pzm"
)

// coloursPage is the colours verb's page.
const coloursPage = `# colours

Prints one line for each role of the shell's highlighting, in the theme
that --theme names (roles, the default, plain, charmtone-dark or
charmtone-light). Each line says the role, the Charmtone key that paints
it and a sample in that colour. On a terminal, slash asks the terminal
whether its ground is dark or light and shows the keys for that ground;
anywhere else, or with NO_COLOR set, the samples are plain and the keys are
the dark ground's. It runs nothing and writes nothing.
Use --profile to show libreadme's reference contrast targets.
`

// showColours is the colours verb: a sample line for each role, in the
// theme that --theme names, for the terminal it is run at.
func showColours(call pzm.Call) error {
	if len(call.Args()) != nothing {
		return fmt.Errorf("slash: colours takes no arguments")
	}
	theme, err := namedTheme(call.Value("theme"))
	if err != nil {
		return err
	}
	if call.On("profile") {
		// The profile is embedded in libreadme when it is built, so it
		// cannot fail to read; no branch here could be reached.
		personal, _ := profile.Current()
		fmt.Fprintf(call.Out(), "%s  %.1f to %.1f prose, %.1f accents\n",
			personal.Name, personal.Contrast.Low, personal.Contrast.High,
			personal.Contrast.ChipMin)
	}
	look, under := painter{}, darkGround
	if file, typed := terminalOf(call.In(), call.Out()); typed {
		look, under = theme.terminalPainter(call.Out(), func() ground {
			return groundOfTerminal(file, call.Out())
		})
	}
	for kind := range roleCount {
		fmt.Fprintln(call.Out(), theme.sampleLine(look, kind, under))
	}
	return nil
}

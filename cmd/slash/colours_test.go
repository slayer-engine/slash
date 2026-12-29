package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestColoursPrintsALinePerRole
//
//	tests: showColours, shellTheme.sampleLine
//	behaviour: the verb prints one line per role with the role and Charmtone key, and no escape
//	added: 2026-12-09
//
// TestColoursPrintsALinePerRole: one line for each role, labelled with
// the role and the Charmtone key, in the theme in force, and nothing else.
func TestColoursPrintsALinePerRole(t *testing.T) {
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"colours"}, nil, &out, &errs)
	if status != 0 {
		t.Fatalf("status %d: %s", status, errs.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != int(roleCount) {
		t.Fatalf("%d lines for %d roles:\n%s", len(lines), roleCount, out.String())
	}
	for at, line := range lines {
		name := role(at).String()
		key := rolesOn(darkGround)[at].key.String()
		if !strings.HasPrefix(line, name) || !strings.Contains(line, key) {
			t.Errorf("line %d is %q, want the role %s and the key %s", at,
				line, name, key)
		}
		if strings.Contains(line, "\x1b") {
			t.Errorf("line %d has colour in a pipe: %q", at, line)
		}
	}
}

// TestColoursNamesTheThemeInForce
//
//	tests: showColours, shellTheme.keyName
//	behaviour: in a ground theme the verb names its ink and ground and no Charmtone role key
//	added: 2026-12-09
//	anti-test of: TestColoursPrintsALinePerRole
//
// TestColoursNamesTheThemeInForce is the anti-test: the same verb in a
// ground theme names its ink and ground, and no Charmtone role key.
func TestColoursNamesTheThemeInForce(t *testing.T) {
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"colours", "--theme", darkTheme}, nil,
		&out, &errs)
	if status != 0 || !strings.Contains(out.String(), "Ice on BBQ") ||
		strings.Contains(out.String(), "Malibu") {
		t.Errorf("status %d, output %q, errors %q", status, out.String(),
			errs.String())
	}
}

// TestColoursCanNameTheCurrentLibreadmeProfile
//
//	tests: showColours
//	behaviour: with --profile the verb names the current libreadme profile and its contrast targets
//	added: 2026-12-09
func TestColoursCanNameTheCurrentLibreadmeProfile(t *testing.T) {
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"colours", "--profile"}, nil, &out, &errs)
	if status != 0 || errs.Len() != 0 {
		t.Fatalf("status %d: %s", status, &errs)
	}
	wants(t, out.String(), "reference-dark-2026-09-03", "10.0 to 12.5 prose",
		"4.5 accents", "Malibu")
}

// TestColoursRefusesWhatItWasNotAsked
//
//	tests: showColours
//	behaviour: an argument, and a theme that is not one, are refused with nothing printed
//	added: 2026-12-09
//
// TestColoursRefusesWhatItWasNotAsked: an argument, and a theme that is
// not one, are refused, and nothing is printed.
func TestColoursRefusesWhatItWasNotAsked(t *testing.T) {
	for _, args := range [][]string{{"colours", "extra"},
		{"colours", "--theme", "unknown"}} {
		var out, errs bytes.Buffer
		status := tool().RunWith(args, nil, &out, &errs)
		if status != 1 || out.Len() != 0 || errs.Len() == 0 {
			t.Errorf("%v: status %d, output %q, errors %q", args, status,
				out.String(), errs.String())
		}
	}
}

// Example_colours is the colours verb where there is no terminal: each
// role, the key it takes on a dark ground, and a sample of it.
func Example_colours() {
	fmt.Println(tool().Run([]string{"colours"}, os.Stdout, os.Stderr))
	// Output:
	// place        Malibu bold    taxa/vertebrates
	// branch       Julep          rc-v0.1.10
	// counts       Squid          2 behind 1 clean to merge
	// marker       Hazy bold      >
	// status       Squid          slash: 3 new remote branches; incoming lists them
	// error        Coral          slash: will not go above the checkout root
	// folder       Malibu         mammals/
	// item         Julep bold     orca
	// ok           Julep          ok
	// failed       Coral          failed
	// not verified Mustard        not verified
	// not run      Squid          not run
	// 0
}

// TestColoursAtATerminalPaintsForItsGround
//
//	tests: showColours, groundOfTerminal
//	behaviour: at a terminal that answers white each sample is in its light key
//	added: 2026-12-09
//
// TestColoursAtATerminalPaintsForItsGround runs the verb at a terminal
// that answers white: each sample is in its light key.
func TestColoursAtATerminalPaintsForItsGround(t *testing.T) {
	forceColour(t)
	master, slave := terminalPair(t)
	done := make(chan int, 1)
	go func() {
		done <- tool().RunWith([]string{"colours"}, slave, slave, slave)
	}()
	seen := make(chan string, 1)
	go func() { seen <- answerAndRead(master, "not run\x1b[m") }()
	select {
	case text := <-seen:
		wants(t, text, "Sapphire bold", "Pom", "Steak",
			"\x1b[1;38;2;73;73;255mtaxa/vertebrates\x1b[m")
	case <-time.After(10 * time.Second):
		t.Fatal("the terminal did not show the samples")
	}
	select {
	case status := <-done:
		if status != 0 {
			t.Fatalf("exit status %d", status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the verb did not finish")
	}
}

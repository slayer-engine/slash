package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"charm.land/tone"
	"github.com/charmbracelet/colorprofile"
	"github.com/janearc/libreadme/colour"
	"github.com/janearc/libreadme/profile"
	"pgregory.net/rapid"
)

// The two reference grounds against which the semantic colours are tested.
const (
	darkGroundHex  = "#1d1430" // defined: the ground of her terminal today
	lightGroundHex = "#f5f2ea" // defined: a light ground, warm white
)

// accentFloor reads the measured floor for semantic terminal roles.
func accentFloor(t *testing.T) float64 {
	t.Helper()
	personal, err := profile.Current()
	if err != nil {
		t.Fatal(err)
	}
	return personal.Contrast.ChipMin
}

// contrast is the WCAG contrast ratio of a key against a ground.
func contrast(t *testing.T, key tone.Key, groundHex string) float64 {
	t.Helper()
	ink, err := colour.Parse(key.Hex())
	if err != nil {
		t.Fatal(err)
	}
	ground, err := colour.Parse(groundHex)
	if err != nil {
		t.Fatal(err)
	}
	return colour.Contrast(ink.RGB, ground.RGB)
}

// groundHexOf is the hexadecimal of the ground a role set is for.
func groundHexOf(under ground) string {
	if under == lightGround {
		return lightGroundHex
	}
	return darkGroundHex
}

// TestEveryRoleReadsOnItsGround
//
//	tests: rolesOn
//	behaviour: no role key has less than the measured accent contrast against its ground
//	added: 2026-12-09
//
// TestEveryRoleReadsOnItsGround is the guard: no role has less than 4.5
// to 1 against the ground it is meant for.
func TestEveryRoleReadsOnItsGround(t *testing.T) {
	leastContrast := accentFloor(t)
	for _, under := range []ground{darkGround, lightGround} {
		for kind, choice := range rolesOn(under) {
			ratio := contrast(t, choice.key, groundHexOf(under))
			if ratio < leastContrast {
				t.Errorf("%s on ground %d: %s is %.2f to 1", role(kind),
					under, choice.key, ratio)
			}
		}
	}
}

// TestTheGuardRefusesAPaleKey
//
//	tests: rolesOn
//	behaviour: keys known to be pale on a ground fall under the floor the guard enforces
//	added: 2026-12-09
//	anti-test of: TestEveryRoleReadsOnItsGround
//
// TestTheGuardRefusesAPaleKey is the anti-test: one key changed, and the
// guard says no. Charple, which the first plan gave the marker, is under
// the line on the dark ground, and so is Malibu on the light one.
func TestTheGuardRefusesAPaleKey(t *testing.T) {
	leastContrast := accentFloor(t)
	if got := contrast(t, tone.Charple, darkGroundHex); got >= leastContrast {
		t.Errorf("Charple on dark is %.2f to 1", got)
	}
	if got := contrast(t, tone.Hazy, darkGroundHex); got < leastContrast {
		t.Errorf("Hazy on dark is %.2f to 1", got)
	}
	if got := contrast(t, tone.Malibu, lightGroundHex); got >= leastContrast {
		t.Errorf("Malibu on light is %.2f to 1", got)
	}
	if got := contrast(t, tone.Malibu, darkGroundHex); got < leastContrast {
		t.Errorf("Malibu on dark is %.2f to 1", got)
	}
}

// TestTheRolesHaveTheirNamedColours
//
//	tests: rolesOn
//	behaviour: the dark ground's role table holds the keys and weights that were decided
//	added: 2026-12-09
//
// TestTheRolesHaveTheirNamedColours holds the table to what was decided,
// for the dark ground.
func TestTheRolesHaveTheirNamedColours(t *testing.T) {
	want := map[role]weighted{
		rolePlace:      {key: tone.Malibu, bold: true},
		roleBranch:     {key: tone.Julep},
		roleCounts:     {key: tone.Squid},
		roleMarker:     {key: tone.Hazy, bold: true},
		roleStatus:     {key: tone.Squid},
		roleError:      {key: tone.Coral},
		roleFolder:     {key: tone.Malibu},
		roleItem:       {key: tone.Julep, bold: true},
		roleOk:         {key: tone.Julep},
		roleFailed:     {key: tone.Coral},
		roleUnverified: {key: tone.Mustard},
		roleNotRun:     {key: tone.Squid},
	}
	got := rolesOn(darkGround)
	for kind, choice := range want {
		if got[kind] != choice {
			t.Errorf("dark %s is %v, want %v", kind, got[kind], choice)
		}
	}
	if len(want) != int(roleCount) {
		t.Errorf("%d roles decided, %d held", len(want), roleCount)
	}
}

// TestTheLightGroundHasItsOwnKeyForEveryRole
//
//	tests: rolesOn
//	behaviour: the light ground has its own key for every role and keeps each role's weight
//	added: 2026-12-09
//	anti-test of: TestTheRolesHaveTheirNamedColours
//
// TestTheLightGroundHasItsOwnKeyForEveryRole: the light ground has its own
// keys for the same roles, and a key that is darker where the dark one is
// pale.
func TestTheLightGroundHasItsOwnKeyForEveryRole(t *testing.T) {
	want := map[role]tone.Key{
		rolePlace: tone.Sapphire, roleBranch: tone.Spinach,
		roleCounts: tone.Oyster, roleMarker: tone.Grape,
		roleStatus: tone.Oyster, roleError: tone.Pom,
		roleFolder: tone.Sapphire, roleItem: tone.Spinach,
		roleOk: tone.Spinach, roleFailed: tone.Pom,
		roleUnverified: tone.Steak, roleNotRun: tone.Oyster,
	}
	got, dark := rolesOn(lightGround), rolesOn(darkGround)
	for kind, key := range want {
		if got[kind].key != key {
			t.Errorf("light %s is %s, want %s", kind, got[kind].key, key)
		}
		if got[kind].key == dark[kind].key {
			t.Errorf("%s has one key on both grounds", kind)
		}
		if got[kind].bold != dark[kind].bold {
			t.Errorf("%s changes weight between grounds", kind)
		}
	}
}

// TestRoleNamesAreWords
//
//	tests: role.String
//	behaviour: each role says its own name and no two roles share one
//	added: 2026-12-09
func TestRoleNamesAreWords(t *testing.T) {
	seen := map[string]bool{}
	for kind := range roleCount {
		name := kind.String()
		if name == "" || name == "role?" || seen[name] {
			t.Errorf("role %d is called %q", kind, name)
		}
		seen[name] = true
	}
}

// TestARolePastTheLastSaysSo
//
//	tests: role.String
//	behaviour: a role past the last is named with a question mark and so is a negative one
//	added: 2026-12-11
//	anti-test of: TestRoleNamesAreWords
func TestARolePastTheLastSaysSo(t *testing.T) {
	for _, kind := range []role{roleCount, roleCount + 5, -1} {
		if got := kind.String(); got != "role?" {
			t.Errorf("role %d is %q", kind, got)
		}
	}
}

// profilesWithColour are the colour profiles the roles are painted at.
var profilesWithColour = []colorprofile.Profile{colorprofile.ANSI256,
	colorprofile.TrueColor}

// profilesWithout are the profiles that cannot hold colour.
var profilesWithout = []colorprofile.Profile{colorprofile.NoTTY,
	colorprofile.ASCII, colorprofile.ANSI}

// drawRole is a role drawn at random.
func drawRole(t *rapid.T) role {
	return role(rapid.IntRange(0, int(roleCount)-1).Draw(t, "role"))
}

// drawGround is a ground drawn at random.
func drawGround(t *rapid.T) ground {
	return rapid.SampledFrom([]ground{darkGround, lightGround}).Draw(t,
		"ground")
}

// failer is what a test or a property says a failure to.
type failer interface {
	Helper()
	Fatal(args ...any)
}

// rolesPainter is the painter of the default theme at a profile.
func rolesPainter(t failer, profile colorprofile.Profile,
	under ground) painter {
	t.Helper()
	theme, err := namedTheme(rolesTheme)
	if err != nil {
		t.Fatal(err)
	}
	return theme.painter(profile, under)
}

// TestEveryRoleHasAStyleAtEveryProfile
//
//	tests: shellTheme.painter, painter.paint
//	behaviour: the roles theme paints each role at each colour profile, foreground only
//	added: 2026-12-09
//
// TestEveryRoleHasAStyleAtEveryProfile is the property that the default
// theme paints each role, on each ground, at each profile that has
// colour, with a foreground only, and bold exactly where the table says.
func TestEveryRoleHasAStyleAtEveryProfile(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		kind, under := drawRole(t), drawGround(t)
		profile := rapid.SampledFrom(profilesWithColour).Draw(t, "profile")
		text := rapid.StringMatching(`[a-z]{1,12}`).Draw(t, "text")
		got := rolesPainter(t, profile, under).paint(kind, text)
		if !strings.HasPrefix(got, "\x1b[") ||
			!strings.HasSuffix(got, "m"+text+"\x1b[m") {
			t.Fatalf("%s at %s: %q", kind, profile, got)
		}
		if strings.Contains(got, ";48;") || strings.Contains(got, "[48;") {
			t.Fatalf("%s paints a ground: %q", kind, got)
		}
		bold := strings.HasPrefix(got, "\x1b[1;")
		if bold != rolesOn(under)[kind].bold {
			t.Fatalf("%s bold is %v: %q", kind, bold, got)
		}
	})
}

// TestPlainGivesNoEscapeBytes
//
//	tests: shellTheme.painter, painter.line
//	behaviour: a theme that paints nothing, or a profile without colour, gives text back unchanged
//	added: 2026-12-09
//	anti-test of: TestEveryRoleHasAStyleAtEveryProfile
//
// TestPlainGivesNoEscapeBytes is the property that a theme that paints
// nothing, and a profile that cannot hold colour, give the text back
// byte for byte.
func TestPlainGivesNoEscapeBytes(t *testing.T) {
	plain, err := namedTheme(plainTheme)
	if err != nil {
		t.Fatal(err)
	}
	rapid.Check(t, func(t *rapid.T) {
		kind, under := drawRole(t), drawGround(t)
		text := rapid.String().Draw(t, "text")
		profile := rapid.SampledFrom(append(profilesWithout,
			profilesWithColour...)).Draw(t, "profile")
		for _, look := range []painter{plain.painter(profile, under),
			rolesPainter(t, colorprofile.NoTTY, under),
			rolesPainter(t, colorprofile.ASCII, under)} {
			if got := look.line(kind, text); got != text {
				t.Fatalf("%q came out as %q", text, got)
			}
		}
	})
}

// TestNoColorGivesNoEscapeBytes
//
//	tests: shellTheme.terminalPainter
//	behaviour: NO_COLOR set to anything gives text unchanged and never asks the terminal its ground
//	added: 2026-12-09
//
// TestNoColorGivesNoEscapeBytes is the same property for NO_COLOR, on a
// terminal that would otherwise have colour.
func TestNoColorGivesNoEscapeBytes(t *testing.T) {
	forceColour(t)
	t.Setenv("NO_COLOR", "1")
	theme, _ := namedTheme(rolesTheme)
	asked := 0
	look, _ := theme.terminalPainter(&bytes.Buffer{}, func() ground {
		asked++
		return darkGround
	})
	rapid.Check(t, func(t *rapid.T) {
		kind := drawRole(t)
		text := rapid.String().Draw(t, "text")
		if got := look.line(kind, text); got != text {
			t.Fatalf("%q came out as %q", text, got)
		}
	})
	if asked != 0 {
		t.Errorf("the terminal was asked its ground %d times", asked)
	}
}

// forceColour makes colorprofile find a true-colour terminal in any
// output, and an unset NO_COLOR.
func forceColour(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "")
}

// TestAnEmptyNoColorKeepsTheHighlight
//
//	tests: shellTheme.terminalPainter
//	behaviour: with NO_COLOR empty the roles are painted for the ground the terminal answers
//	added: 2026-12-09
//	anti-test of: TestNoColorGivesNoEscapeBytes
//
// TestAnEmptyNoColorKeepsTheHighlight is the anti-test of the one above:
// the same terminal with NO_COLOR empty is painted, and asked its ground
// once.
func TestAnEmptyNoColorKeepsTheHighlight(t *testing.T) {
	forceColour(t)
	theme, _ := namedTheme(rolesTheme)
	asked := 0
	look, under := theme.terminalPainter(&bytes.Buffer{}, func() ground {
		asked++
		return lightGround
	})
	got := look.paint(rolePlace, "x")
	if !strings.Contains(got, "38;2;73;73;255") {
		t.Errorf("the light place is %q, want Sapphire", got)
	}
	if asked != 1 || under != lightGround {
		t.Errorf("asked %d times, ground %d", asked, under)
	}
}

// TestADarkGroundPaintsDarkKeys
//
//	tests: shellTheme.terminalPainter
//	behaviour: a terminal that answers dark gets the dark key for the place role
//	added: 2026-12-09
//	anti-test of: TestAnEmptyNoColorKeepsTheHighlight
//
// TestADarkGroundPaintsDarkKeys is the anti-test of the light one above:
// only the answer changes, and the place is Malibu.
func TestADarkGroundPaintsDarkKeys(t *testing.T) {
	forceColour(t)
	theme, _ := namedTheme(rolesTheme)
	look, _ := theme.terminalPainter(&bytes.Buffer{}, func() ground {
		return darkGround
	})
	got := look.paint(rolePlace, "x")
	if !strings.Contains(got, "38;2;0;164;255") {
		t.Errorf("the dark place is %q, want Malibu", got)
	}
}

// TestPaintLeavesNothingAloneUnstyled
//
//	tests: painter.paint, painter.line, painter.active
//	behaviour: empty text is not wrapped and a ground theme's roles are the text's own style
//	added: 2026-12-09
//
// TestPaintLeavesNothingAloneUnstyled: the empty text is not wrapped in
// escapes, and a ground theme's roles are the text's own style.
func TestPaintLeavesNothingAloneUnstyled(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	if got := look.paint(roleCounts, ""); got != "" {
		t.Errorf("empty text came out as %q", got)
	}
	painted, _ := namedTheme(darkTheme)
	held := painted.painter(colorprofile.TrueColor, lightGround)
	if got := held.paint(rolePlace, "x"); got != "x" {
		t.Errorf("a ground theme painted a role: %q", got)
	}
	if got := held.line(rolePlace, "x"); !strings.Contains(got, ";48;") {
		t.Errorf("a ground theme lost its ground: %q", got)
	}
	if held.active() || !look.active() {
		t.Errorf("active is %v for the ground theme, %v for roles",
			held.active(), look.active())
	}
}

// TestVerdictWordsTakeTheirRoles
//
//	tests: painter.verdicts
//	behaviour: each verdict word in a report line takes its role and the other words stay as they were
//	added: 2026-12-09
//
// TestVerdictWordsTakeTheirRoles paints a report's line: each verdict in
// its role and the rest as it was.
func TestVerdictWordsTakeTheirRoles(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	line := "   shape ok, bounds failed [too big], read not run, " +
		"meaning not verified"
	got := look.verdicts(line)
	for _, want := range []string{
		"shape " + look.paint(roleOk, "ok") + ",",
		"bounds " + look.paint(roleFailed, "failed") + " [too big]",
		"read " + look.paint(roleNotRun, "not run") + ",",
		"meaning " + look.paint(roleUnverified, "not verified"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if stripped := stripEscapes(got); stripped != line {
		t.Errorf("the words changed: %q", stripped)
	}
}

// TestVerdictWordsAreLeftInAPlainLine
//
//	tests: painter.verdicts
//	behaviour: a plain painter, or a line that is no verdict, comes back unchanged
//	added: 2026-12-09
//	anti-test of: TestVerdictWordsTakeTheirRoles
//
// TestVerdictWordsAreLeftInAPlainLine is the anti-test: the same line,
// through a painter that paints nothing, and a line that is no verdict.
func TestVerdictWordsAreLeftInAPlainLine(t *testing.T) {
	line := "   shape ok, bounds failed [too big], meaning not verified"
	if got := (painter{}).verdicts(line); got != line {
		t.Errorf("a plain painter changed %q to %q", line, got)
	}
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	words := "   the book is ok but it failed to say so"
	if got := look.verdicts(words); got != words {
		t.Errorf("words that are no verdict became %q", got)
	}
}

// stripEscapes is text without its escape sequences.
func stripEscapes(text string) string {
	var plain strings.Builder
	for at := 0; at < len(text); at++ {
		if text[at] != 0x1b {
			plain.WriteByte(text[at])
			continue
		}
		end := strings.IndexByte(text[at:], 'm')
		at += end
	}
	return plain.String()
}

// TestListingColoursFoldersAndItems
//
//	tests: painter.listing, painter.listed
//	behaviour: a listing line ending in a slash is a folder, a constructor name an item, others stay
//	added: 2026-12-09
//
// TestListingColoursFoldersAndItems: a line of ls that ends in a slash is
// a folder, one that names a constructor is an item, and any other line
// is left alone.
func TestListingColoursFoldersAndItems(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	shown := taxaViewOf("", []string{"orca"}, fixtureOwner, nil)
	got := look.listing(shown, "mammals/\norca\nheader:\n\n")
	want := look.paint(roleFolder, "mammals/") + "\n" +
		look.paint(roleItem, "orca") + "\nheader:\n\n"
	if got != want {
		t.Errorf("listing is %q, want %q", got, want)
	}
	if got := look.listing(shown, ""); got != "" {
		t.Errorf("an empty listing became %q", got)
	}
}

// TestListingIsLeftAloneWithoutRoles
//
//	tests: painter.listing
//	behaviour: a painter with no roles gives the listing back exactly
//	added: 2026-12-09
//	anti-test of: TestListingColoursFoldersAndItems
//
// TestListingIsLeftAloneWithoutRoles is the anti-test: a painter with no
// roles gives the listing back exactly.
func TestListingIsLeftAloneWithoutRoles(t *testing.T) {
	shown := taxaViewOf("", []string{"orca"}, fixtureOwner, nil)
	text := "mammals/\norca\n"
	if got := (painter{}).listing(shown, text); got != text {
		t.Errorf("listing is %q", got)
	}
}

// TestRefusalsAreWrittenInTheErrorRole
//
//	tests: refused.Write
//	behaviour: the wrapper paints a refusal in the error role with the newline outside the colour
//	added: 2026-12-09
//
// TestRefusalsAreWrittenInTheErrorRole: the wrapper keeps the newline
// outside the colour, and writes what it was given and no more.
func TestRefusalsAreWrittenInTheErrorRole(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	var out bytes.Buffer
	written, err := refused{to: &out, look: look}.Write([]byte("slash: no\n"))
	want := look.paint(roleError, "slash: no") + "\n"
	if err != nil || written != len("slash: no\n") || out.String() != want {
		t.Errorf("wrote %d, %v, %q; want %q", written, err, out.String(), want)
	}
}

// brokenWriter is a writer that cannot write.
type brokenWriter struct{}

// Write fails.
func (brokenWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

// TestARefusalThatCannotBeWrittenSaysSo
//
//	tests: refused.Write
//	behaviour: when the writer under fails its error is given and nothing counts as written
//	added: 2026-12-09
//	anti-test of: TestRefusalsAreWrittenInTheErrorRole
//
// TestARefusalThatCannotBeWrittenSaysSo: the error of the writer under is
// the error given, and nothing is said to have been written.
func TestARefusalThatCannotBeWrittenSaysSo(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	written, err := refused{to: brokenWriter{}, look: look}.Write([]byte("x\n"))
	if written != 0 || err != os.ErrClosed {
		t.Errorf("wrote %d, %v", written, err)
	}
}

// TestRefusalsAreOnlyPaintedAtTheTerminal
//
//	tests: shell.refusalsTo
//	behaviour: a plain shell, a buffer and another file are left unwrapped even with roles in force
//	added: 2026-12-09
func TestRefusalsAreOnlyPaintedAtTheTerminal(t *testing.T) {
	var out bytes.Buffer
	inside := &shell{out: &out}
	if got := inside.refusalsTo(os.Stderr); got != os.Stderr {
		t.Errorf("a plain shell wrapped stderr")
	}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	if got := inside.refusalsTo(&out); got != &out {
		t.Errorf("a buffer was wrapped")
	}
	// The Go JSON test runner aliases stderr to stdout. Use a distinct
	// file to check that refusal painting is limited to the error stream.
	other, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if got := inside.refusalsTo(other); got != other {
		t.Errorf("another file was wrapped")
	}
}

// TestRefusalsToStderrAreWrappedWithRoles
//
//	tests: shell.refusalsTo
//	behaviour: the shell's stderr is wrapped when the roles are in force
//	added: 2026-12-11
//	anti-test of: TestRefusalsAreOnlyPaintedAtTheTerminal
func TestRefusalsToStderrAreWrappedWithRoles(t *testing.T) {
	inside := &shell{out: &bytes.Buffer{}}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	if _, wrapped := inside.refusalsTo(os.Stderr).(refused); !wrapped {
		t.Errorf("stderr was not wrapped")
	}
}

// TestGroundOfAnUnansweringTerminalIsDark
//
//	tests: groundOfTerminal
//	behaviour: a file that is no terminal, or an output that is no file, is taken as dark
//	added: 2026-12-09
//
// TestGroundOfAnUnansweringTerminalIsDark: a file that is no terminal, an
// output that is no file, and a terminal that says nothing, are dark.
func TestGroundOfAnUnansweringTerminalIsDark(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if got := groundOfTerminal(null, null); got != darkGround {
		t.Errorf("a null device is ground %d", got)
	}
	if got := groundOfTerminal(null, &bytes.Buffer{}); got != darkGround {
		t.Errorf("a buffer is ground %d", got)
	}
}

// answeringTerminal is a terminal that answers the background query with
// colour, and the device attributes after it, as a real one does.
func answeringTerminal(t *testing.T, colour string) *os.File {
	t.Helper()
	master, slave := terminalPair(t)
	go func() {
		buffer := make([]byte, 64)
		if _, err := master.Read(buffer); err != nil {
			return
		}
		reply := "\x1b]11;rgb:" + colour + "\x1b\\\x1b[?62;c"
		_, _ = master.WriteString(reply)
	}()
	return slave
}

// TestGroundOfATerminalIsWhatItAnswers
//
//	tests: groundOfTerminal
//	behaviour: a terminal that answers white is a light ground and one that answers black is dark
//	added: 2026-12-09
//	anti-test of: TestGroundOfAnUnansweringTerminalIsDark
//
// TestGroundOfATerminalIsWhatItAnswers asks a terminal that answers
// white, and one that answers black.
func TestGroundOfATerminalIsWhatItAnswers(t *testing.T) {
	light := answeringTerminal(t, "ffff/ffff/ffff")
	if got := groundOfTerminal(light, light); got != lightGround {
		t.Errorf("white is ground %d", got)
	}
	dark := answeringTerminal(t, "0000/0000/0000")
	if got := groundOfTerminal(dark, dark); got != darkGround {
		t.Errorf("black is ground %d", got)
	}
}

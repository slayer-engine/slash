package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"pgregory.net/rapid"
)

// TestThePromptHasNoCountsWithoutAWatcher
//
//	tests: shell.prompt, shell.remoteNote
//	behaviour: a shell with no watcher paints no counts after the branch
//	added: 2026-12-11
//	anti-test of: TestThePromptCountsHaveTheirOwnColour
func TestThePromptHasNoCountsWithoutAWatcher(t *testing.T) {
	var out bytes.Buffer
	inside, look := paintedShell(t, &out)
	want := "slash (" + look.paint(rolePlace, "slayer") + " " +
		look.paint(roleBranch, "rc-v0.1.10") + ") " +
		look.paint(roleMarker, ">") + " "
	if got := inside.prompt(); got != want {
		t.Errorf("prompt %q, want %q", got, want)
	}
}

// TestARolesThemePromptIsSeveralStyles
//
//	tests: shell.prompt, shellTheme.painter
//	behaviour: the roles theme styles the place, branch and marker apart, not the prompt as one
//	added: 2026-12-11
//	anti-test of: TestAGroundThemePromptIsOneStyle
func TestARolesThemePromptIsSeveralStyles(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	got := inside.prompt()
	if strings.Count(got, "\x1b[") <= 2 {
		t.Errorf("prompt %q has too few styles", got)
	}
}

// TestNoticesAndStatusAreUnpaintedWithoutRoles
//
//	tests: shell.say, shell.status
//	behaviour: a shell with a plain painter says a status line as it is, with no escape byte
//	added: 2026-12-11
//	anti-test of: TestNoticesAreInTheTerminalsInkAndStatusIsSquid
func TestNoticesAndStatusAreUnpaintedWithoutRoles(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	inside.paint = painter{}
	inside.say("# a note")
	inside.status("slash: fetched")
	if got := out.String(); got != "# a note\nslash: fetched\n" {
		t.Errorf("said %q", got)
	}
}

// TestTheContinuationPromptIsStyledInAGroundTheme
//
//	tests: shell.command
//	behaviour: a ground theme styles the prompt that asks a command to go on, with the same words
//	added: 2026-12-11
//	anti-test of: TestTheContinuationPromptIsPlainInRoles
func TestTheContinuationPromptIsStyledInAGroundTheme(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	dark, _ := namedTheme(darkTheme)
	inside.paint = dark.painter(colorprofile.TrueColor, darkGround)
	var asked []string
	read := func(prompt string) (string, error) {
		asked = append(asked, prompt)
		if len(asked) == 1 {
			return "echo 'a", nil
		}
		return "b'", nil
	}
	if _, err := inside.command(read); err != nil || len(asked) != 2 ||
		asked[1] == continuePrompt || stripEscapes(asked[1]) != continuePrompt {
		t.Errorf("asked %q, %v", asked, err)
	}
}

// TestAnnouncementLeavesNoneAndOneAlone
//
//	tests: announcement
//	behaviour: no line stays none and one line stays as said
//	added: 2026-12-11
//	anti-test of: TestAnnouncementJoinsSeveralLines
func TestAnnouncementLeavesNoneAndOneAlone(t *testing.T) {
	one := "slash: new remote branch origin/a"
	if got := announcement(nil); len(got) != 0 {
		t.Errorf("none became %q", got)
	}
	if got := announcement([]string{one}); len(got) != 1 || got[0] != one {
		t.Errorf("one became %q", got)
	}
}

// TestAnnouncementKeepsAnyOneLineWhole
//
//	tests: announcement
//	behaviour: for any single line the announcement is that line and says no count
//	added: 2026-12-11
//	anti-test of: TestAnnouncementIsOneLineForAnyMany
func TestAnnouncementKeepsAnyOneLineWhole(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		line := rapid.String().Draw(t, "line")
		got := announcement([]string{line})
		if len(got) != 1 || got[0] != line {
			t.Fatalf("%q became %q", line, got)
		}
	})
}

// TestTheVerdictLineOfATurnIsPlainWithoutRoles
//
//	tests: painter.verdicts
//	behaviour: a loop whose painter paints nothing prints the report line without escape bytes
//	added: 2026-12-11
//	anti-test of: TestTheVerdictLineOfATurnIsPainted
func TestTheVerdictLineOfATurnIsPlainWithoutRoles(t *testing.T) {
	rig := newRig(t)
	rig.loop.paint = painter{}
	rig.take(t, eyesWords)
	got := rig.said()
	if got[2] != declinedReport {
		t.Errorf("report line %q, want %q", got[2], declinedReport)
	}
}

// TestATypedSessionWithThePlainThemeIsNotPainted
//
//	tests: keep, shellTheme.terminalPainter
//	behaviour: at a colour terminal the plain theme prompt carries no colour escape
//	added: 2026-12-11
//	anti-test of: TestATypedSessionPaintsThePromptForItsGround
func TestATypedSessionWithThePlainThemeIsNotPainted(t *testing.T) {
	forceColour(t)
	session := inTerminal(t, smallCheckout(t), "shell", "--theme", plainTheme)
	text := session.readUntil(t, "rc-v0.1.10) > ")
	if strings.Contains(text, "\x1b[38;") || strings.Contains(text, "\x1b[1;38;") {
		t.Errorf("the plain prompt was painted: %q", text)
	}
	session.finish(t, "exit\r")
}

// TestPaintWrapsTextInItsRolesStyle
//
//	tests: painter.paint, painter.active
//	behaviour: the roles painter wraps non-empty text in escapes and says it is active
//	added: 2026-12-11
//	anti-test of: TestPaintLeavesNothingAloneUnstyled
func TestPaintWrapsTextInItsRolesStyle(t *testing.T) {
	look := rolesPainter(t, colorprofile.TrueColor, darkGround)
	got := look.paint(roleCounts, "x")
	if !strings.HasPrefix(got, "\x1b[") || !strings.HasSuffix(got, "x\x1b[m") ||
		!look.active() {
		t.Errorf("paint gave %q, active %v", got, look.active())
	}
}

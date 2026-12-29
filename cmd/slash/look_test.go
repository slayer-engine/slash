package main

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"

	"github.com/slayer-engine/slash/cmd/slash/incoming"
	"github.com/slayer-engine/slash/cmd/slash/incoming/mocks"
)

// paintedShell is a shell over the small checkout with the roles painted
// in true colour on a dark ground, writing to out.
func paintedShell(t *testing.T, out *bytes.Buffer) (*shell, painter) {
	t.Helper()
	root := smallCheckout(t)
	inside, err := open(root, root, nil, out)
	if err != nil {
		t.Fatal(err)
	}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	return inside, inside.paint
}

// TestThePromptIsPaintedByRole
//
//	tests: shell.prompt, painter.paint
//	behaviour: the prompt paints place, branch and marker each in its role and keeps the words
//	added: 2026-12-09
//
// TestThePromptIsPaintedByRole: the place, the branch, the marker each in
// their own colour, the frame between them in the terminal's own ink, and
// the words unchanged.
func TestThePromptIsPaintedByRole(t *testing.T) {
	var out bytes.Buffer
	inside, look := paintedShell(t, &out)
	want := "slash (" + look.paint(rolePlace, "slayer") + " " +
		look.paint(roleBranch, "rc-v0.1.10") + ") " +
		look.paint(roleMarker, ">") + " "
	if got := inside.prompt(); got != want {
		t.Errorf("prompt %q, want %q", got, want)
	}
	got := stripEscapes(inside.prompt())
	if got != "slash (slayer rc-v0.1.10) > " {
		t.Errorf("the words are %q", got)
	}
}

// TestThePromptCountsHaveTheirOwnColour
//
//	tests: shell.prompt, shell.remoteNote
//	behaviour: what the watcher adds after the branch is painted in the counts role
//	added: 2026-12-09
//
// TestThePromptCountsHaveTheirOwnColour: what the watcher adds after the
// branch is painted as the counts.
func TestThePromptCountsHaveTheirOwnColour(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, true)
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	counts := inside.paint.paint(roleCounts, " 2 behind 1 clean to merge")
	if got := inside.prompt(); !strings.Contains(got, counts+") ") {
		t.Errorf("prompt %q lacks %q", got, counts)
	}
}

// TestThePromptOfAPlainShellHasNoEscapes
//
//	tests: shell.prompt
//	behaviour: a shell with no painter says the prompt words and no escape byte
//	added: 2026-12-09
//	anti-test of: TestThePromptIsPaintedByRole
//
// TestThePromptOfAPlainShellHasNoEscapes is the anti-test: the same
// shell with no painter says the same words and no escape.
func TestThePromptOfAPlainShellHasNoEscapes(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	inside.paint = painter{}
	if got := inside.prompt(); got != "slash (slayer rc-v0.1.10) > " {
		t.Errorf("prompt %q", got)
	}
}

// TestAGroundThemePromptIsOneStyle
//
//	tests: shell.prompt, shellTheme.painter
//	behaviour: a ground theme styles the whole prompt as one style, with the words unchanged
//	added: 2026-12-09
//
// TestAGroundThemePromptIsOneStyle: a theme that paints a ground still
// styles the whole prompt as one, as it did before the roles.
func TestAGroundThemePromptIsOneStyle(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	dark, _ := namedTheme(darkTheme)
	inside.paint = dark.painter(colorprofile.TrueColor, darkGround)
	got := inside.prompt()
	if strings.Count(got, "\x1b[") != 2 || !strings.HasPrefix(got, "\x1b[38;") ||
		stripEscapes(got) != "slash (slayer rc-v0.1.10) > " {
		t.Errorf("prompt %q", got)
	}
}

// TestNoticesAreInTheTerminalsInkAndStatusIsSquid
//
//	tests: shell.say, shell.status
//	behaviour: a notice is written as given and a status line is painted in the status role
//	added: 2026-12-09
//
// TestNoticesAreInTheTerminalsInkAndStatusIsSquid: a notice is said as it
// is, and a status line of slash's own is painted.
func TestNoticesAreInTheTerminalsInkAndStatusIsSquid(t *testing.T) {
	var out bytes.Buffer
	inside, look := paintedShell(t, &out)
	inside.say("# a package's note")
	inside.say("")
	inside.status("slash: fetched")
	want := "# a package's note\n" + look.paint(roleStatus, "slash: fetched") +
		"\n"
	if out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}
}

// TestTheContinuationPromptIsPlainInRoles
//
//	tests: shell.command
//	behaviour: the prompt that asks a command to go on is the terminal's own ink in the roles theme
//	added: 2026-12-09
//
// TestTheContinuationPromptIsPlainInRoles: the prompt that asks a command
// to go on is in the terminal's ink in the roles theme.
func TestTheContinuationPromptIsPlainInRoles(t *testing.T) {
	var out bytes.Buffer
	inside, _ := paintedShell(t, &out)
	var asked []string
	read := func(prompt string) (string, error) {
		asked = append(asked, prompt)
		if len(asked) == 1 {
			return "echo 'a", nil
		}
		return "b'", nil
	}
	if _, err := inside.command(read); err != nil || asked[1] != continuePrompt {
		t.Errorf("asked %q, %v", asked, err)
	}
}

// TestAnnouncementJoinsSeveralLines
//
//	tests: announcement
//	behaviour: several new-branch lines become one line that says how many
//	added: 2026-12-09
func TestAnnouncementJoinsSeveralLines(t *testing.T) {
	one := "slash: new remote branch origin/a"
	for _, entry := range []struct {
		lines []string
		want  []string
	}{
		{[]string{one, one}, []string{
			"slash: 2 new remote branches; incoming lists them"}},
		{[]string{one, one, one}, []string{
			"slash: 3 new remote branches; incoming lists them"}},
	} {
		got := announcement(entry.lines)
		if strings.Join(got, "|") != strings.Join(entry.want, "|") {
			t.Errorf("%q became %q, want %q", entry.lines, got, entry.want)
		}
	}
}

// TestAnnouncementIsOneLineForAnyMany
//
//	tests: announcement
//	behaviour: for any two or more new branches there is one line and it says the number
//	added: 2026-12-09
//
// TestAnnouncementIsOneLineForAnyMany is the property: for two or more
// new branches there is one line, and it says the number.
func TestAnnouncementIsOneLineForAnyMany(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		count := rapid.IntRange(2, 200).Draw(t, "count")
		lines := make([]string, count)
		for at := range lines {
			lines[at] = "slash: new remote branch origin/x"
		}
		got := announcement(lines)
		if len(got) != 1 ||
			!strings.Contains(got[0], " "+strconv.Itoa(count)+" new ") {
			t.Fatalf("%d lines became %q", count, got)
		}
	})
}

// announcing is a shell whose watcher has found the named remote
// branches since its last look, with a mocked git.
func announcing(t *testing.T, out *bytes.Buffer, names ...string) *shell {
	t.Helper()
	git := mocks.NewMockGit(gomock.NewController(t))
	before := map[string]string{"origin/rc": "t1"}
	after := map[string]string{"origin/rc": "t1"}
	for _, name := range names {
		after[name] = "t2"
	}
	calls := 0
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil).
		AnyTimes()
	git.EXPECT().Upstream(gomock.Any()).Return("origin/rc", nil).AnyTimes()
	git.EXPECT().Head(gomock.Any()).Return("h1", nil).AnyTimes()
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().RemoteBranches(gomock.Any()).DoAndReturn(
		func(context.Context) (map[string]string, error) {
			calls++
			if calls == 1 {
				return before, nil
			}
			return after, nil
		}).AnyTimes()
	git.EXPECT().Unmerged(gomock.Any()).Return(nil, nil).AnyTimes()
	git.EXPECT().Dates(gomock.Any()).Return(map[string]int64{}, nil).
		AnyTimes()
	inside, _ := paintedShell(t, out)
	inside.watch = incoming.New(git)
	inside.watch.Check(context.Background())
	return inside
}

// TestSeveralNewBranchesAreOneStatusLine
//
//	tests: shell.announce, announcement
//	behaviour: three new branches are one status line, and the next prompt says nothing more
//	added: 2026-12-09
//
// TestSeveralNewBranchesAreOneStatusLine: three new branches are said as
// one line, in the status colour, and the next prompt says nothing more.
func TestSeveralNewBranchesAreOneStatusLine(t *testing.T) {
	var out bytes.Buffer
	inside := announcing(t, &out, "origin/a", "origin/b", "origin/c")
	inside.announce()
	want := inside.paint.paint(roleStatus,
		"slash: 3 new remote branches; incoming lists them") + "\n"
	if out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}
	out.Reset()
	inside.announce()
	if out.Len() != 0 {
		t.Errorf("said again: %q", out.String())
	}
}

// TestOneNewBranchIsSaidByName
//
//	tests: shell.announce, announcement
//	behaviour: one new branch is said by its name in the status colour, not as a count
//	added: 2026-12-09
//	anti-test of: TestSeveralNewBranchesAreOneStatusLine
//
// TestOneNewBranchIsSaidByName is the anti-test: one new branch is the
// line the watcher made, in the status colour.
func TestOneNewBranchIsSaidByName(t *testing.T) {
	var out bytes.Buffer
	inside := announcing(t, &out, "origin/a")
	inside.announce()
	want := inside.paint.paint(roleStatus,
		"slash: new remote branch origin/a") + "\n"
	if out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}
}

// paintedView runs a script in a shell whose only view is the fixture's
// taxon view, with the roles painted, and gives the transcript and the
// painter.
func paintedView(t *testing.T, script string) (string, painter) {
	t.Helper()
	root := taxaFixture(t)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.views = []view{taxaViewOf(root, []string{"orca", "fir", "stray"},
		fixtureOwner, fixtureLookup(t, root))}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	inside.loop(context.Background(), scripted(strings.NewReader(script),
		&out))
	return out.String(), inside.paint
}

// TestLsInAViewPaintsFoldersAndItems
//
//	tests: painter.listing, painter.listed
//	behaviour: ls in a view paints a folder in the folder role and a constructor in the item role
//	added: 2026-12-09
//
// TestLsInAViewPaintsFoldersAndItems: a folder is a folder colour, a
// constructor an item colour, in the plain listing and in the long one.
func TestLsInAViewPaintsFoldersAndItems(t *testing.T) {
	out, look := paintedView(t, "taxa\nls\ncd vertebrates/mammals/whales\n"+
		"ls\nls -l\n")
	for _, want := range []string{
		look.paint(roleFolder, "vertebrates/") + "\n",
		look.paint(roleItem, "orca") + "\n",
		look.paint(roleItem, "orca") + "\n  --seed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
}

// TestLsInAViewPaintsNothingInAPipe
//
//	tests: painter.listing, painter.listed
//	behaviour: the same listing piped on is the plain words a script needs
//	added: 2026-12-09
//	anti-test of: TestLsInAViewPaintsFoldersAndItems
//
// TestLsInAViewPaintsNothingInAPipe is the anti-test: the same listing
// piped on is the plain words, as a script needs it.
func TestLsInAViewPaintsNothingInAPipe(t *testing.T) {
	out, _ := paintedView(t, "taxa\ncd vertebrates/mammals/whales\n"+
		"ls | cat\nls -l | cat\n")
	for _, want := range []string{"ls | cat\norca\n",
		"ls -l | cat\norca\n  --seed"} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
}

// TestTheVerdictLineOfATurnIsPainted
//
//	tests: painter.verdicts
//	behaviour: the report line of a turn has each verdict in its colour and says the same words
//	added: 2026-12-09
//
// TestTheVerdictLineOfATurnIsPainted: the report line of a turn has each
// verdict in its colour, and says the same words.
func TestTheVerdictLineOfATurnIsPainted(t *testing.T) {
	rig := newRig(t)
	rig.loop.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	rig.take(t, eyesWords)
	got := rig.said()
	if got[2] != rig.loop.paint.verdicts(declinedReport) ||
		stripEscapes(got[2]) != declinedReport || got[2] == declinedReport {
		t.Errorf("report line %q", got[2])
	}
}

// TestATypedSessionPaintsThePromptForItsGround
//
//	tests: keep, groundOfTerminal, shellTheme.terminalPainter
//	behaviour: at a terminal that answers white the prompt is in the light keys and exit ends it
//	added: 2026-12-09
func TestATypedSessionPaintsThePromptForItsGround(t *testing.T) {
	forceColour(t)
	session := inTerminal(t, smallCheckout(t), "shell")
	text := session.readUntil(t, ">\x1b[m ")
	wants(t, text, "\x1b[1;38;2;73;73;255mslayer\x1b[m",
		"\x1b[38;2;28;54;52mrc-v0.1.10\x1b[m")
	session.finish(t, "exit\r")
}

// TestEmacsKeysEditALineAtARealTerminal
//
//	tests: keep, readlineReader
//	behaviour: a shell at a real terminal edits the typed line with emacs keys before running it
//	added: 2026-12-09
//	anti-test of: TestAShellThatIsNotAtStandardInputIsAScript
//
// TestEmacsKeysEditALineAtARealTerminal types at a real terminal, through
// the whole shell: a wrong first letter, C-a to the start, C-d to delete
// it, and Enter, and the command that runs is the right one.
func TestEmacsKeysEditALineAtARealTerminal(t *testing.T) {
	forceColour(t)
	session := inTerminal(t, smallCheckout(t), "shell")
	session.readUntil(t, ">\x1b[m ")
	session.typeKeys(t, "xecho hi"+ctrlA+ctrlD+enterKey)
	session.readUntil(t, "hi\r\nslash (")
	session.finish(t, "exit\r")
}

// answerAndRead answers the background query on master with white, and
// reads until the text until has come.
func answerAndRead(master io.ReadWriter, until string) string {
	var text strings.Builder
	answered := false
	buffer := make([]byte, 512)
	for {
		count, err := master.Read(buffer)
		text.Write(buffer[:count])
		if !answered && strings.Contains(text.String(), "\x1b]11;?") {
			answered = true
			_, _ = io.WriteString(master,
				"\x1b]11;rgb:ffff/ffff/ffff\x1b\\\x1b[?62;c")
		}
		if strings.Contains(text.String(), until) || err != nil {
			return text.String()
		}
	}
}

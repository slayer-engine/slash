package main

import (
	"os"
	"strings"
	"testing"

	"github.com/reeflective/readline"
)

// controlP is the key that recalls the previous history line.
const controlP = "\x10"

// TestTextWithNoControlKeyIsTypedAsIs
//
//	tests: shell.editor, readlineReader
//	behaviour: text typed with no control key comes out of the editor exactly as typed
//	added: 2026-12-11
//	anti-test of: TestTheEmacsKeysEditTheLine
func TestTextWithNoControlKeyIsTypedAsIs(t *testing.T) {
	editor, _ := testEditor(t)
	got, err := typed(editor, "hello world"+enterKey)
	if err != nil || got != "hello world" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestHistoryIsNotSearchedWithoutControlR
//
//	tests: shell.editor, readlineReader
//	behaviour: typing part of an earlier line without C-r gives only the typed text
//	added: 2026-12-11
//	anti-test of: TestControlRSearchesTheHistory
func TestHistoryIsNotSearchedWithoutControlR(t *testing.T) {
	editor, _ := testEditor(t)
	for _, line := range []string{"echo first", "ls"} {
		if _, err := typed(editor, line+enterKey); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := typed(editor, "echo"+enterKey); err != nil || got != "echo" {
		t.Errorf("echo without C-r is %q, %v", got, err)
	}
}

// TestEnteredLinesAreRecalledInTheSameSession
//
//	tests: shell.editor, readlineReader
//	behaviour: a line entered earlier is kept in memory and the previous-line key brings it back
//	added: 2026-12-11
//	anti-test of: TestTheEditorKeepsItsHistoryInMemory
func TestEnteredLinesAreRecalledInTheSameSession(t *testing.T) {
	editor, _ := testEditor(t)
	if _, err := typed(editor, "echo kept"+enterKey); err != nil {
		t.Fatal(err)
	}
	if got, err := typed(editor, controlP+enterKey); err != nil ||
		got != "echo kept" {
		t.Errorf("the previous line is %q, %v", got, err)
	}
}

// TestControlDInsideALineDeletesACharacter
//
//	tests: readlineReader
//	behaviour: control-D with text on the line deletes a character and is not end of input
//	added: 2026-12-11
//	anti-test of: TestControlDEndsAtAnEmptyLineAndControlCAsksAgain
func TestControlDInsideALineDeletesACharacter(t *testing.T) {
	editor, _ := testEditor(t)
	got, err := typed(editor, "ab"+ctrlA+ctrlD+enterKey)
	if err != nil || got != "b" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestAPlainPromptIsDrawnWithoutEscapes
//
//	tests: readlineReader
//	behaviour: a prompt with no escapes is drawn as it is, with no colour added by the editor
//	added: 2026-12-11
//	anti-test of: TestThePromptIsDrawnWithItsEscapes
func TestAPlainPromptIsDrawnWithoutEscapes(t *testing.T) {
	editor, screen := testEditor(t)
	editor.Keys.Feed(false, []rune(enterKey)...)
	if _, err := readlineReader(editor)("p> "); err != nil {
		t.Fatal(err)
	}
	drawn, err := os.ReadFile(screen)
	if err != nil || !strings.Contains(string(drawn), "p> ") ||
		strings.Contains(string(drawn), "\x1b[1;38;2;0;164;255m") {
		t.Errorf("screen %q (%v)", drawn, err)
	}
}

// TestTabWithSeveralCandidatesTakesTheFirst
//
//	tests: shell.editor, completer.completions
//	behaviour: Tab after a space has many candidates and the editor puts the first on the line
//	added: 2026-12-11
//	anti-test of: TestTabCompletesFromTheShellsOwnCandidates
func TestTabWithSeveralCandidatesTakesTheFirst(t *testing.T) {
	editor, _ := testEditor(t)
	got, err := typed(editor, "cat "+tabKeyTyp+"x"+enterKey)
	if err != nil || got != "cat alpha.txt x" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestTheStockEditorReadsTheInputrcFile
//
//	tests: newReadline
//	behaviour: the stock editor given INPUTRC naming a vi file edits as vi does
//	added: 2026-12-11
//	anti-test of: TestNoInputrcFileIsRead
func TestTheStockEditorReadsTheInputrcFile(t *testing.T) {
	t.Setenv(inputrcVariable, writeInputrc(t))
	quietTerminal(t)
	if got := string(readline.NewShell().Keymap.Main()); got == "emacs" {
		t.Errorf("the stock editor is %s, not vi", got)
	}
}

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reeflective/readline"
)

// The keys the editor is typed, as bytes. A Meta key is an escape and the
// letter after it.
const (
	ctrlA     = "\x01"
	ctrlC     = "\x03"
	ctrlD     = "\x04"
	ctrlE     = "\x05"
	ctrlK     = "\x0b"
	ctrlR     = "\x12"
	ctrlX     = "\x18"
	ctrlY     = "\x19"
	metaB     = "\x1bb"
	metaD     = "\x1bd"
	metaF     = "\x1bf"
	enterKey  = "\r"
	tabKeyTyp = "\t"
)

// quietTerminal sends what the editor draws to a file, which it gives the
// name of, and puts standard output back when the test is done.
func quietTerminal(t *testing.T) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "screen")
	sink, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = sink
	t.Cleanup(func() {
		os.Stdout = saved
		sink.Close()
	})
	return name
}

// testEditor is the shell's editor over the completion fixture, drawing to
// a file, with the cursor-position probe off so that a test run at a real
// terminal does not wait on its answer. It gives the editor and the file.
func testEditor(t *testing.T) (*readline.Shell, string) {
	t.Helper()
	screen := quietTerminal(t)
	root, _ := completionFixture(t)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	editor := inside.editor()
	if err := editor.Config.Set("cursor-position-probe", false); err != nil {
		t.Fatal(err)
	}
	return editor, screen
}

// typed feeds keys to the editor as if they were typed, and reads the line
// they make through the shell's reader.
func typed(editor *readline.Shell, keys string) (string, error) {
	editor.Keys.Feed(false, []rune(keys)...)
	return readlineReader(editor)("p> ")
}

// TestTheEmacsKeysEditTheLine
//
//	tests: shell.editor, readlineReader
//	behaviour: each emacs key edits the line as emacs would, and the line differs without the key
//	added: 2026-12-09
//
// TestTheEmacsKeysEditTheLine types each key the shell's user asked for,
// and the same line without it, and the line comes out as emacs would
// have it, and as it would without the key.
func TestTheEmacsKeysEditTheLine(t *testing.T) {
	for _, entry := range []struct{ name, keys, want string }{
		{"C-a goes to the start", "world" + ctrlA + "hello " + enterKey,
			"hello world"},
		{"without C-a the text is typed at the end",
			"world" + "hello " + enterKey, "worldhello "},
		{"C-e goes back to the end", "ab" + ctrlA + ctrlE + "c" + enterKey,
			"abc"},
		{"without C-e the text is typed at the start",
			"ab" + ctrlA + "c" + enterKey, "cab"},
		{"C-k kills to the end of the line",
			"abc def" + ctrlA + metaF + ctrlK + enterKey, "abc"},
		{"C-y yanks what C-k killed",
			"abc def" + ctrlA + metaF + ctrlK + ctrlA + ctrlY + enterKey,
			" defabc"},
		{"M-b goes back a word", "one two" + metaB + "X" + enterKey,
			"one Xtwo"},
		{"without M-b the text is typed at the end",
			"one two" + "X" + enterKey, "one twoX"},
		{"M-f goes forward a word",
			"one two" + ctrlA + metaF + "X" + enterKey, "oneX two"},
		{"without M-f the text is typed at the start",
			"one two" + ctrlA + "X" + enterKey, "Xone two"},
		{"M-d kills the word after the cursor",
			"one two" + ctrlA + metaD + enterKey, " two"},
		{"without M-d the line is whole",
			"one two" + ctrlA + enterKey, "one two"},
	} {
		editor, _ := testEditor(t)
		got, err := typed(editor, entry.keys)
		if err != nil || got != entry.want {
			t.Errorf("%s: got %q, %v; want %q", entry.name, got, err, entry.want)
		}
	}
}

// TestControlRSearchesTheHistory
//
//	tests: shell.editor, readlineReader
//	behaviour: a line that was entered is found again by searching backward for part of it
//	added: 2026-12-09
func TestControlRSearchesTheHistory(t *testing.T) {
	editor, _ := testEditor(t)
	for _, line := range []string{"echo first", "ls"} {
		if got, err := typed(editor, line+enterKey); err != nil || got != line {
			t.Fatalf("entered %q, got %q, %v", line, got, err)
		}
	}
	if got, err := typed(editor, ctrlR+"echo"+enterKey); err != nil ||
		got != "echo first" {
		t.Errorf("C-r echo found %q, %v", got, err)
	}
}

// TestTheEditorKeepsItsHistoryInMemory
//
//	tests: shell.editor
//	behaviour: the history is the editor's own and nothing is written under the user's home
//	added: 2026-12-09
//
// TestTheEditorKeepsItsHistoryInMemory: the history is the editor's own,
// and nothing is written under the user's home for it.
func TestTheEditorKeepsItsHistoryInMemory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	editor, _ := testEditor(t)
	if _, err := typed(editor, "echo kept"+enterKey); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Errorf("home has %v (%v)", entries, err)
	}
}

// TestControlDEndsAtAnEmptyLineAndControlCAsksAgain
//
//	tests: readlineReader
//	behaviour: control-D on an empty line is end of input and control-C gives an empty line, no error
//	added: 2026-12-09
//
// TestControlDEndsAtAnEmptyLineAndControlCAsksAgain: control-D with no
// line is the end of input, and control-C gives an empty line and no
// error, so the shell asks again.
func TestControlDEndsAtAnEmptyLineAndControlCAsksAgain(t *testing.T) {
	editor, _ := testEditor(t)
	if got, err := typed(editor, ctrlD); err != io.EOF || got != "" {
		t.Errorf("C-d gave %q, %v", got, err)
	}
	if got, err := typed(editor, "abc"+ctrlC); err != nil || got != "" {
		t.Errorf("C-c gave %q, %v", got, err)
	}
	if got, err := typed(editor, "abc"+enterKey); err != nil || got != "abc" {
		t.Errorf("a line after C-c is %q, %v", got, err)
	}
}

// TestThePromptIsDrawnWithItsEscapes
//
//	tests: readlineReader
//	behaviour: the prompt the shell gives is what the editor draws, escapes and all
//	added: 2026-12-09
//
// TestThePromptIsDrawnWithItsEscapes: the prompt the shell gives is what
// the editor draws, escapes and all.
func TestThePromptIsDrawnWithItsEscapes(t *testing.T) {
	editor, screen := testEditor(t)
	editor.Keys.Feed(false, []rune(enterKey)...)
	prompt := "\x1b[1;38;2;0;164;255mslayer\x1b[m > "
	if _, err := readlineReader(editor)(prompt); err != nil {
		t.Fatal(err)
	}
	drawn, err := os.ReadFile(screen)
	if err != nil || !strings.Contains(string(drawn), prompt) {
		t.Errorf("screen %q (%v) lacks the prompt", drawn, err)
	}
}

// TestTabCompletesFromTheShellsOwnCandidates
//
//	tests: shell.editor, completer.completions
//	behaviour: Tab puts the one candidate on the line and leaves a word with no candidate alone
//	added: 2026-12-09
//
// TestTabCompletesFromTheShellsOwnCandidates: Tab puts the one candidate
// on the line, and a word with no candidate is left. A command or a file
// has a space after it, which a typed space does not double; a folder has
// none, so what is typed next goes into it.
func TestTabCompletesFromTheShellsOwnCandidates(t *testing.T) {
	for _, entry := range []struct{ keys, want string }{
		{"inc" + tabKeyTyp + "x" + enterKey, "incoming x"},
		{"inc" + tabKeyTyp + " x" + enterKey, "incoming x"},
		{"cat alphab" + tabKeyTyp + "x" + enterKey, "cat alphabet/x"},
		{"cat alpha." + tabKeyTyp + "x" + enterKey, "cat alpha.txt x"},
		{"cat zzz" + tabKeyTyp + "x" + enterKey, "cat zzzx"},
	} {
		editor, _ := testEditor(t)
		got, err := typed(editor, entry.keys)
		if err != nil || got != entry.want {
			t.Errorf("%q: got %q, %v; want %q", entry.keys, got, err,
				entry.want)
		}
	}
}

// writeInputrc is a file that says to edit as vi does, and its name.
func writeInputrc(t *testing.T) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "inputrc")
	rc := []byte("set editing-mode vi\n")
	if err := os.WriteFile(name, rc, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// TestNoInputrcFileIsRead
//
//	tests: newReadline
//	behaviour: with INPUTRC naming a vi file the shell's editor is emacs and INPUTRC is left as it was
//	added: 2026-12-09
func TestNoInputrcFileIsRead(t *testing.T) {
	name := writeInputrc(t)
	t.Setenv(inputrcVariable, name)
	quietTerminal(t)
	if got := string(newReadline().Keymap.Main()); got != "emacs" {
		t.Errorf("the shell's editor is %s", got)
	}
	if got := os.Getenv(inputrcVariable); got != name {
		t.Errorf("INPUTRC is %q after", got)
	}
	if err := os.Unsetenv(inputrcVariable); err != nil {
		t.Fatal(err)
	}
	newReadline()
	if _, set := os.LookupEnv(inputrcVariable); set {
		t.Error("INPUTRC was left set")
	}
}

// TestControlXControlRDoesNotReadTheInputrcFile
//
//	tests: shell.editor, guardedReadline
//	behaviour: the key that would read the inputrc again does nothing in the shell's editor
//	added: 2026-12-09
func TestControlXControlRDoesNotReadTheInputrcFile(t *testing.T) {
	t.Setenv(inputrcVariable, writeInputrc(t))
	editor, _ := testEditor(t)
	if _, err := typed(editor, "abc"+ctrlX+ctrlR+enterKey); err != nil {
		t.Fatal(err)
	}
	if got := string(editor.Keymap.Main()); got != "emacs" {
		t.Errorf("the shell's editor became %s", got)
	}
}

// TestControlXControlRReadsTheInputrcInTheStockEditor
//
//	tests: newReadline
//	behaviour: the unguarded editor given the same key reads the inputrc and switches to vi
//	added: 2026-12-11
//	anti-test of: TestControlXControlRDoesNotReadTheInputrcFile
func TestControlXControlRReadsTheInputrcInTheStockEditor(t *testing.T) {
	t.Setenv(inputrcVariable, writeInputrc(t))
	quietTerminal(t)
	stock := newReadline()
	if err := stock.Config.Set("cursor-position-probe", false); err != nil {
		t.Fatal(err)
	}
	stock.Keys.Feed(false, []rune(ctrlX+ctrlR+enterKey)...)
	if _, err := stock.Readline(); err != nil {
		t.Fatal(err)
	}
	if got := string(stock.Keymap.Main()); got == "emacs" {
		t.Errorf("the unguarded editor is %s: the test cannot tell", got)
	}
}

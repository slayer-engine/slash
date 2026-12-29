package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// lookParts is a writer that cannot be compared, for the shell's output.
type lookParts struct{ _ []string }

// Write says it wrote what it is given.
func (lookParts) Write(text []byte) (int, error) { return len(text), nil }

// TestTheShellsOwnPaintedOutputIsOnScreen
//
//	tests: shell.onScreen, shell.painterFor
//	behaviour: output that is the shell's own, with the roles painted, gets the shell's painter
//	added: 2026-12-11
func TestTheShellsOwnPaintedOutputIsOnScreen(t *testing.T) {
	var out bytes.Buffer
	inside := &shell{out: &out}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	if !inside.onScreen(&out) || !inside.painterFor(&out).active() {
		t.Errorf("the shell's own output was not on screen")
	}
}

// TestOtherOutputIsNotOnScreen
//
//	tests: shell.onScreen, shell.painterFor
//	behaviour: another writer, no writer, an unpainted shell or an unlike type is never on screen
//	added: 2026-12-11
//	anti-test of: TestTheShellsOwnPaintedOutputIsOnScreen
func TestOtherOutputIsNotOnScreen(t *testing.T) {
	var out, other bytes.Buffer
	painted := rolesPainter(t, colorprofile.TrueColor, darkGround)
	cases := map[string]struct {
		inside *shell
		to     io.Writer
	}{
		"another buffer":  {&shell{out: &out, paint: painted}, &other},
		"no output":       {&shell{out: &out, paint: painted}, nil},
		"no shell output": {&shell{paint: painted}, &out},
		"no painting":     {&shell{out: &out}, &out},
	}
	for name, entry := range cases {
		if entry.inside.onScreen(entry.to) ||
			entry.inside.painterFor(entry.to).active() {
			t.Errorf("%s was on screen", name)
		}
	}
	unlike := &shell{out: &strings.Builder{}, paint: painted}
	if unlike.onScreen(&out) {
		t.Errorf("a writer of another type was on screen")
	}
	held := &shell{out: lookParts{}, paint: painted}
	if held.onScreen(lookParts{}) {
		t.Errorf("a writer that cannot be compared was on screen")
	}
}

// TestRashReaderKeepsTheShellsOwnReader
//
//	tests: shell.rashReader
//	behaviour: away from a terminal a nested prompt reads with the reader the shell already has
//	added: 2026-12-11
func TestRashReaderKeepsTheShellsOwnReader(t *testing.T) {
	inside := &shell{read: func(prompt string) (string, error) {
		return "from the shell " + prompt, nil
	}}
	read := inside.rashReader(strings.NewReader("a script line\n"),
		&bytes.Buffer{}, &rashCompleter{})
	if got, err := read("p> "); err != nil || got != "from the shell p> " {
		t.Errorf("read %q, %v", got, err)
	}
}

// TestRashReaderReadsAScriptWhenTheShellHasNoReader
//
//	tests: shell.rashReader
//	behaviour: with no reader in the shell a nested prompt reads script lines and echoes each
//	added: 2026-12-11
//	anti-test of: TestRashReaderKeepsTheShellsOwnReader
func TestRashReaderReadsAScriptWhenTheShellHasNoReader(t *testing.T) {
	var out bytes.Buffer
	inside := &shell{}
	read := inside.rashReader(strings.NewReader("a script line\n"), &out,
		&rashCompleter{})
	if got, err := read("p> "); err != nil || got != "a script line" ||
		out.String() != "p> a script line\n" {
		t.Errorf("read %q, %v, echoed %q", got, err, out.String())
	}
}

// lookTypedRash is a nested prompt at a terminal that is standard input,
// over the shell's own editor, and the completer it is borrowed with. The
// editor is given keys as if typed.
func lookTypedRash(t *testing.T, keys string) (*rashCompleter, string, error) {
	t.Helper()
	_, slave := terminalPair(t)
	saved := os.Stdin
	os.Stdin = slave
	t.Cleanup(func() { os.Stdin = saved })
	editor, _ := testEditor(t)
	inside := &shell{terminalEditor: editor, read: readlineReader(editor)}
	rash := &rashCompleter{choices: []gadgetSpecimen{{}}}
	read := inside.rashReader(slave, slave, rash)
	editor.Keys.Feed(false, []rune(keys)...)
	line, err := read("p> ")
	return rash, line, err
}

// TestRashReaderAtATerminalClearsTheChoicesOnALine
//
//	tests: shell.rashReader
//	behaviour: a nested prompt at a terminal returns the typed line and clears the offered choices
//	added: 2026-12-11
func TestRashReaderAtATerminalClearsTheChoicesOnALine(t *testing.T) {
	rash, line, err := lookTypedRash(t, "hello"+enterKey)
	if err != nil || line != "hello" || rash.choices != nil {
		t.Errorf("line %q, %v, choices %v", line, err, rash.choices)
	}
}

// TestRashReaderAtATerminalKeepsTheChoicesOnABlankLine
//
//	tests: shell.rashReader
//	behaviour: a blank line at the nested prompt leaves the offered choices as they were
//	added: 2026-12-11
//	anti-test of: TestRashReaderAtATerminalClearsTheChoicesOnALine
func TestRashReaderAtATerminalKeepsTheChoicesOnABlankLine(t *testing.T) {
	rash, line, err := lookTypedRash(t, enterKey)
	if err != nil || line != "" || len(rash.choices) != 1 {
		t.Errorf("line %q, %v, choices %v", line, err, rash.choices)
	}
}

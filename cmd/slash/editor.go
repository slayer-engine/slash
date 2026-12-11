package main

// The line editor. At a terminal the shell reads a line with
// github.com/reeflective/readline in its emacs mode and its default keys:
// C-a and C-e to the ends of the line, C-b and C-f by a character, M-b and
// M-f by a word, C-k and C-u to kill, M-d and M-DEL to kill a word, C-y
// to yank what was killed, C-r to search the history backward, C-d at an
// empty line to end, and Tab for the completion menu.
//
// The history is the editor's own, in memory; nothing is written. Input
// that is not a terminal is read as lines of a script, and no editor is
// made.
//
// The editor reads an inputrc file by default. It is not allowed to here:
// the file named by INPUTRC is the null device while the editor is made,
// so neither the user's ~/.inputrc nor /etc/inputrc is read, and the
// command that would read it again is replaced by one that does nothing.

import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/reeflective/readline"
)

// inputrcVariable is the environment variable the editor takes its first
// inputrc file from.
const inputrcVariable = "INPUTRC"

// rereadInitFile is the editor's command that reads the inputrc file again.
const rereadInitFile = "re-read-init-file"

// newReadline is a readline editor that has read no inputrc file. INPUTRC
// is the null device while it is made, and is as it was after.
func newReadline() *readline.Shell {
	previous, had := os.LookupEnv(inputrcVariable)
	_ = os.Setenv(inputrcVariable, os.DevNull)
	editor := readline.NewShell()
	if had {
		_ = os.Setenv(inputrcVariable, previous)
	} else {
		_ = os.Unsetenv(inputrcVariable)
	}
	return editor
}

// guardedReadline also blocks the command that rereads the inputrc file.
func guardedReadline() *readline.Shell {
	editor := newReadline()
	editor.Keymap.Register(map[string]func(){rereadInitFile: func() {}})
	return editor
}

// editor is the line editor of this shell: emacs mode with the default
// keys, no inputrc, and this shell's completion.
func (inside *shell) editor() *readline.Shell {
	editor := guardedReadline()
	editor.Completer = inside.completer().completions
	return editor
}

// readlineReader reads a line under the prompt with the editor, which
// reads standard input, and puts the terminal back as it found it when
// the line is done, so commands run on a cooked one. Control-C empties the
// line and asks again; control-D at an empty line is the end of input.
func readlineReader(editor *readline.Shell) reader {
	return func(prompt string) (string, error) {
		editor.Prompt.Primary(func() string { return prompt })
		line, err := editor.Readline()
		if errors.Is(err, readline.ErrInterrupt) {
			return "", nil
		}
		return line, err
	}
}

// rashReader borrows Slash's editor for a nested prompt. The outer shell
// resumes its usual completion as soon as the Rash read returns.
func (inside *shell) rashReader(in io.Reader, out io.Writer, rash *rashCompleter) reader {
	read, editor := inside.read, inside.terminalEditor
	file, typed := terminalOf(in, out)
	typed = typed && file == os.Stdin
	if read == nil {
		read = scripted(in, out)
		if typed {
			editor = guardedReadline()
			read = readlineReader(editor)
		}
	}
	if !typed || editor == nil {
		return read
	}
	return func(prompt string) (string, error) {
		// Show available phrases on the first Tab. With one match readline
		// extends the input all the way to that match.
		const showMatches = "menu-complete-display-prefix"
		before := editor.Completer
		displayPrefix := editor.Config.GetBool(showMatches)
		editor.Completer = rash.complete
		_ = editor.Config.Set(showMatches, true)
		defer func() {
			editor.Completer = before
			_ = editor.Config.Set(showMatches, displayPrefix)
		}()
		line, err := read(prompt)
		if err == nil && strings.TrimSpace(line) != "" {
			rash.choices = nil
		}
		return line, err
	}
}

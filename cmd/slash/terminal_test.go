package main

import (
	"io"
	"os"
	"testing"
	"time"

	"github.com/creack/pty"
)

// TestTerminalRunsThemedInput
//
//	tests: keep, shellTheme.terminalPainter
//	behaviour: at a terminal a ground theme styles the whole prompt as one and exit ends the shell
//	added: 2026-12-09
//	anti-test of: TestThemeDoesNotColourAScript
//
// TestTerminalRunsThemedInput runs the shell as a process at a terminal,
// with a ground theme: the prompt is the one style, and exit ends it.
func TestTerminalRunsThemedInput(t *testing.T) {
	forceColour(t)
	session := inTerminal(t, smallCheckout(t), "shell", "--theme", darkTheme)
	text := session.readUntil(t, " > \x1b[m")
	requireTranscript(t, text, "\x1b[38;2;", "slash (slayer rc-v0.1.10)")
	session.finish(t, "exit\r")
}

// TestAShellThatIsNotAtStandardInputIsAScript
//
//	tests: keep, terminalOf
//	behaviour: a terminal that is not standard input is read as a script and each line is echoed
//	added: 2026-12-09
//
// TestAShellThatIsNotAtStandardInputIsAScript: a terminal that is not the
// process's own standard input is not read with the line editor, which
// reads standard input, but as the lines of a script.
func TestAShellThatIsNotAtStandardInputIsAScript(t *testing.T) {
	forceColour(t)
	t.Chdir(smallCheckout(t))
	t.Setenv("SLAYER_CONFIG", t.TempDir()+"/no-settings-file")
	master, slave := terminalPair(t)
	if _, err := io.WriteString(master, "echo scripted\n\x04"); err != nil {
		t.Fatal(err)
	}
	status := tool().RunWith([]string{"shell"}, slave, slave, slave)
	seen := make(chan string, 1)
	go func() { seen <- answerAndRead(master, "> echo scripted") }()
	select {
	case text := <-seen:
		wants(t, text, "> echo scripted")
	case <-time.After(5 * time.Second):
		t.Fatal("the script was not echoed")
	}
	if status != 0 {
		t.Errorf("status %d", status)
	}
}

func terminalPair(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		master.Close()
		slave.Close()
	})
	if err := pty.Setsize(slave, &pty.Winsize{Rows: 24, Cols: 100}); err != nil {
		t.Fatal(err)
	}
	return master, slave
}

// TestProcessHandsTheToolStatusToTheExitFunction
//
//	tests: main
//	behaviour: a run the tool refuses hands its failing status to the exit function exactly once
//	added: 2026-12-09
func TestProcessHandsTheToolStatusToTheExitFunction(t *testing.T) {
	t.Chdir(smallCheckout(t))
	savedArgs, savedExit := os.Args, exitProcess
	t.Cleanup(func() {
		os.Args, exitProcess = savedArgs, savedExit
	})
	for _, entry := range []struct {
		name string
		args []string
		want int
	}{
		{"extra argument", []string{"slash", "shell", "extra"}, 1},
	} {
		t.Run(entry.name, func(t *testing.T) {
			os.Args = entry.args
			calls := 0
			exitProcess = func(status int) {
				calls++
				if status != entry.want {
					t.Errorf("exit status %d, want %d", status, entry.want)
				}
			}
			main()
			if calls != 1 {
				t.Fatalf("requested exit %d times", calls)
			}
		})
	}
}

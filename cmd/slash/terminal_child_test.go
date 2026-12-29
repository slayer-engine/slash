package main

import (
	"bytes"
	"flag"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The line editor reads the process's own standard input, so a session at
// a terminal is tested as a process: this test binary is started again,
// with a terminal for its input, output and error, and runs slash as
// main does. helperVariable carries the arguments to the child.
const helperVariable = "SLASH_TEST_ARGS"

// childPatience is how long a test waits on the child at a terminal.
const childPatience = 15 * time.Second

// What a terminal is asked, and what it answers: the background colour,
// which it says is white, and the cursor position, which it says is the
// top left.
const (
	askBackground  = "\x1b]11;?"
	answerWhite    = "\x1b]11;rgb:ffff/ffff/ffff\x1b\\\x1b[?62;c"
	askCursor      = "\x1b[6n"
	answerTopLeft  = "\x1b[1;1R"
	pollEvery      = 20 * time.Millisecond
	readBufferSize = 512
)

// runHelper is slash run with the arguments the environment names, as the
// child of a terminal test. It says whether it ran, and how it ended; it
// runs nothing when the environment names nothing.
func runHelper(out, errs io.Writer) (bool, int) {
	args, asked := os.LookupEnv(helperVariable)
	if !asked {
		return false, 0
	}
	return true, tool().Run(strings.Fields(args), out, errs)
}

// TestHelperProcess
//
//	tests: tool
//	behaviour: as the child of a terminal test it runs slash with the named arguments and ends well
//	added: 2026-12-09
//
// TestHelperProcess is slash itself, run by the tests that need a real
// terminal. Run by itself it does nothing.
func TestHelperProcess(t *testing.T) {
	if ran, status := runHelper(os.Stdout, os.Stderr); ran && status != 0 {
		t.Fatalf("slash exited %d", status)
	}
}

// TestHelperProcessFailsForAVerbSlashDoesNotHave
//
//	tests: tool
//	behaviour: the same helper, named a verb slash lacks, runs slash and the child ends badly
//	added: 2026-12-11
//	anti-test of: TestHelperProcess
func TestHelperProcessFailsForAVerbSlashDoesNotHave(t *testing.T) {
	// A helper that ended well whatever slash said passes the positive,
	// whose arguments are good, and fails here.
	t.Setenv(helperVariable, "no-such-verb")
	var out, errs bytes.Buffer
	if ran, status := runHelper(&out, &errs); !ran || status == 0 {
		t.Errorf("ran %v, status %d, out %q, errors %q", ran, status,
			out.String(), errs.String())
	}
}

// TestProcessHandsAGoodStatusToTheExitFunction
//
//	tests: main
//	behaviour: a run the tool accepts hands status zero to the exit function exactly once
//	added: 2026-12-11
//	anti-test of: TestProcessHandsTheToolStatusToTheExitFunction
func TestProcessHandsAGoodStatusToTheExitFunction(t *testing.T) {
	t.Chdir(smallCheckout(t))
	savedArgs, savedExit := os.Args, exitProcess
	t.Cleanup(func() {
		os.Args, exitProcess = savedArgs, savedExit
	})
	os.Args = []string{"slash", "shell", "--dry-run"}
	calls, status := 0, -1
	exitProcess = func(code int) { calls, status = calls+1, code }
	main()
	if calls != 1 || status != 0 {
		t.Errorf("exit requested %d times with status %d", calls, status)
	}
}

// terminalSession is slash running as a child at a terminal: the master
// side of the terminal, what it has shown so far, and how the child ended.
type terminalSession struct {
	master *os.File
	ended  chan error
	mutex  sync.Mutex
	shown  strings.Builder
}

// inTerminal starts slash with args as a child in dir, at a terminal that
// answers the queries it is asked.
func inTerminal(t *testing.T, dir string, args ...string) *terminalSession {
	t.Helper()
	master, slave := terminalPair(t)
	command := exec.Command(os.Args[0], childFlags()...)
	command.Dir = dir
	command.Env = append(os.Environ(), helperVariable+"="+strings.Join(args,
		" "), "SLAYER_CONFIG="+dir+"/no-settings-file",
		checkoutEnvironment+"=")
	command.Stdin, command.Stdout, command.Stderr = slave, slave, slave
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	session := &terminalSession{master: master, ended: make(chan error, 1)}
	go func() { session.ended <- command.Wait() }()
	go session.pump()
	t.Cleanup(func() { _ = command.Process.Kill() })
	return session
}

// childFlags are the flags the child is run with: the test that is slash,
// and where to put the coverage it gathers, when this run gathers any.
func childFlags() []string {
	flags := []string{"-test.run=^TestHelperProcess$"}
	if given := flag.Lookup("test.gocoverdir"); given != nil &&
		given.Value.String() != "" {
		flags = append(flags, "-test.gocoverdir="+given.Value.String())
	}
	return flags
}

// pump keeps what the terminal shows, and answers each query it makes,
// until the terminal is closed.
func (session *terminalSession) pump() {
	buffer := make([]byte, readBufferSize)
	backgrounds, cursors := 0, 0
	for {
		count, err := session.master.Read(buffer)
		session.mutex.Lock()
		session.shown.Write(buffer[:count])
		all := session.shown.String()
		session.mutex.Unlock()
		for ; backgrounds < strings.Count(all, askBackground); backgrounds++ {
			_, _ = io.WriteString(session.master, answerWhite)
		}
		for ; cursors < strings.Count(all, askCursor); cursors++ {
			_, _ = io.WriteString(session.master, answerTopLeft)
		}
		if err != nil {
			return
		}
	}
}

// text is all the terminal has shown.
func (session *terminalSession) text() string {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	return session.shown.String()
}

// readUntil waits until the terminal has shown the text, and gives all it
// has shown.
func (session *terminalSession) readUntil(t *testing.T, until string) string {
	t.Helper()
	deadline := time.Now().Add(childPatience)
	for time.Now().Before(deadline) {
		if all := session.text(); strings.Contains(all, until) {
			return all
		}
		time.Sleep(pollEvery)
	}
	t.Fatalf("the terminal did not show %q; it showed %q", until,
		session.text())
	return ""
}

// typeKeys types keys at the terminal.
func (session *terminalSession) typeKeys(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(session.master, keys); err != nil {
		t.Fatal(err)
	}
}

// finish types the last of it and waits for the child to end well.
func (session *terminalSession) finish(t *testing.T, keys string) {
	t.Helper()
	session.typeKeys(t, keys)
	select {
	case err := <-session.ended:
		if err != nil {
			t.Fatalf("the child ended badly: %v; it showed %q", err,
				session.text())
		}
	case <-time.After(childPatience):
		t.Fatalf("the child did not end; it showed %q", session.text())
	}
}

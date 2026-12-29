package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// codeQuiet is how long before the tick that a progress last saw output,
// when a test wants the display to draw.
const codeQuiet = time.Second

// TestProgressTicksDrawSpinnerFramesAfterAQuietSpell
//
//	tests: codeProgress.tick
//	behaviour: after a quiet spell each tick clears the line and draws the next spinner frame
//	added: 2026-12-11
func TestProgressTicksDrawSpinnerFramesAfterAQuietSpell(t *testing.T) {
	var out bytes.Buffer
	now := time.Now()
	progress := &codeProgress{out: &out, label: "Reading alpha", quietSince: now.Add(-codeQuiet)}
	progress.tick(now)
	progress.tick(now)
	want := "\r\x1b[2K| Reading alpha\r\x1b[2K/ Reading alpha"
	if out.String() != want || !progress.visible {
		t.Fatalf("drew %q, visible %v", out.String(), progress.visible)
	}
}

// TestProgressTicksDrawNothingWhileOutputFlows
//
//	tests: codeProgress.tick
//	behaviour: recent output or a half written line keeps the display from drawing
//	added: 2026-12-11
//	anti-test of: TestProgressTicksDrawSpinnerFramesAfterAQuietSpell
func TestProgressTicksDrawNothingWhileOutputFlows(t *testing.T) {
	var out bytes.Buffer
	now := time.Now()
	progress := &codeProgress{out: &out, label: "Reading alpha", quietSince: now}
	progress.tick(now)
	progress.quietSince, progress.partial = now.Add(-codeQuiet), true
	progress.tick(now)
	if out.Len() != 0 || progress.visible {
		t.Fatalf("drew %q", out.String())
	}
}

// TestProgressStreamClearsTheDisplayBeforeForwarding
//
//	tests: codeStream.Write, codeProgress.writer, codeProgress.clear
//	behaviour: output wipes a visible status first and a line without its end holds the display
//	added: 2026-12-11
func TestProgressStreamClearsTheDisplayBeforeForwarding(t *testing.T) {
	var status, forwarded bytes.Buffer
	before := time.Now().Add(-codeQuiet)
	progress := &codeProgress{out: &status, visible: true, quietSince: before}
	n, err := progress.writer(&forwarded).Write([]byte("half a line"))
	if n != len("half a line") || err != nil || forwarded.String() != "half a line" {
		t.Fatalf("forwarded %q, %d, %v", forwarded.String(), n, err)
	}
	if status.String() != "\r\x1b[2K" || progress.visible || !progress.partial ||
		!progress.quietSince.After(before) {
		t.Fatalf("status %q, visible %v, partial %v", status.String(), progress.visible, progress.partial)
	}
}

// TestProgressStreamForwardsQuietlyWhenNothingIsShown
//
//	tests: codeStream.Write
//	behaviour: with no status shown nothing is cleared, a full line releases it, a failed write keeps it
//	added: 2026-12-11
//	anti-test of: TestProgressStreamClearsTheDisplayBeforeForwarding
func TestProgressStreamForwardsQuietlyWhenNothingIsShown(t *testing.T) {
	var status, forwarded bytes.Buffer
	progress := &codeProgress{out: &status, partial: true}
	if _, err := progress.writer(&forwarded).Write([]byte("whole line\n")); err != nil {
		t.Fatal(err)
	}
	if status.Len() != 0 || progress.partial {
		t.Fatalf("status %q, partial %v", status.String(), progress.partial)
	}
	progress.partial = true
	reader, closed := io.Pipe()
	reader.Close()
	if n, err := progress.writer(closed).Write([]byte("lost")); n != 0 || err == nil {
		t.Fatalf("a closed pipe took %d, %v", n, err)
	}
	if !progress.partial {
		t.Fatal("a write that took nothing changed the line state")
	}
}

// TestProgressAtATerminalAnimatesAndClearsOnClose
//
//	tests: startCodeProgress, codeProgress.animate, codeProgress.close
//	behaviour: at a terminal the status is drawn while waiting and wiped when the work ends
//	added: 2026-12-11
func TestProgressAtATerminalAnimatesAndClearsOnClose(t *testing.T) {
	t.Setenv("TERM", "xterm")
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { master.Close(); slave.Close() })
	started := startCodeProgress(slave, "Reading beta")
	if started == nil {
		t.Fatal("no progress at a terminal")
	}
	started.close()
	// The clock is the test's own: a tick sent here is taken before
	// close returns, so no wait is needed for the display to step.
	ticks := make(chan time.Time)
	progress := beginCodeProgress(slave, "Reading alpha", ticks, func() {})
	ticks <- time.Now().Add(codeQuiet)
	progress.close()
	seen := make(chan string, 1)
	go func() {
		var text strings.Builder
		buffer := make([]byte, 256)
		for {
			n, err := master.Read(buffer)
			text.Write(buffer[:n])
			if err != nil || strings.HasSuffix(text.String(), "\r\x1b[2K") &&
				strings.Contains(text.String(), "Reading alpha") {
				seen <- text.String()
				return
			}
		}
	}()
	select {
	case got := <-seen:
		if !strings.Contains(got, "Reading alpha") || !strings.HasSuffix(got, "\r\x1b[2K") {
			t.Fatalf("the terminal saw %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal saw no status and no clear")
	}
}

// TestProgressWithoutATerminalIsNil
//
//	tests: startCodeProgress, codeProgress.close, codeProgress.writer
//	behaviour: a buffer or a dumb terminal gets no display, and a missing display is safe to use
//	added: 2026-12-11
//	anti-test of: TestProgressAtATerminalAnimatesAndClearsOnClose
func TestProgressWithoutATerminalIsNil(t *testing.T) {
	var out bytes.Buffer
	if progress := startCodeProgress(&out, "Reading alpha"); progress != nil {
		t.Fatal("a buffer got a display")
	}
	t.Setenv("TERM", "dumb")
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { master.Close(); slave.Close() })
	progress := startCodeProgress(slave, "Reading alpha")
	if progress != nil {
		t.Fatal("a dumb terminal got a display")
	}
	progress.close()
	if got := progress.writer(&out); got != io.Writer(&out) {
		t.Fatalf("a missing display wrapped the writer in %T", got)
	}
}

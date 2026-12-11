package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// codeProgress displays one cancellable status at a terminal. Both child
// streams use its writer so a line of output clears the status first.
type codeProgress struct {
	out         io.Writer
	label       string
	mu          sync.Mutex
	quietSince  time.Time
	partial     bool
	visible     bool
	frame       int
	stop, ended chan struct{}
}

// startCodeProgress starts a status display for an interactive terminal.
func startCodeProgress(out io.Writer, label string) *codeProgress {
	if !atTerminal(out) || os.Getenv("TERM") == "dumb" {
		return nil
	}
	progress := &codeProgress{out: out, label: label, quietSince: time.Now(),
		stop: make(chan struct{}), ended: make(chan struct{})}
	go progress.animate()
	return progress
}

// animate advances the display until the operation ends.
func (progress *codeProgress) animate() {
	ticker := time.NewTicker(110 * time.Millisecond)
	defer ticker.Stop()
	defer close(progress.ended)
	for {
		select {
		case <-progress.stop:
			return
		case now := <-ticker.C:
			progress.tick(now)
		}
	}
}

// tick draws the next frame after a pause in command output.
func (progress *codeProgress) tick(now time.Time) {
	progress.mu.Lock()
	defer progress.mu.Unlock()
	if progress.partial || now.Sub(progress.quietSince) < 350*time.Millisecond {
		return
	}
	const frames = "|/-\\"
	fmt.Fprintf(progress.out, "\r\x1b[2K%c %s", frames[progress.frame%len(frames)], progress.label)
	progress.visible = true
	progress.frame++
}

// close stops the animation and clears its terminal line.
func (progress *codeProgress) close() {
	if progress == nil {
		return
	}
	close(progress.stop)
	<-progress.ended
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.clear()
}

// clear removes the display while the caller holds the progress lock.
func (progress *codeProgress) clear() {
	if progress.visible {
		fmt.Fprint(progress.out, "\r\x1b[2K")
		progress.visible = false
	}
}

// writer lets command output share the status display's lock.
func (progress *codeProgress) writer(out io.Writer) io.Writer {
	if progress == nil {
		return out
	}
	return codeStream{progress: progress, out: out}
}

type codeStream struct {
	progress *codeProgress
	out      io.Writer
}

// Write clears the display before forwarding command output.
func (stream codeStream) Write(raw []byte) (int, error) {
	progress := stream.progress
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.clear()
	n, err := stream.out.Write(raw)
	if n > 0 {
		progress.partial = raw[n-1] != '\n'
		progress.quietSince = time.Now()
	}
	return n, err
}

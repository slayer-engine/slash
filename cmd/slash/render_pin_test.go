package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestQueuedRendererPinSurvivesInPlaceRebuildAndReusesSameBytes
//
//	tests: pinQueuedRenderer
//	behaviour: a pinned renderer survives an in-place rebuild, and the same bytes reuse one pin
//	added: 2026-12-09
func TestQueuedRendererPinSurvivesInPlaceRebuildAndReusesSameBytes(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	lockQueueWorker(t, queue)
	checkout := smallCheckout(t)
	live := filepath.Join(checkout, "bin", "slayer")
	put(t, checkout, "bin/slayer", "#!/bin/sh\nprintf 'original\\n'\n")
	if err := os.Chmod(live, 0o700); err != nil {
		t.Fatal(err)
	}
	submit := func() queueRequest {
		t.Helper()
		folder := t.TempDir()
		record, err := queue.submit(t.Context(), checkout, renderSource{}, renderPlan{source: []byte("scene: {}\n")}, folder)
		if err != nil || record.State != "queued" {
			t.Fatalf("waiting job missing: %+v, %v", record, err)
		}
		return readCPUWorkerRequest(t, filepath.Join(folder, "request.json"))
	}
	original := submit()
	same := submit()
	if original.Command != same.Command || original.Command == live || filepath.Base(original.Command) != "slayer" {
		t.Fatalf("same renderer was not reused: %q and %q", original.Command, same.Command)
	}
	before, err := os.Stat(live)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := os.Stat(original.Command)
	if err != nil || os.SameFile(before, pin) || pin.Mode().Perm()&0o222 != 0 {
		t.Fatalf("pin is not a separate read-only executable: %v, %v", pin, err)
	}
	if err := os.WriteFile(live, []byte("#!/bin/sh\nprintf 'rebuilt\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	rebuilt := submit()
	if rebuilt.Command == original.Command {
		t.Fatal("new renderer bytes reused the original pin")
	}
	for _, probe := range []struct{ command, want string }{
		{original.Command, "original"}, {rebuilt.Command, "rebuilt"},
	} {
		got, err := exec.CommandContext(t.Context(), probe.command).Output()
		if err != nil || strings.TrimSpace(string(got)) != probe.want {
			t.Fatalf("queued renderer = %q, %v, want %q", got, err, probe.want)
		}
	}
}

// TestRendererPinsOfDifferentBytesAreSeparatePinnedFiles
//
//	tests: pinQueuedRenderer
//	behaviour: two renderers with different bytes get two different pinned commands, each with its bytes
//	added: 2026-12-11
//	anti-test of: TestConcurrentRendererPinsReuseOnePublishedFile
func TestRendererPinsOfDifferentBytesAreSeparatePinnedFiles(t *testing.T) {
	// A pin that kept one file for every renderer passes the positive,
	// whose renderers are the same bytes, and fails here.
	root := t.TempDir()
	var pinned []string
	for folder, body := range map[string]string{"one": "#!/bin/sh\nexit 0\n",
		"two": "#!/bin/sh\nexit 1\n"} {
		put(t, root, filepath.Join(folder, "slayer"), body)
		source := filepath.Join(root, folder, "slayer")
		if err := os.Chmod(source, 0o700); err != nil {
			t.Fatal(err)
		}
		path, err := pinQueuedRenderer(root, source)
		if err != nil {
			t.Fatal(err)
		}
		pinned = append(pinned, path)
	}
	if pinned[0] == pinned[1] {
		t.Fatalf("both renderers were pinned to %q", pinned[0])
	}
}

// TestConcurrentRendererPinsReuseOnePublishedFile
//
//	tests: pinQueuedRenderer, publishRendererPin
//	behaviour: concurrent pins of one renderer end with a single published file
//	added: 2026-12-09
func TestConcurrentRendererPinsReuseOnePublishedFile(t *testing.T) {
	root := t.TempDir()
	put(t, root, "slayer", "#!/bin/sh\nexit 0\n")
	source := filepath.Join(root, "slayer")
	if err := os.Chmod(source, 0o700); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	names := make(chan string, 6)
	for range cap(names) {
		group.Go(func() {
			path, err := pinQueuedRenderer(root, source)
			if err != nil {
				t.Error(err)
			}
			names <- path
		})
	}
	group.Wait()
	close(names)
	first := <-names
	for path := range names {
		if path != first {
			t.Fatalf("concurrent snapshots returned different commands: %q and %q", first, path)
		}
	}
	children, err := os.ReadDir(filepath.Dir(first))
	if err != nil || len(children) != 1 || children[0].Name() != "slayer" {
		t.Fatalf("pin directory still holds duplicate copies: %v, %v", children, err)
	}
}

// TestQueuedRendererPinRefusesChangedStoredBytes
//
//	tests: pinQueuedRenderer, checkRendererPin
//	behaviour: a pin whose stored bytes changed is refused and left as it was, where same bytes reuse it
//	added: 2026-12-09
//	anti-test of: TestQueuedRendererPinSurvivesInPlaceRebuildAndReusesSameBytes
func TestQueuedRendererPinRefusesChangedStoredBytes(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "slayer")
	if err := os.WriteFile(source, []byte("one"), 0o700); err != nil {
		t.Fatal(err)
	}
	pin, err := pinQueuedRenderer(root, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(pin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pin, []byte("two"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(pin, 0o500); err != nil {
		t.Fatal(err)
	}
	if _, err := pinQueuedRenderer(root, source); err == nil || !strings.Contains(err.Error(), "expected") {
		t.Fatalf("wrong bytes accepted: %v", err)
	}
	if got, err := os.ReadFile(pin); err != nil || string(got) != "two" {
		t.Fatalf("submitted executable was silently replaced: %q, %v", got, err)
	}
}

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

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

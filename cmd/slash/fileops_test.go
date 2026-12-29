package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// errDisk is the failure the mocked disk gives where a test makes one.
var errDisk = errors.New("the disk failed")

// withFiles makes slash work on made for the length of the test.
func withFiles(t *testing.T, made fileSystem) {
	t.Helper()
	before := files
	files = made
	t.Cleanup(func() { files = before })
}

// infoOf is what the real disk says of a file of the given size and mode.
func infoOf(t *testing.T, size int, mode fs.FileMode) fs.FileInfo {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, make([]byte, size), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// pinDisk is a mocked disk for pinQueuedRenderer that fails at the named
// step and works until it. The renderer holds the bytes "renderer".
func pinDisk(t *testing.T, step string) fileSystem {
	t.Helper()
	ctrl := gomock.NewController(t)
	disk := NewMockfileSystem(ctrl)
	live := NewMockopenedFile(ctrl)
	root := NewMockopenedRoot(ctrl)
	pins := NewMockopenedRoot(ctrl)
	pin := NewMockopenedFile(ctrl)
	stored := NewMockopenedFile(ctrl)
	runnable := infoOf(t, 8, 0o755)
	protectedDir, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	readOnly := infoOf(t, 8, 0o500)
	reader := bytes.NewReader([]byte("renderer"))

	disk.EXPECT().Open(gomock.Any()).Return(live, nil)
	live.EXPECT().Close().Return(nil).AnyTimes()
	if step == "first stat" {
		live.EXPECT().Stat().Return(nil, errDisk)
		return disk
	}
	live.EXPECT().Stat().Return(runnable, nil)
	if step == "copy" {
		live.EXPECT().Read(gomock.Any()).Return(0, errDisk)
		return disk
	}
	live.EXPECT().Read(gomock.Any()).DoAndReturn(reader.Read).AnyTimes()
	switch step {
	case "second stat":
		live.EXPECT().Stat().Return(nil, errDisk)
		return disk
	case "changed":
		live.EXPECT().Stat().Return(infoOf(t, 9, 0o755), nil)
		return disk
	}
	live.EXPECT().Stat().Return(runnable, nil)
	disk.EXPECT().OpenRoot(gomock.Any()).Return(root, nil)
	root.EXPECT().Close().Return(nil).AnyTimes()
	root.EXPECT().Mkdir(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	if step == "directory" {
		root.EXPECT().Lstat(gomock.Any()).Return(nil, errDisk)
		return disk
	}
	root.EXPECT().Lstat(gomock.Any()).Return(protectedDir, nil).AnyTimes()
	if step == "open pins" {
		root.EXPECT().OpenRoot(gomock.Any()).Return(nil, errDisk)
		return disk
	}
	root.EXPECT().OpenRoot(gomock.Any()).Return(pins, nil)
	pins.EXPECT().Close().Return(nil).AnyTimes()
	pins.EXPECT().Name().Return("pins").AnyTimes()
	if step == "read pin" {
		pins.EXPECT().Lstat(gomock.Any()).Return(readOnly, nil)
		pins.EXPECT().Open(gomock.Any()).Return(stored, nil)
		stored.EXPECT().Read(gomock.Any()).Return(0, errDisk)
		stored.EXPECT().Close().Return(nil).AnyTimes()
		return disk
	}
	pins.EXPECT().Lstat(gomock.Any()).Return(nil, os.ErrNotExist)
	live.EXPECT().Seek(gomock.Any(), gomock.Any()).DoAndReturn(
		func(offset int64, whence int) (int64, error) {
			if step == "seek" {
				return 0, errDisk
			}
			return reader.Seek(offset, whence)
		})
	if step == "seek" {
		return disk
	}
	pins.EXPECT().OpenFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(pin, nil)
	pins.EXPECT().Remove(gomock.Any()).Return(nil)
	pin.EXPECT().Write(gomock.Any()).DoAndReturn(
		func(raw []byte) (int, error) { return len(raw), nil }).AnyTimes()
	fail := func(name string) error {
		if step == name {
			return errDisk
		}
		return nil
	}
	pin.EXPECT().Chmod(gomock.Any()).Return(fail("chmod"))
	pin.EXPECT().Sync().Return(fail("sync")).AnyTimes()
	pin.EXPECT().Close().Return(fail("close")).AnyTimes()
	pins.EXPECT().Link(gomock.Any(), gomock.Any()).Return(fail("link")).AnyTimes()
	return disk
}

// TestPinRefusesEachFileFault
//
//	tests: pinQueuedRenderer, ensureRendererPinDirectory, checkRendererPin, publishRendererPin
//	behaviour: a renderer pin is refused, with the disk's own error, at each file call that fails
//	added: 2026-12-11
func TestPinRefusesEachFileFault(t *testing.T) {
	for _, step := range []string{"first stat", "copy", "second stat",
		"directory", "open pins", "read pin", "seek", "chmod", "sync",
		"close", "link"} {
		t.Run(step, func(t *testing.T) {
			withFiles(t, pinDisk(t, step))
			_, err := pinQueuedRenderer(t.TempDir(), "renderer")
			if !errors.Is(err, errDisk) {
				t.Errorf("pinQueuedRenderer gave %v, want the disk's error", err)
			}
		})
	}
	t.Run("changed", func(t *testing.T) {
		withFiles(t, pinDisk(t, "changed"))
		_, err := pinQueuedRenderer(t.TempDir(), "renderer")
		if err == nil || !strings.Contains(err.Error(), "changed while reading") {
			t.Errorf("pinQueuedRenderer gave %v", err)
		}
	})
}

// TestPinPublishesOnAHealthyDisk
//
//	tests: pinQueuedRenderer
//	behaviour: on a disk that does not fail the renderer is pinned, with its own bytes, under the queue
//	added: 2026-12-11
//	anti-test of: TestPinRefusesEachFileFault
func TestPinPublishesOnAHealthyDisk(t *testing.T) {
	// A pin that refused every renderer passes the positive, which only
	// reads refusals, and fails here.
	source := filepath.Join(t.TempDir(), "renderer")
	if err := os.WriteFile(source, []byte("renderer"), 0o755); err != nil {
		t.Fatal(err)
	}
	queue := t.TempDir()
	path, err := pinQueuedRenderer(queue, source)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "renderer" {
		t.Errorf("the pin holds %q, %v", raw, err)
	}
}

// TestStatusFileRefusesAFileThatFailsOrGrows
//
//	tests: readStatusFile
//	behaviour: a status file whose stat fails, or that grows past the limit while read, is refused
//	added: 2026-12-11
func TestStatusFileRefusesAFileThatFailsOrGrows(t *testing.T) {
	const limit = 10
	t.Run("stat fails", func(t *testing.T) {
		disk := NewMockfileSystem(gomock.NewController(t))
		file := NewMockopenedFile(gomock.NewController(t))
		disk.EXPECT().OpenFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(file, nil)
		file.EXPECT().Stat().Return(nil, errDisk)
		file.EXPECT().Close().Return(nil)
		withFiles(t, disk)
		if _, err := readStatusFile("status", limit); !errors.Is(err, errDisk) {
			t.Errorf("readStatusFile gave %v", err)
		}
	})
	t.Run("grows", func(t *testing.T) {
		disk := NewMockfileSystem(gomock.NewController(t))
		file := NewMockopenedFile(gomock.NewController(t))
		disk.EXPECT().OpenFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(file, nil)
		file.EXPECT().Stat().Return(infoOf(t, 1, 0o600), nil)
		file.EXPECT().Read(gomock.Any()).DoAndReturn(
			bytes.NewReader(make([]byte, 100)).Read).AnyTimes()
		file.EXPECT().Close().Return(nil)
		withFiles(t, disk)
		if _, err := readStatusFile("status", limit); err == nil ||
			!strings.Contains(err.Error(), "grew") {
			t.Errorf("readStatusFile gave %v", err)
		}
	})
}

// TestStatusFileReadsASmallFile
//
//	tests: readStatusFile
//	behaviour: a small regular status file is read whole
//	added: 2026-12-11
//	anti-test of: TestStatusFileRefusesAFileThatFailsOrGrows
func TestStatusFileReadsASmallFile(t *testing.T) {
	// A reader that refused every file passes the positive and fails here.
	path := filepath.Join(t.TempDir(), "status")
	if err := os.WriteFile(path, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw, err := readStatusFile(path, 10); err != nil || string(raw) != "small" {
		t.Errorf("readStatusFile gave %q, %v", raw, err)
	}
}

// TestSketchSourceSaysAFailedRead
//
//	tests: readSketchFile
//	behaviour: a source set that cannot be read to the end is refused, saying it cannot be read
//	added: 2026-12-11
func TestSketchSourceSaysAFailedRead(t *testing.T) {
	disk := NewMockfileSystem(gomock.NewController(t))
	file := NewMockopenedFile(gomock.NewController(t))
	disk.EXPECT().Stat(gomock.Any()).Return(infoOf(t, 1, 0o600), nil)
	disk.EXPECT().Open(gomock.Any()).Return(file, nil)
	file.EXPECT().Read(gomock.Any()).Return(0, errDisk)
	file.EXPECT().Close().Return(nil)
	withFiles(t, disk)
	if _, err := readSketchFile("source.yaml", 100); !errors.Is(err, errDisk) ||
		!strings.Contains(err.Error(), "cannot read source set") {
		t.Errorf("readSketchFile gave %v", err)
	}
}

// TestSketchSourceReadsAWholeFile
//
//	tests: readSketchFile
//	behaviour: a regular source set within the limit is read whole
//	added: 2026-12-11
//	anti-test of: TestSketchSourceSaysAFailedRead
func TestSketchSourceReadsAWholeFile(t *testing.T) {
	// A reader that refused every file passes the positive and fails here.
	path := filepath.Join(t.TempDir(), "source.yaml")
	if err := os.WriteFile(path, []byte("scene: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw, err := readSketchFile(path, 100); err != nil || string(raw) != "scene: {}\n" {
		t.Errorf("readSketchFile gave %q, %v", raw, err)
	}
}

// TestWorkflowRefusesAnUnreadableDirectoryOrBinary
//
//	tests: workflow.located, checkoutSlayer
//	behaviour: no working directory, and a renderer that cannot be statted, are each refused with the disk's error
//	added: 2026-12-11
func TestWorkflowRefusesAnUnreadableDirectoryOrBinary(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		disk := NewMockfileSystem(gomock.NewController(t))
		disk.EXPECT().Getwd().Return("", errDisk)
		withFiles(t, disk)
		if _, err := (workflow{}).located(); !errors.Is(err, errDisk) {
			t.Errorf("located gave %v", err)
		}
	})
	t.Run("binary", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "bin/slayer", "#!/bin/sh\n")
		disk := NewMockfileSystem(gomock.NewController(t))
		disk.EXPECT().Stat(gomock.Any()).Return(nil, errDisk)
		withFiles(t, disk)
		if _, err := checkoutSlayer(root); !errors.Is(err, errDisk) {
			t.Errorf("checkoutSlayer gave %v", err)
		}
	})
}

// TestWorkflowReadsAHealthyBinary
//
//	tests: checkoutSlayer
//	behaviour: an executable bin/slayer in the checkout is the renderer
//	added: 2026-12-11
//	anti-test of: TestWorkflowRefusesAnUnreadableDirectoryOrBinary
func TestWorkflowReadsAHealthyBinary(t *testing.T) {
	// A checkoutSlayer that refused every binary passes the positive and
	// fails here.
	root := t.TempDir()
	executable(t, filepath.Join(root, "bin"), "slayer", "#!/bin/sh\n")
	if got, err := checkoutSlayer(root); err != nil || !strings.HasSuffix(got, "slayer") {
		t.Errorf("checkoutSlayer gave %q, %v", got, err)
	}
}

// TestStageCoverageRefusesAFailedWriteOrClose
//
//	tests: stageCoverage
//	behaviour: a coverage file whose write fails, and one whose close fails, are each refused and named
//	added: 2026-12-11
func TestStageCoverageRefusesAFailedWriteOrClose(t *testing.T) {
	for _, step := range []string{"write", "close"} {
		t.Run(step, func(t *testing.T) {
			disk := NewMockfileSystem(gomock.NewController(t))
			file := NewMockopenedFile(gomock.NewController(t))
			disk.EXPECT().CreateTemp(gomock.Any(), gomock.Any()).Return(file, nil)
			file.EXPECT().Name().Return("staged").AnyTimes()
			if step == "write" {
				file.EXPECT().Write(gomock.Any()).Return(0, errDisk)
				file.EXPECT().Close().Return(nil)
			} else {
				file.EXPECT().Write(gomock.Any()).Return(1, nil)
				file.EXPECT().Close().Return(errDisk)
			}
			withFiles(t, disk)
			name, err := stageCoverage([]byte("x"), t.TempDir())
			if !errors.Is(err, errDisk) || name != "staged" {
				t.Errorf("stageCoverage gave %q, %v", name, err)
			}
		})
	}
}

// TestStageCoverageWritesTheFile
//
//	tests: stageCoverage
//	behaviour: a coverage profile is written whole to a new file in the folder
//	added: 2026-12-11
//	anti-test of: TestStageCoverageRefusesAFailedWriteOrClose
func TestStageCoverageWritesTheFile(t *testing.T) {
	// A stage that failed every write passes the positive and fails here.
	name, err := stageCoverage([]byte("mode: set\n"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(name); err != nil || string(raw) != "mode: set\n" {
		t.Errorf("the staged file holds %q, %v", raw, err)
	}
}

// TestLaunchRefusesALockTheSystemWillNotGive
//
//	tests: renderQueue.launch
//	behaviour: a lock the system refuses for a reason other than another holder is an error
//	added: 2026-12-11
func TestLaunchRefusesALockTheSystemWillNotGive(t *testing.T) {
	disk := NewMockfileSystem(gomock.NewController(t))
	disk.EXPECT().Flock(gomock.Any(), gomock.Any()).Return(errDisk)
	withFiles(t, disk)
	log, done, err := (renderQueue{root: t.TempDir()}).launch(1)
	if !errors.Is(err, errDisk) || log != nil || done != nil {
		t.Errorf("launch gave %v, %v, %v", log, done, err)
	}
}

// TestLaunchGivesWayWhenAnotherLauncherHoldsTheLog
//
//	tests: renderQueue.launch
//	behaviour: a worker log another launcher has locked is no error and starts nothing
//	added: 2026-12-11
//	anti-test of: TestLaunchRefusesALockTheSystemWillNotGive
func TestLaunchGivesWayWhenAnotherLauncherHoldsTheLog(t *testing.T) {
	// A launch that called every refused lock an error passes the
	// positive and fails here.
	queue := renderQueue{root: t.TempDir()}
	holder, err := os.OpenFile(queue.workerLog(), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { holder.Close() })
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if log, done, err := queue.launch(1); err != nil || log != nil || done != nil {
		t.Errorf("launch gave %v, %v, %v", log, done, err)
	}
}

// TestLaunchStopsWhenAWorkerHoldsTheLock
//
//	tests: renderQueue.launch
//	behaviour: a worker already holding the dispatcher lock means no new worker and no error
//	added: 2026-12-11
func TestLaunchStopsWhenAWorkerHoldsTheLock(t *testing.T) {
	queue := renderQueue{root: t.TempDir()}
	lockQueueWorker(t, queue)
	if log, done, err := queue.launch(1); err != nil || log != nil || done != nil {
		t.Errorf("launch gave %v, %v, %v", log, done, err)
	}
}

// TestLaunchRefusesADispatcherLockItCannotRead
//
//	tests: renderQueue.launch
//	behaviour: a dispatcher lock that cannot be opened is an error, not a free queue
//	added: 2026-12-11
//	anti-test of: TestLaunchStopsWhenAWorkerHoldsTheLock
func TestLaunchRefusesADispatcherLockItCannotRead(t *testing.T) {
	// A launch that read an unreadable lock as a free queue passes the
	// positive and fails here.
	queue := renderQueue{root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(queue.root, "worker.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if log, _, err := queue.launch(1); err == nil || log != nil {
		t.Errorf("launch gave %v, %v", log, err)
	}
}

// TestActivateAcceptsAHeldWorkerWhenTheWindowEnds
//
//	tests: renderQueue.activate
//	behaviour: a worker that holds the lock when the startup window ends is taken as serving the job
//	added: 2026-12-11
func TestActivateAcceptsAHeldWorkerWhenTheWindowEnds(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	queue.startupWindow, queue.pollEvery = 300*time.Millisecond, time.Hour
	lockQueueWorker(t, queue)
	if _, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false); err != nil {
		t.Errorf("activate gave %v", err)
	}
}

// TestActivateFailsWhenNoWorkerHoldsTheLockAtTheWindowsEnd
//
//	tests: renderQueue.activate
//	behaviour: with no worker holding the lock when the startup window ends the dispatch has failed
//	added: 2026-12-11
//	anti-test of: TestActivateAcceptsAHeldWorkerWhenTheWindowEnds
func TestActivateFailsWhenNoWorkerHoldsTheLockAtTheWindowsEnd(t *testing.T) {
	// An activate that took every window's end as success passes the
	// positive and fails here, where no worker ever held the lock.
	queue := dispatchFixture(t, queuedStatus)
	queue.startupWindow, queue.pollEvery = 300*time.Millisecond, time.Hour
	_, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, true)
	if err == nil {
		t.Error("activate gave no error with no worker")
	}
}

// TestAQueueWaitsOnTheDefaultClocksUnlessGivenOwn
//
//	tests: renderQueue.startupLimit, renderQueue.pollPeriod, renderQueue.statusPeriod
//	behaviour: a queue with no clocks of its own waits as long as the defaults say
//	added: 2026-12-11
func TestAQueueWaitsOnTheDefaultClocksUnlessGivenOwn(t *testing.T) {
	queue := renderQueue{}
	if queue.startupLimit() != dispatchStartup ||
		queue.pollPeriod() != dispatchPoll ||
		queue.statusPeriod() != statusInterval {
		t.Errorf("defaults were %v, %v, %v", queue.startupLimit(),
			queue.pollPeriod(), queue.statusPeriod())
	}
}

// TestAQueueWaitsOnItsOwnClocksWhenGiven
//
//	tests: renderQueue.startupLimit, renderQueue.pollPeriod, renderQueue.statusPeriod
//	behaviour: a queue given clocks waits as long as they say, not as long as the defaults
//	added: 2026-12-11
//	anti-test of: TestAQueueWaitsOnTheDefaultClocksUnlessGivenOwn
func TestAQueueWaitsOnItsOwnClocksWhenGiven(t *testing.T) {
	// A queue that ignored its fields passes the positive, whose queue
	// has none, and fails here.
	queue := renderQueue{startupWindow: time.Second, pollEvery: time.Minute,
		statusEvery: time.Hour}
	if queue.startupLimit() != time.Second || queue.pollPeriod() != time.Minute ||
		queue.statusPeriod() != time.Hour {
		t.Errorf("clocks were %v, %v, %v", queue.startupLimit(),
			queue.pollPeriod(), queue.statusPeriod())
	}
}

// TestALookupWithNoPlaceHasNoManufactory
//
//	tests: manufactoryLookup.where, manufactoryLookup.tell
//	behaviour: a nil lookup, and one with no tools, say they look nowhere and tell the person nothing
//	added: 2026-12-11
func TestALookupWithNoPlaceHasNoManufactory(t *testing.T) {
	var out bytes.Buffer
	for _, lookup := range []*manufactoryLookup{nil,
		newManufactoryLookup("", nil)} {
		if dir, err := lookup.where(); dir != "" || !errors.Is(err, errNoLookup) {
			t.Errorf("where gave %q, %v", dir, err)
		}
		lookup.tell(&out)
	}
	if out.Len() != 0 {
		t.Errorf("a lookup with no place said %q", out.String())
	}
}

// TestALookupThatFailsTellsOnce
//
//	tests: manufactoryLookup.tell
//	behaviour: a lookup whose go command fails tells the person why the first time and no other
//	added: 2026-12-11
//	anti-test of: TestALookupWithNoPlaceHasNoManufactory
func TestALookupThatFailsTellsOnce(t *testing.T) {
	// A tell that never spoke passes the positive and fails here; one
	// that spoke every time fails on the count.
	var out bytes.Buffer
	lookup := failingLookup(t, "/checkout")
	lookup.tell(&out)
	lookup.tell(&out)
	if strings.Count(out.String(), "slash: the manufactory is not found from "+
		"/checkout: not a known dependency\n") != 1 || strings.Count(out.String(), "\n") != 1 {
		t.Errorf("the lookup told %q", out.String())
	}
}

// failingListener is a mocked listener whose accept fails.
func failingListener(t *testing.T) net.Listener {
	t.Helper()
	listener := NewMockListener(gomock.NewController(t))
	listener.EXPECT().Addr().Return(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1),
		Port: 1}).AnyTimes()
	listener.EXPECT().Accept().Return(nil, errDisk).AnyTimes()
	listener.EXPECT().Close().Return(nil).AnyTimes()
	return listener
}

// TestServeTaxaMCPReportsAListenerThatFails
//
//	tests: serveTaxaMCP, startSlashMCP
//	behaviour: a listener whose accept fails ends the server with that error
//	added: 2026-12-11
func TestServeTaxaMCPReportsAListenerThatFails(t *testing.T) {
	before := listenMCP
	listenMCP = func(context_ context.Context, address string) (net.Listener, error) {
		return failingListener(t), nil
	}
	t.Cleanup(func() { listenMCP = before })
	var out bytes.Buffer
	err := serveTaxaMCP(t.Context(), &out, newTaxaMCP(), "127.0.0.1:0")
	if !errors.Is(err, errDisk) {
		t.Errorf("serveTaxaMCP gave %v", err)
	}
}

// TestServeTaxaMCPStopsWhenCancelled
//
//	tests: serveTaxaMCP
//	behaviour: a server on a healthy listener runs until its context is cancelled, then ends without error
//	added: 2026-12-11
//	anti-test of: TestServeTaxaMCPReportsAListenerThatFails
func TestServeTaxaMCPStopsWhenCancelled(t *testing.T) {
	// A server that ended with an error every time passes the positive
	// and fails here.
	ctx, stop := context.WithCancel(t.Context())
	out := &taxaReceipt{}
	done := make(chan error, 1)
	go func() { done <- serveTaxaMCP(ctx, out, newTaxaMCP(), "127.0.0.1:0") }()
	for !strings.Contains(out.String(), "listening at") {
		time.Sleep(time.Millisecond)
	}
	stop()
	if err := <-done; err != nil {
		t.Errorf("serveTaxaMCP gave %v", err)
	}
}

// TestSketchOfSaysTheMakersRefusal
//
//	tests: sketchOf, whatIf
//	behaviour: a kind the manufactory refuses to make, or whose things it refuses, is said as refused
//	added: 2026-12-11
func TestSketchOfSaysTheMakersRefusal(t *testing.T) {
	for _, step := range []string{"make", "things"} {
		t.Run(step, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			made := NewMockmaker(ctrl)
			if step == "make" {
				made.EXPECT().Make(gomock.Any(), gomock.Any()).Return(nil, errDisk)
			} else {
				grown := NewMockgoods(ctrl)
				grown.EXPECT().Things(gomock.Any()).Return(nil, errDisk)
				made.EXPECT().Make(gomock.Any(), gomock.Any()).Return(grown, nil)
			}
			before := kindMaker
			kindMaker = made
			t.Cleanup(func() { kindMaker = before })
			var out, errs bytes.Buffer
			here := interp.HandlerContext{Stdout: &out, Stderr: &errs}
			err := whatIf(here, set.ConstructorOf("orca"), "7", nil)
			if err == nil || !strings.Contains(errs.String(), "refused: "+
				errDisk.Error()) {
				t.Errorf("whatIf gave %v, errors %q", err, errs.String())
			}
		})
	}
}

// TestSketchOfListsWhatAKindMakes
//
//	tests: sketchOf, whatIf
//	behaviour: a kind the manufactory makes is sketched as parts after the header, with no refusal
//	added: 2026-12-11
//	anti-test of: TestSketchOfSaysTheMakersRefusal
func TestSketchOfListsWhatAKindMakes(t *testing.T) {
	// A sketch that refused every kind passes the positive and fails here.
	var out, errs bytes.Buffer
	here := interp.HandlerContext{Stdout: &out, Stderr: &errs}
	if err := whatIf(here, set.ConstructorOf("orca"), "7", nil); err != nil ||
		!strings.Contains(out.String(), sketchHeader) || errs.Len() != 0 {
		t.Errorf("whatIf gave %v, output %q, errors %q", err, out.String(), errs.String())
	}
}

// TestOsFilesRefuseWhatIsNotThere
//
//	tests: osFiles.Open, osFiles.OpenFile, osFiles.OpenRoot, osFiles.CreateTemp, osRoot.OpenRoot, osRoot.Open, osRoot.OpenFile
//	behaviour: each operating system file call gives its error, and no file, for a name that is not there
//	added: 2026-12-11
func TestOsFilesRefuseWhatIsNotThere(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	disk := osFiles{}
	if file, err := disk.Open(gone); err == nil || file != nil {
		t.Errorf("Open gave %v, %v", file, err)
	}
	if file, err := disk.OpenFile(gone, os.O_RDONLY, 0); err == nil || file != nil {
		t.Errorf("OpenFile gave %v, %v", file, err)
	}
	if root, err := disk.OpenRoot(gone); err == nil || root != nil {
		t.Errorf("OpenRoot gave %v, %v", root, err)
	}
	if file, err := disk.CreateTemp(gone, "x"); err == nil || file != nil {
		t.Errorf("CreateTemp gave %v, %v", file, err)
	}
	root, err := disk.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if inner, err := root.OpenRoot("gone"); err == nil || inner != nil {
		t.Errorf("OpenRoot of a name gave %v, %v", inner, err)
	}
	if file, err := root.Open("gone"); err == nil || file != nil {
		t.Errorf("Open of a name gave %v, %v", file, err)
	}
	if file, err := root.OpenFile("gone", os.O_RDONLY, 0); err == nil || file != nil {
		t.Errorf("OpenFile of a name gave %v, %v", file, err)
	}
}

// TestOsFilesOpenWhatIsThere
//
//	tests: osFiles.Open, osFiles.OpenFile, osFiles.OpenRoot, osFiles.CreateTemp, osRoot.OpenRoot, osRoot.Open, osRoot.OpenFile
//	behaviour: each operating system file call gives a file or folder for a name that is there
//	added: 2026-12-11
//	anti-test of: TestOsFilesRefuseWhatIsNotThere
func TestOsFilesOpenWhatIsThere(t *testing.T) {
	// A wrapper that returned an error for every name passes the positive
	// and fails here.
	folder := t.TempDir()
	put(t, folder, "inner/file", "x")
	disk := osFiles{}
	for _, open := range []func() (io.Closer, error){
		func() (io.Closer, error) { return disk.Open(filepath.Join(folder, "inner/file")) },
		func() (io.Closer, error) {
			return disk.OpenFile(filepath.Join(folder, "inner/file"), os.O_RDONLY, 0)
		},
		func() (io.Closer, error) { return disk.CreateTemp(folder, "x") },
	} {
		file, err := open()
		if err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
	root, err := disk.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inner, err := root.OpenRoot("inner")
	if err != nil {
		t.Fatal(err)
	}
	defer inner.Close()
	for _, open := range []func() (openedFile, error){
		func() (openedFile, error) { return inner.Open("file") },
		func() (openedFile, error) { return inner.OpenFile("file", os.O_RDONLY, 0) },
	} {
		file, err := open()
		if err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
	if _, err := disk.Stat(folder); err != nil {
		t.Error(err)
	}
	if _, err := disk.Getwd(); err != nil {
		t.Error(err)
	}
}

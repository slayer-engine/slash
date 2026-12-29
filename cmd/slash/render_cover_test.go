package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// renderScript is an Azazel client whose verbs are the shell cases given,
// with a queue folder of its own.
func renderScript(t *testing.T, cases string) renderQueue {
	t.Helper()
	root := t.TempDir()
	binary := filepath.Join(root, "azazel")
	program := "#!/bin/sh\ncase \"$1\" in\n" + cases + "\nesac\n"
	if err := os.WriteFile(binary, []byte(program), 0o700); err != nil {
		t.Fatal(err)
	}
	return renderQueue{root: root, binary: binary,
		startupWindow: time.Second, pollEvery: 5 * time.Millisecond,
		statusEvery: 5 * time.Millisecond}
}

// renderCheckout is a checkout with a renderer that Azazel could run.
func renderCheckout(t *testing.T) string {
	t.Helper()
	checkout := smallCheckout(t)
	put(t, checkout, "bin/slayer", "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(checkout, "bin", "slayer"), 0o700); err != nil {
		t.Fatal(err)
	}
	return checkout
}

// renderUnset removes a variable for the length of a test.
func renderUnset(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

// renderLockLinks makes the worker lock of the queue a link, which the
// dispatcher refuses to follow.
func renderLockLinks(t *testing.T, queue renderQueue) {
	t.Helper()
	if err := os.Symlink(queue.root, filepath.Join(queue.root, "worker.lock")); err != nil {
		t.Fatal(err)
	}
}

// TestAzazelWorkerActiveRefusesAnUnreadableLock
//
//	tests: renderQueue.workerActive, heldLock
//	behaviour: a lock that cannot be opened or probed is an error, never a quiet answer
//	added: 2026-12-11
//	anti-test of: TestAzazelWorkerActiveUsesTheLockAndIgnoresTheStaleFile
func TestAzazelWorkerActiveRefusesAnUnreadableLock(t *testing.T) {
	queue := renderQueue{root: t.TempDir()}
	renderLockLinks(t, queue)
	if held, err := queue.workerActive(); held || err == nil {
		t.Fatalf("a linked lock gave %t, %v", held, err)
	}
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	if held, err := heldLock(closed); held || err == nil {
		t.Fatalf("a closed lock gave %t, %v", held, err)
	}
}

// TestAzazelActivateStartsAWorkerWhenTheWakeNoticeNamesAnotherQueue
//
//	tests: renderQueue.wakeNotice, renderQueue.activate
//	behaviour: a wake notice about a different queue does not stop Slash starting its own worker
//	added: 2026-12-11
//	anti-test of: TestAzazelActivateObservesTheNativeWakeWithoutDuplicatingIt
func TestAzazelActivateStartsAWorkerWhenTheWakeNoticeNamesAnotherQueue(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	foreign := fmt.Sprintf("no worker held %s; started one, pid 9, writing to %s\n",
		t.TempDir(), queue.workerLog())
	elsewhere := fmt.Sprintf("no worker held %s; started one, pid 9, writing to %s\n",
		queue.root, filepath.Join(t.TempDir(), "worker.log"))
	if queue.wakeNotice(foreign) || queue.wakeNotice(elsewhere) {
		t.Fatal("a notice about another queue or log was believed")
	}
	_, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"},
		queue.wakeNotice(foreign))
	if err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatalf("the worker was not started: %v", err)
	}
	if _, err := os.Stat(queue.workerLog()); err != nil {
		t.Fatalf("no worker log: %v", err)
	}
}

// TestAzazelSubmitRefusesAnUnacknowledgedJob
//
//	tests: renderQueue.submit, renderQueue.callReport
//	behaviour: a submit with no readable acknowledgement is refused, with the client's failure
//	added: 2026-12-11
//	anti-test of: TestAzazelAcceptedJobSurvivesAQueueHoldOrWakeError
func TestAzazelSubmitRefusesAnUnacknowledgedJob(t *testing.T) {
	checkout := renderCheckout(t)
	for _, trial := range []struct{ name, submit, want string }{
		{"silent client", "echo not-json", "no acknowledgement"},
		{"failing client", "echo not-json; echo broke >&2; exit 1", "run Azazel submit"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			queue := renderScript(t, "submit) "+trial.submit+";;")
			receipt, err := queue.submit(t.Context(), checkout, renderSource{},
				renderPlan{source: []byte("scene: {}\n")}, t.TempDir())
			if receipt.Sequence != 0 || err == nil || !strings.Contains(err.Error(), trial.want) {
				t.Fatalf("receipt %+v, error %v", receipt, err)
			}
		})
	}
}

// TestAzazelActivateAcceptsAHeldDispatcherAfterTheStartupWindow
//
//	tests: renderQueue.activate
//	behaviour: a held dispatcher lock is enough once the startup window ends with the job queued
//	added: 2026-12-11
func TestAzazelActivateAcceptsAHeldDispatcherAfterTheStartupWindow(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	lockQueueWorker(t, queue)
	record, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err != nil || record.State != "queued" {
		t.Fatalf("held dispatcher gave %+v, %v", record, err)
	}
	assertNoWorkerLog(t, queue)
}

// startedMarker is the file the fixture worker leaves where it ran.
func startedMarker(queue renderQueue) string { return queue.binary + ".started" }

// startableQueue is a queue whose worker, once run, makes the job running.
func startableQueue(t *testing.T) renderQueue {
	t.Helper()
	return renderScript(t, "status) if [ -e \"$0.started\" ]; then "+
		"echo '{\"jobs\":[{\"sequence\":1,\"state\":\"running\"}]}'; else "+
		"echo '"+queuedStatus+"'; fi;;\nwork) : > \"$0.started\";;")
}

// TestAzazelActivateDispatchesALaunchNoOtherClientFences
//
//	tests: renderQueue.activate, renderQueue.launch
//	behaviour: with no startup fence held, a queued job gets a worker and is reported running
//	added: 2026-12-11
func TestAzazelActivateDispatchesALaunchNoOtherClientFences(t *testing.T) {
	queue := startableQueue(t)
	record, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err != nil || record.State != "running" {
		t.Fatalf("an unfenced launch gave %+v, %v", record, err)
	}
	if _, err := os.Stat(startedMarker(queue)); err != nil {
		t.Fatalf("the worker did not run: %v", err)
	}
}

// TestAzazelActivateReportsAFencedLaunchAsIdleDispatch
//
//	tests: renderQueue.activate, renderQueue.launch, renderQueue.dispatchFailure
//	behaviour: a startup fence held by another client leaves the job queued with an idle report
//	added: 2026-12-11
//	anti-test of: TestAzazelActivateDispatchesALaunchNoOtherClientFences
func TestAzazelActivateReportsAFencedLaunchAsIdleDispatch(t *testing.T) {
	// A launch that started the worker whether or not another client
	// held the startup fence passes the positive, whose fixture is the
	// same without the fence, and fails here.
	queue := startableQueue(t)
	fence, err := os.OpenFile(queue.workerLog(), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fence.Close() })
	if err := syscall.Flock(int(fence.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	_, err = queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "Dispatch is idle") ||
		!errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("fenced launch gave %v", err)
	}
	if _, err := os.Stat(startedMarker(queue)); !os.IsNotExist(err) {
		t.Fatalf("the worker ran under another client's fence: %v", err)
	}
}

// slowStatus is a status verb that answers once and then never does.
const slowStatus = "status) if [ -e \"$0.flag\" ]; then exec sleep 30; fi; : > \"$0.flag\"; " +
	"printf '%s\\n' '{\"jobs\":[{\"sequence\":1,\"state\":\"queued\"}]}';;\nwork) exit 7;;"

// TestAzazelActivateTrustsAHeldDispatcherWhenStatusStalls
//
//	tests: renderQueue.activate
//	behaviour: a status call that stalls past the window is forgiven while a dispatcher holds the lock
//	added: 2026-12-11
func TestAzazelActivateTrustsAHeldDispatcherWhenStatusStalls(t *testing.T) {
	queue := renderScript(t, slowStatus)
	lockQueueWorker(t, queue)
	record, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err != nil || record.Sequence != 1 {
		t.Fatalf("stalled status gave %+v, %v", record, err)
	}
}

// TestAzazelActivateReportsAStalledStatusWithNoDispatcher
//
//	tests: renderQueue.activate
//	behaviour: a status call that stalls with no dispatcher is reported as idle dispatch
//	added: 2026-12-11
//	anti-test of: TestAzazelActivateTrustsAHeldDispatcherWhenStatusStalls
func TestAzazelActivateReportsAStalledStatusWithNoDispatcher(t *testing.T) {
	queue := renderScript(t, slowStatus)
	_, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "Dispatch is idle") {
		t.Fatalf("stalled status gave %v", err)
	}
}

// TestAzazelActivateReportsFailuresItCannotRecoverFrom
//
//	tests: renderQueue.activate, renderQueue.launch, renderQueue.startWorker
//	behaviour: a failing status, lock, log or worker binary, or a caller who gives up, ends activation
//	added: 2026-12-11
func TestAzazelActivateReportsFailuresItCannotRecoverFrom(t *testing.T) {
	queued := renderReceipt{Sequence: 1, State: "queued"}
	t.Run("caller gives up", func(t *testing.T) {
		queue := dispatchFixture(t, queuedStatus)
		lockQueueWorker(t, queue)
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(350*time.Millisecond, cancel)
		if _, err := queue.activate(ctx, queued, false); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("status fails", func(t *testing.T) {
		queue := renderScript(t, "status) echo broken >&2; exit 1;;")
		if _, err := queue.activate(t.Context(), queued, false); err == nil ||
			!strings.Contains(err.Error(), "run Azazel status") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("lock is a link", func(t *testing.T) {
		queue := dispatchFixture(t, queuedStatus)
		renderLockLinks(t, queue)
		if _, err := queue.activate(t.Context(), queued, false); err == nil ||
			strings.Contains(err.Error(), "Dispatch is idle") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("log is a link", func(t *testing.T) {
		queue := dispatchFixture(t, queuedStatus)
		if err := os.Symlink(queue.root, queue.workerLog()); err != nil {
			t.Fatal(err)
		}
		if _, err := queue.activate(t.Context(), queued, false); err == nil ||
			!strings.Contains(err.Error(), "Dispatch is idle") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("worker will not start", func(t *testing.T) {
		queue := renderScript(t, "status) chmod 600 \"$0\"; printf '%s\\n' '"+queuedStatus+"';;")
		if _, err := queue.activate(t.Context(), queued, false); err == nil ||
			!strings.Contains(err.Error(), "Dispatch is idle") {
			t.Fatalf("got %v", err)
		}
	})
}

// TestAzazelActivateLeavesAJobThatIsNoLongerQueued
//
//	tests: renderQueue.activate
//	behaviour: a job past the queued state is returned as given, without asking the queue
//	added: 2026-12-11
//	anti-test of: TestAzazelActivateReportsFailuresItCannotRecoverFrom
func TestAzazelActivateLeavesAJobThatIsNoLongerQueued(t *testing.T) {
	// An activate that asked the queue before it looked at the state
	// passes the positive, whose queued job gets a failing status
	// refused, and fails here, where the same failing status is never
	// asked of a running job.
	queue := renderScript(t, "status) echo broken >&2; exit 1;;")
	given := renderReceipt{Sequence: 4, State: "running"}
	got, err := queue.activate(t.Context(), given, false)
	if err != nil || got.Sequence != 4 || got.State != "running" {
		t.Fatalf("activate gave %+v, %v", got, err)
	}
}

// TestAzazelDispatchProblemNamesAHoldOrAnIdleQueue
//
//	tests: renderQueue.dispatchProblem, pausedDispatch, renderQueue.dispatchFailure
//	behaviour: a paused queue, an idle queue and an unreadable lock each give a distinct error
//	added: 2026-12-11
func TestAzazelDispatchProblemNamesAHoldOrAnIdleQueue(t *testing.T) {
	queue := renderQueue{root: t.TempDir()}
	paused := renderReceipt{Sequence: 2, State: "queued", Pause: "memory"}
	if err := queue.dispatchProblem(paused); err == nil || !strings.Contains(err.Error(), "paused: memory") {
		t.Fatalf("paused gave %v", err)
	}
	queued := renderReceipt{Sequence: 2, State: "queued"}
	if err := queue.dispatchProblem(queued); err == nil || !strings.Contains(err.Error(), "Dispatch is idle") {
		t.Fatalf("idle gave %v", err)
	}
	renderLockLinks(t, queue)
	if err := queue.dispatchProblem(queued); err == nil || strings.Contains(err.Error(), "Dispatch is idle") {
		t.Fatalf("unreadable lock gave %v", err)
	}
}

// TestAzazelDispatchProblemIsNilWhileADispatcherHoldsTheLock
//
//	tests: renderQueue.dispatchProblem
//	behaviour: a queued job with a live dispatcher and no hold has no dispatch problem
//	added: 2026-12-11
//	anti-test of: TestAzazelDispatchProblemNamesAHoldOrAnIdleQueue
func TestAzazelDispatchProblemIsNilWhileADispatcherHoldsTheLock(t *testing.T) {
	queue := renderQueue{root: t.TempDir()}
	lockQueueWorker(t, queue)
	if err := queue.dispatchProblem(renderReceipt{Sequence: 2, State: "queued"}); err != nil {
		t.Fatalf("a held dispatcher was a problem: %v", err)
	}
}

// TestAzazelStartWorkerRefusesLogsAndBinariesItCannotUse
//
//	tests: renderQueue.startWorker
//	behaviour: a log that is a pipe or read-only, or a binary that will not run, is refused
//	added: 2026-12-11
func TestAzazelStartWorkerRefusesLogsAndBinariesItCannotUse(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
	if _, err := queue.startWorker(writer, 1); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("a pipe log gave %v", err)
	}
	put(t, queue.root, "readonly.log", "")
	readOnly, err := os.Open(filepath.Join(queue.root, "readonly.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = readOnly.Close() })
	if _, err := queue.startWorker(readOnly, 1); err == nil {
		t.Fatal("a read-only log was written")
	}
	log, err := os.OpenFile(queue.workerLog(), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	queue.binary = filepath.Join(queue.root, "missing")
	if _, err := queue.startWorker(log, 1); err == nil {
		t.Fatal("a missing binary was started")
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.startWorker(log, 1); err == nil {
		t.Fatal("a closed log was used")
	}
}

// TestAzazelStartWorkerDetachesAChildThatWritesTheLog
//
//	tests: renderQueue.startWorker
//	behaviour: a regular log gets the request line and the child's own output, and its exit comes back
//	added: 2026-12-11
//	anti-test of: TestAzazelStartWorkerRefusesLogsAndBinariesItCannotUse
func TestAzazelStartWorkerDetachesAChildThatWritesTheLog(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	log, err := os.OpenFile(queue.workerLog(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	done, err := queue.startWorker(log, 7)
	if err != nil {
		t.Fatal(err)
	}
	if exit := <-done; exit == nil || !strings.Contains(exit.Error(), "exit status 7") {
		t.Fatalf("worker exit %v", exit)
	}
	written, err := os.ReadFile(queue.workerLog())
	if err != nil || !strings.Contains(string(written), "accepted job 7") ||
		!strings.Contains(string(written), "worker fixture refused") {
		t.Fatalf("log %q, %v", written, err)
	}
}

// pinSource is an executable renderer in a folder of its own.
func pinSource(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	put(t, folder, "slayer", "#!/bin/sh\nexit 0\n")
	source := filepath.Join(folder, "slayer")
	if err := os.Chmod(source, 0o700); err != nil {
		t.Fatal(err)
	}
	return source
}

// pinDigest is the name Slash gives the folder of a renderer's pin.
func pinDigest(t *testing.T, source string) string {
	t.Helper()
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// protectedFolder makes a folder that the test can later remove.
func protectedFolder(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}

// TestRendererPinRefusesUnusableSourcesAndQueues
//
//	tests: pinQueuedRenderer, ensureRendererPinDirectory
//	behaviour: a missing or non-executable renderer, an unsafe queue or pin folder are refused; not as root
//	added: 2026-12-11
func TestRendererPinRefusesUnusableSourcesAndQueues(t *testing.T) {
	source := pinSource(t)
	idle := t.TempDir()
	if _, err := pinQueuedRenderer(idle, filepath.Join(idle, "missing")); err == nil {
		t.Error("a missing renderer was pinned")
	}
	plain := filepath.Join(idle, "plain")
	put(t, idle, "plain", "text")
	if _, err := pinQueuedRenderer(idle, plain); err == nil || !strings.Contains(err.Error(), "regular executable") {
		t.Errorf("a plain file was pinned: %v", err)
	}
	if _, err := pinQueuedRenderer(filepath.Join(idle, "no-queue"), source); err == nil {
		t.Error("a missing queue was used")
	}
	if _, err := pinQueuedRenderer(plain, source); err == nil {
		t.Error("a file was used as the queue")
	}
	for _, trial := range []struct {
		name  string
		setup func(t *testing.T, queue string)
	}{
		{"queue is read-only", func(t *testing.T, queue string) { protectedFolder(t, queue, 0o500) }},
		{"store is writable by others", func(t *testing.T, queue string) {
			protectedFolder(t, filepath.Join(queue, rendererPinStore), 0o777)
		}},
		{"store is a file", func(t *testing.T, queue string) {
			put(t, queue, rendererPinStore, "")
		}},
		{"pin folder is read-only", func(t *testing.T, queue string) {
			protectedFolder(t, filepath.Join(queue, rendererPinStore), 0o700)
			protectedFolder(t, filepath.Join(queue, rendererPinStore, pinDigest(t, source)), 0o500)
		}},
		{"pin folder is writable by others", func(t *testing.T, queue string) {
			protectedFolder(t, filepath.Join(queue, rendererPinStore), 0o700)
			protectedFolder(t, filepath.Join(queue, rendererPinStore, pinDigest(t, source)), 0o777)
		}},
	} {
		t.Run(trial.name, func(t *testing.T) {
			queue := t.TempDir()
			trial.setup(t, queue)
			if path, err := pinQueuedRenderer(queue, source); err == nil {
				t.Fatalf("pinned %s into an unsafe queue", path)
			}
		})
	}
}

// TestRendererPinAcceptsAQueueReachedThroughALink
//
//	tests: pinQueuedRenderer
//	behaviour: a queue named through a link is pinned inside the folder the link resolves to
//	added: 2026-12-11
//	anti-test of: TestRendererPinRefusesUnusableSourcesAndQueues
func TestRendererPinAcceptsAQueueReachedThroughALink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "queue")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	path, err := pinQueuedRenderer(link, pinSource(t))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(real)
	if err != nil || !strings.HasPrefix(path, filepath.Join(resolved, rendererPinStore)) {
		t.Fatalf("pin %s is not inside %s: %v", path, resolved, err)
	}
}

// TestRendererPinCheckAcceptsAReadOnlyPinOfTheRightBytes
//
//	tests: checkRendererPin
//	behaviour: a present read-only executable pin whose bytes match the digest passes its check
//	added: 2026-12-11
func TestRendererPinCheckAcceptsAReadOnlyPinOfTheRightBytes(t *testing.T) {
	folder := t.TempDir()
	pins, err := files.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pins.Close() })
	put(t, folder, slayerCommand, "bytes")
	if err := os.Chmod(filepath.Join(folder, slayerCommand), 0o500); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("bytes")))
	if err := checkRendererPin(pins, digest); err != nil {
		t.Fatal(err)
	}
}

// TestRendererPinCheckRefusesMissingWritableAndUnreadablePins
//
//	tests: checkRendererPin
//	behaviour: a pin that is absent, writable, unreadable or of other bytes fails; not as root
//	added: 2026-12-11
//	anti-test of: TestRendererPinCheckAcceptsAReadOnlyPinOfTheRightBytes
func TestRendererPinCheckRefusesMissingWritableAndUnreadablePins(t *testing.T) {
	// A check that accepted any pin that exists passes the positive and
	// fails here, whose pins are absent, writable or of other bytes.
	folder := t.TempDir()
	pins, err := files.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pins.Close() })
	if err := checkRendererPin(pins, "none"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an absent pin gave %v", err)
	}
	put(t, folder, slayerCommand, "bytes")
	pin := filepath.Join(folder, slayerCommand)
	for _, trial := range []struct {
		mode os.FileMode
		want string
	}{
		{0o700, "read-only executable"},
		{0o100, "permission"},
		{0o500, "expected"},
	} {
		if err := os.Chmod(pin, trial.mode); err != nil {
			t.Fatal(err)
		}
		if err := checkRendererPin(pins, "none"); err == nil || !strings.Contains(err.Error(), trial.want) {
			t.Errorf("mode %o gave %v, want %q", trial.mode, err, trial.want)
		}
	}
}

// TestRendererPinPublishRefusesBytesThatChangeInTheCopy
//
//	tests: publishRendererPin
//	behaviour: a copy whose bytes differ from the digest, or that cannot be read, is not published
//	added: 2026-12-11
func TestRendererPinPublishRefusesBytesThatChangeInTheCopy(t *testing.T) {
	folder := t.TempDir()
	pins, err := files.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pins.Close() })
	want := fmt.Sprintf("%x", sha256.Sum256([]byte("one")))
	if err := publishRendererPin(pins, strings.NewReader("two"), want); err == nil ||
		!strings.Contains(err.Error(), "changed while copying") {
		t.Fatalf("other bytes gave %v", err)
	}
	if err := publishRendererPin(pins, iotest.ErrReader(errors.New("read broke")), want); err == nil {
		t.Fatal("an unreadable renderer was published")
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Fatalf("pending copies remain: %v", left)
	}
}

// TestRendererPinPublishAcceptsAnIdenticalPinAlreadyThere
//
//	tests: publishRendererPin
//	behaviour: publishing the same bytes twice keeps one read-only pin and succeeds both times
//	added: 2026-12-11
//	anti-test of: TestRendererPinPublishRefusesBytesThatChangeInTheCopy
func TestRendererPinPublishAcceptsAnIdenticalPinAlreadyThere(t *testing.T) {
	folder := t.TempDir()
	pins, err := files.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pins.Close() })
	want := fmt.Sprintf("%x", sha256.Sum256([]byte("same")))
	for range 2 {
		if err := publishRendererPin(pins, strings.NewReader("same"), want); err != nil {
			t.Fatal(err)
		}
	}
	left, err := os.ReadDir(folder)
	if err != nil || len(left) != 1 || left[0].Name() != slayerCommand {
		t.Fatalf("folder holds %v, %v", left, err)
	}
}

// TestQueuedPreviewErrorSaysTheReceiptTheWarningAndThePause
//
//	tests: queuedPreview.Error
//	behaviour: a queued preview names its job and picture, then the warning or the queue hold
//	added: 2026-12-11
func TestQueuedPreviewErrorSaysTheReceiptTheWarningAndThePause(t *testing.T) {
	waiting := queuedPreview{path: "/p.png",
		receipt: renderReceipt{Sequence: 3, State: "queued", Pause: "hold"}}
	wants(t, waiting.Error(), "Azazel job 3 queued. Picture when ready /p.png",
		"paused: hold")
	warned := waiting
	warned.warning = errors.New("worker refused")
	if got := warned.Error(); !strings.HasSuffix(got, "\nworker refused") || strings.Contains(got, "paused") {
		t.Fatalf("warned preview says %q", got)
	}
}

// TestQueuedPreviewErrorStaysShortOnceTheJobHasRun
//
//	tests: queuedPreview.Error
//	behaviour: a job past the queued state says only its receipt, whatever the hold records
//	added: 2026-12-11
//	anti-test of: TestQueuedPreviewErrorSaysTheReceiptTheWarningAndThePause
func TestQueuedPreviewErrorStaysShortOnceTheJobHasRun(t *testing.T) {
	ran := queuedPreview{path: "/p.png",
		receipt: renderReceipt{Sequence: 3, State: "succeeded", Pause: "hold"}}
	if got := ran.Error(); got != "Azazel job 3 succeeded. Picture when ready /p.png" {
		t.Fatalf("got %q", got)
	}
}

// TestRenderQueueFromTakesTeamEnvironmentAndSettings
//
//	tests: renderQueueFrom, renderEnvironment, setting
//	behaviour: the team names the agent and each given setting reaches the child environment
//	added: 2026-12-11
func TestRenderQueueFromTakesTeamEnvironmentAndSettings(t *testing.T) {
	renders := t.TempDir()
	client := filepath.Join(renders, "azazel")
	put(t, renders, "azazel", "")
	t.Setenv(renderHomeVariable, renders)
	t.Setenv(queueVariable, renders)
	t.Setenv(azazelVariable, client)
	t.Setenv("SLAYER_TEAM", "Example Team")
	t.Setenv("SLAYER_SHELF", "/shelf")
	renderUnset(t, "SLAYER_DATA")
	renderUnset(t, "SLAYER_CACHE")
	queue, err := renderQueueFrom(slayerconfig.Settings{Cache: "/cache", Data: "/data"})
	if err != nil || queue.agent != "example-team" {
		t.Fatalf("agent %q, %v", queue.agent, err)
	}
	for name, want := range map[string]string{"SLAYER_SHELF": "/shelf",
		"SLAYER_CACHE": "/cache", "SLAYER_DATA": "/data", "SLAYER_TEAM": "Example Team"} {
		if queue.environment[name] != want {
			t.Errorf("%s is %q, want %q", name, queue.environment[name], want)
		}
	}
}

// TestRenderQueueFromKeepsTheDefaultAgentAndDropsEmptySettings
//
//	tests: renderQueueFrom, renderEnvironment
//	behaviour: no team gives the slash agent, and settings that nobody gave stay out of the child
//	added: 2026-12-11
//	anti-test of: TestRenderQueueFromTakesTeamEnvironmentAndSettings
func TestRenderQueueFromKeepsTheDefaultAgentAndDropsEmptySettings(t *testing.T) {
	renders := t.TempDir()
	put(t, renders, "azazel", "")
	t.Setenv(renderHomeVariable, renders)
	t.Setenv(queueVariable, renders)
	t.Setenv(azazelVariable, filepath.Join(renders, "azazel"))
	for _, name := range []string{"SLAYER_TEAM", "SLAYER_SHELF", "SLAYER_CACHE",
		"SLAYER_DATA", "SLAYER_SETS"} {
		renderUnset(t, name)
	}
	queue, err := renderQueueFrom(slayerconfig.Settings{})
	if err != nil || queue.agent != "slash" {
		t.Fatalf("agent %q, %v", queue.agent, err)
	}
	if _, found := queue.environment["SLAYER_SHELF"]; found || queue.environment[renderHomeVariable] != renders {
		t.Fatalf("environment %v", queue.environment)
	}
}

// TestRenderQueueFromRefusesUnusableLocations
//
//	tests: renderQueueFrom
//	behaviour: a relative queue, an unreadable renders folder or an absent client is refused
//	added: 2026-12-11
//	anti-test of: TestRenderFindsTheExistingDeploymentInTheRenderRoot
func TestRenderQueueFromRefusesUnusableLocations(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "file", "")
	put(t, folder, "azazel", "")
	t.Run("relative queue", func(t *testing.T) {
		t.Setenv(queueVariable, "relative")
		if _, err := renderQueueFrom(slayerconfig.Settings{}); err == nil ||
			!strings.Contains(err.Error(), "absolute queue path") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("renders below a file", func(t *testing.T) {
		renderUnset(t, queueVariable)
		t.Setenv(renderHomeVariable, filepath.Join(folder, "file", "renders"))
		if _, err := renderQueueFrom(slayerconfig.Settings{}); err == nil ||
			errors.Is(err, errNoRenderQueue) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("no client", func(t *testing.T) {
		t.Setenv(queueVariable, folder)
		t.Setenv(renderHomeVariable, "")
		t.Setenv(azazelVariable, "")
		if _, err := renderQueueFrom(slayerconfig.Settings{}); err == nil ||
			!strings.Contains(err.Error(), "absolute Azazel client path") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("default client absent", func(t *testing.T) {
		t.Setenv(queueVariable, folder)
		t.Setenv(renderHomeVariable, folder)
		renderUnset(t, azazelVariable)
		if _, err := renderQueueFrom(slayerconfig.Settings{}); err == nil ||
			!strings.Contains(err.Error(), "cannot open Azazel client") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("absent client", func(t *testing.T) {
		t.Setenv(queueVariable, folder)
		t.Setenv(azazelVariable, filepath.Join(folder, "missing"))
		if _, err := renderQueueFrom(slayerconfig.Settings{}); err == nil ||
			!strings.Contains(err.Error(), "cannot open Azazel client") {
			t.Fatalf("got %v", err)
		}
	})
}

// TestAzazelSubmitRefusesBeforeAnythingIsQueued
//
//	tests: renderQueue.submit
//	behaviour: bad worker counts, a missing renderer, queue or folder stop a submit unqueued
//	added: 2026-12-11
func TestAzazelSubmitRefusesBeforeAnythingIsQueued(t *testing.T) {
	checkout := renderCheckout(t)
	queue := dispatchFixture(t, queuedStatus)
	plan := renderPlan{source: []byte("scene: {}\n")}
	gone := filepath.Join(t.TempDir(), "gone")
	blocked := t.TempDir()
	if err := os.Mkdir(filepath.Join(blocked, "request.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		name     string
		queue    renderQueue
		checkout string
		plan     renderPlan
		folder   string
	}{
		{"worker count", queue, checkout, renderPlan{lane: "tests", cpuWorkers: "x"}, t.TempDir()},
		{"renderer absent", queue, t.TempDir(), plan, t.TempDir()},
		{"queue absent", renderQueue{root: gone}, checkout, plan, t.TempDir()},
		{"folder absent", queue, checkout, plan, gone},
		{"request is a folder", queue, checkout, plan, blocked},
	} {
		t.Run(trial.name, func(t *testing.T) {
			receipt, err := trial.queue.submit(t.Context(), trial.checkout,
				renderSource{}, trial.plan, trial.folder)
			if err == nil || receipt.Sequence != 0 {
				t.Fatalf("receipt %+v, error %v", receipt, err)
			}
		})
	}
}

// TestAzazelSubmitKeepsTheReceiptWhenLaterStepsFail
//
//	tests: renderQueue.submit
//	behaviour: an accepted job keeps its receipt when the ledger write or the dispatch fails
//	added: 2026-12-11
//	anti-test of: TestAzazelSubmitRefusesBeforeAnythingIsQueued
func TestAzazelSubmitKeepsTheReceiptWhenLaterStepsFail(t *testing.T) {
	checkout := renderCheckout(t)
	plan := renderPlan{source: []byte("scene: {}\n")}
	t.Run("ledger write", func(t *testing.T) {
		queue := renderScript(t, "submit) echo '{\"sequence\":4,\"state\":\"succeeded\"}';;")
		folder := t.TempDir()
		if err := os.Mkdir(filepath.Join(folder, renderReceiptFile), 0o700); err != nil {
			t.Fatal(err)
		}
		receipt, err := queue.submit(t.Context(), checkout, renderSource{}, plan, folder)
		if err == nil || receipt.Sequence != 4 {
			t.Fatalf("receipt %+v, error %v", receipt, err)
		}
	})
	t.Run("dispatch", func(t *testing.T) {
		queue := dispatchFixture(t, queuedStatus)
		receipt, err := queue.submit(t.Context(), checkout, renderSource{}, plan, t.TempDir())
		if err == nil || receipt.Sequence != 1 || !strings.Contains(err.Error(), "wake fixture") {
			t.Fatalf("receipt %+v, error %v", receipt, err)
		}
	})
}

// TestAzazelStatusRefusesAnUnreadableLedger
//
//	tests: renderQueue.status, receiptFor
//	behaviour: a failing client or a ledger that is not JSON gives an error, not a receipt
//	added: 2026-12-11
//	anti-test of: TestSlashRenderStatusSelectsOnlyTheRequestedJob
func TestAzazelStatusRefusesAnUnreadableLedger(t *testing.T) {
	if _, err := receiptFor([]byte("not json"), 1); err == nil || !strings.Contains(err.Error(), "read Azazel status") {
		t.Fatalf("garbage gave %v", err)
	}
	queue := renderScript(t, "status) exit 1;;")
	if _, err := queue.status(t.Context(), 1); err == nil {
		t.Fatal("a failing client gave a receipt")
	}
}

// TestAzazelWaitFollowsAJobToSuccess
//
//	tests: renderQueue.wait
//	behaviour: a running job is followed until the queue says it succeeded
//	added: 2026-12-11
func TestAzazelWaitFollowsAJobToSuccess(t *testing.T) {
	queue := renderScript(t, "status) echo '{\"jobs\":[{\"sequence\":1,\"state\":\"succeeded\"}]}';;")
	got, err := queue.wait(t.Context(), renderReceipt{Sequence: 1, State: "running"})
	if err != nil || got.State != "succeeded" {
		t.Fatalf("wait gave %+v, %v", got, err)
	}
	done, err := queue.wait(t.Context(), renderReceipt{Sequence: 1, State: "succeeded"})
	if err != nil || done.State != "succeeded" {
		t.Fatalf("a finished job gave %+v, %v", done, err)
	}
}

// TestAzazelWaitRefusesFailedJobsStalledQueuesAndCancellation
//
//	tests: renderQueue.wait
//	behaviour: a failed job, a failing status, a held queue or a cancelled wait each end in an error
//	added: 2026-12-11
//	anti-test of: TestAzazelWaitFollowsAJobToSuccess
func TestAzazelWaitRefusesFailedJobsStalledQueuesAndCancellation(t *testing.T) {
	for _, trial := range []struct{ name, status, want string }{
		{"failed", `echo '{"jobs":[{"sequence":1,"state":"failed","result":{"reason":"boom"}}]}'`, "failed boom"},
		{"status error", "exit 1", "run Azazel status"},
		{"held queue", `echo '{"paused":"hold","jobs":[{"sequence":1,"state":"queued"}]}'`, "paused: hold"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()
			queue := renderScript(t, "status) "+trial.status+";;")
			_, err := queue.wait(t.Context(), renderReceipt{Sequence: 1, State: "running"})
			if err == nil || !strings.Contains(err.Error(), trial.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		queue := renderQueue{}
		if _, err := queue.wait(ctx, renderReceipt{Sequence: 1, State: "queued"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
}

// renderFixtureRecord writes the receipt record that a submit leaves.
func renderFixtureRecord(t *testing.T, folder string, saved renderReceipt, outputs ...string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"job": saved, "outputs": outputs})
	if err != nil {
		t.Fatal(err)
	}
	put(t, folder, renderReceiptFile, string(raw))
}

// TestRenderStatusIgnoresReceiptsItDidNotWrite
//
//	tests: recordedRenderPictures, printRenderPictures
//	behaviour: no picture is named for a failed job, a foreign key, or a record that disagrees
//	added: 2026-12-11
//	anti-test of: TestRenderStatusUsesRecordedStillPath
func TestRenderStatusIgnoresReceiptsItDidNotWrite(t *testing.T) {
	folder := t.TempDir()
	good := func() renderReceipt {
		receipt := renderReceipt{Sequence: 5, State: "succeeded"}
		receipt.Request.Key = renderJobKey(folder)
		receipt.Request.Args = []string{"draw", filepath.Join(folder, renderSnapshotFile)}
		return receipt
	}
	picture := filepath.Join(folder, "p.png")
	renderFixtureRecord(t, folder, good(), picture, filepath.Join(folder, "p.pfm"),
		filepath.Join(filepath.Dir(folder), "other.png"))
	if got := recordedRenderPictures(good()); !slices.Equal(got, []string{picture}) {
		t.Fatalf("the honest receipt gave %v", got)
	}
	for name, change := range map[string]func(*renderReceipt){
		"no arguments":  func(r *renderReceipt) { r.Request.Args = nil },
		"not a draw":    func(r *renderReceipt) { r.Request.Args[0] = "status" },
		"relative path": func(r *renderReceipt) { r.Request.Args[1] = renderSnapshotFile },
		"other file":    func(r *renderReceipt) { r.Request.Args[1] = filepath.Join(folder, "x.yaml") },
		"other key":     func(r *renderReceipt) { r.Request.Key = "slash-other" },
		"other job":     func(r *renderReceipt) { r.Sequence = 6 },
	} {
		receipt := good()
		change(&receipt)
		if got := recordedRenderPictures(receipt); got != nil {
			t.Errorf("%s gave %v", name, got)
		}
	}
	failed := good()
	failed.State = "failed"
	var out strings.Builder
	printRenderPictures(&out, failed)
	if out.Len() != 0 {
		t.Errorf("a failed job printed %q", out.String())
	}
	put(t, folder, renderReceiptFile, "{broken")
	if got := recordedRenderPictures(good()); got != nil {
		t.Errorf("a broken record gave %v", got)
	}
	if err := os.Remove(filepath.Join(folder, renderReceiptFile)); err != nil {
		t.Fatal(err)
	}
	if got := recordedRenderPictures(good()); got != nil {
		t.Errorf("a missing record gave %v", got)
	}
}

// TestRenderStatusFileReaderRefusesPipesAndOversizeFiles
//
//	tests: readStatusFile
//	behaviour: a missing file, a pipe, or a file over its limit is refused
//	added: 2026-12-11
func TestRenderStatusFileReaderRefusesPipesAndOversizeFiles(t *testing.T) {
	folder := t.TempDir()
	if _, err := readStatusFile(filepath.Join(folder, "missing"), 10); err == nil {
		t.Error("a missing file was read")
	}
	pipe := filepath.Join(folder, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readStatusFile(pipe, 10); err == nil {
		t.Error("a pipe was read")
	}
	put(t, folder, "big", "0123456789")
	if _, err := readStatusFile(filepath.Join(folder, "big"), 5); err == nil {
		t.Error("an oversize file was read")
	}
}

// TestRenderStatusFileReaderGivesARegularFileWithinItsLimit
//
//	tests: readStatusFile
//	behaviour: a regular file that fits its limit is returned whole
//	added: 2026-12-11
//	anti-test of: TestRenderStatusFileReaderRefusesPipesAndOversizeFiles
func TestRenderStatusFileReaderGivesARegularFileWithinItsLimit(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "fits", "01234")
	got, err := readStatusFile(filepath.Join(folder, "fits"), 5)
	if err != nil || string(got) != "01234" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// TestRenderStatusWarnsNothingForPicturesItCannotRead
//
//	tests: pictureHasNoVisibleRGB
//	behaviour: a missing, garbled or truncated picture gives no black-picture warning
//	added: 2026-12-11
//	anti-test of: TestRenderStatusOnlyWarnsForZeroVisibleRGB
func TestRenderStatusWarnsNothingForPicturesItCannotRead(t *testing.T) {
	folder := t.TempDir()
	if pictureHasNoVisibleRGB(filepath.Join(folder, "missing.png")) {
		t.Error("a missing picture warned")
	}
	put(t, folder, "garbled.png", "not a picture")
	if pictureHasNoVisibleRGB(filepath.Join(folder, "garbled.png")) {
		t.Error("a garbled picture warned")
	}
	var whole bytes.Buffer
	if err := png.Encode(&whole, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	put(t, folder, "cut.png", string(whole.Bytes()[:whole.Len()-14]))
	if pictureHasNoVisibleRGB(filepath.Join(folder, "cut.png")) {
		t.Error("a truncated picture warned")
	}
}

// TestCPUEnvironmentUsesThePlanWorkersEvenWithAnUnreadablePreferenceFile
//
//	tests: renderCPUEnvironment
//	behaviour: workers named by the plan build a fresh environment and never read the preferences
//	added: 2026-12-11
func TestCPUEnvironmentUsesThePlanWorkersEvenWithAnUnreadablePreferenceFile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, slayerconfig.RenderPreferencesFile), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	env, err := renderCPUEnvironment(nil, renderPlan{lane: "render", cpuWorkers: "3"})
	if err != nil || env[cpuWorkerVariable] != "3" {
		t.Fatalf("environment %v, %v", env, err)
	}
}

// TestCPUEnvironmentRefusesAnUnreadablePreferenceFileWithoutPlanWorkers
//
//	tests: renderCPUEnvironment
//	behaviour: with no workers in the plan, a preference file that cannot be read is an error
//	added: 2026-12-11
//	anti-test of: TestCPUEnvironmentUsesThePlanWorkersEvenWithAnUnreadablePreferenceFile
func TestCPUEnvironmentRefusesAnUnreadablePreferenceFileWithoutPlanWorkers(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, slayerconfig.RenderPreferencesFile), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	renderUnset(t, cpuWorkerVariable)
	if env, err := renderCPUEnvironment(nil, renderPlan{lane: "tests"}); err == nil {
		t.Fatalf("environment %v was built", env)
	}
}

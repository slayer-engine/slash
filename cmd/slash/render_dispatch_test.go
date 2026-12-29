package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const queuedStatus = `{"jobs":[{"sequence":1,"state":"queued"}]}`

// TestAzazelWorkerActiveUsesTheLockAndIgnoresTheStaleFile
//
//	tests: renderQueue.workerActive, heldLock
//	behaviour: a worker is active only while its lock is held, never because a lock file remains
//	added: 2026-12-09
func TestAzazelWorkerActiveUsesTheLockAndIgnoresTheStaleFile(t *testing.T) {
	queue := renderQueue{root: t.TempDir()}
	assertWorker(t, queue, false)
	file := lockQueueWorker(t, queue)
	assertWorker(t, queue, true)
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	assertWorker(t, queue, false)
}

// TestAzazelActivateLeavesAPausedQueueAndItsReceiptAlone
//
//	tests: renderQueue.activate, pausedDispatch
//	behaviour: a paused queue keeps the job's receipt, reports the hold and starts no worker
//	added: 2026-12-09
func TestAzazelActivateLeavesAPausedQueueAndItsReceiptAlone(t *testing.T) {
	queue := dispatchFixture(t, `{"paused":"operator hold","jobs":[{"sequence":1,"state":"queued"},{"sequence":2,"state":"running"}]}`)
	lockQueueWorker(t, queue)
	record, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "operator hold") || record.Sequence != 1 {
		t.Fatalf("paused receipt %+v, wake error %v", record, err)
	}
	assertNoWorkerLog(t, queue)
}

// TestAzazelActivateReusesAnActiveDispatcher
//
//	tests: renderQueue.activate
//	behaviour: the same queue and held lock, with no hold on the queue, reuses the dispatcher with no error
//	added: 2026-12-09
//	anti-test of: TestAzazelActivateLeavesAPausedQueueAndItsReceiptAlone
func TestAzazelActivateReusesAnActiveDispatcher(t *testing.T) {
	// The ledger and the lock are the positive's; only the hold is
	// missing. An activate that refused every queued job as held passes
	// the positive and fails here.
	queue := dispatchFixture(t, `{"jobs":[{"sequence":1,"state":"queued"},{"sequence":2,"state":"running"}]}`)
	lockQueueWorker(t, queue)
	if _, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false); err != nil {
		t.Fatal(err)
	}
	assertNoWorkerLog(t, queue)
}

// TestAzazelActivateObservesTheNativeWakeWithoutDuplicatingIt
//
//	tests: renderQueue.wakeNotice, renderQueue.activate
//	behaviour: a wake notice for this queue is trusted, so no second worker is started
//	added: 2026-12-09
func TestAzazelActivateObservesTheNativeWakeWithoutDuplicatingIt(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	lockQueueWorker(t, queue)
	notice := fmt.Sprintf("azazel: no worker held %s; started one, pid 111, writing to %s\n", queue.root, queue.workerLog())
	if queue.wakeNotice("started one") || !queue.wakeNotice(notice) {
		t.Fatal("wake notice lost its queue identity")
	}
	if _, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, queue.wakeNotice(notice)); err != nil {
		t.Fatal(err)
	}
	assertNoWorkerLog(t, queue)
}

// TestAzazelActivateKeepsAReceiptWhenTheWorkerRefusesToStart
//
//	tests: renderQueue.activate, renderQueue.launch
//	behaviour: a worker that exits at once leaves the receipt and its words in the worker log
//	added: 2026-12-09
//	anti-test of: TestAzazelActivateAcceptsAHeldDispatcherAfterTheStartupWindow
func TestAzazelActivateKeepsAReceiptWhenTheWorkerRefusesToStart(t *testing.T) {
	// An activate that took any queued job as dispatched, whether or not
	// the dispatcher lock was held, passes the positive and fails here,
	// where no lock is held and a worker must be started.
	queue := dispatchFixture(t, queuedStatus)
	record, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "exit status 7") || record.Sequence != 1 {
		t.Fatalf("queued receipt %+v, wake error %v", record, err)
	}
	log, err := os.ReadFile(queue.workerLog())
	if err != nil || !strings.Contains(string(log), "worker fixture refused") {
		t.Fatalf("dispatcher log %q, error %v", log, err)
	}
}

// TestAzazelWorkerAppendsToAnExistingReadableLog
//
//	tests: renderQueue.launch, renderQueue.startWorker
//	behaviour: an existing worker log keeps its earlier lines and gets the new worker's output after
//	added: 2026-12-09
func TestAzazelWorkerAppendsToAnExistingReadableLog(t *testing.T) {
	queue := dispatchFixture(t, queuedStatus)
	if err := os.WriteFile(queue.workerLog(), []byte("existing log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatalf("the worker fixture did not start: %v", err)
	}
	log, err := os.ReadFile(queue.workerLog())
	if err != nil || !strings.Contains(string(log), "existing log\n") ||
		!strings.Contains(string(log), "worker fixture refused") {
		t.Fatalf("worker log was not preserved and appended: %q, %v", log, err)
	}
}

// TestAzazelWorkerLogThatIsALinkIsNotWrittenThrough
//
//	tests: renderQueue.launch, renderQueue.startWorker
//	behaviour: a worker log that is a link is refused as idle dispatch and the file behind it is untouched
//	added: 2026-12-11
//	anti-test of: TestAzazelWorkerAppendsToAnExistingReadableLog
func TestAzazelWorkerLogThatIsALinkIsNotWrittenThrough(t *testing.T) {
	// A launch that opened the worker log by following links passes the
	// positive, whose log is a plain file, and fails here, where the
	// file behind the link would gain the worker's words.
	queue := dispatchFixture(t, queuedStatus)
	behind := filepath.Join(t.TempDir(), "behind.log")
	if err := os.WriteFile(behind, []byte("existing log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(behind, queue.workerLog()); err != nil {
		t.Fatal(err)
	}
	_, err := queue.activate(t.Context(), renderReceipt{Sequence: 1, State: "queued"}, false)
	if err == nil || !strings.Contains(err.Error(), "Dispatch is idle") {
		t.Fatalf("a linked log gave %v", err)
	}
	if raw, err := os.ReadFile(behind); err != nil || string(raw) != "existing log\n" {
		t.Fatalf("the file behind the link holds %q, %v", raw, err)
	}
}

// TestAzazelAcceptedJobSurvivesAQueueHoldOrWakeError
//
//	tests: renderQueue.submit, renderQueue.activate
//	behaviour: a job Azazel accepted keeps its receipt through a queue hold or a failed wake
//	added: 2026-12-09
func TestAzazelAcceptedJobSurvivesAQueueHoldOrWakeError(t *testing.T) {
	for _, tc := range []struct{ name, status, pause string }{
		{"operator hold", `{"paused":"memory pressure","jobs":[{"sequence":1,"state":"queued"}]}`, "memory pressure"},
		{"another worker", `{"jobs":[{"sequence":1,"state":"queued"},{"sequence":2,"state":"running"}]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queue := dispatchFixture(t, tc.status)
			if tc.pause == "" {
				lockQueueWorker(t, queue)
			}
			verifyAcceptedSubmission(t, queue, tc.pause)
		})
	}
}

func verifyAcceptedSubmission(t *testing.T, queue renderQueue, pause string) {
	t.Helper()
	checkout := smallCheckout(t)
	binary := filepath.Join(checkout, "bin", "slayer")
	if err := os.MkdirAll(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	plan := renderPlan{source: []byte("scene: {}\n")}
	receipt, err := queue.submit(t.Context(), checkout, renderSource{}, plan, t.TempDir())
	if err != nil || receipt.Sequence != 1 || receipt.Pause != pause {
		t.Fatalf("accepted receipt %+v, err %v", receipt, err)
	}
	assertNoWorkerLog(t, queue)
}

func assertWorker(t *testing.T, queue renderQueue, want bool) {
	t.Helper()
	if served, err := queue.workerActive(); err != nil || served != want {
		t.Fatalf("worker active %t, error %v, expected %t", served, err, want)
	}
}

func assertNoWorkerLog(t *testing.T, queue renderQueue) {
	t.Helper()
	if _, err := os.Stat(queue.workerLog()); !os.IsNotExist(err) {
		t.Fatalf("the fixture worker was started: %v", err)
	}
}

func lockQueueWorker(t *testing.T, queue renderQueue) *os.File {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(queue.root, "worker.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	return file
}

func dispatchFixture(t *testing.T, status string) renderQueue {
	t.Helper()
	root := t.TempDir()
	binary := filepath.Join(root, "azazel")
	program := "#!/bin/sh\ncase \"$1\" in\nstatus) printf '%s\\n' '" + status + "';;\n" +
		"submit) echo '{\"sequence\":1,\"state\":\"queued\"}'; echo 'wake fixture refused' >&2; exit 1;;\n" +
		"work) echo 'worker fixture refused' >&2; exit 7;;\nesac\n"
	if err := os.WriteFile(binary, []byte(program), 0o700); err != nil {
		t.Fatal(err)
	}
	return renderQueue{root: root, binary: binary,
		startupWindow: time.Second, pollEvery: 5 * time.Millisecond,
		statusEvery: 5 * time.Millisecond}
}

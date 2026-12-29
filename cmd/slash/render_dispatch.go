package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	dispatchStartup = 4 * time.Second
	dispatchPoll    = 100 * time.Millisecond
)

// startupLimit is how long a submitted job may wait for a worker: the
// queue's own window when one is set, and dispatchStartup otherwise.
func (queue renderQueue) startupLimit() time.Duration {
	if queue.startupWindow > 0 {
		return queue.startupWindow
	}
	return dispatchStartup
}

// workerLog is shared with Azazel's own automatic dispatch launcher.
func (queue renderQueue) workerLog() string {
	return filepath.Join(queue.root, "worker.log")
}

// wakeNotice recognizes the newer client's own launch report. Queues
// with an existing worker need no notice because it already holds lock.
func (queue renderQueue) wakeNotice(stderr string) bool {
	return strings.Contains(stderr, "no worker held "+queue.root+"; started one, pid ") &&
		strings.Contains(stderr, "writing to "+queue.workerLog())
}

// workerActive checks the actual dispatcher lock without creating it or
// relying on a stored process ID. Azazel alone takes it for dispatch.
func (queue renderQueue) workerActive() (bool, error) {
	path := filepath.Join(queue.root, "worker.lock")
	file, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	return heldLock(file)
}

// heldLock probes the lock and releases a successful probe immediately.
func heldLock(file *os.File) (bool, error) {
	fd := int(file.Fd())
	err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, syscall.Flock(fd, syscall.LOCK_UN)
}

// activate waits for evidence of one worker or completed dispatch. The
// job receipt survives a paused queue or failed worker startup.
func (queue renderQueue) activate(ctx context.Context, receipt renderReceipt,
	nativeWake bool) (renderReceipt, error) {
	if receipt.State != "queued" {
		return receipt, nil
	}
	startup, cancel := context.WithTimeout(ctx, queue.startupLimit())
	defer cancel()
	ticker := time.NewTicker(queue.pollPeriod())
	defer ticker.Stop()
	var launch *os.File
	defer func() {
		if launch != nil {
			unlockLaunch(launch)
		}
	}()
	var done <-chan error
	var exited error
	var finished, held bool
	for {
		current, err := queue.status(startup, receipt.Sequence)
		if err != nil {
			if startup.Err() != nil {
				if ctx.Err() == nil && held {
					return receipt, nil
				}
				return receipt, queue.dispatchFailure(receipt, startup.Err())
			}
			return receipt, err
		}
		receipt = current
		if receipt.State != "queued" {
			return receipt, nil
		}
		if receipt.Pause != "" {
			return receipt, pausedDispatch(receipt)
		}
		held, err = queue.workerActive()
		if err != nil {
			return receipt, err
		}
		if held && (nativeWake || launch != nil || receipt.Active || receipt.Held != "") {
			return receipt, nil
		}
		if !held && finished {
			return receipt, queue.dispatchFailure(receipt, exited)
		}
		if !held && launch == nil && !nativeWake {
			launch, done, err = queue.launch(receipt.Sequence)
			if err != nil {
				return receipt, queue.dispatchFailure(receipt, err)
			}
		}
		select {
		case <-startup.Done():
			if held && ctx.Err() == nil {
				return receipt, nil
			}
			return receipt, queue.dispatchFailure(receipt, startup.Err())
		case exited = <-done:
			finished, done = true, nil
		case <-ticker.C:
		}
	}
}

// launch serializes the brief startup alongside Azazel's own lock.
// Only the Azazel child acquires admission, never this launcher.
func (queue renderQueue) launch(sequence uint64) (*os.File, <-chan error, error) {
	flags := os.O_WRONLY | os.O_APPEND | os.O_CREATE | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	log, err := os.OpenFile(queue.workerLog(), flags, 0o600)
	if err != nil {
		return nil, nil, err
	}
	if err := files.Flock(int(log.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		log.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	held, err := queue.workerActive()
	if held || err != nil {
		unlockLaunch(log)
		return nil, nil, err
	}
	done, err := queue.startWorker(log, sequence)
	if err != nil {
		unlockLaunch(log)
		return nil, nil, err
	}
	return log, done, nil
}

// unlockLaunch releases the startup fence while the child retains its log.
func unlockLaunch(log *os.File) {
	_ = syscall.Flock(int(log.Fd()), syscall.LOCK_UN)
	_ = log.Close()
}

// startWorker detaches one non-serving worker from the caller's terminal
// and context. Its actual lock belongs to Azazel and its logs survive Slash.
func (queue renderQueue) startWorker(log *os.File, sequence uint64) (<-chan error, error) {
	info, err := log.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("worker log for Azazel must be a regular file")
	}
	if _, err := fmt.Fprintf(log, "slash: requesting dispatch for accepted job %d\n", sequence); err != nil {
		return nil, err
	}
	command := exec.Command(queue.binary, "work", "--queue", queue.root)
	command.Stdout, command.Stderr = log, log
	command.Env = rashChildEnvironment()
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	return done, nil
}

// dispatchProblem reports holds or missing workers for queued work.
func (queue renderQueue) dispatchProblem(receipt renderReceipt) error {
	if receipt.Pause != "" {
		return pausedDispatch(receipt)
	}
	active, err := queue.workerActive()
	if err != nil {
		return err
	}
	if !active {
		return queue.dispatchFailure(receipt, nil)
	}
	return nil
}

// pausedDispatch reports the operator's recorded hold for an accepted job.
func pausedDispatch(receipt renderReceipt) error {
	return fmt.Errorf("job %d was accepted and the Azazel queue is paused: %s", receipt.Sequence, receipt.Pause)
}

// dispatchFailure points to the durable log when accepted work cannot start.
func (queue renderQueue) dispatchFailure(receipt renderReceipt, cause error) error {
	message := fmt.Sprintf("Azazel accepted job %d. Dispatch is idle. Worker log %s", receipt.Sequence, queue.workerLog())
	if cause == nil {
		return errors.New(message)
	}
	return fmt.Errorf("%s: %w", message, cause)
}

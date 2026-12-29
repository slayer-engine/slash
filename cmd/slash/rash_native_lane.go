package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"time"
)

const (
	nativeLeaseArgument    = "native-lease"
	nativeLeaseEnvironment = "SLASH_NATIVE_LEASE"
	nativeLeaseReady       = "slash-native-ready\n"
	nativeLeaseGrace       = 4 * time.Second
)

// holdNativeLease is a fixed pipe protocol. It never receives a model,
// prompt, endpoint or program to run.
func holdNativeLease(in io.Reader, out io.Writer) error {
	if _, err := io.WriteString(out, nativeLeaseReady); err != nil {
		return err
	}
	_, err := io.Copy(io.Discard, in)
	return err
}

type nativeRequestCall func(context.Context, rashTarget, string, any) (string, error)

// nativeAsk runs just the inference within a shared GPU lease. Tests use
// an explicit replacement for the call, without changing process policy.
func (inside *shell) nativeAsk(notices io.Writer) nativeRequestCall {
	if inside.nativeModelCall != nil {
		return inside.nativeModelCall
	}
	return laneAsker{notices: notices}.Ask
}

// laneAsker is the nativeAsker that asks the model inside Game's GPU lane.
type laneAsker struct {
	notices io.Writer
}

var _ nativeAsker = laneAsker{}

// Ask sends the prompt to the target model while the lane is held.
func (asker laneAsker) Ask(ctx context.Context, target rashTarget, instruction string, prompt any) (string, error) {
	return inNativeGPULane(ctx, asker.notices, func(held context.Context) (string, error) {
		return askNativeModel(held, target, instruction, prompt)
	})
}

// gameNativeModeller lets local camera callers use the same release policy
// while retaining the ordinary Modeller interface.
type gameNativeModeller struct {
	base Modeller
	out  io.Writer
}

// Complete runs the completion while holding a Game GPU lane.
func (m gameNativeModeller) Complete(ctx context.Context, instruction, request string) (string, error) {
	return inNativeGPULane(ctx, m.out, func(held context.Context) (string, error) {
		inference, cancel := context.WithTimeout(held, authoredCameraTime)
		defer cancel()
		return m.base.Complete(inference, instruction, request)
	})
}

// inNativeGPULane obtains a Game lane for one native GPU operation.
func inNativeGPULane(ctx context.Context, notices io.Writer,
	call func(context.Context) (string, error)) (string, error) {
	exe, err := nativeHost.Executable()
	if err != nil {
		return "", fmt.Errorf("locate Slash for the native GPU lane: %w", err)
	}
	lease := exec.Command("game", "lane", "gpu", "--", exe, nativeLeaseArgument)
	// In particular, retain GAME_LANES. Only Game decides if a parent
	// actually holds a live GPU lease and can pass it through.
	lease.Env = append(rashChildEnvironment(), nativeLeaseEnvironment+"=1")
	lease.Stderr = notices
	return nativeWhileHeld(ctx, lease, call)
}

// nativeWhileHeld supervises the lease and the model call until either fails or completes.
func nativeWhileHeld(ctx context.Context, lease *exec.Cmd,
	call func(context.Context) (string, error)) (answer string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	workerIn, parentOut, err := nativeHost.Pipe()
	if err != nil {
		return "", err
	}
	defer parentOut.Close()
	parentIn, workerOut, err := nativeHost.Pipe()
	if err != nil {
		_ = workerIn.Close()
		return "", err
	}
	defer parentIn.Close()
	lease.Stdin, lease.Stdout = workerIn, workerOut
	started := lease.Start()
	_ = workerIn.Close()
	_ = workerOut.Close()
	if started != nil {
		return "", fmt.Errorf("start Game's GPU lane for the native model: %w", started)
	}
	exited := make(chan struct{})
	var exitError error
	go func() {
		exitError = lease.Wait()
		close(exited)
	}()
	defer func() {
		_ = parentOut.Close()
		if ctx.Err() != nil {
			// Game leaves a queued seat on interrupt. A running helper
			// exits independently through the closed stdin pipe.
			_ = lease.Process.Signal(os.Interrupt)
		}
		select {
		case <-exited:
			if err == nil && exitError != nil {
				err = fmt.Errorf("release the native GPU lane: %w", exitError)
			}
		case <-time.After(nativeLeaseGrace):
			_ = lease.Process.Kill()
			<-exited
			if err == nil {
				err = errors.New("native GPU lane was not released by Game")
			}
		}
	}()
	ready := make(chan error, 1)
	go func() {
		marker := make([]byte, len(nativeLeaseReady))
		_, err := io.ReadFull(parentIn, marker)
		if err == nil && !slices.Equal(marker, []byte(nativeLeaseReady)) {
			err = errors.New("unexpected Slash GPU lease handshake")
		}
		ready <- err
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-exited:
		return "", fmt.Errorf("the Game GPU lane exited before the native model: %v", exitError)
	case err := <-ready:
		if err != nil {
			return "", fmt.Errorf("the Game GPU lane did not admit the native model: %w", err)
		}
	}
	held, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-held.Done():
		case <-exited:
			cancel()
		}
	}()
	answer, err = call(held)
	select {
	case <-exited:
		return "", fmt.Errorf("the Game GPU lane ended during the native model: %v", exitError)
	default:
		return answer, err
	}
}

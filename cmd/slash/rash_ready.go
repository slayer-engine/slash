package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// What crush does around a hook, and rash with it.
const (
	// hookTimeoutSeconds is crush's default hook timeout.
	hookTimeoutSeconds = 30
	// hookGrace is how long a hook that was told to stop is waited for.
	hookGrace = time.Second
	// answerTimeout is the longest rash waits to learn that a server does
	// not answer.
	answerTimeout = 3 * time.Second
	// hookEvent is the event's name in the hook's payload and its
	// environment.
	hookEvent = "PreModelUse"
	// hookSession names the session in the payload; rash has one.
	hookSession = "rash"
)

// localReadier is the Readier on this machine.
type localReadier struct {
	// directory is the working folder the hook runs in.
	directory string
}

// Answers is whether a GET of base gets any HTTP reply.
func (localReadier) Answers(ctx context.Context, base string) bool {
	ctx, stop := context.WithTimeout(ctx, answerTimeout)
	defer stop()
	if !isLocal(base) {
		return false
	}
	// The request cannot fail to build: the method is fixed, the context is
	// live, and isLocal has already parsed base as a URL.
	asked, _ := http.NewRequestWithContext(ctx, http.MethodGet, base, nil)
	reply, err := modelClient(true).Do(asked)
	if err != nil {
		return false
	}
	_ = reply.Body.Close()
	return true
}

// hookPayload is what crush gives a PreModelUse hook on its standard
// input.
func hookPayload(directory, provider, model string) []byte {
	// Marshal cannot fail here: the map holds only strings and an empty map.
	raw, _ := json.Marshal(map[string]any{"event": hookEvent,
		"session_id": hookSession, "cwd": directory, "tool_name": "",
		"tool_input": map[string]any{}, "provider": provider,
		"model": model})
	return raw
}

// hookEnvironment is the environment crush gives a PreModelUse hook,
// after the process's own.
func hookEnvironment(directory, provider, model string) []string {
	return append(rashChildEnvironment(), "CRUSH=1", "AGENT=crush", "AI_AGENT=crush",
		"CRUSH_EVENT="+hookEvent, "CRUSH_SESSION_ID="+hookSession,
		"CRUSH_CWD="+directory, "CRUSH_PROJECT_DIR="+directory,
		"CRUSH_PROVIDER="+provider, "CRUSH_MODEL="+model)
}

// RunHook runs the command in a shell with the payload on its standard
// input, for at most the timeout (crush's thirty seconds when it is
// zero). A nonzero exit or a timeout is the failure, with what the hook
// wrote to its standard error as the reason.
func (readier localReadier) RunHook(ctx context.Context, command string,
	timeoutSeconds int, provider, model string) error {
	if timeoutSeconds <= nothing {
		timeoutSeconds = hookTimeoutSeconds
	}
	payload := hookPayload(readier.directory, provider, model)
	ctx, stop := context.WithTimeout(ctx,
		time.Duration(timeoutSeconds)*time.Second)
	defer stop()
	var failed bytes.Buffer
	run := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	run.Dir, run.Stdin, run.Stderr = readier.directory,
		bytes.NewReader(payload), &failed
	run.Env, run.WaitDelay = hookEnvironment(readier.directory, provider,
		model), hookGrace
	err := run.Run()
	if ctx.Err() != nil {
		return fmt.Errorf("timed out after %d seconds", timeoutSeconds)
	}
	if err == nil {
		return nil
	}
	if reason := strings.TrimSpace(failed.String()); reason != "" {
		return errors.New(reason)
	}
	return err
}

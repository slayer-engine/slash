package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"go.uber.org/mock/gomock"
)

// nativeFixtureScripts are the lanes a test starts in place of Game. Each
// is a shell program that speaks, or fails to speak, the lease protocol.
var nativeFixtureScripts = map[string]string{
	"holding":  "printf 'slash-native-ready\\n'; cat >/dev/null",
	"exited":   "exit 3",
	"waiting":  "cat >/dev/null",
	"garbage":  "printf 'xxxxxxxxxxxxxxxxxxx'; cat >/dev/null",
	"short":    "printf 'slash'; exec 1>&-; cat >/dev/null",
	"stubborn": "printf 'slash-native-ready\\n'; exec sleep 30",
	"failing":  "printf 'slash-native-ready\\n'; cat >/dev/null; exit 5",
	"leaving":  "printf 'slash-native-ready\\n'; sleep 1",
}

// nativeLeaseFixture is the command that plays the named lane.
func nativeLeaseFixture(mode string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", nativeFixtureScripts[mode])
}

// gameLaneStub puts a program named game first on the path. It admits at
// once and holds until its input closes, as Game does for a free lane.
func gameLaneStub(t *testing.T) {
	t.Helper()
	folder := t.TempDir()
	script := "#!/bin/sh\n" + nativeFixtureScripts["holding"] + "\n"
	if err := os.WriteFile(filepath.Join(folder, "game"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// modelServer answers the inventory and chat requests of a native model.
func modelServer(t *testing.T, content string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		if in.URL.Path == "/v1/models" {
			_, _ = out.Write([]byte(`{"data":[{"id":"fixture"}]}`))
			return
		}
		_, _ = out.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"` + content + `"}}]}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// useNativeHost installs a system for the native lane and restores the
// real one when the test ends.
func useNativeHost(t *testing.T, system nativeSystem) {
	t.Helper()
	restore := nativeHost
	nativeHost = system
	t.Cleanup(func() { nativeHost = restore })
}

func Example_nativeLease() {
	_ = holdNativeLease(strings.NewReader(""), os.Stdout)
	// Output: slash-native-ready
}

// TestNativeLeaseVerbIsOnlyDeclaredForTheCallingGameProcess
//
//	tests: holdNativeLease
//	behaviour: with the lease variable set the native-lease verb prints the ready line
//	added: 2026-12-09
func TestNativeLeaseVerbIsOnlyDeclaredForTheCallingGameProcess(t *testing.T) {
	t.Setenv(nativeLeaseEnvironment, "1")
	var out, stderr strings.Builder
	code := tool().RunWith([]string{nativeLeaseArgument}, strings.NewReader(""), &out, &stderr)
	if code != 0 || out.String() != nativeLeaseReady {
		t.Fatalf("lease verb exited %d, output %q, error %q", code, out.String(), stderr.String())
	}
}

// TestNativeLeaseVerbIsAbsentWithoutTheGameProcessVariable
//
//	tests: holdNativeLease
//	behaviour: without the lease variable the native-lease verb does not print the ready line
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseVerbIsOnlyDeclaredForTheCallingGameProcess
func TestNativeLeaseVerbIsAbsentWithoutTheGameProcessVariable(t *testing.T) {
	// A broken implementation that declares the verb for every caller
	// passes the positive test and prints the ready line here.
	t.Setenv(nativeLeaseEnvironment, "")
	var out, stderr strings.Builder
	tool().RunWith([]string{nativeLeaseArgument}, strings.NewReader(""), &out, &stderr)
	if strings.Contains(out.String(), nativeLeaseReady) {
		t.Fatalf("the verb was declared for an ordinary caller: %q", out.String())
	}
}

// TestNativeLeaseHoldReportsAClosedPipe
//
//	tests: holdNativeLease
//	behaviour: a ready line that cannot be written comes back as an error
//	added: 2026-12-11
func TestNativeLeaseHoldReportsAClosedPipe(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = reader.Close()
	_ = writer.Close()
	if err := holdNativeLease(strings.NewReader(""), writer); err == nil {
		t.Fatal("a closed output pipe was not reported")
	}
}

// TestNativeLeaseHoldWaitsForItsInputToClose
//
//	tests: holdNativeLease
//	behaviour: an open pipe gets the ready line and the hold ends when input ends
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseHoldReportsAClosedPipe
func TestNativeLeaseHoldWaitsForItsInputToClose(t *testing.T) {
	// A broken implementation that returns an error for any writer
	// passes the positive test and fails here.
	var out strings.Builder
	if err := holdNativeLease(strings.NewReader("held"), &out); err != nil || out.String() != nativeLeaseReady {
		t.Fatalf("hold wrote %q, %v", out.String(), err)
	}
}

// TestNativeLeaseHoldsOnlyAroundOneInference
//
//	tests: nativeWhileHeld
//	behaviour: the lane is admitted, the call answers once, and the lane exits cleanly
//	added: 2026-12-09
func TestNativeLeaseHoldsOnlyAroundOneInference(t *testing.T) {
	for range 2 {
		child := nativeLeaseFixture("holding")
		answer, err := nativeWhileHeld(t.Context(), child, func(ctx context.Context) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return "answer", nil
		})
		if err != nil || answer != "answer" || child.ProcessState == nil || !child.ProcessState.Success() {
			t.Fatalf("native lease failed to hold and release: %q, %v", answer, err)
		}
	}
}

// TestNativeLeaseReportsALaneThatFailsOnRelease
//
//	tests: nativeWhileHeld
//	behaviour: a lane that exits with a failure after the call is reported as a release error
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseHoldsOnlyAroundOneInference
func TestNativeLeaseReportsALaneThatFailsOnRelease(t *testing.T) {
	// A broken implementation that ignores the lane's exit status passes
	// the positive test and returns no error here.
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("failing"), func(context.Context) (string, error) {
		return "answer", nil
	})
	if err == nil || !strings.Contains(err.Error(), "release the native GPU lane") {
		t.Fatalf("a failed release was not reported: %v", err)
	}
}

// TestNativeLeaseDoesNotRunBeforeAdmission
//
//	tests: nativeWhileHeld
//	behaviour: a lane that exits, hangs, garbles or truncates its hello never runs the call
//	added: 2026-12-09
func TestNativeLeaseDoesNotRunBeforeAdmission(t *testing.T) {
	for _, mode := range []string{"exited", "waiting", "garbage", "short"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 750*time.Millisecond)
			defer cancel()
			called := false
			_, err := nativeWhileHeld(ctx, nativeLeaseFixture(mode), func(context.Context) (string, error) {
				called = true
				return "", nil
			})
			if called || err == nil || (mode == "waiting" && !errors.Is(err, context.DeadlineExceeded)) {
				t.Fatalf("executed before Game admission: called=%t err=%v", called, err)
			}
		})
	}
	if _, err := nativeWhileHeld(t.Context(), exec.Command("/nonexistent/lane"),
		func(context.Context) (string, error) { return "", nil }); err == nil ||
		!strings.Contains(err.Error(), "start Game's GPU lane") {
		t.Fatalf("an unstartable lane was not reported: %v", err)
	}
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	if _, err := nativeWhileHeld(cancelled, nativeLeaseFixture("holding"),
		func(context.Context) (string, error) { return "", nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled request started a lane: %v", err)
	}
}

// TestNativeLeaseRunsTheCallOnceAdmitted
//
//	tests: nativeWhileHeld
//	behaviour: an admitted lane runs the call exactly once with a live context
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseDoesNotRunBeforeAdmission
func TestNativeLeaseRunsTheCallOnceAdmitted(t *testing.T) {
	// A broken implementation that never runs the call passes the
	// positive test and fails here.
	calls := 0
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(ctx context.Context) (string, error) {
		calls++
		return "", ctx.Err()
	})
	if err != nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

// TestNativeLeaseStopsTheCallWhenGameEndsTheLane
//
//	tests: nativeWhileHeld
//	behaviour: a lane that exits during the call cancels the call and reports the loss
//	added: 2026-12-11
func TestNativeLeaseStopsTheCallWhenGameEndsTheLane(t *testing.T) {
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("leaving"), func(ctx context.Context) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(10 * time.Second):
			return "late", nil
		}
	})
	if err == nil || !strings.Contains(err.Error(), "ended during the native model") {
		t.Fatalf("the ended lane was not reported: %v", err)
	}
}

// TestNativeLeaseKeepsTheCallRunningWhileHeld
//
//	tests: nativeWhileHeld
//	behaviour: a lane that stays up lets a slow call finish with its answer
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseStopsTheCallWhenGameEndsTheLane
func TestNativeLeaseKeepsTheCallRunningWhileHeld(t *testing.T) {
	// A broken implementation that cancels every call after a moment
	// passes the positive test and loses the answer here.
	answer, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(ctx context.Context) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(1200 * time.Millisecond):
			return "slow answer", nil
		}
	})
	if err != nil || answer != "slow answer" {
		t.Fatalf("answer %q, error %v", answer, err)
	}
}

// TestNativeLeaseKillsALaneGameDoesNotRelease
//
//	tests: nativeWhileHeld
//	behaviour: a lane that outlives the grace period is killed and the failure is reported
//	added: 2026-12-11
func TestNativeLeaseKillsALaneGameDoesNotRelease(t *testing.T) {
	started := time.Now()
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("stubborn"), func(context.Context) (string, error) {
		return "answer", nil
	})
	if err == nil || !strings.Contains(err.Error(), "not released by Game") || time.Since(started) < nativeLeaseGrace {
		t.Fatalf("the stuck lane was not killed after the grace period: %v", err)
	}
}

// TestNativeLeaseReleasesAtOnceWhenGameExits
//
//	tests: nativeWhileHeld
//	behaviour: a lane that exits when released returns well inside the grace period
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseKillsALaneGameDoesNotRelease
func TestNativeLeaseReleasesAtOnceWhenGameExits(t *testing.T) {
	// A broken implementation that always waits out the grace period
	// passes the positive test and is slow here.
	started := time.Now()
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(context.Context) (string, error) {
		return "answer", nil
	})
	if err != nil || time.Since(started) >= nativeLeaseGrace {
		t.Fatalf("release took %v: %v", time.Since(started), err)
	}
}

// TestNativeLeaseRefusesWhenTheSystemCannotOpenAPipe
//
//	tests: nativeWhileHeld, operatingSystem.Pipe
//	behaviour: a system that fails the first or the second pipe stops the lane before it starts
//	added: 2026-12-11
func TestNativeLeaseRefusesWhenTheSystemCannotOpenAPipe(t *testing.T) {
	broken := errors.New("no pipes left")
	for _, afterFirst := range []bool{false, true} {
		system := NewMocknativeSystem(gomock.NewController(t))
		if afterFirst {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			system.EXPECT().Pipe().Return(reader, writer, nil)
		}
		system.EXPECT().Pipe().Return(nil, nil, broken)
		useNativeHost(t, system)
		_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(context.Context) (string, error) {
			t.Error("the call ran without a lane")
			return "", nil
		})
		if !errors.Is(err, broken) {
			t.Fatalf("pipe failure (second=%t) was not reported: %v", afterFirst, err)
		}
	}
}

// TestNativeLeaseWorksOverPipesTheSystemOpens
//
//	tests: nativeWhileHeld, operatingSystem.Pipe
//	behaviour: a system that opens its pipes carries a whole lease from hello to release
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseRefusesWhenTheSystemCannotOpenAPipe
func TestNativeLeaseWorksOverPipesTheSystemOpens(t *testing.T) {
	// A broken implementation that refuses whatever the system gives it
	// passes the positive test and returns an error here.
	system := NewMocknativeSystem(gomock.NewController(t))
	system.EXPECT().Pipe().DoAndReturn(os.Pipe).Times(2)
	useNativeHost(t, system)
	answer, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(context.Context) (string, error) {
		return "answer", nil
	})
	if err != nil || answer != "answer" {
		t.Fatalf("answer %q, error %v", answer, err)
	}
}

// TestNativeGPULaneRefusesWithoutAnExecutable
//
//	tests: inNativeGPULane, operatingSystem.Executable
//	behaviour: a system that cannot name the running program stops the lane with a plain error
//	added: 2026-12-11
func TestNativeGPULaneRefusesWithoutAnExecutable(t *testing.T) {
	system := NewMocknativeSystem(gomock.NewController(t))
	system.EXPECT().Executable().Return("", errors.New("no path"))
	useNativeHost(t, system)
	_, err := inNativeGPULane(t.Context(), nil, func(context.Context) (string, error) { return "", nil })
	if err == nil || !strings.Contains(err.Error(), "locate Slash") {
		t.Fatalf("a missing executable was not reported: %v", err)
	}
}

// TestNativeGPULaneRunsTheCallInsideGamesLane
//
//	tests: inNativeGPULane
//	behaviour: with the program found and Game admitting, the call runs and answers
//	added: 2026-12-11
//	anti-test of: TestNativeGPULaneRefusesWithoutAnExecutable
func TestNativeGPULaneRunsTheCallInsideGamesLane(t *testing.T) {
	// A broken implementation that always reports a missing executable
	// passes the positive test and returns an error here.
	gameLaneStub(t)
	answer, err := inNativeGPULane(t.Context(), nil, func(context.Context) (string, error) { return "inside", nil })
	if err != nil || answer != "inside" {
		t.Fatalf("answer %q, error %v", answer, err)
	}
}

// TestNativeAskUsesTheGameLaneForTheDefaultCall
//
//	tests: shell.nativeAsk, askNativeModel
//	behaviour: with no replacement the model is asked inside Game's lane and its reply returned
//	added: 2026-12-11
func TestNativeAskUsesTheGameLaneForTheDefaultCall(t *testing.T) {
	gameLaneStub(t)
	server := modelServer(t, "ok")
	target, err := nativeModelTarget(server.URL, "fixture", 100)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := (&shell{}).nativeAsk(nil)(t.Context(), target, "instruction", map[string]string{"brief": "x"})
	if err != nil || reply != "ok" {
		t.Fatalf("reply %q, error %v", reply, err)
	}
}

// TestNativeAskUsesAnInstalledReplacement
//
//	tests: shell.nativeAsk
//	behaviour: an installed model call is returned as it is, and no lane is started
//	added: 2026-12-11
//	anti-test of: TestNativeAskUsesTheGameLaneForTheDefaultCall
func TestNativeAskUsesAnInstalledReplacement(t *testing.T) {
	// A broken implementation that ignores the replacement passes the
	// positive test and would reach for a lane (none is on the path).
	t.Setenv("PATH", t.TempDir())
	inside := &shell{nativeModelCall: func(context.Context, rashTarget, string, any) (string, error) {
		return "replaced", nil
	}}
	reply, err := inside.nativeAsk(nil)(t.Context(), rashTarget{}, "", nil)
	if err != nil || reply != "replaced" {
		t.Fatalf("reply %q, error %v", reply, err)
	}
}

// TestGameNativeModellerCompletesInsideTheLane
//
//	tests: gameNativeModeller.Complete
//	behaviour: a completion is run by the base modeller while the lane is held
//	added: 2026-12-11
func TestGameNativeModellerCompletesInsideTheLane(t *testing.T) {
	gameLaneStub(t)
	base := mocks.NewMockModeller(gomock.NewController(t))
	base.EXPECT().Complete(gomock.Any(), "instruction", "request").Return("completed", nil)
	reply, err := gameNativeModeller{base: base}.Complete(t.Context(), "instruction", "request")
	if err != nil || reply != "completed" {
		t.Fatalf("reply %q, error %v", reply, err)
	}
}

// TestGameNativeModellerReturnsTheBaseError
//
//	tests: gameNativeModeller.Complete
//	behaviour: a base failure comes back as its own error and not as a reply
//	added: 2026-12-11
//	anti-test of: TestGameNativeModellerCompletesInsideTheLane
func TestGameNativeModellerReturnsTheBaseError(t *testing.T) {
	// A broken implementation that swallows the base error passes the
	// positive test and returns no error here.
	gameLaneStub(t)
	broken := errors.New("model down")
	base := mocks.NewMockModeller(gomock.NewController(t))
	base.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("", broken)
	if _, err := (gameNativeModeller{base: base}).Complete(t.Context(), "i", "r"); !errors.Is(err, broken) {
		t.Fatalf("the base error was lost: %v", err)
	}
}

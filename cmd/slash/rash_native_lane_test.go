package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const nativeFixtureLease = "SLASH_TEST_NATIVE_LEASE"

func Example_nativeLease() {
	_ = holdNativeLease(strings.NewReader(""), os.Stdout)
	// Output: slash-native-ready
}

func TestNativeLeaseVerbIsOnlyDeclaredForTheCallingGameProcess(t *testing.T) {
	t.Setenv(nativeLeaseEnvironment, "1")
	var out, stderr strings.Builder
	code := tool().RunWith([]string{nativeLeaseArgument}, strings.NewReader(""), &out, &stderr)
	if code != 0 || out.String() != nativeLeaseReady {
		t.Fatalf("lease verb exited %d, output %q, error %q", code, out.String(), stderr.String())
	}
}

func TestNativeLeaseHelper(t *testing.T) {
	switch os.Getenv(nativeFixtureLease) {
	case "holding":
		if err := holdNativeLease(os.Stdin, os.Stdout); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "exited":
		os.Exit(3)
	case "waiting":
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	default:
		t.Skip("helper process only")
	}
}

func nativeLeaseFixture(mode string) *exec.Cmd {
	child := exec.Command(os.Args[0], "-test.run=^TestNativeLeaseHelper$")
	child.Env = append(os.Environ(), nativeFixtureLease+"="+mode)
	return child
}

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

func TestNativeLeaseDoesNotRunBeforeAdmission(t *testing.T) {
	for _, mode := range []string{"exited", "waiting"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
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
}

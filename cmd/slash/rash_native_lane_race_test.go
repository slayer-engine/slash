package main

import (
	"context"
	"os"
	"strings"
	"syscall"
	"testing"

	"go.uber.org/mock/gomock"
)

// hostWithPipes installs a system whose pipes are real ones. When keepOpen
// is set it also holds a second write end of the lane's reply pipe, so the
// reply pipe never reaches its end and only the lane's exit can happen.
func hostWithPipes(t *testing.T, keepOpen bool) {
	t.Helper()
	system := NewMocknativeSystem(gomock.NewController(t))
	system.EXPECT().Executable().Return("slash", nil).AnyTimes()
	calls := 0
	system.EXPECT().Pipe().DoAndReturn(func() (*os.File, *os.File, error) {
		calls++
		reader, writer, err := os.Pipe()
		if err != nil || calls != 2 || !keepOpen {
			return reader, writer, err
		}
		duplicate, err := syscall.Dup(int(writer.Fd()))
		if err != nil {
			return nil, nil, err
		}
		held := os.NewFile(uintptr(duplicate), "held reply end")
		t.Cleanup(func() { _ = held.Close() })
		return reader, writer, nil
	}).AnyTimes()
	useNativeHost(t, system)
}

// TestNativeLeaseReportsALaneThatExitsBeforeTheModel
//
//	tests: nativeWhileHeld
//	behaviour: a lane that exits while its hello is still awaited reports that it left before the model
//	added: 2026-12-11
func TestNativeLeaseReportsALaneThatExitsBeforeTheModel(t *testing.T) {
	hostWithPipes(t, true)
	called := false
	_, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("exited"), func(context.Context) (string, error) {
		called = true
		return "", nil
	})
	if called || err == nil || !strings.Contains(err.Error(), "exited before the native model") {
		t.Fatalf("called=%t err=%v", called, err)
	}
}

// TestNativeLeaseRunsTheModelWhenTheLaneStaysUp
//
//	tests: nativeWhileHeld
//	behaviour: with the same pipes, a lane that says hello and holds runs the call and answers
//	added: 2026-12-11
//	anti-test of: TestNativeLeaseReportsALaneThatExitsBeforeTheModel
func TestNativeLeaseRunsTheModelWhenTheLaneStaysUp(t *testing.T) {
	// A broken implementation that reports every lane as gone before
	// the model passes the positive test and fails here.
	hostWithPipes(t, true)
	answer, err := nativeWhileHeld(t.Context(), nativeLeaseFixture("holding"), func(context.Context) (string, error) {
		return "answered", nil
	})
	if err != nil || answer != "answered" {
		t.Fatalf("answer %q, %v", answer, err)
	}
}

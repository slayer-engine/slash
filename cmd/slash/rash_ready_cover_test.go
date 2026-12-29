package main

import (
	"strings"
	"testing"
)

// The hook timeouts and sleeps of the real-hook tests, in seconds.
const (
	hookShortTimeout = 1  // chosen: the shortest timeout the hook takes
	hookLongSleep    = 30 // chosen: far past the short timeout
)

// TestAnAddressOutsideThisMachineOrNotAnAddressIsNotAnAnswer
//
//	tests: localReadier.Answers
//	behaviour: a base that is not loopback or not a URL is said not to answer, with no request sent
//	added: 2026-12-11
//	anti-test of: TestAnyHTTPReplyIsAnAnswerAndNoListenerIsNot
func TestAnAddressOutsideThisMachineOrNotAnAddressIsNotAnAnswer(t *testing.T) {
	// An Answers that asks any address passes the positive and sends a
	// request to a documentation address here.
	readier := localReadier{}
	for _, base := range []string{"http://203.0.113.1:8080", "http://127.0.0.1:%zz"} {
		if readier.Answers(t.Context(), base) {
			t.Errorf("%q was said to answer", base)
		}
	}
}

// TestAHookThatRunsPastItsTimeoutIsTimedOut
//
//	tests: localReadier.RunHook
//	behaviour: a hook still running at its timeout fails with the seconds it was given
//	added: 2026-12-11
func TestAHookThatRunsPastItsTimeoutIsTimedOut(t *testing.T) {
	readier := localReadier{directory: t.TempDir()}
	err := readier.RunHook(t.Context(), "sleep 30", hookShortTimeout, "p", "m")
	if err == nil || !strings.Contains(err.Error(), "timed out after 1 seconds") {
		t.Errorf("got %v", err)
	}
}

// TestAHookThatExitsNonzeroWithNoMessageGivesTheExitError
//
//	tests: localReadier.RunHook
//	behaviour: a hook that fails quickly and says nothing gives its exit error and not a timeout
//	added: 2026-12-11
//	anti-test of: TestAHookThatRunsPastItsTimeoutIsTimedOut
func TestAHookThatExitsNonzeroWithNoMessageGivesTheExitError(t *testing.T) {
	// A runner that calls every failure a timeout passes the positive and
	// says so here.
	readier := localReadier{directory: t.TempDir()}
	err := readier.RunHook(t.Context(), "exit 3", hookLongSleep, "p", "m")
	if err == nil || strings.Contains(err.Error(), "timed out") ||
		!strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("got %v", err)
	}
}

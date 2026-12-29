package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestAReplayFileThatWillNotReadIsARefusal
//
//	tests: replayAnswerer
//	behaviour: a replay path that is not a file gives the will-not-read refusal and no answerer
//	added: 2026-12-11
func TestAReplayFileThatWillNotReadIsARefusal(t *testing.T) {
	got, err := replayAnswerer(filepath.Join(t.TempDir(), "gone.jsonl"))
	failWith(t, err, "the replay file will not read")
	if got != nil {
		t.Errorf("got an answerer %+v", got)
	}
}

// TestAReplayThatIsNotRecordedRepliesIsRefusedByTheModelPackage
//
//	tests: replayAnswerer
//	behaviour: a replay file that reads but holds no recorded replies is refused with its own message
//	added: 2026-12-11
//	anti-test of: TestAReplayFileThatWillNotReadIsARefusal
func TestAReplayThatIsNotRecordedRepliesIsRefusedByTheModelPackage(t *testing.T) {
	// A loader that reports every failure as a file that will not read
	// passes the positive and says so here.
	dir := t.TempDir()
	put(t, dir, "bad.jsonl", "this is not a recording\n")
	got, err := replayAnswerer(filepath.Join(dir, "bad.jsonl"))
	if err == nil || got != nil ||
		strings.Contains(err.Error(), "will not read") {
		t.Errorf("got %+v, %v", got, err)
	}
}

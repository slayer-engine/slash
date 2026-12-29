package edits_test

import (
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/model"
)

// otherElapsed is a time that is not the fixture's.
const otherElapsed = 14200 * time.Millisecond

// TestElapsedIsTheTimeTheReplyTook
//
//	tests: Session.Ask, Turn.Elapsed
//	behaviour: a turn reports the time its reply said the model took
//	added: 2026-12-09
func TestElapsedIsTheTimeTheReplyTook(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	turn := rig.ask(session, appliedScript(t, first, document(t, secondScene)))
	if want := replayMillis * time.Millisecond; turn.Elapsed() != want {
		t.Errorf("elapsed %v, want %v", turn.Elapsed(), want)
	}
}

// TestElapsedIsTheRepliesAndNotAFixedTime
//
//	tests: Session.Ask, Turn.Elapsed
//	behaviour: a reply that took another time gives a turn that reports that other time
//	added: 2026-12-09
//	anti-test of: TestElapsedIsTheTimeTheReplyTook
func TestElapsedIsTheRepliesAndNotAFixedTime(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	play := appliedScript(t, first, document(t, secondScene))
	var err error
	play.reply, err = model.NewReply(raw(replyRaw), checkpointName,
		otherElapsed)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	turn, err := rig.attempt(session, play)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if turn.Elapsed() != otherElapsed {
		t.Errorf("elapsed %v, want %v", turn.Elapsed(), otherElapsed)
	}
}

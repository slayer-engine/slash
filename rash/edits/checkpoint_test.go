package edits_test

import (
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/model"
)

// otherCheckpoint is a checkpoint name that is not the fixture's.
const otherCheckpoint = "bonsai@2"

// TestCheckpointNamesWhatAnswered
//
//	tests: Session.Ask, Turn.Checkpoint
//	behaviour: a turn names the checkpoint its reply came from
//	added: 2026-12-09
func TestCheckpointNamesWhatAnswered(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	turn := rig.ask(session, appliedScript(t, first, document(t, secondScene)))
	if turn.Checkpoint() != checkpointName {
		t.Errorf("checkpoint %q, want %q", turn.Checkpoint(), checkpointName)
	}
}

// TestCheckpointIsTheRepliesAndNotAFixedName
//
//	tests: Session.Ask, Turn.Checkpoint
//	behaviour: a reply from another checkpoint gives a turn that names that other checkpoint
//	added: 2026-12-09
//	anti-test of: TestCheckpointNamesWhatAnswered
func TestCheckpointIsTheRepliesAndNotAFixedName(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	play := appliedScript(t, first, document(t, secondScene))
	var err error
	play.reply, err = model.NewReply(raw(replyRaw), otherCheckpoint,
		replayMillis*time.Millisecond)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	turn, err := rig.attempt(session, play)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if turn.Checkpoint() != otherCheckpoint {
		t.Errorf("checkpoint %q, want %q", turn.Checkpoint(), otherCheckpoint)
	}
}

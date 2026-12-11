package edits_test

import (
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/model"
)

// otherCheckpoint is a checkpoint name that is not the fixture's.
const otherCheckpoint = "bonsai@2"

func TestCheckpointNamesWhatAnswered(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	turn := rig.ask(session, appliedScript(t, first, document(t, secondScene)))
	if turn.Checkpoint() != checkpointName {
		t.Errorf("checkpoint %q, want %q", turn.Checkpoint(), checkpointName)
	}
}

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

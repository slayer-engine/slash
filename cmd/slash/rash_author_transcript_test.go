package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// TestAnAuthorTurnIsKeptAsAskedAndAnsweredAndAFailedOneIsNot
//
//	tests: rashSession.authorCompletion
//	behaviour: the trace holds the system, user and reply of a good turn and nothing for a failed one
//	added: 2026-12-11
func TestAnAuthorTurnIsKeptAsAskedAndAnsweredAndAFailedOneIsNot(t *testing.T) {
	chat, model, _, _ := opened(t)
	var trace []sceneAuthorTurn
	chat.trace = &trace
	model.EXPECT().Complete(gomock.Any(), "system", "user").Return("reply", nil)
	model.EXPECT().Complete(gomock.Any(), "system", "again").Return("", errors.New("down"))
	reply, err := chat.authorCompletion(t.Context(), model, "system", "user")
	if err != nil || reply != "reply" || len(trace) != 1 ||
		trace[0] != (sceneAuthorTurn{System: "system", User: "user", Reply: "reply"}) {
		t.Fatalf("got %q, %v, %+v", reply, err, trace)
	}
	if _, err := chat.authorCompletion(t.Context(), model, "system", "again"); err == nil || len(trace) != 1 {
		t.Fatalf("a failed turn was kept: %v, %+v", err, trace)
	}
}

// TestAModelThatKnowsItsOwnTurnWritesItIntoTheTrace
//
//	tests: rashSession.authorCompletion
//	behaviour: a model that transcribes itself has its own turn kept in place of the generic one
//	added: 2026-12-11
//	anti-test of: TestAnAuthorTurnIsKeptAsAskedAndAnsweredAndAFailedOneIsNot
func TestAModelThatKnowsItsOwnTurnWritesItIntoTheTrace(t *testing.T) {
	// A session that kept only the generic turn passes the positive test
	// and fails here.
	chat, _, _, _ := opened(t)
	var trace []sceneAuthorTurn
	chat.trace = &trace
	native := NewMockAuthorTranscriber(gomock.NewController(t))
	native.EXPECT().Complete(gomock.Any(), "system", "user").Return("reply", nil)
	native.EXPECT().Transcribe(sceneAuthorTurn{System: "system", User: "user", Reply: "reply"}, "user").
		Return(sceneAuthorTurn{System: "native", User: "user", Reply: "reply", TokenLimit: 5})
	if _, err := chat.authorCompletion(t.Context(), native, "system", "user"); err != nil {
		t.Fatal(err)
	}
	if len(trace) != 1 || trace[0].System != "native" || trace[0].TokenLimit != 5 {
		t.Fatalf("got %+v", trace)
	}
}

// TestTheNativeAuthorTranscribesItsPromptAndItsTokenLimit
//
//	tests: mlxSceneAuthor.Transcribe
//	behaviour: without a studio the turn carries the native instruction, prompt and 720 tokens
//	added: 2026-12-11
func TestTheNativeAuthorTranscribesItsPromptAndItsTokenLimit(t *testing.T) {
	turn := mlxSceneAuthor{instruction: "native"}.Transcribe(sceneAuthorTurn{System: "generic", User: "words"}, "words")
	if turn.System != "native" || turn.TokenLimit != 720 || turn.Contract != "" || turn.AnchorSHA != "" ||
		turn.RawPrefix != mlxScenePrompt("native", "words") {
		t.Fatalf("got %+v", turn)
	}
}

// TestTheNativeStudioAuthorTranscribesItsAnchorAndShorterLimit
//
//	tests: mlxSceneAuthor.Transcribe
//	behaviour: with a studio the turn also names the subjects contract, the anchor digest and 384 tokens
//	added: 2026-12-11
//	anti-test of: TestTheNativeAuthorTranscribesItsPromptAndItsTokenLimit
func TestTheNativeStudioAuthorTranscribesItsAnchorAndShorterLimit(t *testing.T) {
	// An author that ignored its studio passes the positive test and fails here.
	author := mlxSceneAuthor{instruction: "native", studio: &studioAnchor{digest: "abc"}}
	turn := author.Transcribe(sceneAuthorTurn{}, "words")
	if turn.TokenLimit != 384 || turn.Contract != studioSubjectsContract || turn.AnchorSHA != "abc" {
		t.Fatalf("got %+v", turn)
	}
}

// rejectedSession is a session holding one attempted turn.
func rejectedSession(t *testing.T) (rashSession, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	turns := []sceneAuthorTurn{{System: "s", User: "u", Reply: "r"}}
	return rashSession{trace: &turns, renders: t.TempDir(), out: &out,
		target: rashTarget{model: "fixture"}}, &out
}

// TestRejectedTurnsAreKeptWithTheBriefAndTheRefusal
//
//	tests: rashSession.saveRejectedTurns
//	behaviour: attempted turns and the refusal are saved under native-attempts and the path is said
//	added: 2026-12-11
func TestRejectedTurnsAreKeptWithTheBriefAndTheRefusal(t *testing.T) {
	chat, out := rejectedSession(t)
	if err := chat.saveRejectedTurns("a brief", errors.New("refused here")); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(strings.TrimPrefix(out.String(), "Local author diagnostic"))
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "refused here") || !strings.Contains(string(raw), "a brief") ||
		filepath.Base(path) != wholeSceneReceipt || !strings.HasPrefix(path, filepath.Join(chat.renders, "native-attempts")) {
		t.Fatalf("saved %q at %q: %v", raw, path, err)
	}
	empty := rashSession{out: out, renders: t.TempDir()}
	if err := empty.saveRejectedTurns("a brief", errors.New("refused")); err != nil {
		t.Fatalf("a session with no trace saved something: %v", err)
	}
}

// TestEachDiskStepThatRefusesStopsTheDiagnosticAndSaysNothing
//
//	tests: rashSession.saveRejectedTurns
//	behaviour: a folder, temporary folder, encoding or file write that refuses is given back unsaid
//	added: 2026-12-11
//	anti-test of: TestRejectedTurnsAreKeptWithTheBriefAndTheRefusal
func TestEachDiskStepThatRefusesStopsTheDiagnosticAndSaysNothing(t *testing.T) {
	// A saver that ignored the disk's errors and printed a path anyway passes
	// the positive test and fails here.
	for _, method := range []string{"MkdirAll", "MkdirTemp", "MarshalIndent", "WriteFile"} {
		t.Run(method, func(t *testing.T) {
			refusingDisk(t, method, 1)
			chat, out := rejectedSession(t)
			if err := chat.saveRejectedTurns("a brief", errors.New("refused")); !errors.Is(err, errReceiptDiskRefused) {
				t.Fatalf("got %v", err)
			}
			if out.Len() != 0 {
				t.Fatalf("said %q", out.String())
			}
		})
	}
}

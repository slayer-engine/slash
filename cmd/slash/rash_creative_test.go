package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

func creativeFixture(t *testing.T) (*loopRig, func(string)) {
	t.Helper()
	noSettings(t)
	dir := t.TempDir()
	put(t, dir, "original.yaml", string(sets.ClayBall()))
	inputs, err := readInputs(dir, &loopOptions{scene: "original.yaml"}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	chat, model, drawer, _ := opened(t)
	rig.loop.localSketch = func() (rashSession, string, error) { return chat, "fixture-local", nil }
	respond := func(words string) {
		candidate := clayBall(t)
		candidate["scene"].(map[string]any)["name"] = "warmer clay"
		model.EXPECT().Complete(gomock.Any(), "instruction", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
				wants(t, prompt, "Source scene set (YAML)", words, "clay ball")
				return answerJSON(t, candidate, nil), nil
			})
		rig.assesses()
		drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	}
	return rig, respond
}

// TestOrdinaryVisualRequestWaitsForAcceptAndCanBeUndone
//
//	tests: rashLoop.proposeCreative, rashLoop.acceptCreative
//	behaviour: a visual request is only a proposal until accept, then one turn that undo and redo move
//	added: 2026-12-09
func TestOrdinaryVisualRequestWaitsForAcceptAndCanBeUndone(t *testing.T) {
	rig, respond := creativeFixture(t)
	const words = "Can you make the light warmer?"
	respond(words)
	original := rig.loop.session.Document().Hash()
	rig.loop.command(t.Context(), words)
	wants(t, rig.out.String(), "Trying a local sketch", "Structural changes", "scene.name", "accept", "discard")
	if n := len(rig.loop.session.Turns()); n != 0 || rig.loop.session.Document().Hash() != original {
		t.Fatalf("proposal changed the working scene or created a turn: %d", n)
	}
	rig.loop.command(t.Context(), "accept")
	accepted := rig.loop.session.Document().Hash()
	if n := len(rig.loop.session.Turns()); n != 1 || accepted == original {
		t.Fatalf("accept did not apply one turn: %d", n)
	}
	wants(t, rig.out.String(), "Applied sketch as turn 1", "undo")
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != original {
		t.Fatalf("undo did not restore the exact set: %v", err)
	}
	if err := rig.loop.session.Redo(); err != nil || rig.loop.session.Document().Hash() != accepted {
		t.Fatalf("redo did not restore the exact proposal: %v", err)
	}
}

// TestCreativeProposalRejectsChangedWorkingSource
//
//	tests: rashLoop.acceptCreative
//	behaviour: a proposal made before a hand edit is refused at accept and the hand edit stays
//	added: 2026-12-09
//	anti-test of: TestOrdinaryVisualRequestWaitsForAcceptAndCanBeUndone
func TestCreativeProposalRejectsChangedWorkingSource(t *testing.T) {
	rig, respond := creativeFixture(t)
	const words = "Make the lighting feel like dusk"
	respond(words)
	rig.loop.command(t.Context(), words)
	scene := string(sets.ClayBall())
	manual := []byte(strings.ReplaceAll(scene, "clay ball", "by hand"))
	working := filepath.Join(rig.folder, edits.SceneFile)
	if err := os.WriteFile(working, manual, 0o600); err != nil {
		t.Fatal(err)
	}
	rig.loop.command(t.Context(), "accept")
	wants(t, rig.out.String(), "working set changed", "Ask again")
	after, err := os.ReadFile(working)
	if err != nil || string(after) != string(manual) || len(rig.loop.session.Turns()) != 0 {
		t.Fatalf("stale proposal overwrote a hand edit or gained a turn: %v", err)
	}
}

// TestCreativeProposalCanBeDiscarded
//
//	tests: rashLoop.discardCreative, rashLoop.acceptCreative
//	behaviour: a discarded proposal is gone, and accepting afterwards says there is none
//	added: 2026-12-09
func TestCreativeProposalCanBeDiscarded(t *testing.T) {
	rig, respond := creativeFixture(t)
	const words = "Put a building on the beach"
	respond(words)
	rig.loop.command(t.Context(), words)
	rig.loop.command(t.Context(), "discard")
	rig.loop.command(t.Context(), "accept")
	wants(t, rig.out.String(), "Discarded", "There is no sketch proposal")
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("discarded proposal became a turn")
	}
}

// TestCreativeOffersExamplesAndPreservesExplicitFailures
//
//	tests: vagueVisualRequest, rashLoop.proposeCreative
//	behaviour: vague words get examples and explicit checked requests keep their own refusals
//	added: 2026-12-09
func TestCreativeOffersExamplesAndPreservesExplicitFailures(t *testing.T) {
	rig, _ := creativeFixture(t)
	for _, words := range []string{"help me", "halve the exposure if it is too bright", "Set the film width to 320", "What is the renderer?"} {
		rig.loop.command(t.Context(), words)
	}
	wants(t, rig.out.String(), "Try a visual change", "make the light warmer", "missed conditional edits", "no checkpoint is configured")
	if strings.Contains(rig.out.String(), "Trying a local sketch") {
		t.Fatal("ambiguous or explicit checked requests fell through")
	}
}

// TestCreativeSecondRequestCannotAcceptAnEarlierProposalOnFailure
//
//	tests: rashLoop.proposeCreative, rashLoop.acceptCreative
//	behaviour: a failed second request drops the first proposal so accept applies nothing
//	added: 2026-12-09
//	anti-test of: TestCreativeOffersExamplesAndPreservesExplicitFailures
func TestCreativeSecondRequestCannotAcceptAnEarlierProposalOnFailure(t *testing.T) {
	rig, respond := creativeFixture(t)
	const first = "Make the key light warmer"
	respond(first)
	rig.loop.command(t.Context(), first)
	rig.loop.localSketch = func() (rashSession, string, error) {
		return rashSession{}, "", errors.New("local model is unavailable")
	}
	rig.loop.command(t.Context(), "Make it feel like dusk")
	rig.loop.command(t.Context(), "accept")
	wants(t, rig.out.String(), "Set aside the earlier sketch proposal", "local model is unavailable", "There is no sketch proposal to accept")
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("accept applied a superseded proposal")
	}
}

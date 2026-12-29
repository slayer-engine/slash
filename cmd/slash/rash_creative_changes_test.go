package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"go.uber.org/mock/gomock"
)

// TestAProposalThatChangesNothingIsRefused
//
//	tests: rashLoop.proposeCreative
//	behaviour: an answer equal to the source is refused as no change and nothing is pending
//	added: 2026-12-11
func TestAProposalThatChangesNothingIsRefused(t *testing.T) {
	rig, _, model, _ := creativeRig(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "proposed no changes")
	if rig.loop.pending != nil {
		t.Error("a sketch with no change is pending")
	}
}

// TestAProposalThatRenamesTheSceneIsAChange
//
//	tests: rashLoop.proposeCreative
//	behaviour: an answer that renames the scene is a change and is pending
//	added: 2026-12-11
//	anti-test of: TestAProposalThatChangesNothingIsRefused
func TestAProposalThatRenamesTheSceneIsAChange(t *testing.T) {
	// A proposal that refuses every answer passes the positive and
	// fails this.
	rig, _, model, drawer := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "make the light warmer")
	if rig.loop.pending == nil || strings.Contains(rig.out.String(),
		"proposed no changes") {
		t.Errorf("pending %v: %s", rig.loop.pending, rig.out)
	}
}

// TestAProposalNeedsTheWorkingSetFile
//
//	tests: rashLoop.proposeCreative
//	behaviour: with the working set file gone the error is said and the model is not asked
//	added: 2026-12-11
func TestAProposalNeedsTheWorkingSetFile(t *testing.T) {
	rig, _, _, _ := creativeRig(t)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	err := rig.loop.proposeCreative(t.Context(), "make the light warmer")
	if err == nil {
		t.Fatal("a proposal was made without a working set")
	}
}

// TestAProposalSendsTheWorkingSetFileToTheModel
//
//	tests: rashLoop.proposeCreative
//	behaviour: the model is sent the working set file as it is, with the request
//	added: 2026-12-11
//	anti-test of: TestAProposalNeedsTheWorkingSetFile
func TestAProposalSendsTheWorkingSetFileToTheModel(t *testing.T) {
	// A proposal that never reads the file passes the positive and sends
	// no source here.
	rig, _, model, drawer := creativeRig(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, "Source scene set (YAML)", "clay ball",
				"make the light warmer")
			return goodAnswer(t, nil), nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue).AnyTimes()
	rig.loop.command(t.Context(), "make the light warmer")
}

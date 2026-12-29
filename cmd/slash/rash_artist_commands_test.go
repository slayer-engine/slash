package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// TestRashDescribesTheWorkingSetWithoutAModelCall
//
//	tests: rashLoop.artistCommand, rashLoop.describeScene
//	behaviour: a question about the scene reads names and framing from the set and adds no turn
//	added: 2026-12-09
func TestRashDescribesTheWorkingSetWithoutAModelCall(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), "What’s in the scene?")
	for _, want := range []string{"Working set", rig.folder, "Cameras (3)", "front", "profile", "Field of view"} {
		if !strings.Contains(rig.out.String(), want) {
			t.Errorf("scene readout omitted %q: %s", want, rig.out)
		}
	}
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("asking about the scene created an edit")
	}
}

// TestRashRequestsFinalForExactlyTheWorkingSet
//
//	tests: rashLoop.artistCommand
//	behaviour: the render words send the working set to the runner, and an edit is not render words
//	added: 2026-12-09
func TestRashRequestsFinalForExactlyTheWorkingSet(t *testing.T) {
	rig := newRig(t)
	var submitted string
	rig.loop.runFinal = func(_ context.Context, path string) error {
		submitted = path
		return errors.New("render queue unavailable")
	}
	rig.loop.command(t.Context(), "Render it!")
	if submitted != filepath.Join(rig.folder, edits.SceneFile) || !strings.Contains(rig.out.String(), "render queue unavailable") {
		t.Errorf("submitted %q, response %q", submitted, rig.out)
	}
	if rig.loop.artistCommand(t.Context(), "render it with more light on the ball") {
		t.Fatal("a creative edit incorrectly started the final render")
	}
}

// TestRashAuthorPromptCanExplainItselfAfterABlankLine
//
//	tests: rashSession.prompts
//	behaviour: at a terminal a blank line is skipped and a help question gets the prompt's help
//	added: 2026-12-09
func TestRashAuthorPromptCanExplainItselfAfterABlankLine(t *testing.T) {
	chat, _, _, out := opened(t)
	chat.terminal = true
	read := scripted(strings.NewReader("\nwhat can I do here?\nexit\n"), out)
	chat.prompts(t.Context(), read, "rash> ")
	wants(t, out.String(), "Describe a scene to sketch", "clay ball", "set path")
}

// TestRashFinalWaitsForTheArtistToChooseAPendingSketch
//
//	tests: rashLoop.artistCommand
//	behaviour: with a sketch pending, the render words queue nothing and discard drops the sketch
//	added: 2026-12-09
func TestRashFinalWaitsForTheArtistToChooseAPendingSketch(t *testing.T) {
	rig := newRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.runFinal = func(context.Context, string) error {
		t.Fatal("queued a final before the artist chose the scene")
		return nil
	}
	rig.loop.command(t.Context(), "render it")
	wants(t, rig.out.String(), "accept or discard")
	rig.loop.command(t.Context(), "never mind")
	if rig.loop.pending != nil {
		t.Fatal("discard left a pending sketch")
	}
}

// TestRashAdviceQuestionLeavesThePictureAndPendingChoiceAlone
//
//	tests: rashLoop.sceneAdvice, rashLoop.artistCommand
//	behaviour: a how question about light gets light advice and changes nothing, a polite edit is not one
//	added: 2026-12-09
func TestRashAdviceQuestionLeavesThePictureAndPendingChoiceAlone(t *testing.T) {
	rig := newRig(t)
	before := rig.loop.session.Document().Hash()
	proposal := &edits.Revision{}
	rig.loop.pending = proposal
	rig.loop.command(t.Context(), "How could I make the lighting softer?")
	wants(t, rig.out.String(), "Cameras", "try", "fill light")
	if rig.loop.session.Document().Hash() != before || rig.loop.pending != proposal || len(rig.loop.session.Turns()) != 0 {
		t.Fatal("a discussion question changed the scene or its pending proposal")
	}
	if rig.loop.artistCommand(t.Context(), "Can you add two balls?") {
		t.Fatal("a polite edit was treated as a discussion question")
	}
}

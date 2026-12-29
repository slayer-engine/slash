package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// The numbers of spheres the readout tests name.
const (
	fewSpheres  = 2 // chosen: under the six names a readout lists
	manySpheres = 8 // chosen: two more than the six a readout lists
	nameLimit6  = 6 // the longest list of names a readout gives
)

// sphereSet is a set document that names count spheres.
func sphereSet(t *testing.T, count int) *setdoc.Document {
	t.Helper()
	var source strings.Builder
	source.WriteString("scene:\n  world:\n    spheres:\n")
	for number := range count {
		fmt.Fprintf(&source, "      sphere%d: {}\n", number)
	}
	document, err := setdoc.NewDocument("spheres.set.yaml", []byte(source.String()))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestRashDescribeStopsWhenTheWorkingSetCannotBeRefreshed
//
//	tests: rashLoop.artistCommand
//	behaviour: with the scene file gone, a question about the scene gives the error and no readout
//	added: 2026-12-11
//	anti-test of: TestRashDescribesTheWorkingSetWithoutAModelCall
func TestRashDescribeStopsWhenTheWorkingSetCannotBeRefreshed(t *testing.T) {
	// A command that describes the document it holds without refreshing it
	// passes the positive and prints a readout here.
	rig := newRig(t)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	if !rig.loop.artistCommand(t.Context(), "what is in the scene") {
		t.Fatal("the question was not taken")
	}
	wants(t, rig.out.String(), "could not be read")
	if strings.Contains(rig.out.String(), "Working set") {
		t.Errorf("a readout was given: %s", rig.out)
	}
}

// TestRashFinalIsUnavailableWithoutARunner
//
//	tests: rashLoop.artistCommand
//	behaviour: with no way to queue a final the render words say it is unavailable
//	added: 2026-12-11
//	anti-test of: TestRashRequestsFinalForExactlyTheWorkingSet
func TestRashFinalIsUnavailableWithoutARunner(t *testing.T) {
	// A command that calls a nil runner passes nothing here: it panics.
	rig := newRig(t)
	rig.loop.runFinal = nil
	rig.loop.command(t.Context(), "final render")
	wants(t, rig.out.String(), "Final rendering is unavailable")
}

// TestRashAuthorPromptEndsAtABlankLineOutsideATerminal
//
//	tests: rashSession.prompts
//	behaviour: where output is not a terminal a blank line ends the prompt and says no help
//	added: 2026-12-11
//	anti-test of: TestRashAuthorPromptCanExplainItselfAfterABlankLine
func TestRashAuthorPromptEndsAtABlankLineOutsideATerminal(t *testing.T) {
	// A prompt that skips a blank line everywhere passes the positive,
	// and then reads the question, which the mock model refuses to hear.
	chat, _, _, out := opened(t)
	chat.terminal = false
	read := scripted(strings.NewReader("\nwhat can I do here?\nexit\n"), out)
	chat.prompts(t.Context(), read, "rash> ")
	if strings.Contains(out.String(), "Describe a scene to sketch") ||
		strings.Contains(out.String(), "clay ball") {
		t.Errorf("help was said: %s", out)
	}
}

// TestRashFinalRunsWhenNoSketchIsPending
//
//	tests: rashLoop.artistCommand
//	behaviour: with nothing pending the render words send the working set to the runner
//	added: 2026-12-11
//	anti-test of: TestRashFinalWaitsForTheArtistToChooseAPendingSketch
func TestRashFinalRunsWhenNoSketchIsPending(t *testing.T) {
	// A command that always waits passes the positive and never queues.
	rig := newRig(t)
	var submitted string
	rig.loop.runFinal = func(_ context.Context, path string) error {
		submitted = path
		return nil
	}
	rig.loop.command(t.Context(), "render the final image")
	if submitted != filepath.Join(rig.folder, edits.SceneFile) {
		t.Errorf("submitted %q: %s", submitted, rig.out)
	}
}

// TestRashAdviceOffersTheGeneralWayWhenNoLightIsAsked
//
//	tests: rashLoop.sceneAdvice
//	behaviour: a how question that is not about light gets the general offer, not the light advice
//	added: 2026-12-11
//	anti-test of: TestRashAdviceQuestionLeavesThePictureAndPendingChoiceAlone
func TestRashAdviceOffersTheGeneralWayWhenNoLightIsAsked(t *testing.T) {
	// Advice that always says the light line passes the positive and
	// fails this.
	rig := newRig(t)
	if !rig.loop.sceneAdvice("how could i move the camera") {
		t.Fatal("a how question was not taken as advice")
	}
	wants(t, rig.out.String(), "I can read the set and sketch a change")
	if strings.Contains(rig.out.String(), "fill light") {
		t.Errorf("light advice for a question about the camera: %s", rig.out)
	}
}

// TestRashLooksGoodSaysTheSetIsReadyWhenNothingIsPending
//
//	tests: rashLoop.artistCommand
//	behaviour: with no sketch pending, "looks good" says the set is ready and applies nothing
//	added: 2026-12-11
func TestRashLooksGoodSaysTheSetIsReadyWhenNothingIsPending(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), "Looks good.")
	wants(t, rig.out.String(), "The current set is ready")
}

// TestRashLooksGoodTriesToAcceptAPendingSketch
//
//	tests: rashLoop.artistCommand
//	behaviour: with a sketch pending, "looks good" goes to the accept and not to the ready line
//	added: 2026-12-11
//	anti-test of: TestRashLooksGoodSaysTheSetIsReadyWhenNothingIsPending
func TestRashLooksGoodTriesToAcceptAPendingSketch(t *testing.T) {
	// A command that always says the set is ready passes the positive and
	// fails this. The empty revision is not this session's, so it is refused.
	rig := newRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "use that")
	wants(t, rig.out.String(), "no such sketch proposal")
	if strings.Contains(rig.out.String(), "The current set is ready") {
		t.Errorf("said ready: %s", rig.out)
	}
}

// TestRashUndoThatTakesTheNewestTurnBack
//
//	tests: rashLoop.artistCommand
//	behaviour: "undo that" after a turn undoes it and draws the scene before it
//	added: 2026-12-11
func TestRashUndoThatTakesTheNewestTurnBack(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.draws("before-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.said()
	rig.loop.command(t.Context(), "undo that")
	wants(t, rig.out.String(), "undid turn 1")
}

// TestRashUndoThatRefusesWithNoTurnToUndo
//
//	tests: rashLoop.artistCommand
//	behaviour: "undo that" with no turn taken says the undo was refused and draws nothing
//	added: 2026-12-11
//	anti-test of: TestRashUndoThatTakesTheNewestTurnBack
func TestRashUndoThatRefusesWithNoTurnToUndo(t *testing.T) {
	// A command that says it undid a turn whatever the session holds
	// passes the positive and fails this.
	rig := newRig(t)
	rig.loop.command(t.Context(), "go back one edit")
	wants(t, rig.out.String(), "undo was refused")
	if strings.Contains(rig.out.String(), "undid turn") {
		t.Errorf("said it undid a turn: %s", rig.out)
	}
}

// TestRashShowMeDrawsTheWorkingSet
//
//	tests: rashLoop.artistCommand
//	behaviour: "show me" says the scene path and draws the first show picture
//	added: 2026-12-11
func TestRashShowMeDrawsTheWorkingSet(t *testing.T) {
	rig := newRig(t)
	rig.draws("show-1.png", 1, nil)
	rig.loop.command(t.Context(), "Show me the scene")
	wants(t, rig.out.String(), filepath.Join(rig.folder, edits.SceneFile),
		"show-1.png")
}

// TestRashShowMeSaysWhyTheDrawFailed
//
//	tests: rashLoop.artistCommand
//	behaviour: when the draw fails "show me" says the error and names no picture
//	added: 2026-12-11
//	anti-test of: TestRashShowMeDrawsTheWorkingSet
func TestRashShowMeSaysWhyTheDrawFailed(t *testing.T) {
	// A command that ignores the draw error passes the positive and says
	// nothing of the failure here.
	rig := newRig(t)
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).Return(errors.New("no graphics card"))
	rig.loop.command(t.Context(), "show me a preview")
	wants(t, rig.out.String(), "no graphics card")
	if strings.Contains(rig.out.String(), "show-1.png") {
		t.Errorf("named a picture that was not drawn: %s", rig.out)
	}
}

// TestRashDescribeSaysHowManyMoreNamesThereAre
//
//	tests: rashLoop.describeScene
//	behaviour: more than six names are cut to six and the rest are counted
//	added: 2026-12-11
func TestRashDescribeSaysHowManyMoreNamesThereAre(t *testing.T) {
	rig := newRig(t)
	rig.loop.describeScene(sphereSet(t, manySpheres))
	wants(t, rig.out.String(), fmt.Sprintf("Spheres (%d)", manySpheres),
		fmt.Sprintf(", and %d more", manySpheres-nameLimit6))
}

// TestRashDescribeListsAFewNamesWithoutACount
//
//	tests: rashLoop.describeScene
//	behaviour: six names or fewer are all listed with no count of more
//	added: 2026-12-11
//	anti-test of: TestRashDescribeSaysHowManyMoreNamesThereAre
func TestRashDescribeListsAFewNamesWithoutACount(t *testing.T) {
	// A readout that always adds a count passes the positive and fails
	// this.
	rig := newRig(t)
	rig.loop.describeScene(sphereSet(t, fewSpheres))
	wants(t, rig.out.String(), fmt.Sprintf("Spheres (%d)", fewSpheres),
		"sphere0, sphere1")
	if strings.Contains(rig.out.String(), "more") {
		t.Errorf("counted more names: %s", rig.out)
	}
}

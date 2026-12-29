package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// creativeRig is a loop over the clay ball, and the mock model and drawer
// of its local sketch session.
func creativeRig(t *testing.T) (*loopRig, *rashSession, *mocks.MockModeller,
	*mocks.MockDrawer) {
	t.Helper()
	noSettings(t)
	dir := t.TempDir()
	put(t, dir, "original.yaml", string(sets.ClayBall()))
	inputs, err := readInputs(dir, &loopOptions{scene: "original.yaml"},
		plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	chat, model, drawer, _ := opened(t)
	rig.loop.localSketch = func() (rashSession, string, error) {
		return chat, "fixture-local", nil
	}
	return rig, &chat, model, drawer
}

// answersWith has the mock model give the clay ball renamed, once.
func answersWith(t *testing.T, model *mocks.MockModeller) {
	t.Helper()
	candidate := clayBall(t)
	candidate["scene"].(map[string]any)["name"] = "warmer clay"
	model.EXPECT().Complete(gomock.Any(), "instruction", gomock.Any()).
		Return(answerJSON(t, candidate, nil), nil)
}

// TestDiscardWithNoProposalSaysThereIsNone
//
//	tests: rashLoop.discardCreative
//	behaviour: discard with nothing pending says there is no proposal to discard
//	added: 2026-12-11
//	anti-test of: TestCreativeProposalCanBeDiscarded
func TestDiscardWithNoProposalSaysThereIsNone(t *testing.T) {
	// A discard that always says it discarded passes the positive and
	// fails this.
	rig := newRig(t)
	rig.loop.command(t.Context(), "discard")
	wants(t, rig.out.String(), "There is no sketch proposal to discard")
	if strings.Contains(rig.out.String(), "Discarded") {
		t.Errorf("said it discarded: %s", rig.out)
	}
}

// TestAMissingSpecialistAnswersWithItsOwnError
//
//	tests: missingSpecialist.Answer
//	behaviour: a missing specialist answers every request with the error it was made with
//	added: 2026-12-11
func TestAMissingSpecialistAnswersWithItsOwnError(t *testing.T) {
	gone := errors.New("the specialist is not installed")
	reply, err := missingSpecialist{err: gone}.Answer(t.Context(), nil)
	if !errors.Is(err, gone) || reply != nil {
		t.Errorf("%v, %v", reply, err)
	}
}

// TestAMissingSpecialistKeepsEachErrorApart
//
//	tests: missingSpecialist.Answer
//	behaviour: two missing specialists answer with their own errors and not each other's
//	added: 2026-12-11
//	anti-test of: TestAMissingSpecialistAnswersWithItsOwnError
func TestAMissingSpecialistKeepsEachErrorApart(t *testing.T) {
	// An answerer that gives one fixed error passes the positive and
	// fails this.
	one, two := errors.New("one"), errors.New("two")
	_, first := missingSpecialist{err: one}.Answer(t.Context(), nil)
	_, second := missingSpecialist{err: two}.Answer(t.Context(), nil)
	if errors.Is(first, two) || errors.Is(second, one) {
		t.Errorf("%v and %v", first, second)
	}
}

// TestACountedAdditionIsProposedWithItsCount
//
//	tests: rashLoop.proposeCreative
//	behaviour: adding one box is proposed and says how many new boxes the sketch has
//	added: 2026-12-11
func TestACountedAdditionIsProposedWithItsCount(t *testing.T) {
	rig, _, model, drawer := creativeRig(t)
	reply := map[string]any{"scene": map[string]any{"world": map[string]any{
		"boxes": map[string]any{"plinth": map[string]any{
			"middle": []any{0.0, 0.0, -2.0}, "size": []any{1.0, 1.0, 1.0},
			"material": "clay", "source": "eye"}}}}}
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(answerJSON(t, reply, nil), nil)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "add one box")
	wants(t, rig.out.String(), "New boxes in this sketch  1")
}

// TestAProposalNeedsALocalModel
//
//	tests: rashLoop.proposeCreative
//	behaviour: a remote target is refused for an interactive proposal and the model is not asked
//	added: 2026-12-11
//	anti-test of: TestACountedAdditionIsProposedWithItsCount
func TestAProposalNeedsALocalModel(t *testing.T) {
	// A proposal that asks whatever model it is given passes the positive
	// and asks the mock model, which has no expectation here.
	rig, chat, _, _ := creativeRig(t)
	chat.target.service = rashAnthropic
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "require a local model")
	if strings.Contains(rig.out.String(), "Trying a local sketch") {
		t.Errorf("tried a remote model: %s", rig.out)
	}
}

// TestAModelThatKeepsAnsweringBadSetsIsGivenUpOn
//
//	tests: rashLoop.proposeCreative
//	behaviour: unreadable answers end in a refusal that says how many tries were made
//	added: 2026-12-11
func TestAModelThatKeepsAnsweringBadSetsIsGivenUpOn(t *testing.T) {
	rig, _, model, _ := creativeRig(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(badAnswer(t), nil).AnyTimes()
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "could not write a readable revision after")
	if rig.loop.pending != nil {
		t.Error("a refused sketch is pending")
	}
}

// TestAnEngineeringQuestionIsNotSketched
//
//	tests: rashLoop.proposeCreative
//	behaviour: a question for the engineering conversation is referred and the model is not asked
//	added: 2026-12-11
//	anti-test of: TestAModelThatKeepsAnsweringBadSetsIsGivenUpOn
func TestAnEngineeringQuestionIsNotSketched(t *testing.T) {
	// A proposal that asks the model first passes the positive and asks
	// the mock model, which has no expectation here.
	rig, _, _, _ := creativeRig(t)
	err := rig.loop.proposeCreative(t.Context(),
		"How does the slayer renderer work?")
	if err == nil || !strings.Contains(err.Error(), "engineering conversation") {
		t.Errorf("got %v", err)
	}
}

// TestAPreviewThatFailsIsSaidAndTheProposalStays
//
//	tests: rashLoop.proposeCreative
//	behaviour: a preview that cannot be drawn is said and the checked proposal stays pending
//	added: 2026-12-11
func TestAPreviewThatFailsIsSaidAndTheProposalStays(t *testing.T) {
	rig, _, model, drawer := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errors.New("no graphics card"))
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "no graphics card", "Type accept")
	if rig.loop.pending == nil {
		t.Error("the proposal was dropped")
	}
}

// TestAPreviewWithNoQueueIsSkippedQuietly
//
//	tests: rashLoop.proposeCreative
//	behaviour: with no render queue the preview is skipped and nothing is said of a failure
//	added: 2026-12-11
//	anti-test of: TestAPreviewThatFailsIsSaidAndTheProposalStays
func TestAPreviewWithNoQueueIsSkippedQuietly(t *testing.T) {
	// A proposal that reports every draw error passes the positive and
	// says one here.
	rig, _, model, drawer := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "Preview skipped")
	if strings.Contains(rig.out.String(), "preview unavailable") {
		t.Errorf("said a preview failed: %s", rig.out)
	}
}

// TestASketchThatCannotBeSavedIsNotPending
//
//	tests: rashLoop.proposeCreative
//	behaviour: a checked sketch that cannot be saved gives the error and nothing is pending
//	added: 2026-12-11
func TestASketchThatCannotBeSavedIsNotPending(t *testing.T) {
	rig, chat, model, _ := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), nil, fileMode); err != nil {
		t.Fatal(err)
	}
	chat.renders = filepath.Join(root, "file")
	rig.loop.command(t.Context(), "make the light warmer")
	if rig.loop.pending != nil || strings.Contains(rig.out.String(),
		"Checked sketch proposal") {
		t.Errorf("pending %v: %s", rig.loop.pending, rig.out)
	}
}

// TestASavedSketchSaysWhereItIsAndIsPending
//
//	tests: rashLoop.proposeCreative
//	behaviour: a checked sketch is saved, its path is said and it is pending for accept
//	added: 2026-12-11
//	anti-test of: TestASketchThatCannotBeSavedIsNotPending
func TestASavedSketchSaysWhereItIsAndIsPending(t *testing.T) {
	// A proposal that never saves passes the positive and says no path.
	rig, chat, model, drawer := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "Checked sketch proposal",
		filepath.Join(chat.renders, stillsName))
	if rig.loop.pending == nil {
		t.Error("nothing is pending")
	}
}

// TestASketchSlayerWillNotAssessIsNotPending
//
//	tests: rashLoop.proposeCreative
//	behaviour: a sketch slayer refuses to assess gives the refusal and nothing is pending
//	added: 2026-12-11
func TestASketchSlayerWillNotAssessIsNotPending(t *testing.T) {
	rig, _, model, _ := creativeRig(t)
	answersWith(t, model)
	rig.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).
		Return(errors.New("slayer will not draw it"))
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "will not draw it")
	if rig.loop.pending != nil {
		t.Error("a refused sketch is pending")
	}
}

// TestASketchSlayerAssessesIsPendingAgainstTheSourceHash
//
//	tests: rashLoop.proposeCreative, rashLoop.acceptCreative
//	behaviour: a sketch slayer assesses is pending and accept applies it as the first turn
//	added: 2026-12-11
//	anti-test of: TestASketchSlayerWillNotAssessIsNotPending
func TestASketchSlayerAssessesIsPendingAgainstTheSourceHash(t *testing.T) {
	// A proposal that ignores the assess result passes the positive and
	// is pending after a refusal.
	rig, _, model, drawer := creativeRig(t)
	answersWith(t, model)
	rig.assesses()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "make the light warmer")
	rig.loop.command(t.Context(), "accept")
	wants(t, rig.out.String(), "Applied sketch as turn 1")
	if got := len(rig.loop.session.Turns()); got != 1 {
		t.Errorf("%d turns", got)
	}
}

// TestAModelThatFailsIsReportedAsItself
//
//	tests: rashLoop.proposeCreative
//	behaviour: a model that cannot answer is reported with its own error and nothing is pending
//	added: 2026-12-11
func TestAModelThatFailsIsReportedAsItself(t *testing.T) {
	rig, _, model, _ := creativeRig(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return("", errors.New("the model is offline")).AnyTimes()
	rig.loop.command(t.Context(), "make the light warmer")
	wants(t, rig.out.String(), "the model is offline")
	if rig.loop.pending != nil {
		t.Error("a failed sketch is pending")
	}
}

// TestAModelThatFailsIsNotReportedAsUnreadable
//
//	tests: rashLoop.proposeCreative
//	behaviour: a model that cannot answer is not blamed for unreadable sets or counted in tries
//	added: 2026-12-11
//	anti-test of: TestAModelThatFailsIsReportedAsItself
func TestAModelThatFailsIsNotReportedAsUnreadable(t *testing.T) {
	// A proposal that turns every error into the refusal of unreadable
	// sets passes the positive's check of the pending proposal and says
	// "readable revision" here.
	rig, _, model, _ := creativeRig(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return("", errors.New("the model is offline")).AnyTimes()
	rig.loop.command(t.Context(), "make the light warmer")
	if strings.Contains(rig.out.String(), "readable revision") {
		t.Errorf("blamed the sets: %s", rig.out)
	}
}

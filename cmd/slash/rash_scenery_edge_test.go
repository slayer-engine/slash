package main

import (
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// sceneryWalkText is a set with one group of two boxes, walk and walk__a.
const sceneryWalkText = "scene:\n  world:\n    boxes:\n      walk:\n        middle: [0, 0, 0]\n      walk__a:\n        middle: [1, 0, 0]\n"

// sceneryLoneText is the same set with the walk__a box gone.
const sceneryLoneText = "scene:\n  world:\n    boxes:\n      walk:\n        middle: [0, 0, 0]\n"

// sceneryTangledText is a set whose boxes are a list and not a mapping.
const sceneryTangledText = "scene:\n  world:\n    boxes: [1, 2]\n"

// sceneryUnreadableText is the walk set with a value that cannot be read.
const sceneryUnreadableText = sceneryWalkText + "junk: !!binary \"###\"\n"

// sceneryDocument reads the text as a set file.
func sceneryDocument(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("scene.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// sceneryRig is a loop over the scenery fixture, with its source remembered,
// and the folder of the original set.
func sceneryRig(t *testing.T) (*loopRig, string) {
	t.Helper()
	source := sceneryMoveFixture(t, false)
	noSettings(t)
	inputs, err := readInputs(filepath.Dir(source), &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, source); err != nil {
		t.Fatal(err)
	}
	return rig, source
}

// TestSceneryOriginRefusesASourceRecordThatLoopsBack
//
//	tests: originalScenerySource, readSceneryOrigin
//	behaviour: two folders whose source records name each other are refused as a cycle
//	added: 2026-12-11
func TestSceneryOriginRefusesASourceRecordThatLoopsBack(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if err := rememberSource(first, filepath.Join(second, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	if err := rememberSource(second, filepath.Join(first, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	working := filepath.Join(first, edits.SceneFile)
	if _, err := originalScenerySource(working); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("a cycle was followed: %v", err)
	}
	if _, _, err := readSceneryOrigin(working); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("a cycle gave an origin: %v", err)
	}
}

// TestSceneryOriginFollowsARecordToItsSource
//
//	tests: originalScenerySource, readSceneryOrigin
//	behaviour: a working copy's record leads to the authored source and its plan
//	added: 2026-12-11
//	anti-test of: TestSceneryOriginRefusesASourceRecordThatLoopsBack
func TestSceneryOriginFollowsARecordToItsSource(t *testing.T) {
	// A broken implementation that refuses every record passes the
	// positive test and fails here.
	source := sceneryMoveFixture(t, false)
	folder := t.TempDir()
	if err := rememberSource(folder, source); err != nil {
		t.Fatal(err)
	}
	working := filepath.Join(folder, edits.SceneFile)
	if got, err := originalScenerySource(working); err != nil || got != source {
		t.Fatalf("source %q, %v", got, err)
	}
	if authored, names, err := readSceneryOrigin(working); err != nil || authored == nil || len(names) == 0 {
		t.Fatalf("origin %v, %v, %v", authored, names, err)
	}
}

// TestSceneryGroupsRefuseWhatTheyCannotRead
//
//	tests: sceneryGroupPaths, checkSceneryGroup, translateSceneryGroup
//	behaviour: boxes that are not a mapping, a value that cannot be read and a group that changed each refuse
//	added: 2026-12-11
func TestSceneryGroupsRefuseWhatTheyCannotRead(t *testing.T) {
	walk, lone := sceneryDocument(t, sceneryWalkText), sceneryDocument(t, sceneryLoneText)
	tangled, unreadable := sceneryDocument(t, sceneryTangledText), sceneryDocument(t, sceneryUnreadableText)
	paths, err := sceneryGroupPaths(walk, "walk")
	if err != nil || len(paths) != 2 {
		t.Fatalf("paths %v, %v", paths, err)
	}
	if _, err := sceneryGroupPaths(tangled, "walk"); err == nil {
		t.Error("boxes that are a list gave paths")
	}
	if err := checkSceneryGroup(walk, tangled, "walk", paths); err == nil {
		t.Error("a current set whose boxes are a list was checked")
	}
	if err := checkSceneryGroup(walk, unreadable, "walk", paths); err == nil {
		t.Error("a value that cannot be read was compared")
	}
	move := sceneryMove{name: "walk", direction: "east", distance: 2}
	if _, _, err := translateSceneryGroup(tangled, walk, move); err == nil {
		t.Error("an original whose boxes are a list was moved")
	}
	if _, _, err := translateSceneryGroup(walk, lone, move); err == nil {
		t.Error("a group that lost a part was moved")
	}
	move.distance = math.Inf(1)
	if _, _, err := translateSceneryGroup(walk, walk, move); err == nil {
		t.Error("a distance that is not finite was placed")
	}
}

// TestSceneryGroupsMoveAMatchingGroupAsOne
//
//	tests: sceneryGroupPaths, checkSceneryGroup, translateSceneryGroup
//	behaviour: a group that matches its original is checked and both its parts move by the distance
//	added: 2026-12-11
//	anti-test of: TestSceneryGroupsRefuseWhatTheyCannotRead
func TestSceneryGroupsMoveAMatchingGroupAsOne(t *testing.T) {
	// A broken implementation that refuses every group passes the
	// positive test and fails here.
	walk := sceneryDocument(t, sceneryWalkText)
	paths, err := sceneryGroupPaths(walk, "walk")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSceneryGroup(walk, walk, "walk", paths); err != nil {
		t.Fatalf("a matching group was refused: %v", err)
	}
	moved, parts, err := translateSceneryGroup(walk, walk, sceneryMove{name: "walk", direction: "east", distance: 2})
	if err != nil || parts != 2 {
		t.Fatalf("parts %d, %v", parts, err)
	}
	if middle, err := moved.SequenceNumbers(paths[1]); err != nil || middle[0] != 3 {
		t.Fatalf("second part at %v, %v", middle, err)
	}
}

// TestSceneryMoveStopsWhereThePlanTheGroupOrTheBenchRefuses
//
//	tests: rashLoop.proposeSceneryMove
//	behaviour: no plan is left alone, and a broken plan, a split group and a refusing bench each answer an error
//	added: 2026-12-11
func TestSceneryMoveStopsWhereThePlanTheGroupOrTheBenchRefuses(t *testing.T) {
	plain := newRig(t)
	handled, err := plain.loop.proposeSceneryMove(t.Context(),
		request{words: "move the walk 2 metres west", source: plain.loop.session.Document()})
	if handled || err != nil {
		t.Errorf("a scene with no plan was handled: %t, %v", handled, err)
	}
	broken, source := sceneryRig(t)
	put(t, filepath.Dir(source), sceneryPlanFile, "{")
	handled, err = broken.loop.proposeSceneryMove(t.Context(),
		request{words: "move the walk 2 metres west", source: broken.loop.session.Document()})
	if !handled || err == nil {
		t.Errorf("a broken plan was passed over: %t, %v", handled, err)
	}
	split, source := sceneryRig(t)
	original, _, err := readSceneryOrigin(source)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := sceneryGroupPaths(original, "walk")
	if err != nil || len(paths) == 0 {
		t.Fatal("fixture group is missing", err)
	}
	middle, err := original.SequenceNumbers(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	apart, err := original.WithSequenceNumbers([]setdoc.SequenceNumberChange{{Path: paths[0], Index: 0, Value: middle[0] + .5}})
	if err != nil {
		t.Fatal(err)
	}
	current, err := setdoc.NewDocument(split.loop.session.Document().Name(), apart.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	handled, err = split.loop.proposeSceneryMove(t.Context(), request{words: "move the walk 2 metres west", source: current})
	if !handled || err == nil || !strings.Contains(err.Error(), "no longer form the same scenery group") {
		t.Errorf("a split group was moved: %t, %v", handled, err)
	}
	refused, _ := sceneryRig(t)
	refused.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(errors.New("bench refused"))
	handled, err = refused.loop.proposeSceneryMove(t.Context(),
		request{words: "move the walk 2 metres west", source: refused.loop.session.Document()})
	if !handled || err == nil || refused.loop.pending != nil {
		t.Errorf("a refused proposal was kept: %t, %v", handled, err)
	}
}

// TestSceneryMoveProposesWhenThePlanTheGroupAndTheBenchAgree
//
//	tests: rashLoop.proposeSceneryMove
//	behaviour: a named group with its plan, whole and accepted by the bench, waits as a proposal
//	added: 2026-12-11
//	anti-test of: TestSceneryMoveStopsWhereThePlanTheGroupOrTheBenchRefuses
func TestSceneryMoveProposesWhenThePlanTheGroupAndTheBenchAgree(t *testing.T) {
	// A broken implementation that refuses every move passes the
	// positive test and fails here.
	rig, _ := sceneryRig(t)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	handled, err := rig.loop.proposeSceneryMove(t.Context(),
		request{words: "move the walk 2 metres west", source: rig.loop.session.Document()})
	if !handled || err != nil || rig.loop.pending == nil {
		t.Fatalf("no proposal: %t, %v", handled, err)
	}
}

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// yardPlan is one tank in a yard, which the checks accept.
func yardPlan() sceneryPlan {
	return sceneryPlan{Title: "Yard", Ground: "sand", Light: "daylight", Elements: []sceneryElement{
		{Name: "tank", Kind: "tank", At: [3]float64{0, 0, 0}, Size: [3]float64{4, 4, 3}, Color: "brick"},
	}}
}

// TestSceneryStudyIsRefusedWhenSlayerRefusesTheComposedScene
//
//	tests: buildSceneryStudy
//	behaviour: a plan that passes every check is still refused when the profile reader refuses its scene
//	added: 2026-12-11
func TestSceneryStudyIsRefusedWhenSlayerRefusesTheComposedScene(t *testing.T) {
	reader := NewMockprofileAssetReader(gomock.NewController(t))
	reader.EXPECT().ReadWithProfileAssets(gomock.Any(), gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("no such key"))
	restore := sceneryProfiles
	sceneryProfiles = reader
	t.Cleanup(func() { sceneryProfiles = restore })
	if _, err := buildSceneryStudy(yardPlan()); err == nil || !strings.Contains(err.Error(), "check the composed Slayer scene") {
		t.Fatalf("a scene Slayer refused was built: %v", err)
	}
}

// TestSceneryStudyIsBuiltWhenSlayerReadsTheComposedScene
//
//	tests: buildSceneryStudy
//	behaviour: the same plan read by the real profile reader gives a set text
//	added: 2026-12-11
//	anti-test of: TestSceneryStudyIsRefusedWhenSlayerRefusesTheComposedScene
func TestSceneryStudyIsBuiltWhenSlayerReadsTheComposedScene(t *testing.T) {
	// A broken implementation that refuses every plan passes the
	// positive test and fails here.
	raw, err := buildSceneryStudy(yardPlan())
	if err != nil || !strings.Contains(string(raw), "overview") {
		t.Fatalf("the yard was not built: %v", err)
	}
}

// TestSceneryGroupsThatCannotBeClearedAreLeftWhereTheyAre
//
//	tests: spaceSceneryGroups
//	behaviour: a group that overlaps a mass wider than the search rings stays put and is not reported moved
//	added: 2026-12-11
func TestSceneryGroupsThatCannotBeClearedAreLeftWhereTheyAre(t *testing.T) {
	plan := sceneryPlan{Elements: []sceneryElement{
		{Name: "slab", Kind: "tank", Size: [3]float64{100, 100, 5}},
		{Name: "walk", Kind: "arbor", Size: [3]float64{3, 3, 2.5}},
	}}
	if moved := spaceSceneryGroups(&plan); len(moved) != 0 || plan.Elements[1].At != [3]float64{} {
		t.Fatalf("moved %v to %v", moved, plan.Elements[1].At)
	}
}

// TestSceneryGroupsThatCanBeClearedAreMovedAndReported
//
//	tests: spaceSceneryGroups
//	behaviour: a group that overlaps a small mass moves to the nearest free ring and is reported
//	added: 2026-12-11
//	anti-test of: TestSceneryGroupsThatCannotBeClearedAreLeftWhereTheyAre
func TestSceneryGroupsThatCanBeClearedAreMovedAndReported(t *testing.T) {
	// A broken implementation that never moves a group passes the
	// positive test and fails here.
	plan := sceneryPlan{Elements: []sceneryElement{
		{Name: "slab", Kind: "tank", Size: [3]float64{4, 4, 5}},
		{Name: "walk", Kind: "arbor", Size: [3]float64{3, 3, 2.5}},
	}}
	if moved := spaceSceneryGroups(&plan); !slices.Equal(moved, []string{"walk"}) || plan.Elements[1].At == [3]float64{} {
		t.Fatalf("moved %v to %v", moved, plan.Elements[1].At)
	}
}

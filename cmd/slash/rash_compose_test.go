package main

import (
	"slices"
	"testing"
)

func TestCompositionBriefChoosesASeparateSet(t *testing.T) {
	for _, line := range []string{"okay let's build a distillery on an island with an arbor", "compose a signal yard",
		"draw a marble pavilion beside a gate with a watchtower", "stage an imaginary machine in a meadow"} {
		if !startsSceneryStudy(line) {
			t.Errorf("new set missed: %s", line)
		}
	}
	for _, line := range []string{"move the arbor left", "make the light warmer", "add a dome to the scene", "make a voxel arch"} {
		if startsSceneryStudy(line) {
			t.Errorf("current scene or voxel request claimed: %s", line)
		}
	}
}

func TestIslandBriefRequiresVisibleLandAndFitsTheBuildingGroup(t *testing.T) {
	const brief = "a workshop on an island with an arbor"
	plan := sceneryPlan{Title: "Island workshop", Ground: "sand", Light: "daylight", Elements: []sceneryElement{
		{Name: "island", Kind: "landform", At: [3]float64{0, 0, 0}, Size: [3]float64{8, 8, 1.5}, Color: "grass"},
		{Name: "workshop", Kind: "gabled-hall", At: [3]float64{2, 4, 0}, Size: [3]float64{4, 4, 3}, Color: "brick"},
		{Name: "walk", Kind: "arbor", At: [3]float64{2, 4, 0}, Size: [3]float64{3, 3, 2.5}, Color: "wood"},
	}}
	if checkSceneryBrief(brief, plan) == nil {
		t.Fatal("sand was counted as surrounding water")
	}
	plan.Ground = "water"
	if !settleIsland(brief, &plan) || plan.Elements[1].At != [3]float64{2, 4, 1.5} {
		t.Fatal("failed to place the workshop on the island")
	}
	if moved := spaceSceneryGroups(&plan); !slices.Equal(moved, []string{"walk"}) {
		t.Fatalf("moved groups %v", moved)
	}
	settleIsland(brief, &plan)
	if err := checkSceneryBrief(brief, plan); err != nil {
		t.Fatal(err)
	}
	if _, err := buildSceneryStudy(plan); err != nil {
		t.Fatal(err)
	}
	if moved := spaceSceneryGroups(&plan); len(moved) > 0 {
		t.Fatalf("layout kept drifting: %v", moved)
	}
	if !fixedSceneryPlacement.MatchString("put the workshop exactly 2 metres west") {
		t.Fatal("an explicit measurement must skip spacing")
	}
}

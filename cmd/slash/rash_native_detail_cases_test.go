package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// detailVariant reads the detail fixture with one replacement made, in the
// folder that holds its profile book.
func detailVariant(t *testing.T, old, replacement string) (set.Set, []nativeDetailSubject) {
	t.Helper()
	source, _, _ := nativeDetailFixture(t)
	raw := strings.Replace(detailFixture, old, replacement, 1)
	if err := os.WriteFile(source, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	scene, err := set.DefaultReader().Read(source, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return scene, detailSubjects(scene)
}

// TestNativeDetailParsingKeepsRelativeAndAbsoluteRequestsApart
//
//	tests: parseNativeDetail, detailStep, explicitDetail
//	behaviour: more, less, increase and decrease are steps, and a named level is an absolute request
//	added: 2026-12-11
//	anti-test of: TestNativeDetailUsesSelectedCameraAndBindsPluralFamilies
func TestNativeDetailParsingKeepsRelativeAndAbsoluteRequestsApart(t *testing.T) {
	// A broken implementation that reads every request as an absolute
	// level passes the camera test and fails here.
	for words, want := range map[string]nativeDetailRequest{
		"give the trees less detail":           {target: "the trees", step: -1},
		"increase the detail of the trees":     {target: "the trees", step: 1},
		"decrease the detail of the trees":     {target: "the trees", step: -1},
		"set cabin-spruce to more detail":      {target: "cabin-spruce", step: 1},
		"use less detail for the far conifers": {target: "the far conifers", step: -1},
		"use demo detail for cabin-spruce":     {target: "cabin-spruce", level: "demo"},
	} {
		got, handled := parseNativeDetail(words)
		if !handled || got != want {
			t.Errorf("%q gave %+v (%t), want %+v", words, got, handled, want)
		}
	}
}

// TestNativeDetailStepsStayInsideTheRungs
//
//	tests: nativeDetailSubject.requestedLevel
//	behaviour: a single rung, an unknown current level and an unoffered level each refuse with a reason
//	added: 2026-12-11
func TestNativeDetailStepsStayInsideTheRungs(t *testing.T) {
	single := nativeDetailSubject{name: "marker", current: "quick", rungs: []string{"quick"}}
	odd := nativeDetailSubject{name: "odd", current: "mystery", rungs: []string{"quick", "demo"}}
	for name, try := range map[string]func() (string, error){
		"single rung":   func() (string, error) { return single.requestedLevel(nativeDetailRequest{step: 1}) },
		"unknown start": func() (string, error) { return odd.requestedLevel(nativeDetailRequest{step: 1}) },
		"unoffered":     func() (string, error) { return odd.requestedLevel(nativeDetailRequest{level: "ultra"}) },
	} {
		if _, err := try(); err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
}

// TestNativeDetailStepsMoveAlongTheRungsAndStopAtTheEnds
//
//	tests: nativeDetailSubject.requestedLevel
//	behaviour: a step moves one rung, stops at either end, and the current level is kept as it is
//	added: 2026-12-11
//	anti-test of: TestNativeDetailStepsStayInsideTheRungs
func TestNativeDetailStepsMoveAlongTheRungsAndStopAtTheEnds(t *testing.T) {
	// A broken implementation that refuses every request passes the
	// positive test and fails here.
	subject := nativeDetailSubject{name: "tree", current: "quick", rungs: []string{"quick", "demo", "full"}}
	for ask, want := range map[nativeDetailRequest]string{
		{step: 1}:                       "demo",
		{step: -1}:                      "quick",
		{level: "quick"}:                "quick",
		{level: "full"}:                 "full",
		{step: 1, target: "to the end"}: "demo",
	} {
		if got, err := subject.requestedLevel(ask); err != nil || got != want {
			t.Errorf("%+v gave %q, %v, want %q", ask, got, err, want)
		}
	}
	subject.current = "full"
	if got, err := subject.requestedLevel(nativeDetailRequest{step: 1}); err != nil || got != "full" {
		t.Errorf("a step past the top gave %q, %v", got, err)
	}
}

// TestNativeDetailSpatialRequestsNeedAClearCamera
//
//	tests: selectDetailSubjects, spatialDetailSubjects, detailDepthGroup, detailChoices
//	behaviour: subjects behind, tied or evenly spread in view, and unknown nouns, refuse with a reason
//	added: 2026-12-11
func TestNativeDetailSpatialRequestsNeedAClearCamera(t *testing.T) {
	behind, behindRows := detailVariant(t, "location: {at: [0, -8, 3]}\n      orientation: {look_at: [0, 2, 2]}",
		"location: {at: [0, 100, 3]}\n      orientation: {look_at: [0, 200, 2]}")
	if _, err := selectDetailSubjects(behind, behindRows, "nearest spruce"); err == nil ||
		!strings.Contains(err.Error(), "in front of camera") {
		t.Errorf("subjects behind the camera were chosen: %v", err)
	}
	tied, tiedRows := detailVariant(t, "position: {east: {value: -1, unit: m}, north: {value: 19, unit: m}",
		"position: {east: {value: -2, unit: m}, north: {value: 18, unit: m}")
	if _, err := selectDetailSubjects(tied, tiedRows, "farthest spruce"); err == nil || !strings.Contains(err.Error(), "equally") {
		t.Errorf("a tie was broken: %v", err)
	}
	even, evenRows := detailVariant(t, "north: {value: 18, unit: m}, up: {value: 0, unit: m}}, complexity: quick}",
		"north: {value: 9, unit: m}, up: {value: 0, unit: m}}, complexity: quick}")
	if _, err := selectDetailSubjects(even, evenRows, "foreground spruce"); err == nil || !strings.Contains(err.Error(), "no clear foreground group") {
		t.Errorf("an even spread had a foreground: %v", err)
	}
	if _, err := selectDetailSubjects(even, evenRows, "nearest boulder"); err == nil {
		t.Error("an unknown noun was chosen")
	}
	if got := detailChoices(nil); !strings.Contains(got, "Imported meshes") {
		t.Errorf("no subjects gave %q", got)
	}
}

// TestNativeDetailSpatialRequestsPickTheNearestFarthestAndForeground
//
//	tests: selectDetailSubjects, spatialDetailSubjects, detailDepthGroup, detailRank
//	behaviour: nearest, farthest and foreground each pick the subjects the selected camera shows
//	added: 2026-12-11
//	anti-test of: TestNativeDetailSpatialRequestsNeedAClearCamera
func TestNativeDetailSpatialRequestsPickTheNearestFarthestAndForeground(t *testing.T) {
	// A broken implementation that refuses every spatial request
	// passes the positive test and fails here.
	scene, rows := detailVariant(t, "", "")
	names := func(request string) []string {
		picked, err := selectDetailSubjects(scene, rows, request)
		if err != nil {
			t.Fatalf("%s: %v", request, err)
		}
		var found []string
		for _, row := range picked {
			found = append(found, row.name)
		}
		slices.Sort(found)
		return found
	}
	if got := names("farthest spruce"); !slices.Equal(got, []string{"spruce-west"}) {
		t.Errorf("farthest %v", got)
	}
	if got := names("nearest spruce"); !slices.Equal(got, []string{"cabin-spruce"}) {
		t.Errorf("nearest %v", got)
	}
	if got := names("foreground spruce"); !slices.Equal(got, []string{"cabin-spruce"}) {
		t.Errorf("foreground %v", got)
	}
}

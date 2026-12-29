package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
)

// coverageVisibleBrief asks for both subjects in view and says nothing of
// a quarter view, so every authored camera is a candidate.
const coverageVisibleBrief = "The sampan and the orca must both be visible in the shot."

// coverageRaster is a camera at the origin that looks north, with a square
// field one unit across at one unit away.
func coverageRaster() *nativeRaster {
	return &nativeRaster{eye: maths.Local(), horizontal: 1, vertical: 1}
}

// TestNativeCoverageStartsFromTheFirstAuthoredCamera
//
//	tests: checkNativeCoverageCamera
//	behaviour: with no camera named, the first authored camera is kept when it frames every subject
//	added: 2026-12-11
func TestNativeCoverageStartsFromTheFirstAuthoredCamera(t *testing.T) {
	stage, plan := seaStage(t)
	plan.Camera = ""
	stage.CameraViews = append(stage.CameraViews, nativeCameraView{Name: "missing"})
	coverage, receipt, err := checkNativeCoverageCamera(t.Context(), coverageVisibleBrief, &plan,
		[]nativeEvidence{stage}, rashTarget{outputTokens: 100}, nil)
	if err != nil || receipt != nil || coverage == nil || coverage.raster == nil {
		t.Fatalf("the first camera was not kept: %+v, %+v, %v", coverage, receipt, err)
	}
	if plan.Camera != "" || len(coverage.suggestions) == 0 {
		t.Errorf("camera %q, suggestions %v", plan.Camera, coverage.suggestions)
	}
}

// TestNativeCoverageReportsWhatNoViewCanVerify
//
//	tests: checkNativeCoverageCamera
//	behaviour: no usable view, subjects out of every view and views with no target each stop or note
//	added: 2026-12-11
//	anti-test of: TestNativeCoverageStartsFromTheFirstAuthoredCamera
func TestNativeCoverageReportsWhatNoViewCanVerify(t *testing.T) {
	// A broken implementation that keeps the first authored camera
	// without checking its frame passes the positive test and fails here.
	target := rashTarget{outputTokens: 100}
	stage, plan := seaStage(t)
	unknown := stage
	unknown.CameraViews = []nativeCameraView{{Name: "nowhere"}}
	coverage, receipt, err := checkNativeCoverageCamera(t.Context(), coverageVisibleBrief, &plan,
		[]nativeEvidence{unknown}, target, nil)
	if err != nil || coverage != nil || receipt == nil || !strings.Contains(receipt.Unverified, "no static") {
		t.Errorf("views no raster fits: %+v, %+v, %v", coverage, receipt, err)
	}
	away := plan
	away.Kept = []nativeInstance{{Name: "sampan", Kind: "sampan", Position: &[3]float64{-1500, 9000, 0}}}
	if _, _, err := checkNativeCoverageCamera(t.Context(), coverageVisibleBrief, &away,
		[]nativeEvidence{stage}, target, nil); err == nil || !strings.Contains(err.Error(), "no authored camera") {
		t.Errorf("a subject out of every view was framed: %v", err)
	}
	targetless := stage
	targetless.CameraViews = []nativeCameraView{{Name: "above"}}
	empty := plan
	empty.Kept = nil
	if _, _, err := checkNativeCoverageCamera(t.Context(), coverageVisibleBrief, &empty,
		[]nativeEvidence{targetless}, target, nil); err == nil || !strings.Contains(err.Error(), "no authored camera") {
		t.Errorf("a view with no target gave points: %v", err)
	}
}

// TestNativeCoverageRefusesKeptSubjectsWithoutAFrame
//
//	tests: nativeLayoutCoverage.checkKept
//	behaviour: a kept subject with no position, behind the camera or outside the frame is refused
//	added: 2026-12-11
func TestNativeCoverageRefusesKeptSubjectsWithoutAFrame(t *testing.T) {
	for name, kept := range map[string]nativeInstance{
		"no position": {Name: "sampan"},
		"behind":      {Name: "sampan", Position: &[3]float64{0, -10, 0}},
		"outside":     {Name: "sampan", Position: &[3]float64{50, 10, 0}},
	} {
		coverage := &nativeLayoutCoverage{raster: coverageRaster()}
		if coverage.checkKept([]nativeInstance{kept}) || len(coverage.fixed) != 0 {
			t.Errorf("%s: a kept subject was accepted: %v", name, coverage.fixed)
		}
	}
}

// TestNativeCoverageRecordsKeptSubjectsInFrame
//
//	tests: nativeLayoutCoverage.checkKept
//	behaviour: kept subjects inside the frame are accepted and each leaves its place in the frame
//	added: 2026-12-11
//	anti-test of: TestNativeCoverageRefusesKeptSubjectsWithoutAFrame
func TestNativeCoverageRecordsKeptSubjectsInFrame(t *testing.T) {
	// A broken implementation that refuses every kept subject passes the
	// refusal test and fails here.
	coverage := &nativeLayoutCoverage{raster: coverageRaster()}
	if !coverage.checkKept(nil) || len(coverage.fixed) != 0 {
		t.Fatal("no kept subject was refused")
	}
	kept := []nativeInstance{
		{Name: "sampan", Position: &[3]float64{0, 10, 0}},
		{Name: "skiff", Position: &[3]float64{2, 10, 0}},
	}
	if !coverage.checkKept(kept) || len(coverage.fixed) != 2 || coverage.fixed[0] != [2]float64{.5, .5} {
		t.Errorf("kept subjects in frame: %v", coverage.fixed)
	}
}

// TestNativeCoverageRefusesAPlacementBesideAPriorOne
//
//	tests: nativeLayoutCoverage.check
//	behaviour: a placement too close in the frame to an earlier placement is refused with a guide
//	added: 2026-12-11
func TestNativeCoverageRefusesAPlacementBesideAPriorOne(t *testing.T) {
	coverage := &nativeLayoutCoverage{raster: coverageRaster(), separation: .2}
	prior := []nativePlacement{{Name: "sampan", East: .5, North: 10}}
	place := []nativePlacement{{Name: "orca", East: 0, North: 10}}
	err := coverage.check(place, prior, nil)
	if err == nil || !strings.Contains(err.Error(), `place "orca"`) {
		t.Errorf("a placement beside a prior one was accepted: %v", err)
	}
}

// TestNativeCoverageIgnoresPriorPlacementsThatCannotCrowd
//
//	tests: nativeLayoutCoverage.check
//	behaviour: prior placements behind the camera or far across the frame leave a placement accepted
//	added: 2026-12-11
//	anti-test of: TestNativeCoverageRefusesAPlacementBesideAPriorOne
func TestNativeCoverageIgnoresPriorPlacementsThatCannotCrowd(t *testing.T) {
	// A broken implementation that refuses whenever a prior placement
	// exists passes the refusal test and fails here.
	coverage := &nativeLayoutCoverage{raster: coverageRaster(), separation: .2}
	prior := []nativePlacement{{Name: "behind", East: 0, North: -10}, {Name: "across", East: 5, North: 10}}
	place := []nativePlacement{{Name: "orca", East: 0, North: 10}}
	if err := coverage.check(place, prior, nil); err != nil {
		t.Errorf("a placement was refused: %v", err)
	}
}

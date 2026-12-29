package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/set/mocks"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// seaStage is an open-water set with an overhead camera and a quarter
// view, a kept boat at the origin of the set, and a plan that adds an orca.
func seaStage(t *testing.T) (nativeEvidence, nativePlan) {
	t.Helper()
	home := t.TempDir()
	raw := strings.Replace(string(sets.ClayBall()), `    front:
      location: {at: [0, -4, 0]}
      orientation: {look_at: [0, 0, 0]}`, `    above:
      location: {at: [-1507, -2, 9]}
      orientation: {look_at: [-1500, 0, 0.3]}
    quarter:
      location: {at: [-1504, 6, 1.6]}
      orientation: {look_at: [-1500, 2.5, 0.4]}`, 1)
	put(t, home, "set.yaml", raw)
	heading, water := 0.0, 0.0
	stage := nativeEvidence{ID: "sea", Kind: nativeSet, Source: filepath.Join(home, "set.yaml"), Waterline: &water,
		CameraViews: []nativeCameraView{
			{Name: "above", Eye: []float64{-1507, -2, 9}, Target: []float64{-1500, 0, 0.3}},
			{Name: "quarter", Eye: []float64{-1504, 6, 1.6}, Target: []float64{-1500, 2.5, 0.4}},
		}}
	boat := nativeInstance{Name: "sampan", Kind: "sampan", Position: &[3]float64{-1500, 0, 0}, Heading: &heading}
	return stage, nativePlan{Environment: stage.ID, Camera: "above", Kept: []nativeInstance{boat},
		Placements: []nativePlacement{{Name: "orca", Asset: "constructor/orca"}}}
}

// reselects is a model call that answers with the reply.
func reselects(reply string, failure error) nativeRequestCall {
	return func(context.Context, rashTarget, string, any) (string, error) { return reply, failure }
}

// TestNativeGuidanceHasNoPointsWithoutATargetOrAWidth
//
//	tests: nativeCoveragePoints
//	behaviour: a view with no target and no kept subject, or a zero field width, offers no points
//	added: 2026-12-11
//	anti-test of: TestNativePlacementGuidanceScalesWithTheSelectedCamera
func TestNativeGuidanceHasNoPointsWithoutATargetOrAWidth(t *testing.T) {
	// A broken implementation that always offers points passes the
	// scaling test, where points exist, and fails here.
	flat := nativeLayoutCoverage{raster: &nativeRaster{eye: maths.Local(), horizontal: 1, vertical: .5}}
	if got := nativeCoveragePoints(&flat, nativeCameraView{}, nil); got != nil {
		t.Errorf("a view with no target gave %v", got)
	}
	empty := nativeLayoutCoverage{raster: &nativeRaster{eye: maths.Local()}}
	if got := nativeCoveragePoints(&empty, nativeCameraView{Target: []float64{0, 5, 0}}, nil); got != nil {
		t.Errorf("a zero field width gave %v", got)
	}
}

// TestNativeCoverageRefusesWhatItCannotVerify
//
//	tests: checkNativeCoverageCamera, nativeCameraIsQuarter, nativeLayoutCoverage.checkKept
//	behaviour: unknown sets, unreadable sources, unframed subjects and bad reselections each stop or note
//	added: 2026-12-11
//	anti-test of: TestNativeCoverageUsesAuthoredQuarterAndChecksVisibleSurfacedOrigin
func TestNativeCoverageRefusesWhatItCannotVerify(t *testing.T) {
	// A broken implementation that always finds the quarter camera
	// passes the reselection test and fails on every case here.
	stage, plan := seaStage(t)
	evidence := []nativeEvidence{stage}
	target := rashTarget{outputTokens: 100}
	if coverage, receipt, err := checkNativeCoverageCamera(t.Context(), "a boat", &plan, evidence, target, nil); coverage != nil || receipt != nil || err != nil {
		t.Errorf("a brief with no framing cue was checked: %v", err)
	}
	if _, _, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &nativePlan{Environment: "elsewhere"}, evidence, target, nil); err == nil {
		t.Error("an unknown environment was checked")
	}
	gone := stage
	gone.Source = filepath.Join(t.TempDir(), "absent.yaml")
	if _, _, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &plan, []nativeEvidence{gone}, target, nil); err == nil {
		t.Error("a missing source was checked")
	}
	unframed := plan
	unframed.Kept = []nativeInstance{{Name: "sampan", Kind: "sampan"}}
	if _, receipt, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &unframed, evidence, target, nil); err != nil || receipt == nil || receipt.Unverified == "" {
		t.Errorf("a kept subject with no position was not noted: %+v, %v", receipt, err)
	}
	far := plan
	far.Kept = []nativeInstance{{Name: "sampan", Kind: "sampan", Position: &[3]float64{0, 0, -100}}}
	if _, _, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &far, evidence, target, nil); err == nil ||
		!strings.Contains(err.Error(), "no authored camera") {
		t.Errorf("subjects outside every view were framed: %v", err)
	}
	for name, call := range map[string]nativeRequestCall{
		"model failure": reselects("", errors.New("offline")),
		"bad reply":     reselects("nope", nil),
		"no match":      reselects(`{"camera":"nowhere"}`, nil),
	} {
		again := plan
		if _, _, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &again, evidence, target, call); err == nil {
			t.Errorf("%s: a reselection was accepted", name)
		}
	}
	if nativeCameraIsQuarter(nativeCameraView{Eye: []float64{1, 2}}, nil) {
		t.Error("a short eye was a quarter view")
	}
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable"))
	useSetReader(t, reader)
	if _, _, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief, &plan, evidence, target, nil); err == nil {
		t.Error("a scene the reader refused was checked")
	}
}

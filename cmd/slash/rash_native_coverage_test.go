package main

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/sets"
)

// TestNativePlacementGuidanceScalesWithTheSelectedCamera
//
//	tests: nativeCoveragePoints, nativeCoveredOrigin, nativeLayoutCoverage.separated
//	behaviour: suggested origins stay in frame and keep their relative place at any scene scale
//	added: 2026-12-09
func TestNativePlacementGuidanceScalesWithTheSelectedCamera(t *testing.T) {
	coverage := nativeLayoutCoverage{raster: &nativeRaster{eye: maths.Local(), horizontal: 1, vertical: .5},
		fixed: [][2]float64{{.5, .5}}, separation: .2}
	var reference [3]float64
	for i, depth := range []float64{1, .001, 1e6} {
		view := nativeCameraView{Target: []float64{0, depth, 0}}
		points := nativeCoveragePoints(&coverage, view, nil)
		if len(points) == 0 {
			t.Fatal("no guidance at depth", depth)
		}
		where := coverage.raster.project("origin", points[0])
		if !nativeCoveredOrigin(where) || !coverage.separated(*where.Fraction, coverage.fixed) {
			t.Fatalf("invalid suggestion at depth %g: %+v", depth, where)
		}
		if i == 0 {
			reference = points[0]
			continue
		}
		// Symmetric views may prefer either side. Their projected margins and suggested
		// relative depth should be consistent from a macro study to a mountain range.
		if math.Abs(math.Abs(points[0][0]/depth)-math.Abs(reference[0])) > 1e-8 ||
			math.Abs(points[0][1]/depth-reference[1]) > 1e-8 {
			t.Fatalf("guidance depends on absolute scene scale: %v at %g, vs %v", points[0], depth, reference)
		}
	}
}

// TestNativeCoverageUsesAuthoredQuarterAndChecksVisibleSurfacedOrigin
//
//	tests: checkNativeCoverageCamera, nativeLayoutCoverage.guides, nativeLayoutCoverage.check
//	behaviour: a visible-subjects brief reselects the quarter camera and checks origins and water height
//	added: 2026-12-09
func TestNativeCoverageUsesAuthoredQuarterAndChecksVisibleSurfacedOrigin(t *testing.T) {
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
	plan := nativePlan{
		Environment: stage.ID, Camera: "above", Kept: []nativeInstance{boat},
		Placements: []nativePlacement{{Name: "orca", Asset: "constructor/orca"}},
	}
	calls := 0
	coverage, receipt, err := checkNativeCoverageCamera(t.Context(), openWaterDayBrief,
		&plan, []nativeEvidence{stage}, rashTarget{outputTokens: 100},
		func(_ context.Context, target rashTarget, instruction string, prompt any) (string, error) {
			calls++
			if target.replySchema == nil || instruction != nativeCoverageInstructions {
				t.Fatalf("camera reselect did not use the bounded exact name contract: %+v", target)
			}
			return `{"camera":"quarter"}`, nil
		})
	if err != nil || coverage == nil || receipt == nil || receipt.Initial != "above" ||
		len(receipt.Offered) != 1 || receipt.Offered[0] != "quarter" || plan.Camera != "quarter" || calls != 1 {
		t.Fatalf("wrong checked view: %+v, %+v, %v", plan, receipt, err)
	}
	frame := nativeFrameForLayout(plan, stage.CameraViews)
	guides := coverage.guides(plan.Placements, frame)
	if len(guides) != 1 || len(guides[0].SuggestedENU) < 1 || guides[0].WaterUpRange == nil {
		t.Fatalf("no checked point/height hints for the local surface: %+v", guides)
	}
	hint := coverage.suggestions[0]
	place := nativePlacement{Name: "orca", East: hint[0], North: hint[1], Up: hint[2]}
	if err := coverage.check([]nativePlacement{place}, nil, frame); err != nil {
		t.Fatalf("model-picked suggested origin rejected: %v", err)
	}
	for _, bad := range []nativePlacement{
		{Name: "orca", East: -1485, North: -2.5, Up: 4.2},
		{Name: "orca", East: hint[0], North: hint[1], Up: 5},
		{Name: "orca", East: -1500, North: 0, Up: 0},
	} {
		if err := coverage.check([]nativePlacement{bad}, nil, frame); !errors.Is(err, errNativeWire) ||
			!strings.Contains(err.Error(), "suggested_origin_points_enu_m") {
			t.Errorf("unchecked origin %+v missed actionable repair: %v", bad, err)
		}
	}
}

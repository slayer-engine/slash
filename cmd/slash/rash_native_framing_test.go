package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// TestNativeFrameChecksPlacementOriginsWithTheSelectedCamera
//
//	tests: nativeFramePositions, nativeRasterAt, nativeRaster.project
//	behaviour: origins are inside, outside or behind the frame of the selected authored camera
//	added: 2026-12-09
func TestNativeFrameChecksPlacementOriginsWithTheSelectedCamera(t *testing.T) {
	const raw = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: framing check
  setting: space
  light: none
  seed: 1
  film: {width: 600, height: 300, wide: 90}
  cameras:
    north: {location: {at: [0, 0, 1]}, orientation: {look_at: [0, 10, 1]}}
    south: {location: {at: [0, 0, 1]}, orientation: {look_at: [0, -10, 1]}}
  set:
    things:
      center: {kind: log, seed: 3, position: {east: {value: 0, unit: m}, north: {value: 20, unit: m}, up: {value: 1, unit: m}}}
      right: {kind: log, seed: 2, position: {east: {value: 25, unit: m}, north: {value: 20, unit: m}, up: {value: 1, unit: m}}}
`
	scene, err := set.Read("framing.yaml", []byte(strings.TrimSpace(raw)))
	if err != nil {
		t.Fatal(err)
	}
	plan := nativePlan{Kept: []nativeInstance{{Name: "center"}}, Placements: []nativePlacement{{Name: "right"}}}
	points := nativeFramePositions(scene, plan)
	if len(points) != 2 || points[0].Location != "inside frame" || points[0].Fraction == nil ||
		*points[0].Fraction != [2]float64{.5, .5} || points[1].Location != "outside frame" {
		t.Fatalf("north framing: %+v", points)
	}
	plan.Camera = "south"
	points = nativeFramePositions(scene, plan)
	if len(points) != 2 || points[0].Location != "behind camera" || points[1].Fraction != nil {
		t.Fatalf("south framing: %+v", points)
	}
}

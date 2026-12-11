package main

import (
	"fmt"
	"math"
	"slices"
)

// Translate the local origin without rotating the set's ENU axes. The absolute
// offset belongs in the local receipt and stays out of the model prompt.
type nativeLayoutFrame struct {
	Anchor      string     `json:"anchor"`
	WorldOrigin [3]float64 `json:"world_origin_enu_m"`
}

// nativeFrameForLayout chooses a bounded planner frame around the retained scene evidence.
func nativeFrameForLayout(plan nativePlan, cameras []nativeCameraView) *nativeLayoutFrame {
	for _, kept := range plan.Kept {
		if kept.Position != nil && boundedNativeLayoutPoint(*kept.Position) {
			return &nativeLayoutFrame{"existing " + nativeLabel(kept.Name), *kept.Position}
		}
	}
	for _, camera := range cameras {
		if camera.Name != plan.Camera || len(camera.Target) != 3 {
			continue
		}
		target := [3]float64(camera.Target)
		if boundedNativeLayoutPoint(target) {
			return &nativeLayoutFrame{"aim of " + nativeLabel(camera.Name), target}
		}
	}
	return nil
}

// label formats the coordinate basis supplied with a layout request.
func (frame *nativeLayoutFrame) label() string {
	if frame == nil {
		return ""
	}
	return "Metre offsets in east, north, up from " + frame.Anchor + " at [0,0,0]"
}

// relative subtracts the layout origin from a world location.
func (frame *nativeLayoutFrame) relative(point [3]float64) [3]float64 {
	return [3]float64{point[0] - frame.WorldOrigin[0], point[1] - frame.WorldOrigin[1], point[2] - frame.WorldOrigin[2]}
}

// relativeView translates a complete camera coordinate triple into the layout frame.
func (frame *nativeLayoutFrame) relativeView(point []float64) []float64 {
	if len(point) != 3 {
		return point
	}
	offset := frame.relative([3]float64(point))
	return offset[:]
}

// relativeEvidence copies evidence with coordinates translated for the layout model.
func (frame *nativeLayoutFrame) relativeEvidence(rows []nativeModelEvidence) []nativeModelEvidence {
	if frame == nil {
		return rows
	}
	for i := range rows {
		row := &rows[i]
		row.CameraViews = slices.Clone(row.CameraViews)
		for j := range row.CameraViews {
			view := &row.CameraViews[j]
			view.Eye, view.Target = frame.relativeView(view.Eye), frame.relativeView(view.Target)
		}
		row.Landmarks = slices.Clone(row.Landmarks)
		for j := range row.Landmarks {
			mark := &row.Landmarks[j]
			p := frame.relative([3]float64{mark.East, mark.North, mark.Up})
			mark.East, mark.North, mark.Up = p[0], p[1], p[2]
		}
		for j := range row.Instances {
			instance := &row.Instances[j]
			if instance.Position != nil {
				p := frame.relative(*instance.Position)
				instance.Position = &p
			}
		}
		if row.Waterline != nil {
			up := *row.Waterline - frame.WorldOrigin[2]
			row.Waterline = &up
		}
	}
	return rows
}

// absolutePlacements restores accepted layout positions to world coordinates.
func (frame *nativeLayoutFrame) absolutePlacements(placements []nativePlacement) ([]nativePlacement, error) {
	if frame == nil {
		return placements, nil
	}
	placed := slices.Clone(placements)
	for i := range placed {
		p := &placed[i]
		point := [3]float64{p.East + frame.WorldOrigin[0], p.North + frame.WorldOrigin[1], p.Up + frame.WorldOrigin[2]}
		if !boundedNativeLayoutPoint(point) {
			return nil, fmt.Errorf("%w: layout offset for %q leaves the set's metre bounds", errNativeWire, p.Name)
		}
		p.East, p.North, p.Up = point[0], point[1], point[2]
	}
	return placed, nil
}

// boundedNativeLayoutPoint requires every local coordinate to lie inside the layout limits.
func boundedNativeLayoutPoint(p [3]float64) bool {
	return math.Abs(p[0]) <= 1e6 && math.Abs(p[1]) <= 1e6 && math.Abs(p[2]) <= 1e6
}

// authoredNativeWaterline reads the authored water level in the planner’s scene units.
func authoredNativeWaterline(metadata nativeSceneMetadata) *float64 {
	unit := metadata.Scene.World["unit"]
	var scale float64
	if unit.Decode(&scale) != nil || scale != 1 {
		return nil
	}
	ocean := metadata.Scene.World["ocean"]
	middle := powerYAMLValue(&ocean, "middle")
	if middle == nil {
		return nil
	}
	var coordinates []float64
	if middle.Decode(&coordinates) != nil {
		return nil
	}
	if p := finiteNativeTriple(coordinates); p != nil {
		return &p[2]
	}
	return nil
}

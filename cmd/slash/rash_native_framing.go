package main

import (
	"math"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
)

// The frame check describes the projected placement origins before tracing.
// Size, articulation, occlusion, atmospheric bending and reflections are
// properties of the final picture and cannot be established here.
type nativeFramePosition struct {
	Name     string      `json:"name"`
	Location string      `json:"origin_location"`
	Fraction *[2]float64 `json:"frame_fraction_xy,omitempty"`
}

type nativeRaster struct {
	eye                  maths.Subspace
	horizontal, vertical float64
}

// nativeRasterAt resolves an authored camera and film into a projection for placement checks.
func nativeRasterAt(scene set.Set, name string) *nativeRaster {
	film, ok := scene.Film()
	if !ok {
		return nil
	}
	if _, rigged := film.Rig(); rigged {
		return nil
	}
	if world, exists := scene.World(); exists && world.Unit() != 1 {
		return nil
	}
	cameras := scene.Cameras()
	if len(cameras) == 0 {
		return nil
	}
	if name == "" {
		name = cameras[0]
	}
	if scene.CameraUsesOrbitingBody(name) {
		return nil
	}
	shot, err := scene.Shot(name, func(string) (maths.Vec, bool) { return maths.Vec{}, false })
	if err != nil {
		return nil
	}
	width, height, _ := film.Size()
	if width < 1 || height < 1 {
		return nil
	}
	lens := shot.Lens()
	if lens.Wide == 0 {
		lens.Wide = film.Wide() * maths.Degree
	}
	if optics, exists := shot.Optics(); exists {
		if optics.Projection() != "rectilinear" {
			return nil
		}
		lens.Wide = optics.Wide(width, height)
	}
	// The corner ray carries the tracer's own horizontal and vertical
	// field limits, including its default lens and raster aspect ratio.
	corner := lens.RayThrough(0, 0, -0.5, -0.5, width, height, maths.Band{}).Dir
	horizontal, vertical := corner.X/corner.Z, -corner.Y/corner.Z
	// A field of view under 180 degrees, which the reader enforces, gives positive limits.
	return &nativeRaster{shot.Eye(), horizontal, vertical}
}

// project projects a positioned point into the selected camera’s normalized frame.
func (raster nativeRaster) project(name string, point [3]float64) nativeFramePosition {
	local := raster.eye.In(maths.V(point[0], point[2], -point[1]))
	origin := nativeFramePosition{Name: name, Location: "behind camera"}
	if local.Z < 0 {
		u := .5 + .5*(local.X/-local.Z)/raster.horizontal
		v := .5 - .5*(local.Y/-local.Z)/raster.vertical
		origin.Location = "outside frame"
		if !math.IsInf(u, 0) && !math.IsInf(v, 0) && !math.IsNaN(u) && !math.IsNaN(v) {
			origin.Fraction = &[2]float64{u, v}
			if u >= 0 && u <= 1 && v >= 0 && v <= 1 {
				origin.Location = "inside frame"
			}
		}
	}
	return origin
}

// nativeFramePositions projects the planned positions through the selected authored camera.
func nativeFramePositions(scene set.Set, plan nativePlan) []nativeFramePosition {
	raster := nativeRasterAt(scene, plan.Camera)
	if raster == nil {
		return nil
	}
	names := map[string]bool{}
	for _, place := range plan.Placements {
		names[place.Name] = true
	}
	for _, kept := range plan.Kept {
		names[kept.Name] = true
	}
	var results []nativeFramePosition
	for _, item := range scene.Things() {
		where, found := item.Position()
		if !names[item.Name()] || !found {
			continue
		}
		point := [3]float64{where.East(), where.North(), where.Up()}
		results = append(results, raster.project(item.Name(), point))
	}
	slices.SortFunc(results, func(a, b nativeFramePosition) int { return strings.Compare(a.Name, b.Name) })
	return results
}

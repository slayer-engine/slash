package main

import (
	"fmt"
	"math"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
)

// Check the cases in which a compact world's static camera is fully
// enclosed by its own opaque inline geometry. The actual preview is
// still needed for framing, occlusion and lighting.
func checkCompactWorldEye(raw []byte) error {
	scene, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		return err
	}
	world, hasWorld := scene.World()
	names := scene.Cameras()
	if !scene.InSpace() || !hasWorld || world.Unit() != 1 || len(names) != 1 ||
		scene.CameraUsesOrbitingBody(names[0]) {
		return nil
	}
	shot, err := scene.Shot(names[0], func(string) (maths.Vec, bool) { return maths.Vec{}, false })
	if err != nil {
		return nil
	}
	eye := shot.Eye().Origin
	opaque := map[string]bool{}
	for _, material := range world.Materials() {
		_, clear := material.Clear()
		opaque[material.Name()] = !clear
	}
	for _, box := range world.Boxes() {
		heading, _ := box.Heading()
		_, surface := box.SurfaceFrame()
		if heading != 0 || surface || box.Body() != "" || !opaque[box.Material()] {
			continue
		}
		offset, size := eye.Sub(box.Middle()), box.Size()
		if 2*math.Abs(offset.X) < size.X && 2*math.Abs(offset.Y) < size.Y && 2*math.Abs(offset.Z) < size.Z {
			return fmt.Errorf("camera %q is inside opaque scene.world.boxes.%s; move its eye outside the box and keep the requested viewpoint", shot.Name(), box.Name())
		}
	}
	for _, sphere := range world.Spheres() {
		if _, moving := sphere.Motion(); moving || !opaque[sphere.Material()] {
			continue
		}
		if eye.Sub(sphere.Middle()).Len() < sphere.Radius() {
			return fmt.Errorf("camera %q is inside opaque scene.world.spheres.%s; move its eye outside the sphere and keep the requested viewpoint", shot.Name(), sphere.Name())
		}
	}
	return nil
}

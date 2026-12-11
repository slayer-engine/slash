package main

import (
	"fmt"
	"math"

	"github.com/slayer-engine/manufactory/geom"
)

// countedGeometryPlacementHint gives the model two verified open positions
// when one existing sphere anchors a simple, symmetric arrangement.
func countedGeometryPlacementHint(asked request) string {
	add := countedGeometry(asked)
	if add.branch != "spheres" || add.count != 2 {
		return ""
	}
	source, ok := asStanza(string(asked.source.Bytes()))
	scene := geometryMap(source, "scene")
	existing := geometryMap(geometryMap(scene, "world"), add.branch)
	view := simpleGeometryView(scene)
	if !ok || len(existing) != 1 || view == nil {
		return ""
	}
	for _, value := range existing {
		anchor, ok := add.geometry(value)
		if !ok {
			return ""
		}
		left, right, ok := view.flank(anchor)
		if ok {
			return fmt.Sprintf("\nPlacement hint from this camera and existing sphere: use radius %.4g "+
				"with middle %s for one new sphere and middle %s for the other. "+
				"These are two free slots in the existing frame.",
				left.radius, inline(left.middle), inline(right.middle))
		}
	}
	return ""
}

// flank selects the camera-relative side of the placed reference object.
func (view geometryView) flank(anchor placedGeometry) (placedGeometry, placedGeometry, bool) {
	for _, proportion := range []float64{0.3, 0.15, 0.08} {
		radius := proportion * anchor.radius
		side := view.right.Scale(1.2*anchor.radius + radius)
		left := placedGeometry{middle: anchor.middle.Sub(side), radius: radius}
		right := placedGeometry{middle: anchor.middle.Add(side), radius: radius}
		if view.contains(left) && view.contains(right) && !view.overlaps(anchor, left) &&
			!view.overlaps(anchor, right) && !view.overlaps(left, right) {
			return left, right, true
		}
	}
	return placedGeometry{}, placedGeometry{}, false
}

// geometryView describes the ordinary single-camera look-at perspective.
// Other camera formats still get the world-space spacing check.
type geometryView struct {
	at, forward, right, up geom.Vec3
	horizontal, vertical   float64
}

// simpleGeometryView extracts the supported camera pose for geometry placement checks.
func simpleGeometryView(scene map[string]any) *geometryView {
	cameras := geometryMap(scene, "cameras")
	if len(cameras) != 1 {
		return nil
	}
	for name := range cameras {
		camera := geometryMap(cameras, name)
		location, orientation := geometryMap(camera, "location"), geometryMap(camera, "orientation")
		at, atOK := geometryVector(location["at"])
		target, targetOK := geometryVector(orientation["look_at"])
		film := geometryMap(scene, "film")
		wide, wideOK := geometryNumber(film["wide"])
		width, widthOK := geometryNumber(film["width"])
		height, heightOK := geometryNumber(film["height"])
		if len(location) != 1 || len(orientation) != 1 || !atOK || !targetOK ||
			!wideOK || !widthOK || !heightOK || wide <= 0 || wide >= 180 || width <= 0 || height <= 0 {
			return nil
		}
		forward := target.Sub(at).Normalize()
		right := forward.Cross(geom.Vec3{0, 0, 1}).Normalize()
		if right == (geom.Vec3{}) {
			return nil
		}
		horizontal := math.Tan(wide * math.Pi / 360)
		return &geometryView{at: at, forward: forward, right: right, up: right.Cross(forward),
			horizontal: horizontal, vertical: horizontal * height / width}
	}
	return nil
}

// contains compares the whole sphere with the four perspective side planes.
func (view geometryView) contains(shape placedGeometry) bool {
	position := shape.middle.Sub(view.at)
	depth := position.Dot(view.forward)
	return depth*view.horizontal-math.Abs(position.Dot(view.right)) >
		shape.radius*math.Hypot(1, view.horizontal) &&
		depth*view.vertical-math.Abs(position.Dot(view.up)) >
			shape.radius*math.Hypot(1, view.vertical)
}

// overlaps compares the angular cones occupied by two spheres in the image.
func (view geometryView) overlaps(first, second placedGeometry) bool {
	a, b := first.middle.Sub(view.at), second.middle.Sub(view.at)
	aLen, bLen := math.Sqrt(a.Dot(a)), math.Sqrt(b.Dot(b))
	if aLen <= first.radius || bLen <= second.radius {
		return true
	}
	cos := max(-1, min(1, a.Dot(b)/(aLen*bLen)))
	return math.Acos(cos) <= math.Asin(first.radius/aLen)+math.Asin(second.radius/bLen)
}

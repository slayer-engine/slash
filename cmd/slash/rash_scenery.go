package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	yaml "gopkg.in/yaml.v3"
)

type sceneryStudio struct {
	bounds         maths.Box
	envelopes      []maths.Box
	boxes, spheres map[string]any
	anchored       bool
}

type sceneryShape struct {
	studio *sceneryStudio
	sceneryElement
	cos, sin float64
}

// buildSceneryStudy checks a scenery plan and emits the corresponding Slayer set.
func buildSceneryStudy(plan sceneryPlan) ([]byte, error) {
	if err := plan.check(); err != nil {
		return nil, err
	}
	layout, err := plan.place()
	if err != nil {
		return nil, err
	}
	studio := sceneryStudio{boxes: map[string]any{}, spheres: map[string]any{}}
	for _, element := range layout {
		sin, cos := math.Sincos(element.Turn * maths.Degree)
		shape := sceneryShape{&studio, element, cos, sin}
		sceneryForms[element.Kind](shape)
	}
	if len(studio.boxes)+len(studio.spheres) > 1600 {
		return nil, fmt.Errorf("reduce the plan to 1600 native geometry parts or fewer")
	}
	camera, center := studio.camera()
	sceneryGround(&studio, plan.Ground)
	world := sceneryWorld(plan.Light)
	world["boxes"], world["spheres"] = studio.boxes, studio.spheres
	scene := map[string]any{
		"name": strings.TrimSpace(plan.Title), "setting": "space", "light": "none", "renderer": "cpu",
		"film": map[string]any{"width": sceneryWidth, "height": sceneryHeight, "wide": sceneryWide, "rays": 2, "exposure": 1.1},
		"cameras": map[string]any{"overview": map[string]any{
			"location": map[string]any{"at": sceneryXYZ(camera)}, "orientation": map[string]any{"look_at": sceneryXYZ(center)},
		}}, "world": world,
	}
	// The scene holds strings, finite numbers and maps of them, which
	// always marshal.
	raw, _ := yaml.Marshal(map[string]any{schemaKey: schemaURL, "scene": scene})
	if _, err := sceneryProfiles.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset); err != nil {
		return nil, fmt.Errorf("check the composed Slayer scene: %w", err)
	}
	return raw, nil
}

// place expands copies in the map frame and checks major neighbouring masses.
func (plan sceneryPlan) place() ([]sceneryElement, error) {
	var layout []sceneryElement
	for _, element := range plan.Elements {
		for index := range max(element.Repeat, 1) {
			copy := element
			if element.Repeat > 1 {
				copy.Name = fmt.Sprintf("%s__%d", element.Name, index+1)
				copy.At[0] += float64(index) * element.Step[0]
				copy.At[1] += float64(index) * element.Step[1]
			}
			for _, other := range layout {
				if sceneryOverlap(copy, other) {
					point := sceneryClearPosition(copy, other)
					return nil, fmt.Errorf("the solids %s and %s overlap. To clear %s, change the at array for %s to [%.2f, %.2f, %.2f] or resize it", copy.Name, other.Name, other.Name, element.Name, element.At[0]+point[0]-copy.At[0], element.At[1]+point[1]-copy.At[1], element.At[2])
				}
			}
			layout = append(layout, copy)
		}
	}
	if len(layout) > 64 {
		return nil, fmt.Errorf("use at most 64 placements after expanding repeats")
	}
	return layout, nil
}

// sceneryClearPosition suggests the shortest axis-aligned move outside a
// neighbour's rotated bounding box. The next model plan is checked again.
func sceneryClearPosition(element, other sceneryElement) [2]float64 {
	width := func(e sceneryElement, axis int) float64 {
		sin, cos := math.Sincos(e.Turn * maths.Degree)
		return (math.Abs(cos)*e.Size[axis] + math.Abs(sin)*e.Size[1-axis]) / 2
	}
	target := [2]float64{element.At[0], element.At[1]}
	best := math.Inf(1)
	for axis := range 2 {
		clearance := width(element, axis) + width(other, axis) + 0.5
		delta := element.At[axis] - other.At[axis]
		motion := math.Copysign(clearance, delta) - delta
		if math.Abs(motion) < best {
			best = math.Abs(motion)
			target = [2]float64{element.At[0], element.At[1]}
			target[axis] += motion
		}
	}
	return target
}

// sceneryMass recognizes shapes that contribute to the study’s overall massing.
func sceneryMass(kind string) bool {
	switch kind {
	case "gabled-hall", "tank", "stack", "dome", "arbor", "capsule", "spire":
		return true
	}
	return false
}

// sceneryOverlap is the separating-axis test on the oriented footprints,
// with a small allowance for contact and trim. Open forms and layered terrain
// deliberately remain composable with paths, walls and planting.
func sceneryOverlap(a, b sceneryElement) bool {
	const allowance = .08
	if !sceneryMass(a.Kind) || !sceneryMass(b.Kind) ||
		min(a.At[2]+a.Size[2], b.At[2]+b.Size[2])-max(a.At[2], b.At[2]) <= allowance {
		return false
	}
	basis := func(turn float64) [2]maths.Vec {
		sin, cos := math.Sincos(turn * maths.Degree)
		return [2]maths.Vec{maths.V(cos, -sin, 0), maths.V(sin, cos, 0)}
	}
	ab, bb := basis(a.Turn), basis(b.Turn)
	delta := maths.V(b.At[0]-a.At[0], b.At[1]-a.At[1], 0)
	width := func(e sceneryElement, b [2]maths.Vec, axis maths.Vec) float64 {
		return (math.Abs(axis.Dot(b[0]))*e.Size[0] + math.Abs(axis.Dot(b[1]))*e.Size[1]) / 2
	}
	for _, axis := range [4]maths.Vec{ab[0], ab[1], bb[0], bb[1]} {
		if math.Abs(delta.Dot(axis))+allowance >= width(a, ab, axis)+width(b, bb, axis) {
			return false
		}
	}
	return true
}

// point transforms a local shape coordinate into its placed scene coordinate.
func (shape sceneryShape) point(x, y, z float64) maths.Vec {
	return maths.V(shape.At[0]+x*shape.cos+y*shape.sin, shape.At[1]-x*shape.sin+y*shape.cos, shape.At[2]+z)
}

// named derives a unique part name from the parent shape name.
func (shape sceneryShape) named(part string) string {
	if part == "" {
		return shape.Name
	}
	return shape.Name + "__" + part
}

// box adds a box at the transformed local position using the named finish.
func (shape sceneryShape) box(part string, x, y, z, w, d, h float64, material string) {
	point := shape.point(x, y, z+h/2)
	value := powerConceptBox(point.X, point.Y, point.Z, w, d, h, material)
	if shape.Turn != 0 {
		value["heading"] = map[string]any{"value": shape.Turn, "unit": "deg"}
	}
	shape.studio.boxes[shape.named(part)] = value
	half := maths.V((math.Abs(shape.cos)*w+math.Abs(shape.sin)*d)/2, (math.Abs(shape.sin)*w+math.Abs(shape.cos)*d)/2, h/2)
	shape.studio.enclose(point, half)
}

// sphere adds a sphere with the selected material at a transformed point.
func (shape sceneryShape) sphere(part string, x, y, z, radius float64, material string) {
	point := shape.point(x, y, z)
	shape.studio.spheres[shape.named(part)] = map[string]any{"middle": sceneryXYZ(point), "radius": radius, "material": material, "source": "eye"}
	shape.studio.enclose(point, maths.V(radius, radius, radius))
}

// enclose extends the studio’s measured envelope to include a new shape.
func (studio *sceneryStudio) enclose(point, half maths.Vec) {
	low, high := point.Sub(half), point.Add(half)
	studio.envelopes = append(studio.envelopes, maths.NewBox(low, high))
	if studio.anchored {
		a, b := studio.bounds.Min, studio.bounds.Max
		low = maths.V(min(a.X, low.X), min(a.Y, low.Y), min(a.Z, low.Z))
		high = maths.V(max(b.X, high.X), max(b.Y, high.Y), max(b.Z, high.Z))
	}
	studio.bounds, studio.anchored = maths.NewBox(low, high), true
}

const sceneryWidth, sceneryHeight, sceneryWide = 760, 510, 44

// camera selects a camera and aim from the completed studio bounds.
func (studio sceneryStudio) camera() (maths.Vec, maths.Vec) {
	low, high := studio.bounds.Min, studio.bounds.Max
	center := low.Add(high).Scale(.5)
	outward := maths.V(.60, -.82, .67).Unit()
	right := maths.ZAxis.Cross(outward).Unit()
	up := outward.Cross(right).Unit()
	tanH := math.Tan(sceneryWide * maths.Degree / 2)
	tanV := tanH * sceneryHeight / sceneryWidth
	distance := .15
	for _, shape := range studio.envelopes {
		for _, x := range [...]float64{shape.Min.X, shape.Max.X} {
			for _, y := range [...]float64{shape.Min.Y, shape.Max.Y} {
				for _, z := range [...]float64{shape.Min.Z, shape.Max.Z} {
					offset := maths.V(x, y, z).Sub(center)
					edge := max(math.Abs(offset.Dot(right))/tanH, math.Abs(offset.Dot(up))/tanV)
					distance = max(distance, offset.Dot(outward)+1.14*edge)
				}
			}
		}
	}
	return center.Add(outward.Scale(distance)), center
}

// sceneryXYZ encodes a vector’s coordinates as a YAML-ready triple.
func sceneryXYZ(v maths.Vec) [3]float64 { return [3]float64{v.X, v.Y, v.Z} }

// sceneryGround lays out the ground witness below the model bounds.
func sceneryGround(studio *sceneryStudio, ground string) {
	low, high := studio.bounds.Min, studio.bounds.Max
	center, size := low.Add(high).Scale(.5), high.Sub(low)
	spread := max(35, 12*max(size.X, size.Y, size.Z))
	z := -.16
	if ground == "water" {
		z = -.165 // keep the sea surface slightly below the modelled shore
	}
	studio.boxes["scenery-ground"] = powerConceptBox(center.X, center.Y, z, spread, spread, .32, ground)
}

var sceneryColors = map[string]exteriorRGB{
	"grass": {.18, .32, .095}, "forest": {.065, .19, .075}, "sand": {.65, .49, .30}, "stone": {.36, .37, .38},
	"snow": {.82, .87, .91}, "teal": {.055, .33, .32}, "blue": {.052, .22, .53}, "red": {.56, .085, .058},
	"brick": {.48, .195, .102}, "copper": {.59, .31, .145}, "wood": {.37, .19, .092}, "ivory": {.76, .71, .60},
	"slate": {.105, .158, .205}, "steel": {.49, .54, .55}, "violet": {.34, .125, .49}, "gold": {.73, .51, .09},
	"water": {.045, .20, .31}, "glass": {.060, .135, .19}, "soil": {.26, .17, .090}, "green-light": {.22, .40, .13},
}

// sceneryWorld assembles the study’s materials and selected lighting.
func sceneryWorld(light string) map[string]any {
	materials := map[string]any{}
	for key, color := range sceneryColors {
		materials[key] = map[string]any{"colour": sceneryRGB(color), "source": "eye"}
	}
	key, fill := exteriorRGB{1.75, 1.61, 1.38}, exteriorRGB{.55, .66, .77}
	horizon, zenith := exteriorRGB{.42, .60, .78}, exteriorRGB{.20, .39, .62}
	switch light {
	case "dusk":
		key, fill = exteriorRGB{1.19, .64, .40}, exteriorRGB{.42, .50, .83}
		horizon, zenith = exteriorRGB{.43, .26, .31}, exteriorRGB{.14, .22, .43}
	case "overcast":
		key, fill = exteriorRGB{1.05, 1.08, 1.14}, exteriorRGB{.77, .81, .88}
		horizon, zenith = exteriorRGB{.62, .66, .70}, exteriorRGB{.48, .53, .62}
	}
	return map[string]any{
		"unit": 1, "materials": materials,
		"suns": map[string]any{
			"key":  map[string]any{"toward": [3]float64{-1.5, -1.7, 2.8}, "colour": sceneryRGB(key), "source": "eye"},
			"fill": map[string]any{"toward": [3]float64{1.25, .9, 2.0}, "colour": sceneryRGB(fill), "source": "eye"},
		},
		"sky": map[string]any{"horizon": sceneryRGB(horizon), "zenith": sceneryRGB(zenith), "ground": sceneryRGB(exteriorRGB{.12, .14, .18}), "source": "eye"},
	}
}

// sceneryRGB encodes a scenery finish colour in linear RGB.
func sceneryRGB(color exteriorRGB) map[string]any { return map[string]any{"srgb_linear": color} }

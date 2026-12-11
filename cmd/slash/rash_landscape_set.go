package main

import (
	"fmt"
	"math"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/session/placement"
	"gopkg.in/yaml.v3"
)

const (
	landscapeSeed   = 74
	landscapeWidth  = 960
	landscapeHeight = 540
)

type landscapeFootprint struct {
	radius, bottom, top float64
}

type landscapeLayout struct {
	things                      map[string]any
	east, north, radius, height float64
}

// landscapeFootprints measures constructor footprints for the authored landscape subjects.
func landscapeFootprints(subjects []landscapeSubject) ([]landscapeFootprint, float64, error) {
	var footprints []landscapeFootprint
	unit := .5
	for _, item := range subjects {
		kind, err := manufacture.KindNamed(item.Kind)
		if err != nil || manufacture.Deforms(kind) {
			return nil, 0, fmt.Errorf("%q has no static native placement extent", item.Kind)
		}
		seed := manufacture.Sow(placement.Seed(landscapeSeed, item.Seed))
		box, err := manufacture.ExtentOf(kind, seed)
		if err != nil || !finiteFrameBox(box) {
			return nil, 0, fmt.Errorf("%q has no finite native extent for this seed", item.Kind)
		}
		radius := math.Hypot(max(math.Abs(box.Min.X), math.Abs(box.Max.X)),
			max(math.Abs(box.Min.Z), math.Abs(box.Max.Z))) * item.Scale
		bottom, top := box.Min.Y*item.Scale, box.Max.Y*item.Scale
		if radius <= 0 || radius > 10000 || top-bottom <= 0 || top-bottom > 10000 {
			return nil, 0, fmt.Errorf("%q has an unsupported static landscape scale", item.Kind)
		}
		footprints = append(footprints, landscapeFootprint{radius, bottom, top})
		unit = max(unit, radius)
	}
	return footprints, unit, nil
}

// placeLandscapeSubjects fits the selected subjects into a layout using their measured footprints.
func placeLandscapeSubjects(subjects []landscapeSubject) (landscapeLayout, error) {
	feet, unit, err := landscapeFootprints(subjects)
	if err != nil {
		return landscapeLayout{}, err
	}
	made := landscapeLayout{things: make(map[string]any, len(subjects))}
	west, east := math.Inf(1), math.Inf(-1)
	south, north := math.Inf(1), math.Inf(-1)
	for i, subject := range subjects {
		x, y := subject.At[0]*unit, subject.At[1]*unit
		foot := feet[i]
		for earlier, other := range subjects[:i] {
			separation := math.Hypot(x-other.At[0]*unit, y-other.At[1]*unit)
			if separation < .68*(foot.radius+feet[earlier].radius) {
				return landscapeLayout{}, fmt.Errorf("space %q farther from %q", subject.Name, other.Name)
			}
		}
		west, east = min(west, x-foot.radius), max(east, x+foot.radius)
		south, north = min(south, y-foot.radius), max(north, y+foot.radius)
		made.height = max(made.height, foot.top-foot.bottom)
		made.things[subject.Name] = map[string]any{
			"kind": subject.Kind, "seed": subject.Seed, "scale": subject.Scale,
			"heading": nativeQuantity(subject.Heading, "deg"),
			"position": map[string]any{"east": nativeQuantity(x, "m"),
				"north": nativeQuantity(y, "m"), "up": nativeQuantity(-foot.bottom, "m")},
		}
	}
	made.east, made.north = (west+east)/2, (south+north)/2
	made.radius = math.Hypot(east-west, north-south) / 2
	return made, nil
}

type landscapeView struct {
	eye, aim    [3]float64
	east, north float64
	distance    float64
}

// fitLandscape chooses a camera frame around the landscape bounds.
func fitLandscape(layout landscapeLayout, camera landscapeCamera) landscapeView {
	east, north := math.Sincos(camera.Bearing * maths.Degree)
	tanWide := math.Tan(camera.Wide * maths.Degree / 2)
	tanHigh := tanWide * float64(landscapeHeight) / float64(landscapeWidth)
	distance := layout.radius + max(layout.radius*1.12/tanWide,
		layout.height*.82/tanHigh, 1.3)
	height := max(.38, layout.height*.68)
	switch camera.Height {
	case "eye":
		height = max(.7, layout.height*1.1)
	case "high":
		height = max(1, layout.height*1.6)
	}
	aimUp := min(layout.height*.48, height)
	return landscapeView{
		eye:  [3]float64{layout.east - east*distance, layout.north - north*distance, height},
		aim:  [3]float64{layout.east, layout.north, aimUp},
		east: east, north: north, distance: distance,
	}
}

// landscapeColour encodes a linear RGB colour and its requested strength.
func landscapeColour(rgb []float64, strength float64) map[string]any {
	return map[string]any{"srgb_linear": [3]float64{rgb[0] * strength, rgb[1] * strength, rgb[2] * strength}}
}

// landscapeLight places the scene light in the landscape camera frame.
func landscapeLight(plan landscapePlan, view landscapeView) map[string]any {
	around, across := math.Sincos(plan.Sun.Bearing * maths.Degree)
	up, flat := math.Sincos(plan.Sun.Elevation * maths.Degree)
	direction := [3]float64{
		flat * (view.east*across + view.north*around),
		flat * (view.north*across - view.east*around),
		up,
	}
	return map[string]any{"key-sun": map[string]any{
		"toward": direction, "colour": landscapeColour(plan.Sun.RGB, 2.8), "source": "eye",
	}}
}

// landscapeCloudDecks expresses the authored cloud deck positions in the scene frame.
func landscapeCloudDecks(plan []landscapeCloud, view landscapeView) map[string]any {
	out := make(map[string]any, len(plan))
	for i, cloud := range plan {
		depth := max(55, view.distance*5) * (1 + .25*float64(i))
		up := view.eye[2] + depth*math.Tan(cloud.Elevation*maths.Degree)
		base := [3]float64{view.eye[0] + view.east*depth, view.eye[1] + view.north*depth, up}
		size := [3]float64{depth * 1.6, depth * .26, depth * .055}
		out[fmt.Sprintf("band-%d", i+1)] = map[string]any{
			"base": base, "size": size, "colour": landscapeColour(cloud.RGB, 1),
			"coverage": cloud.Coverage, "extinction": 5 / depth, "scale": depth * .125,
			"seed": landscapeSeed + i*53, "source": "eye",
		}
	}
	return out
}

// buildLandscape compiles the planned layout, lighting and camera into a Slayer set.
func buildLandscape(plan landscapePlan) ([]byte, error) {
	layout, err := placeLandscapeSubjects(plan.Subjects)
	if err != nil {
		return nil, err
	}
	view := fitLandscape(layout, plan.Camera)
	floor := max(60, view.distance*13)
	world := map[string]any{
		"unit": 1,
		"materials": map[string]any{"landscape-floor": map[string]any{
			"colour": landscapeColour(plan.Ground, 1), "source": "eye",
		}},
		"boxes": map[string]any{"landscape-floor": map[string]any{
			"middle": [3]float64{layout.east, layout.north, -.15}, "size": [3]float64{floor, floor, .3},
			"material": "landscape-floor", "source": "eye",
		}},
		"sky": map[string]any{
			"horizon": landscapeColour(plan.Sky.Horizon, 1), "zenith": landscapeColour(plan.Sky.Zenith, 1),
			"ground": landscapeColour(plan.Ground, .45), "source": "eye",
		},
		"suns": landscapeLight(plan, view),
	}
	if len(plan.Clouds) != 0 {
		world["cloud-decks"] = landscapeCloudDecks(plan.Clouds, view)
	}
	root := map[string]any{schemaKey: schemaURL, "scene": map[string]any{
		"name": plan.Title, "setting": "space", "light": "none", "seed": landscapeSeed, "renderer": "cpu",
		"film": map[string]any{"width": landscapeWidth, "height": landscapeHeight, "rays": 2, "wide": plan.Camera.Wide, "exposure": 1.15},
		"cameras": map[string]any{"landscape": map[string]any{
			"location": map[string]any{"at": view.eye}, "orientation": map[string]any{"look_at": view.aim},
		}},
		"set": map[string]any{"things": layout.things}, "world": world,
	}}
	raw, err := yaml.Marshal(root)
	if err == nil {
		err = checkAuthoredSet(root, raw)
	}
	return raw, err
}

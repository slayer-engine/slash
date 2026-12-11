package main

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const workshopInstructions = `Compose a static workshop exhibit from several named mechanical shapes. Choose the dimensions, colors, placements, and repetition for the visual brief. Return only one compact JSON object with title and parts.
Every part has name (unique lowercase slug), kind, at, size and finish. at is the centre in global [X,Y,Z] in millimetres; size is local [X,Y,Z] in millimetres. For round parts the first two sizes are the same diameter and the third is axial length. Their local axis is +Z before rotation. Optional rotate is [X,Y,Z] degrees; [0,90,0] turns a shaft toward +X. Keep parts intended to share a shaft on its axis, with the same orientation and appropriate bore. A mounting base has independent sizes and Y is up.
Use 1 to 24 named parts. Kinds: gear (toothed visual disc); shaft (solid axle); flywheel (open hub, spokes and rim); crank (offset pin and web); bearing (rings and visible rollers); collar (bored ring); pulley (shallow groove); wheel (dark tyre); drum (narrow barrel with two end flanges); base (box). Finishes: steel, copper, brass, casting, dark, fin, paint. bore is the hole diameter in mm; omit on shaft, crank or base. For a part riding on a shaft use a bore slightly larger than the shaft diameter. Optional teeth applies only to gear (12–72).
For copies use repeat with count (2 to 12) and either step [dX,dY,dZ] in millimetres, or around [X,Y,Z] (centre of a ring about global Z). Never use both. Keep put-together evidence visible and avoid one solid hiding another unintentionally. This is a visual assembly with no speed, load, fit or manufacturing claims.
Format example: {"title":"Twin flywheel winding drum","parts":[{"name":"axle","kind":"shaft","at":[0,0,0],"size":[30,30,380],"finish":"steel"},{"name":"spool","kind":"drum","at":[0,0,0],"size":[170,170,145],"bore":32,"finish":"copper"},{"name":"balance-wheel","kind":"flywheel","at":[0,0,-125],"size":[210,210,22],"bore":32,"finish":"steel","repeat":{"count":2,"step":[0,0,250]}}]}`

type workshopPlan struct {
	Title string         `json:"title"`
	Parts []workshopPart `json:"parts"`
}

type workshopPart struct {
	Name   string          `json:"name"`
	Kind   string          `json:"kind"`
	At     *[3]float64     `json:"at"`
	Size   [3]float64      `json:"size"`
	Rotate [3]float64      `json:"rotate,omitempty"`
	Finish string          `json:"finish"`
	Bore   float64         `json:"bore,omitempty"`
	Teeth  int             `json:"teeth,omitempty"`
	Repeat *workshopRepeat `json:"repeat,omitempty"`
}

type workshopRepeat struct {
	Count  int         `json:"count"`
	Step   *[3]float64 `json:"step,omitempty"`
	Around *[3]float64 `json:"around,omitempty"`
}

var workshopName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// readWorkshopPlan decodes workshop part data and checks the resulting plan.
func readWorkshopPlan(reply string) (workshopPlan, error) {
	var plan workshopPlan
	if len(reply) > 8<<10 {
		return plan, fmt.Errorf("return a compact workshop plan under 8 KiB")
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &plan, jsonv2.RejectUnknownMembers(true)); err != nil {
		return plan, fmt.Errorf("return one workshop JSON object: %w", err)
	}
	return plan, plan.check()
}

// check validates the workshop scene and its authored part limits.
func (plan workshopPlan) check() error {
	title := strings.TrimSpace(plan.Title)
	if title == "" || utf8.RuneCountInString(title) > 90 || strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf("choose a title of 1 to 90 printable characters")
	}
	if len(plan.Parts) < 1 || len(plan.Parts) > 24 {
		return fmt.Errorf("give 1 to 24 named parts")
	}
	names, count := map[string]bool{}, 0
	for _, part := range plan.Parts {
		if !workshopName.MatchString(part.Name) || names[part.Name] {
			return fmt.Errorf("part %q needs a unique lowercase slug", part.Name)
		}
		names[part.Name] = true
		if err := part.check(); err != nil {
			return fmt.Errorf("part %s: %w", part.Name, err)
		}
		if part.Repeat == nil {
			count++
		} else {
			count += part.Repeat.Count
		}
	}
	if count > 64 {
		return fmt.Errorf("use at most 64 placements after expanding repeats")
	}
	return nil
}

// check checks the part shape, dimensions and supported placements.
func (part workshopPart) check() error {
	if !slices.Contains([]string{"gear", "shaft", "flywheel", "crank", "bearing", "collar", "pulley", "wheel", "drum", "base"}, part.Kind) {
		return fmt.Errorf("unknown workshop kind %q", part.Kind)
	}
	if !slices.Contains([]string{"steel", "copper", "brass", "casting", "dark", "fin", "paint"}, part.Finish) {
		return fmt.Errorf("unknown workshop finish %q", part.Finish)
	}
	if part.At == nil || !workshopVector(*part.At, 2500) || !workshopVector(part.Rotate, 360) {
		return fmt.Errorf("give a centre within ±2500 mm and rotations within ±360 degrees")
	}
	for _, size := range part.Size {
		if !(size >= 4 && size <= 1800) {
			return fmt.Errorf("each size must be from 4 to 1800 mm")
		}
	}
	if part.Kind != "base" && math.Abs(part.Size[0]-part.Size[1]) > 1e-7 {
		return fmt.Errorf("the first two sizes of a round part must be the same diameter")
	}
	if !(part.Bore >= 0 && part.Bore <= .55*part.Size[0]) ||
		part.Bore > 0 && (part.Bore < 1 || !part.bored()) {
		return fmt.Errorf("use a bore of at least 1 mm and at most 55%% of the diameter on hollow parts only")
	}
	if part.Teeth != 0 && (part.Kind != "gear" || part.Teeth < 12 || part.Teeth > 72) {
		return fmt.Errorf("only a gear can choose 12 to 72 teeth")
	}
	return part.checkRepeat()
}

// bored reports whether this part kind can carry a bore.
func (part workshopPart) bored() bool {
	return part.Kind != "shaft" && part.Kind != "crank" && part.Kind != "base"
}

// workshopVector bounds each authored coordinate before constructing a placement.
func workshopVector(point [3]float64, limit float64) bool {
	return math.Abs(point[0]) <= limit && math.Abs(point[1]) <= limit && math.Abs(point[2]) <= limit
}

// checkRepeat checks the part’s repeat count and placement increments.
func (part workshopPart) checkRepeat() error {
	repeat := part.Repeat
	if repeat == nil {
		return nil
	}
	if repeat.Count < 2 || repeat.Count > 12 || (repeat.Step == nil) == (repeat.Around == nil) {
		return fmt.Errorf("repeat requires count 2 to 12 and exactly one of step or around")
	}
	if repeat.Step != nil {
		step := *repeat.Step
		if !workshopVector(step, 2500) || math.Hypot(math.Hypot(step[0], step[1]), step[2]) < 1 {
			return fmt.Errorf("linear copy step must have a length of at least 1 mm")
		}
		return nil
	}
	center := *repeat.Around
	if !workshopVector(center, 2500) || math.Hypot(part.At[0]-center[0], part.At[1]-center[1]) < 1 || math.Abs(part.At[2]-center[2]) > 1e-7 {
		return fmt.Errorf("a round repeat needs a centre in the part's XY plane at least 1 mm from the part")
	}
	return nil
}

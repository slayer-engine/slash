package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
)

// buildWorkshopStudy validates a mechanism plan and writes the mechanism and its display scene.
func buildWorkshopStudy(plan workshopPlan) (mechanism, scene []byte, err error) {
	if err := plan.check(); err != nil {
		return nil, nil, err
	}
	placed, err := plan.place()
	if err != nil {
		return nil, nil, err
	}
	title := strings.TrimSpace(plan.Title)
	mechanism, bounds, err := manufacture.WorkshopStudy(title, placed)
	if err != nil {
		return nil, nil, err
	}
	camera, center := workshopCamera(bounds)
	scene, err = generatedEngineScene(title+" · static workshop study", "workshop-study", camera, center)
	if err != nil {
		return nil, nil, err
	}
	return mechanism, scene, nil
}

// place expands the authored workshop placements and repeats.
func (plan workshopPlan) place() ([]manufacture.WorkshopPart, error) {
	var placed []manufacture.WorkshopPart
	for _, part := range plan.Parts {
		count := 1
		if part.Repeat != nil {
			count = part.Repeat.Count
		}
		for index := range count {
			name, at, rotate := part.pose(index)
			if !workshopVector(at, 2500) {
				return nil, fmt.Errorf("copy %s falls beyond the ±2500 mm placement range", name)
			}
			native := manufacture.WorkshopPart{Name: name, Kind: part.Kind, Finish: part.Finish,
				At: workshopMetres(at), Size: workshopMetres(part.Size), Rotate: rotate, Bore: part.Bore / 1000, Teeth: part.Teeth}
			for _, earlier := range placed {
				if native.Name == earlier.Name {
					return nil, fmt.Errorf("the expanded name %s conflicts; rename one part", name)
				}
				if native.Kind == earlier.Kind && native.At == earlier.At && native.Size == earlier.Size &&
					native.Rotate == earlier.Rotate && native.Bore == earlier.Bore {
					return nil, fmt.Errorf("parts %s and %s occupy the same pose and size", name, earlier.Name)
				}
			}
			placed = append(placed, native)
		}
	}
	return placed, nil
}

// pose computes one repeated part’s name, position and rotation.
func (part workshopPart) pose(index int) (name string, at, rotate [3]float64) {
	name, at, rotate = part.Name, *part.At, part.Rotate
	if part.Repeat == nil {
		return name, at, rotate
	}
	name = fmt.Sprintf("%s-%02d", name, index+1)
	if step := part.Repeat.Step; step != nil {
		for axis := range at {
			at[axis] += float64(index) * step[axis]
		}
		return name, at, rotate
	}
	center := *part.Repeat.Around
	angle := 360 * float64(index) / float64(part.Repeat.Count)
	sin, cos := math.Sincos(angle * maths.Degree)
	x, y := at[0]-center[0], at[1]-center[1]
	at[0], at[1] = center[0]+cos*x-sin*y, center[1]+sin*x+cos*y
	rotate[2] = math.Remainder(rotate[2]+angle, 360)
	return name, at, rotate
}

// workshopMetres converts the authored three-axis position from millimetres to metres.
func workshopMetres(mm [3]float64) [3]float64 {
	return [3]float64{mm[0] / 1000, mm[1] / 1000, mm[2] / 1000}
}

// workshopCamera chooses an inspection camera from the mechanism’s measured bounds.
func workshopCamera(bounds maths.Box) (camera, focus [3]float64) {
	center := bounds.Min.Add(bounds.Max).Scale(.5)
	outward := maths.V(1.0, .80, .68).Unit()
	right := maths.YAxis.Cross(outward).Unit()
	up := outward.Cross(right).Unit()
	const filmWidth, filmHeight, wide = 680, 480, 40
	tanH := math.Tan(wide * maths.Degree / 2)
	tanV := tanH * filmHeight / filmWidth
	distance := .02
	for _, x := range [2]float64{bounds.Min.X, bounds.Max.X} {
		for _, y := range [2]float64{bounds.Min.Y, bounds.Max.Y} {
			for _, z := range [2]float64{bounds.Min.Z, bounds.Max.Z} {
				offset := maths.V(x, y, z).Sub(center)
				edge := max(math.Abs(offset.Dot(right))/tanH, math.Abs(offset.Dot(up))/tanV)
				distance = max(distance, offset.Dot(outward)+1.10*edge)
			}
		}
	}
	position := center.Add(outward.Scale(distance))
	// Native mechanism axes are east, up and south. A set uses east, north, up.
	return [3]float64{position.X, -position.Z, position.Y}, [3]float64{center.X, -center.Z, center.Y}
}

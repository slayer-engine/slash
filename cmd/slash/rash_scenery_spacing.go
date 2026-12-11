package main

import (
	"math"
	"regexp"
)

var fixedSceneryPlacement = regexp.MustCompile(`(?i)\bat\s*[(\[]|\b(?:exactly|coordinates?|fixed positions?|do not move|don't move)\b|[0-9]\s*(?:metres?|meters?|m)\b`)

// Space whole groups, retaining repeat vectors and rotations. Each group
// keeps the nearest free candidate on successively wider half-metre rings.
// Failed placements remain visible to the normal checker and model retry.
func spaceSceneryGroups(plan *sceneryPlan) []string {
	var placed []sceneryElement
	var moved []string
	for i := range plan.Elements {
		e := &plan.Elements[i]
		if !sceneryMass(e.Kind) {
			continue
		}
		group := func(dx, dy float64) ([]sceneryElement, bool) {
			var copies []sceneryElement
			for j := range max(e.Repeat, 1) {
				copy := *e
				copy.At[0] += dx + float64(j)*e.Step[0]
				copy.At[1] += dy + float64(j)*e.Step[1]
				for _, other := range placed {
					if sceneryOverlap(copy, other) {
						return nil, false
					}
				}
				copies = append(copies, copy)
			}
			return copies, true
		}
		copies, clear := group(0, 0)
		for ring := 1; !clear && ring <= 24; ring++ {
			for angle := range 16 {
				sin, cos := math.Sincos(float64(angle) * math.Pi / 8)
				dx, dy := .5*float64(ring)*cos, .5*float64(ring)*sin
				copies, clear = group(dx, dy)
				if clear {
					e.At[0] += dx
					e.At[1] += dy
					moved = append(moved, e.Name)
					break
				}
			}
		}
		if !clear {
			return moved
		}
		placed = append(placed, copies...)
	}
	return moved
}

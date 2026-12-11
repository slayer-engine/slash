package main

import (
	"fmt"

	"github.com/slayer-engine/manufactory/manufacture"
)

// buildDelticStudy wraps the checked polygonal assembly in a camera facing
// the cutaways, so each bank and vertex are distinguishable in one view.
func buildDelticStudy(count int) (mechanism, scene []byte, err error) {
	mechanism, bounds, err := manufacture.PolygonalDeltic(count)
	if err != nil {
		return nil, nil, err
	}
	center := bounds.Min.Add(bounds.Max).Scale(.5)
	span := bounds.Max.Sub(bounds.Min)
	// Pad the front view for a 40-degree horizontal field and 680×480 film.
	distance := max(2.18*span.X, 2.35*span.Y) + span.Z/2
	scene, err = generatedEngineScene(
		fmt.Sprintf("%d-sided opposed-piston concept inspired by the Napier Deltic", count),
		"polygonal-opposed-piston",
		[3]float64{center.X + distance*.10, -center.Z - distance, center.Y + distance*.13},
		[3]float64{center.X, -center.Z, center.Y})
	if err != nil {
		return nil, nil, err
	}
	return mechanism, scene, nil
}

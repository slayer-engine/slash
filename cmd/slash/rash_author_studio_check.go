package main

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/set"
)

type studioSolid struct {
	name         string
	centre, size maths.Vec
}

// checkStudioComposition checks a simple tabletop made with inline boxes
// and spheres. The set reader already checks the schema. Stacked or
// suspended sculpture and other placement types still use the normal check.
func checkStudioComposition(raw []byte, asked request) error {
	if !tabletopStudy(asked) || !dispatch.Mentions(asked.words, "tabletop", "table top") ||
		dispatch.Mentions(asked.words, "stack", "stacked", "suspended", "floating", "hanging", "levitating") {
		return nil
	}
	scene, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		return err
	}
	world, present := scene.World()
	if !present || world.Unit() != 1 || len(scene.Things()) != 0 || len(scene.Texts()) != 0 {
		return nil
	}
	table, solids, repeated := studioInlineSolids(world)
	if len(solids) == 0 || table.name == "" {
		return fmt.Errorf("this tabletop study needs a flat supporting box and actual inline subjects")
	}
	if problems := studioLayoutProblems(asked.words, table, solids, repeated, nativeRasterAt(scene, "")); len(problems) > 0 {
		return fmt.Errorf("the tabletop composition needs these corrections:\n%s", strings.Join(problems, "\n"))
	}
	return nil
}

// studioInlineSolids separates the tabletop, individual solids and repeated forms in the proposed world.
func studioInlineSolids(world set.World) (studioSolid, []studioSolid, []studioSolid) {
	var tabletop studioSolid
	for _, box := range world.Boxes() {
		size := box.Size()
		if size.Y < min(size.X, size.Z)/4 && size.X*size.Z > tabletop.size.X*tabletop.size.Z {
			tabletop = studioSolid{box.Name(), box.Middle(), size}
		}
	}
	var solids []studioSolid
	groups := map[maths.Vec][]studioSolid{}
	var repeated []studioSolid
	for _, box := range world.Boxes() {
		if box.Name() == tabletop.name {
			continue
		}
		size := box.Size()
		solid := studioSolid{box.Name(), box.Middle(), size}
		solids = append(solids, solid)
		groups[size] = append(groups[size], solid)
		if len(groups[size]) > len(repeated) {
			repeated = groups[size]
		}
	}
	for _, sphere := range world.Spheres() {
		if dispatch.Mentions(sphere.Name(), "pip", "pips", "dot", "dots", "mark", "marks") {
			continue
		}
		diameter := 2 * sphere.Radius()
		solids = append(solids, studioSolid{sphere.Name(), sphere.Middle(), maths.V(diameter, diameter, diameter)})
	}
	return tabletop, solids, repeated
}

// studioLayoutProblems checks whether the proposed solids meet the brief and fit the staged studio view.
func studioLayoutProblems(brief string, table studioSolid, solids, repeated []studioSolid, view *nativeRaster) []string {
	var problems []string
	var unsupported []string
	top := table.centre.Y + table.size.Y/2
	points := make([]maths.Vec, 0, 8*len(solids))
	for _, item := range solids {
		half := item.size.Scale(.5)
		if math.Abs(item.centre.Y-half.Y-top) > item.size.Y*.12 {
			unsupported = append(unsupported, item.name)
		}
		for _, x := range []float64{-half.X, half.X} {
			for _, y := range []float64{-half.Y, half.Y} {
				for _, z := range []float64{-half.Z, half.Z} {
					points = append(points, item.centre.Add(maths.V(x, y, z)))
				}
			}
		}
	}
	if len(unsupported) > 0 {
		problems = append(problems, fmt.Sprintf("Set the tabletop top to up=0 and rest these objects there, using half their height or sphere radius for middle up: %s.", strings.Join(unsupported, ", ")))
	}
	if len(repeated) >= 2 && dispatch.Mentions(brief, "standing", "upright") &&
		repeated[0].size.Y < max(repeated[0].size.X, repeated[0].size.Z) {
		problems = append(problems, fmt.Sprintf("Make %s and its matching boxes upright, with the height in the third size field and the small thickness in the second.", repeated[0].name))
	}
	if len(repeated) >= 3 && dispatch.Mentions(brief, "arc", "curve") && studioRowIsStraight(repeated) {
		problems = append(problems, "Curve the repeated boxes into an arc. Give the middle objects different north coordinates from the two end objects.")
	}
	if view != nil {
		frame := projectFrameMargins(*view, points)
		if frame.Behind != 0 || frame.Edges == nil || frame.clearance() < 0 {
			problems = append(problems, "Keep every whole tabletop subject in camera frame with room around it.")
		} else if edge := *frame.Edges; 1-edge[0]-edge[1] < .46 && 1-edge[2]-edge[3] < .46 {
			problems = append(problems, "Frame the subjects more closely with the low camera so the group occupies at least about half the width or height.")
		}
	}
	return problems
}

// studioRowIsStraight checks repeated placements along a common row.
func studioRowIsStraight(items []studioSolid) bool {
	ordered := slices.Clone(items)
	slices.SortFunc(ordered, func(a, b studioSolid) int {
		if a.centre.X < b.centre.X {
			return -1
		}
		if a.centre.X > b.centre.X {
			return 1
		}
		return 0
	})
	first, last := ordered[0].centre, ordered[len(ordered)-1].centre
	axis := last.Sub(first)
	span := math.Hypot(axis.X, axis.Z)
	for _, item := range ordered[1 : len(ordered)-1] {
		offset := item.centre.Sub(first)
		if math.Abs(axis.X*offset.Z-axis.Z*offset.X) > .025*span*span {
			return false
		}
	}
	return true
}

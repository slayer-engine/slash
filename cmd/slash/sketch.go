package main

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/scrith/scene/thing"
	"github.com/slayer-engine/slayer/set"
)

// The words a sketch says where a part has none of something.
const (
	noMaterialName = "none"
	noShapeName    = "none"
)

// sketchHeader and sketchFormat are the columns of a sketch's parts.
const (
	sketchHeader = "# part count bounds material"
	sketchFormat = "# %s x%d %s %s"
)

// part is what a sketch says of the things that share a shape type and a
// material: how many there are, and the box that holds them all.
type part struct {
	shape, material string
	count           int
	bounds          maths.Box
}

// sketchOf is the lines, each a YAML comment, saying what the constructor
// makes from the seed: each part's name, count, bounds and material name,
// from making the kind as the catalogue's hash does and not drawing it.
// The lines made so far come back with a refusal.
func sketchOf(made set.Set, kind, seed string) ([]string, error) {
	row, err := kindOf(made, kind)
	if err != nil {
		return nil, err
	}
	number, err := seedNumber(seed)
	if err != nil {
		return nil, err
	}
	grown, err := manufacture.Make(*row, manufacture.Sow(number))
	if err != nil {
		return nil, errors.New("refused: " + err.Error())
	}
	things, err := grown.Things(maths.Subspace{})
	if err != nil {
		return nil, errors.New("refused: " + err.Error())
	}
	lines := []string{fmt.Sprintf("# makes, from seed %s", seed), sketchHeader}
	for _, each := range partsOf(things) {
		lines = append(lines, fmt.Sprintf(sketchFormat, each.shape,
			each.count, boundsText(each.bounds), each.material))
	}
	return lines, nil
}

// kindOf is the kind the set makes of the name: its recipe's, with the
// options the recipe says, or the manufactory's own for a name placed
// without a recipe.
func kindOf(made set.Set, name string) (*manufacture.Kind, error) {
	if recipe, found := made.Recipe(name); found {
		return recipe.Construction()
	}
	row, err := manufacture.KindNamed(name)
	return &row, err
}

// partsOf groups things by shape type and material name, in the order
// each group first appears.
func partsOf(things []thing.Thing) []*part {
	var parts []*part
	groups := map[[2]string]*part{}
	for _, one := range things {
		key := [2]string{shapeName(one), materialName(one)}
		found, known := groups[key]
		if !known {
			found = &part{shape: key[0], material: key[1],
				bounds: boundsOf(one)}
			groups[key] = found
			parts = append(parts, found)
			found.count++
			continue
		}
		found.count++
		found.bounds = joined(found.bounds, boundsOf(one))
	}
	return parts
}

// boundsOf is the box a thing's shape stays inside, and nothing for a
// thing with no shape.
func boundsOf(one thing.Thing) maths.Box {
	if one.Shape == nil {
		return maths.Box{}
	}
	return one.Shape.Bounds()
}

// shapeName is the name of the type of a thing's shape.
func shapeName(one thing.Thing) string {
	if one.Shape == nil {
		return noShapeName
	}
	return reflect.Indirect(reflect.ValueOf(one.Shape)).Type().Name()
}

// materialName is the name of a thing's material.
func materialName(one thing.Thing) string {
	if one.Material == nil || one.Material.Name == "" {
		return noMaterialName
	}
	return one.Material.Name
}

// joined is the smallest box that holds both.
func joined(left, right maths.Box) maths.Box {
	return maths.NewBox(
		maths.Vec{X: math.Min(left.Min.X, right.Min.X),
			Y: math.Min(left.Min.Y, right.Min.Y),
			Z: math.Min(left.Min.Z, right.Min.Z)},
		maths.Vec{X: math.Max(left.Max.X, right.Max.X),
			Y: math.Max(left.Max.Y, right.Max.Y),
			Z: math.Max(left.Max.Z, right.Max.Z)})
}

// boundsText is a box as its two corners, to four figures.
func boundsText(box maths.Box) string {
	return fmt.Sprintf("[%.4g %.4g %.4g] [%.4g %.4g %.4g]", box.Min.X,
		box.Min.Y, box.Min.Z, box.Max.X, box.Max.Y, box.Max.Z)
}

package humanpatch

import (
	"fmt"
	"slices"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/manufactory/manufacture/animals/vertebrates/mammals/primates"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

const (
	chartCommon = "reference_chart_diameter_mm"
	chartLeft   = "left_reference_chart_diameter_mm"
	chartRight  = "right_reference_chart_diameter_mm"
	// radiusToDiameter converts a metre-radius into a millimetre-diameter.
	radiusToDiameter = 2000
	// A missing ratio uses the constructor's reference dimension.
	referenceRatio = 1
)

// control pairs a wire field with its exact suffix under a human recipe.
type control struct {
	name, unit string
	tail       []string
	low, high  float64
	scale      float64
}

var controls = []control{
	{name: "stature_m", unit: "metres", tail: []string{"stature"}, low: 1.45, high: 2.05, scale: 1},
	proportion("shoulder_breadth_ratio", "shoulder-breadth", "shoulder breadth"),
	proportion("hip_breadth_ratio", "hip-breadth", "hip breadth"),
	proportion("nasal_breadth_ratio", "nasal-breadth", "nasal breadth"),
	chart(chartCommon, "common"),
	chart(chartLeft, "left"),
	chart(chartRight, "right"),
}

// proportion reads the named range from the native reference constructor.
// It panics on a name the constructor lacks, so that a rename there fails
// loudly at start-up and never gives a control whose range is 0 to 0.
func proportion(name, key, reference string) control {
	low, high, found := primates.ProportionRange(reference)
	if !found {
		panic("unknown native proportion " + reference)
	}
	return control{name: name, unit: "as a reference ratio",
		tail: []string{"proportions", key}, low: low, high: high, scale: 1}
}

// chart converts the set reader's 0.01 to 0.03 metre radius into its wire range.
func chart(name, side string) control {
	return control{name: name, unit: "millimetres", tail: []string{"chest", side, "areola-radius"},
		low: 20, high: 60, scale: radiusToDiameter}
}

// location gives a writable path and its effective value in storage units.
type location struct {
	control control
	path    *setdoc.Path
	current *float64
}

// locate finds the single native human recipe and the writable dimensions.
func locate(doc *setdoc.Document, reader set.Reader) (map[string]location, error) {
	name, spec, err := humanRecipe(doc, reader)
	if err != nil {
		return nil, err
	}
	root := []string{"scene", "recipes", name, "human"}
	slots := make(map[string]location, len(controls))
	for _, entry := range controls {
		slot, writable := writableLocation(doc, root, entry, spec)
		if writable {
			slots[entry.name] = slot
		}
	}
	return slots, nil
}

// humanRecipe gets the typed recipe so untouched controls inherit the
// actual named study, including any authored side override.
func humanRecipe(doc *setdoc.Document, reader set.Reader) (string, primates.HumanSpec, error) {
	if doc == nil {
		return "", primates.HumanSpec{}, fmt.Errorf("human-patch needs a Slayer set")
	}
	parsed, err := reader.Read(doc.Name(), doc.Bytes())
	if err != nil {
		return "", primates.HumanSpec{}, err
	}
	path, _ := setdoc.NewPath("scene", "recipes")
	names, err := doc.Keys(path)
	if err != nil {
		return "", primates.HumanSpec{}, err
	}
	return selectedRecipe(parsed, names)
}

// selectedRecipe refuses ambiguous recipes and unaddressable names.
func selectedRecipe(parsed set.Set, names []string) (string, primates.HumanSpec, error) {
	var humans []string
	var chosen set.Recipe
	for _, name := range names {
		if recipe, found := parsed.Recipe(name); found && recipe.HasHumanControls() {
			humans = append(humans, name)
			chosen = recipe
		}
	}
	if len(humans) != 1 || strings.Contains(humans[0], ".") {
		return "", primates.HumanSpec{}, fmt.Errorf("human-patch needs one addressable native human recipe, found %q", humans)
	}
	// The reader marks a recipe human only where it keeps that recipe's own
	// row (slayer set/human_recipe.go sets both together), so Construction
	// gives a row, never nil, and never refuses.
	row, _ := chosen.Construction()
	spec, err := manufacture.HumanReference(*row)
	return humans[0], spec, err
}

// writableLocation omits a missing parent mapping and a shared chart
// radius that would be masked by either explicit side's radius.
func writableLocation(doc *setdoc.Document, root []string, entry control,
	spec primates.HumanSpec) (location, bool) {
	keys := append(slices.Clone(root), entry.tail...)
	path, err := setdoc.NewPath(keys...)
	if err != nil {
		return location{}, false
	}
	parent, _ := setdoc.NewPath(keys[:len(keys)-1]...)
	if _, err := doc.Keys(parent); err != nil {
		return location{}, false
	}
	if entry.name == chartCommon && sideOverride(doc, root) {
		return location{}, false
	}
	return location{entry, path, currentValue(entry.name, spec)}, true
}

// sideOverride finds a source-side alias of the shared chart dimension.
func sideOverride(doc *setdoc.Document, root []string) bool {
	for _, side := range []string{"left", "right"} {
		path, _ := setdoc.NewPath(append(slices.Clone(root), "chest", side, "areola-radius")...)
		if doc.Has(path) {
			return true
		}
	}
	return false
}

// currentValue reports the effective constructor value under a wire name.
func currentValue(name string, spec primates.HumanSpec) *float64 {
	switch name {
	case "stature_m":
		return &spec.Stature
	case "shoulder_breadth_ratio":
		return ratio(spec.Proportions.ShoulderBreadth)
	case "hip_breadth_ratio":
		return ratio(spec.Proportions.HipBreadth)
	case "nasal_breadth_ratio":
		return ratio(spec.Proportions.NasalBreadth)
	case chartLeft:
		return &spec.Torso.Left.AreolaRadius
	case chartRight:
		return &spec.Torso.Right.AreolaRadius
	case chartCommon:
		if spec.Torso.Left.AreolaRadius == spec.Torso.Right.AreolaRadius {
			return &spec.Torso.Left.AreolaRadius
		}
	}
	return nil
}

// ratio restores the named reference for an unoverridden factor.
func ratio(value float64) *float64 {
	if value == 0 {
		value = referenceRatio
	}
	return &value
}

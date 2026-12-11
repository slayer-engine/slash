package main

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/slayer-engine/manufactory/geom"
)

// Count only a complete, single instruction. Directions and compound
// revisions still go through the general scene author.
var geometryAddRequest = regexp.MustCompile(
	`(?i)^\s*(?:(?:can|could|would)\s+you\s+)?(?:please\s+)?add\s+([1-9]|10|a|an|one|two|three|four|five|six|seven|eight|nine|ten)\s+(?:more\s+)?(ball|balls|sphere|spheres|box|boxes)(?:\s+to\s+(?:the|this)\s+scene)?(?:\s+please)?[.!?]?\s*$`)

var geometryAddNumbers = map[string]int{
	"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4,
	"five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

type geometryAddition struct {
	branch string
	count  int
}

// countedGeometry extracts a bounded request to add geometry to the existing source.
func countedGeometry(asked request) geometryAddition {
	if asked.source == nil || asked.given != nil {
		return geometryAddition{}
	}
	match := geometryAddRequest.FindStringSubmatch(asked.words)
	if match == nil {
		return geometryAddition{}
	}
	countText := strings.ToLower(match[1])
	count, err := strconv.Atoi(countText)
	if err != nil {
		count = geometryAddNumbers[countText]
	}
	branch := "spheres"
	if strings.HasPrefix(strings.ToLower(match[2]), "box") {
		branch = "boxes"
	}
	return geometryAddition{branch: branch, count: count}
}

// countedGeometryInstruction formats authoring guidance for the counted geometry request.
func countedGeometryInstruction(asked request) string {
	add := countedGeometry(asked)
	if add.count == 0 {
		return ""
	}
	dimensions := "positive radius"
	if add.branch == "boxes" {
		dimensions = "positive size [east, north, up]"
	}
	return fmt.Sprintf("\n\nFor this counted addition return a partial set in the usual JSON "+
		"envelope: set.scene.world.%s must contain exactly %d NEW named entries. "+
		"Return only that branch. The application keeps the entire source and "+
		"appends your entries. Use fresh names, middle [east, north, up], %s, "+
		"an existing material name and source eye. Place each new shape wholly "+
		"in the existing camera frame, with a clear visible gap from each "+
		"other and all existing shapes of this kind. Use the source center, "+
		"camera and dimensions to judge space. Smaller shapes to either side "+
		"of the subject are often easiest to frame. Keep camera and film as given.",
		add.branch, add.count, dimensions)
}

// applyCountedGeometry assembles the reply onto an independent copy of the
// checked source. Model output cannot write anywhere outside new entries.
func applyCountedGeometry(asked request, candidate map[string]any) (map[string]any, error) {
	add := countedGeometry(asked)
	if add.count == 0 {
		return candidate, nil
	}
	scene := geometryMap(candidate, "scene")
	world := geometryMap(scene, "world")
	newShapes := geometryMap(world, add.branch)
	if len(candidate) != 1 || len(scene) != 1 || len(world) != 1 || newShapes == nil {
		return nil, fmt.Errorf("return only new entries under set.scene.world.%s. "+
			"The source already contains the rest of the scene", add.branch)
	}
	if len(newShapes) != add.count {
		return nil, fmt.Errorf("add exactly %d new %s. The reply supplied %d",
			add.count, add.branch, len(newShapes))
	}
	base, ok := asStanza(string(asked.source.Bytes()))
	if !ok || geometryMap(base, "scene") == nil {
		return nil, fmt.Errorf("counted geometry needs a source scene mapping")
	}
	baseScene := geometryMap(base, "scene")
	baseWorld := geometryMap(baseScene, "world")
	existing := geometryMap(baseWorld, add.branch)
	if err := add.checkPlacement(baseScene, existing, newShapes); err != nil {
		return nil, err
	}
	if baseWorld == nil {
		baseWorld = map[string]any{}
		baseScene["world"] = baseWorld
	}
	if existing == nil {
		existing = map[string]any{}
		baseWorld[add.branch] = existing
	}
	maps.Copy(existing, newShapes)
	return base, nil
}

// geometryMap returns a named geometry mapping when the field is a mapping.
func geometryMap(table map[string]any, key string) map[string]any {
	field, _ := table[key].(map[string]any)
	return field
}

type placedGeometry struct {
	middle geom.Vec3
	half   geom.Vec3
	radius float64
}

// checkPlacement checks added geometry against existing and newly placed scene objects.
func (add geometryAddition) checkPlacement(scene, existing, newly map[string]any) error {
	taken := make(map[string]placedGeometry, len(existing)+len(newly))
	for name, value := range existing {
		if made, ok := add.geometry(value); ok {
			taken[name] = made
		}
	}
	view := simpleGeometryView(scene)
	for _, name := range slices.Sorted(maps.Keys(newly)) {
		if _, exists := existing[name]; exists || strings.TrimSpace(name) == "" {
			return fmt.Errorf("give every new shape a fresh, nonempty name. %q is unavailable", name)
		}
		made, ok := add.geometry(newly[name])
		if !ok {
			return fmt.Errorf("give %q a finite middle and positive dimensions", name)
		}
		if made.radius > 0 && view != nil && !view.contains(made) {
			return fmt.Errorf("move or shrink %q so the whole sphere is in the existing camera frame", name)
		}
		for _, other := range slices.Sorted(maps.Keys(taken)) {
			prior := taken[other]
			if made.overlaps(prior) {
				if made.radius > 0 {
					return fmt.Errorf("leave a physical gap between %q and %q by placing their centers more than %.4g units apart",
						name, other, made.radius+prior.radius)
				}
				return fmt.Errorf("leave a physical gap between %q and %q", name, other)
			}
			if made.radius > 0 && view != nil && view.overlaps(made, prior) {
				return fmt.Errorf("leave a visible gap between %q and %q in the existing camera", name, other)
			}
		}
		taken[name] = made
	}
	return nil
}

// geometry reads a proposed object’s placement and extent for collision checks.
func (add geometryAddition) geometry(value any) (placedGeometry, bool) {
	fields, _ := value.(map[string]any)
	middle, ok := geometryVector(fields["middle"])
	if !ok {
		return placedGeometry{}, false
	}
	if add.branch == "spheres" {
		radius, ok := geometryNumber(fields["radius"])
		return placedGeometry{middle: middle, radius: radius}, ok && radius > 0
	}
	size, ok := geometryVector(fields["size"])
	return placedGeometry{middle: middle, half: size.Scale(0.5)},
		ok && size[0] > 0 && size[1] > 0 && size[2] > 0
}

// overlaps checks whether two placed geometry bounds overlap.
func (shape placedGeometry) overlaps(other placedGeometry) bool {
	difference := shape.middle.Sub(other.middle)
	if shape.radius > 0 {
		reach := shape.radius + other.radius
		return difference.Dot(difference) <= reach*reach
	}
	reach := shape.half.Add(other.half)
	return math.Abs(difference[0]) <= reach[0] && math.Abs(difference[1]) <= reach[1] &&
		math.Abs(difference[2]) <= reach[2]
}

// geometryVector decodes a three-component coordinate from the authored reply.
func geometryVector(field any) (geom.Vec3, bool) {
	pieces, ok := field.([]any)
	if !ok || len(pieces) != 3 {
		return geom.Vec3{}, false
	}
	var result geom.Vec3
	for axis, piece := range pieces {
		result[axis], ok = geometryNumber(piece)
		if !ok {
			return geom.Vec3{}, false
		}
	}
	return result, true
}

// geometryNumber extracts a finite numeric geometry value.
func geometryNumber(field any) (float64, bool) {
	value, ok := field.(float64)
	return value, ok && !math.IsNaN(value) && !math.IsInf(value, 0)
}

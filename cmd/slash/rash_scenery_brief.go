package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
)

var islandUnderBuildings = regexp.MustCompile(`\bon (?:an?|the) (?:[[:alpha:]]+ )?island\b`)

// asksForIsland detects whether the brief includes an island in the scenery.
func asksForIsland(brief string) bool {
	lower := strings.ToLower(brief)
	return dispatch.Mentions(lower, "island", "islands") && !strings.Contains(lower, "without an island")
}

// A request for buildings on a single island specifies their support. Keep
// the artist's layout in plan view and resolve the deck heights and coastline
// from the actual footprints. The raw model draft is kept with this plan.
func settleIsland(brief string, plan *sceneryPlan) bool {
	if plan.Ground != "water" || !islandUnderBuildings.MatchString(strings.ToLower(brief)) {
		return false
	}
	var land *sceneryElement
	for i := range plan.Elements {
		e := &plan.Elements[i]
		if e.Kind == "landform" {
			if land != nil || e.Repeat > 1 {
				return false
			}
			land = e
		}
	}
	if land == nil {
		return false
	}
	changed := false
	scale := 1.0
	sin, cos := math.Sincos(land.Turn * math.Pi / 180)
	for i := range plan.Elements {
		e := &plan.Elements[i]
		if e.Kind == "pier" || e.Kind == "landform" || e.Kind == "rock" {
			continue
		}
		top := land.At[2] + land.Size[2]
		if e.At[2] != top {
			e.At[2] = top
			changed = true
		}
		es, ec := math.Sincos(e.Turn * math.Pi / 180)
		for index := range max(e.Repeat, 1) {
			for _, corner := range [4][2]float64{{-.5, -.5}, {-.5, .5}, {.5, -.5}, {.5, .5}} {
				x, y := corner[0]*e.Size[0], corner[1]*e.Size[1]
				east := e.At[0] + float64(index)*e.Step[0] + x*ec + y*es - land.At[0]
				north := e.At[1] + float64(index)*e.Step[1] - x*es + y*ec - land.At[1]
				// Keep a visible verge inside the upper terrace.
				scale = max(scale, math.Hypot((east*cos-north*sin)/(.37*land.Size[0]), (east*sin+north*cos)/(.37*land.Size[1])))
			}
		}
	}
	if scale > 1 {
		land.Size[0] *= scale
		land.Size[1] *= scale
		changed = true
	}
	return changed
}

// Check physical claims that have a direct representation in the plan.
// Artistic interpretation of other subjects remains visible in the sketch.
func checkSceneryBrief(brief string, plan sceneryPlan) error {
	if asksForSceneryExhibit(brief) {
		return checkSceneryExhibit(plan)
	}
	if !asksForIsland(brief) {
		return nil
	}
	var land []sceneryElement
	for _, element := range plan.Elements {
		if element.Kind == "landform" {
			land = append(land, element)
		}
	}
	if plan.Ground != "water" || len(land) == 0 {
		return fmt.Errorf("an island needs ground water and a landform; add the island geometry and set its buildings on its top")
	}
	if !islandUnderBuildings.MatchString(strings.ToLower(brief)) {
		return nil
	}
	for _, element := range plan.Elements {
		if !sceneryMass(element.Kind) {
			continue
		}
		for index := range max(element.Repeat, 1) {
			at := element.At
			at[0] += float64(index) * element.Step[0]
			at[1] += float64(index) * element.Step[1]
			if !onSceneryIsland(at, land) {
				return fmt.Errorf("place %s on the island, within the top of a landform. Enlarge the landform if needed; the first island has top height %.2f m", element.Name, land[0].At[2]+land[0].Size[2])
			}
		}
	}
	return nil
}

// onSceneryIsland checks whether a placement is supported by an authored island footprint.
func onSceneryIsland(at [3]float64, land []sceneryElement) bool {
	for _, island := range land {
		sin, cos := math.Sincos(island.Turn * math.Pi / 180)
		for index := range max(island.Repeat, 1) {
			east := at[0] - island.At[0] - float64(index)*island.Step[0]
			north := at[1] - island.At[1] - float64(index)*island.Step[1]
			x := (east*cos - north*sin) / (0.415 * island.Size[0])
			y := (east*sin + north*cos) / (0.415 * island.Size[1])
			if math.Hypot(x, y) <= 1 && math.Abs(at[2]-island.At[2]-island.Size[2]) < 0.12 {
				return true
			}
		}
	}
	return false
}

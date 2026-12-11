package main

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	yaml "gopkg.in/yaml.v3"
)

const (
	nativeLightDay    = "daylight"
	nativeLightNight  = "night"
	nativeLightDusk   = "twilight"
	nativeLightStudio = "studio"
	nativeSunDusk     = -6.0
)

// These are authored weather and lighting facts, not guesses from scene names.
type nativeEnvironmentFacts struct {
	OpenWater bool   `json:"open_water"`
	DryStudio bool   `json:"dry_studio"`
	Light     string `json:"light,omitempty"`
}

type nativeEnvironmentNeed struct {
	OpenWater bool `json:"open_water,omitempty"`
	DryStudio bool `json:"dry_studio,omitempty"`
	Day       bool `json:"daylight,omitempty"`
	Night     bool `json:"night,omitempty"`
}

var nativeOpenWaterCue = regexp.MustCompile(`\b(?:open (?:water|sea|ocean)|(?:on|at|in) (?:the )?(?:sea|ocean))\b`)
var nativeDryStudioCue = regexp.MustCompile(`\b(?:dry|indoor) studio\b`)
var nativeDayCue = regexp.MustCompile(`\b(?:daylight|daytime|sunlight|(?:in|by|during) the day)\b`)
var nativeNightCue = regexp.MustCompile(`\b(?:nighttime|moonlight|moonlit|(?:at|by|during|in) (?:the )?night|after dark)\b`)
var nativeNegatedCue = regexp.MustCompile(`\b(?:no|not|without|avoid|instead of|rather than)(?: (?:in|at|on|the|a|an|any)){0,3} *$`)

// nativeEnvironmentFor extracts required environment cues from the composition brief.
func nativeEnvironmentFor(brief string) nativeEnvironmentNeed {
	line := strings.ToLower(strings.Join(strings.Fields(brief), " "))
	return nativeEnvironmentNeed{
		OpenWater: hasNativeEnvironmentCue(line, nativeOpenWaterCue),
		DryStudio: hasNativeEnvironmentCue(line, nativeDryStudioCue),
		Day:       hasNativeEnvironmentCue(line, nativeDayCue),
		Night:     hasNativeEnvironmentCue(line, nativeNightCue),
	}
}

// hasNativeEnvironmentCue checks for a matched cue in the brief’s wording.
func hasNativeEnvironmentCue(brief string, pattern *regexp.Regexp) bool {
	for _, found := range pattern.FindAllStringIndex(brief, -1) {
		if !nativeNegatedCue.MatchString(brief[:found[0]]) {
			return true
		}
	}
	return false
}

// requirements lists the environment features the composition must satisfy.
func (need nativeEnvironmentNeed) requirements() []string {
	var names []string
	if need.OpenWater {
		names = append(names, "open water")
	}
	if need.DryStudio {
		names = append(names, "dry studio")
	}
	if need.Day {
		names = append(names, nativeLightDay)
	}
	if need.Night {
		names = append(names, nativeLightNight)
	}
	return names
}

// fits checks whether the authored environment supplies every requested feature.
func (need nativeEnvironmentNeed) fits(facts *nativeEnvironmentFacts) bool {
	if need == (nativeEnvironmentNeed{}) {
		return true
	}
	return facts != nil && (!need.OpenWater || facts.OpenWater) && (!need.DryStudio || facts.DryStudio) &&
		(!need.Day || facts.Light == nativeLightDay) && (!need.Night || facts.Light == nativeLightNight)
}

// authoredNativeEnvironment summarizes environment facts supported by the scene source.
func authoredNativeEnvironment(meta nativeSceneMetadata) nativeEnvironmentFacts {
	scene := meta.Scene
	facts := nativeEnvironmentFacts{
		OpenWater: scene.World["ocean"].Kind == yaml.MappingNode,
		DryStudio: scene.Setting == "space" && scene.Light == "none" && scene.Terrain.Kind == 0 &&
			scene.World["ocean"].Kind == 0 && scene.World["water"].Kind == 0,
	}
	switch {
	case scene.Light == "moon":
		facts.Light = nativeLightNight
	case scene.Light == "sun" && scene.Sun.Altitude != nil &&
		math.Abs(*scene.Sun.Altitude) <= 90:
		switch altitude := *scene.Sun.Altitude; {
		case altitude > 0:
			facts.Light = nativeLightDay
		case altitude > nativeSunDusk:
			facts.Light = nativeLightDusk
		default:
			facts.Light = nativeLightNight
		}
	case facts.DryStudio:
		facts.Light = nativeLightStudio
	}
	return facts
}

type nativeInstance struct {
	Name     string      `json:"name"`
	Kind     string      `json:"kind,omitempty"`
	Position *[3]float64 `json:"position_enu_m,omitempty"`
	Heading  *float64    `json:"heading_degrees,omitempty"`
}

// Keep absent or implicit coordinates out of model evidence. In particular,
// an authored zero is different from a missing position or seeded heading.
func explicitNativeQuantity(node *yaml.Node, unit string) *float64 {
	if node == nil {
		return nil
	}
	var quantity struct {
		Value *float64 `yaml:"value"`
		Unit  string   `yaml:"unit"`
	}
	if node.Decode(&quantity) != nil || quantity.Unit != unit || quantity.Value == nil ||
		math.IsNaN(*quantity.Value) || math.IsInf(*quantity.Value, 0) {
		return nil
	}
	return quantity.Value
}

// explicitNativePosition reads a finite authored coordinate triple when present.
func explicitNativePosition(node *yaml.Node) *[3]float64 {
	var position [3]float64
	for index, axis := range []string{"east", "north", "up"} {
		value := explicitNativeQuantity(powerYAMLValue(node, axis), "m")
		if value == nil {
			return nil
		}
		position[index] = *value
	}
	return &position
}

// authoredNativeInstances collects named authored instances from the scene and its world.
func authoredNativeInstances(meta nativeSceneMetadata) []nativeInstance {
	var named []nativeInstance
	for _, instances := range []map[string]map[string]yaml.Node{meta.Scene.Set.Things, meta.Scene.Set.Stands} {
		for name, fields := range instances {
			kind := fields["kind"].Value
			if recipe := meta.Scene.Recipes[fields["recipe"].Value]; kind == "" && recipe != nil {
				kind = recipe["kind"].Value
				if animal, known := recipe["animal"]; known {
					if species := powerYAMLValue(&animal, "species"); species != nil {
						kind = species.Value
					}
				}
				if kind == "" {
					kind = fields["recipe"].Value
				}
			}
			position, heading := fields["position"], fields["heading"]
			named = append(named, nativeInstance{Name: name, Kind: kind,
				Position: explicitNativePosition(&position), Heading: explicitNativeQuantity(&heading, "deg")})
		}
	}
	slices.SortFunc(named, func(a, b nativeInstance) int {
		if a.Name == b.Name {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return named
}

// nativeRecipeKeys returns authored recipe names in a stable order.
func nativeRecipeKeys(meta nativeSceneMetadata) []string {
	return slices.Sorted(maps.Keys(meta.Scene.Recipes))
}

// checkNativeInstanceName rejects a proposed name that collides with a retained instance or recipe.
func checkNativeInstanceName(name string, names []nativeInstance, recipes []string) error {
	for _, item := range names {
		if strings.EqualFold(item.Name, name) {
			return fmt.Errorf("the selected set already stages %q. Keep the existing instance or choose a different placement name", item.Name)
		}
	}
	for _, key := range recipes {
		if strings.EqualFold(key, name) {
			return fmt.Errorf("the selected set already has recipe key %q. Choose a different placement name", key)
		}
	}
	return nil
}

// checkNativeEnvironment rechecks the built set against the selected environment requirements.
func checkNativeEnvironment(plan nativePlan, scene *yaml.Node) error {
	var meta nativeSceneMetadata
	if err := scene.Decode(&meta); err != nil {
		return fmt.Errorf("read selected environment metadata: %w", err)
	}
	facts := authoredNativeEnvironment(meta)
	if !plan.requirements.fits(&facts) {
		return fmt.Errorf("the selected native environment no longer provides %s",
			strings.Join(plan.requirements.requirements(), " and "))
	}
	names, keys := authoredNativeInstances(meta), nativeRecipeKeys(meta)
	for _, place := range plan.Placements {
		if err := checkNativeInstanceName(place.Name, names, keys); err != nil {
			return err
		}
	}
	return nil
}

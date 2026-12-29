package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/set"
	"gopkg.in/yaml.v3"
)

// Native plans refer to entries from discovery. Only the catalog can supply a file path.
type nativePlan struct {
	coverage     *nativeLayoutCoverage
	Kept         []nativeInstance  `json:"kept_instances,omitempty"`
	Environment  string            `json:"environment"`
	Placements   []nativePlacement `json:"placements"`
	Camera       string            `json:"camera,omitempty"`
	requirements nativeEnvironmentNeed
}

type nativePlacement struct {
	Asset      string            `json:"asset"`
	Name       string            `json:"name"`
	East       float64           `json:"east"`
	North      float64           `json:"north"`
	Up         float64           `json:"up"`
	Heading    float64           `json:"heading"`
	Seed       uint64            `json:"seed,omitempty"`
	Complexity string            `json:"complexity,omitempty"`
	Options    map[string]string `json:"options,omitempty"`
}

// executeNativePlan works in a new private sketch directory owned by the caller.
// It keeps the selected environment and copies the files its native reader consumed.
func executeNativePlan(ctx context.Context, plan nativePlan, evidence []nativeEvidence, workDir string) ([]byte, error) {
	entries := make(map[string]nativeEvidence, len(evidence))
	for _, entry := range evidence {
		if _, exists := entries[entry.ID]; exists {
			return nil, fmt.Errorf("ambiguous native catalog ID %q", entry.ID)
		}
		entries[entry.ID] = entry
	}
	env := entries[plan.Environment]
	if env.Kind != "set" || len(plan.Placements) > 64 {
		return nil, fmt.Errorf("a native sketch needs a catalog environment and at most 64 placements")
	}
	raw, err := copyNativeEnvironment(ctx, env.Source, workDir)
	if err != nil {
		return nil, err
	}
	// The job already parsed this text as one YAML document, so it parses
	// again to a document node with exactly one child.
	var tree yaml.Node
	_ = yaml.Unmarshal(raw, &tree)
	if err := checkNativeEnvironment(plan, tree.Content[0]); err != nil {
		return nil, err
	}
	if err := checkNativeKeptInstances(plan.Kept, tree.Content[0]); err != nil {
		return nil, err
	}
	scene := powerYAMLValue(tree.Content[0], "scene")
	for _, place := range plan.Placements {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := addNativePlacement(scene, place, entries[place.Asset], workDir); err != nil {
			return nil, fmt.Errorf("place %q: %w", place.Name, err)
		}
	}
	if len(plan.Placements) != 0 {
		// A tree built from parsed YAML and checked placements always
		// marshals.
		raw, _ = yaml.Marshal(&tree)
	}
	if plan.Camera != "" {
		raw, err = preferAuthoredCamera(raw, plan.Camera)
		if err != nil {
			return nil, err
		}
	}
	built, err := setReader.Read(filepath.Join(workDir, setFileName), raw)
	if err != nil {
		return nil, fmt.Errorf("native composition refused by Slayer: %w", err)
	}
	if omitted := built.Unrendered(); len(omitted) > 0 {
		return nil, fmt.Errorf("composition contains items Slayer cannot draw: %v", omitted)
	}
	return raw, nil
}

// nativeMapping adds a missing branch without touching existing YAML keys or comments.
func nativeMapping(parent *yaml.Node, key string) (*yaml.Node, error) {
	if parent == nil || parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a native mapping for %s", key)
	}
	if child := powerYAMLValue(parent, key); child != nil {
		if child.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is not a mapping", key)
		}
		return child, nil
	}
	child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	nativeAppend(parent, key, child)
	return child, nil
}

// nativeAppend adds one key and value pair to the composition’s YAML mapping.
func nativeAppend(parent *yaml.Node, key string, value *yaml.Node) {
	parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

// addNativePlacement adds a checked placement and its recipe to the authored scene.
func addNativePlacement(scene *yaml.Node, place nativePlacement, item nativeEvidence, dir string) error {
	if !sceneryName.MatchString(place.Name) {
		return fmt.Errorf("use a short lowercase instance name")
	}
	stage, err := nativeMapping(scene, "set")
	if err != nil {
		return err
	}
	things, err := nativeMapping(stage, "things")
	if err != nil {
		return err
	}
	if powerYAMLValue(things, place.Name) != nil {
		return fmt.Errorf("that name already belongs to a thing")
	}

	position := map[string]any{
		"east": nativeQuantity(place.East, "m"), "north": nativeQuantity(place.North, "m"),
		"up": nativeQuantity(place.Up, "m"),
	}
	seed := place.Seed
	if seed == 0 {
		seed = 1
	}
	instance := map[string]any{"seed": seed, "position": position, "heading": nativeQuantity(place.Heading, "deg")}
	if place.Complexity != "" {
		if item.Kind != nativeConstructor || !slices.Contains(manufacture.Complexities(), place.Complexity) {
			return fmt.Errorf("unknown constructor representation %q for %s", place.Complexity, item.Name)
		}
		instance["complexity"] = place.Complexity
	}
	recipe, err := nativePlacementRecipe(item, place.Options, seed, dir)
	if err != nil {
		return err
	}
	if recipe != nil {
		recipes, err := nativeMapping(scene, "recipes")
		if err != nil {
			return err
		}
		if powerYAMLValue(recipes, place.Name) != nil {
			return fmt.Errorf("that name already belongs to a recipe")
		}
		nativeAppend(recipes, place.Name, recipe)
		instance["recipe"] = place.Name
	} else {
		instance["kind"] = item.Name
	}
	// The instance holds only strings and numbers, which always encode.
	var value yaml.Node
	_ = value.Encode(instance)
	nativeAppend(things, place.Name, &value)
	return nil
}

// nativeQuantity encodes a scalar with its authored unit.
func nativeQuantity(value float64, unit string) map[string]any {
	return map[string]any{"value": value, "unit": unit}
}

// nativePlacementRecipe resolves the selected constructor or asset into a scene recipe.
func nativePlacementRecipe(item nativeEvidence, options map[string]string, seed uint64, dir string) (*yaml.Node, error) {
	switch item.Kind {
	case "vehicle":
		if len(options) > 0 {
			return nil, fmt.Errorf("this authored vehicle has no recipe options")
		}
		raw, err := os.ReadFile(item.Source)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(raw)
		rel := filepath.Join("rash-assets", fmt.Sprintf("%x.vehicle.yaml", digest))
		if err := os.MkdirAll(filepath.Join(dir, "rash-assets"), folderMode); err != nil {
			return nil, err
		}
		dest := filepath.Join(dir, rel)
		if err := os.WriteFile(dest, raw, fileMode); err != nil {
			return nil, err
		}
		// A map of two strings always encodes.
		var recipe yaml.Node
		_ = recipe.Encode(map[string]any{"vehicle": map[string]string{"file": filepath.ToSlash(rel)}})
		return &recipe, nil
	case "constructor":
		constructor := set.ConstructorOf(item.Name)
		var selected []set.Option
		params := constructor.Parameters()
		for _, key := range slices.Sorted(maps.Keys(options)) {
			at := slices.IndexFunc(params, func(p set.Parameter) bool { return p.Name == key })
			if at < 0 || key == "seed" || params[at].Type == "text" {
				return nil, fmt.Errorf("no bounded option %q for %s", key, item.Name)
			}
			selected = append(selected, set.Option{Name: key, Value: options[key]})
		}
		text, _, err := constructor.Place(strconv.FormatUint(seed, 10), selected)
		if err != nil {
			return nil, err
		}
		// The sample is the YAML Slayer's own constructor wrote, which
		// always parses.
		var sample yaml.Node
		_ = yaml.Unmarshal([]byte(text), &sample)
		scene := powerYAMLValue(sample.Content[0], "scene")
		return powerYAMLValue(powerYAMLValue(scene, "recipes"), item.Name), nil
	default:
		return nil, fmt.Errorf("choose a placeable catalog entry")
	}
}

// cameraNames returns camera keys in render order.
func cameraNames(raw []byte) ([]string, error) {
	var tree yaml.Node
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	if len(tree.Content) != 1 {
		return nil, fmt.Errorf("expected a scene document")
	}
	cameras := powerYAMLValue(powerYAMLValue(tree.Content[0], "scene"), "cameras")
	if cameras == nil || cameras.Kind != yaml.MappingNode {
		return nil, nil
	}
	names := make([]string, 0, len(cameras.Content)/2)
	for i := 0; i < len(cameras.Content); i += 2 {
		names = append(names, cameras.Content[i].Value)
	}
	return names, nil
}

// preferAuthoredCamera reuses the checked, value-preserving reorder used by exhibits.
func preferAuthoredCamera(raw []byte, name string) ([]byte, error) {
	names, err := cameraNames(raw)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(names, name) {
		return nil, fmt.Errorf("unknown camera %q; available cameras are %v", name, names)
	}
	if names[0] == name {
		return raw, nil
	}
	return preferPowerCamera(raw, name)
}

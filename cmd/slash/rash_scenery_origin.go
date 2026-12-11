package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// readSceneryOrigin accepts the original compiled set linked in the
// working scene's lineage. Old receipts are verified by exact recompilation.
func readSceneryOrigin(working string) (*setdoc.Document, []string, error) {
	source, err := originalScenerySource(working)
	if err != nil {
		return nil, nil, err
	}
	data, err := readSketchFile(filepath.Join(filepath.Dir(source), sceneryPlanFile), localSketchBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var draft sceneryDraft
	if err := json.Unmarshal(data, &draft); err != nil {
		return nil, nil, fmt.Errorf("read the original scenery plan: %w", err)
	}
	if err := draft.Plan.check(); err != nil {
		return nil, nil, fmt.Errorf("check the original scenery plan: %w", err)
	}
	authored, err := readSketchSource(source, localSketchBytes)
	if err != nil {
		return nil, nil, err
	}
	if draft.SceneHash == "" {
		scene, err := buildSceneryStudy(draft.Plan)
		if err != nil || !bytes.Equal(scene, authored.Bytes()) {
			return nil, nil, fmt.Errorf("the scenery plan does not reproduce the original set")
		}
	} else if draft.SceneHash != authored.Hash() {
		return nil, nil, fmt.Errorf("the scenery plan does not match the original set hash")
	}
	names := make([]string, 0, len(draft.Plan.Elements))
	for _, element := range draft.Plan.Elements {
		names = append(names, element.Name)
	}
	return authored, names, nil
}

// originalScenerySource follows the working copy’s origin records to its authored source.
func originalScenerySource(working string) (string, error) {
	seen := map[string]bool{}
	for !seen[working] {
		seen[working] = true
		original, err := workingSource(working)
		if err != nil || original == working {
			return original, err
		}
		working = original
	}
	return "", fmt.Errorf("the scenery source record has a cycle")
}

// sceneryGroupPaths collects the scene nodes belonging to the selected group.
func sceneryGroupPaths(doc *setdoc.Document, group string) ([]*setdoc.Path, error) {
	var paths []*setdoc.Path
	for _, kind := range []string{"boxes", "spheres"} {
		world, _ := setdoc.NewPath("scene", "world", kind)
		if !doc.Has(world) {
			continue
		}
		keys, err := doc.Keys(world)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			if ownsSceneryPart(group, key) {
				path, _ := setdoc.NewPath("scene", "world", kind, key, "middle")
				paths = append(paths, path)
			}
		}
	}
	slices.SortFunc(paths, func(a, b *setdoc.Path) int { return strings.Compare(a.String(), b.String()) })
	return paths, nil
}

// ownsSceneryPart recognizes a group name or one of its namespaced parts.
func ownsSceneryPart(group, name string) bool {
	return name == group || strings.HasPrefix(name, group+"__")
}

// checkSceneryGroup checks that the selected group still matches its authored structure.
func checkSceneryGroup(authored, current *setdoc.Document, group string, paths []*setdoc.Path) error {
	present, err := sceneryGroupPaths(current, group)
	if err != nil {
		return err
	}
	if !slices.EqualFunc(paths, present, func(a, b *setdoc.Path) bool { return a.String() == b.String() }) {
		return fmt.Errorf("the current %q part names do not match its scenery plan", group)
	}
	changed, err := authored.Changed(current)
	if err != nil {
		return err
	}
	for _, key := range changed {
		fields := strings.SplitN(key, ".", 5)
		if len(fields) >= 4 && fields[0] == "scene" && fields[1] == "world" &&
			(fields[2] == "boxes" || fields[2] == "spheres") && ownsSceneryPart(group, fields[3]) &&
			(len(fields) != 5 || fields[4] != "middle") {
			return fmt.Errorf("the current %q geometry differs from its scenery plan", group)
		}
	}
	return nil
}

// sceneryCoordinateChanges builds the per-placement edits for a group translation.
func sceneryCoordinateChanges(authored, current *setdoc.Document, paths []*setdoc.Path, axis int,
	offset float64) ([]setdoc.SequenceNumberChange, error) {
	const tolerance = 1e-8
	var displacement [3]float64
	changes := make([]setdoc.SequenceNumberChange, 0, len(paths))
	for index, path := range paths {
		initial, err := authored.SequenceNumbers(path)
		if err != nil || len(initial) != 3 {
			return nil, fmt.Errorf("invalid original scenery coordinate at %s", path)
		}
		active, err := current.SequenceNumbers(path)
		if err != nil || len(active) != 3 {
			return nil, fmt.Errorf("invalid active scenery coordinate at %s", path)
		}
		for component := range displacement {
			delta := active[component] - initial[component]
			if index == 0 {
				displacement[component] = delta
			}
			if math.Abs(delta-displacement[component]) > tolerance {
				return nil, fmt.Errorf("the active parts no longer form the same scenery group")
			}
		}
		value := active[axis] + offset
		if value == active[axis] || math.Abs(value-active[axis]-offset) > tolerance {
			return nil, fmt.Errorf("that distance cannot be placed accurately in the scene")
		}
		changes = append(changes, setdoc.SequenceNumberChange{Path: path, Index: axis, Value: value})
	}
	return changes, nil
}

package main

import (
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
)

const studioSubjectsContract = "slayer-studio-subjects-v1"

// Each turn starts from the same byte-pinned camera, materials and lighting.
type studioAnchor struct {
	raw    []byte
	digest string
}

// openStudioAnchor opens the pinned anchor source after verifying its digest.
func openStudioAnchor(pack, digest string) (*studioAnchor, error) {
	raw, err := readSketchFile(filepath.Join(pack, "data", "studio-anchor.json"), 256<<10)
	if err != nil {
		return nil, err
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(raw)); sum != digest {
		return nil, errors.New("the studio anchor does not match lineage.json")
	}
	anchor := &studioAnchor{raw: raw, digest: digest}
	fields, _, _, err := anchor.fields()
	if err != nil {
		return nil, err
	}
	// The fields were decoded from JSON a moment ago, so encoding them
	// cannot fail.
	checked, _ := json.Marshal(fields)
	if err := checkAuthoredSet(fields, checked); err != nil {
		return nil, fmt.Errorf("studio anchor: %w", err)
	}
	return anchor, nil
}

// fields extracts the editable set and world mappings from the anchor.
func (anchor *studioAnchor) fields() (root, set, world map[string]any, err error) {
	if err = jsonv2.Unmarshal(anchor.raw, &root); err != nil {
		return
	}
	if root == nil {
		err = errors.New("the studio anchor must be a set object")
		return
	}
	if schema, exists := root[schemaKey]; exists && schema != schemaURL {
		err = errors.New("unexpected studio anchor schema")
		return
	}
	root[schemaKey] = schemaURL
	scene, _ := root["scene"].(map[string]any)
	set, _ = scene["set"].(map[string]any)
	world, _ = scene["world"].(map[string]any)
	if set == nil || world == nil {
		err = errors.New("the studio anchor needs a scene with set and world branches")
		return
	}
	for _, branch := range []struct {
		parent map[string]any
		key    string
	}{{set, "things"}, {world, "boxes"}, {world, "spheres"}} {
		if value, exists := branch.parent[branch.key]; exists {
			if entries, ok := value.(map[string]any); !ok || len(entries) != 0 {
				err = fmt.Errorf("studio anchor %s must be an empty collection", branch.key)
				return
			}
		}
	}
	return
}

// compose inserts checked subjects into a copy of the authored anchor scene.
func (anchor *studioAnchor) compose(reply string) (string, error) {
	var subjects struct {
		Things  map[string]any  `json:"things"`
		Boxes   map[string]any  `json:"boxes"`
		Spheres map[string]any  `json:"spheres"`
		Cannot  json.RawMessage `json:"cannot_express"`
	}
	if err := jsonv2.Unmarshal([]byte(reply), &subjects, jsonv2.RejectUnknownMembers(true)); err != nil {
		return "", fmt.Errorf("studio subject reply: %w", err)
	}
	omitted, ok := authorOmissions(subjects.Cannot)
	if !ok || subjects.Things == nil || subjects.Boxes == nil || subjects.Spheres == nil {
		return "", errors.New("the studio subject reply needs named things, boxes and spheres plus a list of omissions")
	}
	root, set, world, err := anchor.fields()
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	materials, _ := world["materials"].(map[string]any)
	for _, branch := range []struct {
		key     string
		entries map[string]any
	}{{"things", subjects.Things}, {"boxes", subjects.Boxes}, {"spheres", subjects.Spheres}} {
		for name, value := range branch.entries {
			if used[name] {
				return "", fmt.Errorf("repeated studio subject name %q", name)
			}
			used[name] = true
			item, _ := value.(map[string]any)
			if !studioSubjectFields(branch.key, item, materials) {
				return "", fmt.Errorf("unexpected studio placement fields or material in %s.%s", branch.key, name)
			}
		}
	}
	set["things"] = subjects.Things
	if len(subjects.Boxes) > 0 {
		world["boxes"] = subjects.Boxes
	}
	if len(subjects.Spheres) > 0 {
		world["spheres"] = subjects.Spheres
	}
	encoded, err := json.Marshal(rashReply{Set: root, Cannot: omitted})
	return string(encoded), err
}

// The patch covers static placements in metres. The normal set reader
// subsequently validates the geometry, native constructor and scene.
func studioSubjectFields(branch string, item, materials map[string]any) bool {
	if branch == "things" {
		if len(item) != 3 || item["kind"] == nil || item["seed"] == nil {
			return false
		}
		position, _ := item["position"].(map[string]any)
		if len(position) != 3 {
			return false
		}
		for _, axis := range []string{"east", "north", "up"} {
			quantity, _ := position[axis].(map[string]any)
			if len(quantity) != 2 || quantity["unit"] != "m" || quantity["value"] == nil {
				return false
			}
		}
		return true
	}
	shape := "size"
	if branch == "spheres" {
		shape = "radius"
	}
	material, ok := item["material"].(string)
	return len(item) == 4 && item["middle"] != nil && item[shape] != nil &&
		item["source"] == "eye" && ok && materials[material] != nil
}

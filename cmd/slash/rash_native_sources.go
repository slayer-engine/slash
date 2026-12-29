package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/slayer-engine/slayer/job"
	"gopkg.in/yaml.v3"
)

// Anchor sidecars to the artist's set directory and verify the bytes recorded by the job.
func copyNativeEnvironment(ctx context.Context, file, dir string) ([]byte, error) {
	// The resolution fails when the working folder is gone, and without
	// this check the copy would carry on with an empty path.
	absolute, err := nativePaths.Absolute(file)
	if err != nil {
		return nil, err
	}
	// The import reader records paths with the source directory symlinks resolved.
	base, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	file = filepath.Join(base, filepath.Base(absolute))
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	still, err := job.StillFrom(file, raw)
	if err != nil {
		return nil, err
	}
	var wire struct {
		Inputs map[string]string `json:"inputs"`
	}
	// The job wrote this canonical form itself, so it always parses.
	_ = json.Unmarshal(still.Canonical(), &wire)
	inputs := still.Inputs()
	ancestor := base
	for _, path := range inputs {
		// Recorded inputs are absolute, so the filesystem root contains
		// every one and the climb always ends.
		for !nativeWithin(ancestor, path) {
			ancestor = filepath.Dir(ancestor)
		}
	}
	root, err := os.OpenRoot(ancestor)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	destination := dir
	if ancestor != base {
		destination = filepath.Join(dir, "scene-inputs")
	}
	refs := map[string]string{}
	for key, path := range inputs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if path == file {
			continue
		}
		// Every input lies inside the ancestor chosen above, and both
		// paths are absolute, so neither Rel call can fail.
		rel, _ := filepath.Rel(ancestor, path)
		if err := copyGadgetInput(root, destination, rel, wire.Inputs[key]); err != nil {
			return nil, err
		}
		out, _ := filepath.Rel(dir, filepath.Join(destination, rel))
		refs[path] = filepath.ToSlash(out)
	}
	// The job already parsed this text as YAML, so it parses again.
	var tree yaml.Node
	_ = yaml.Unmarshal(raw, &tree)
	if relocateNativeRefs(&tree, base, refs) {
		return yaml.Marshal(&tree)
	}
	return raw, nil
}

// nativeWithin checks that a resolved path remains within the allowed source folder.
func nativeWithin(folder, name string) bool {
	rel, err := filepath.Rel(folder, name)
	return err == nil && filepath.IsLocal(rel)
}

// Rewrite only declared file references pinned by the native reader. Nested glTF
// buffers and recipe libraries retain their relative layout when copied together.
func relocateNativeRefs(node *yaml.Node, base string, refs map[string]string) bool {
	edited := false
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i].Value, node.Content[i+1]
			if (key == "file" || key == "climate-normals") && value.Kind == yaml.ScalarNode {
				path := value.Value
				if !filepath.IsAbs(path) {
					path = filepath.Join(base, path)
				}
				if rel, ok := refs[path]; ok && rel != value.Value {
					value.Value = rel
					edited = true
				}
			} else if relocateNativeRefs(value, base, refs) {
				edited = true
			}
		}
	} else {
		for _, child := range node.Content {
			if relocateNativeRefs(child, base, refs) {
				edited = true
			}
		}
	}
	return edited
}

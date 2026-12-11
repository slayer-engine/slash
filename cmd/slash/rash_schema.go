package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The checkout's file for the set schema, and the shapes of the compact
// schema built from it.
const (
	setSchemaFile    = "set/ecosystem-v2.schema.json"
	definitionPrefix = "#/$defs/"
	// shrinkDepth is how many levels of the schema are kept whole: the
	// set, the scene, its sections, and the things and cameras in them.
	// Below that a section is any object, and the reader judges it.
	shrinkDepth = 4
	// wakeDepth is the levels kept under the wake block, whole, so the
	// model sees its speed, heading, amplitude and foam.
	wakeDepth = 3
	// longestNote is the most characters of a description kept.
	longestNote = 200
)

// wakePath is where in the set a wake block lives, in the schema's own
// names.
const wakePath = "scene/world/ocean/surface-wake"

// keptKeys are the schema keys the model's server can use; the rest
// (oneOf, if, patterns) are dropped.
var keptKeys = []string{"type", "enum", "const", "required", "minimum",
	"maximum", "exclusiveMinimum"}

// loadSchema is the compact schema of the answer, from the checkout's
// own set schema: an object of the set and the list of what it could not
// express. The full schema is far too large for a model to be held to.
func loadSchema(root string) ([]byte, error) {
	raw, err := readSchemaSource(root)
	if err != nil {
		return nil, err
	}
	return compactSchema(raw)
}

// readSchemaSource reads the checked scene schema used by the authoring command.
func readSchemaSource(root string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, setSchemaFile))
	if err != nil {
		return nil, fmt.Errorf("rash: no set schema: %w", err)
	}
	return raw, nil
}

// compactSchema shrinks a set schema, resolving its references to a
// fixed depth, and wraps it as the model's answer.
func compactSchema(raw []byte) ([]byte, error) {
	var full map[string]any
	if err := json.Unmarshal(raw, &full); err != nil {
		return nil, fmt.Errorf("rash: set schema is not JSON: %w", err)
	}
	definitions, _ := full["$defs"].(map[string]any)
	if properties, ok := full["properties"].(map[string]any); ok {
		delete(properties, "edit")
		delete(properties, "timeline")
	}
	small := shrinker{definitions: definitions}.shrink(full, shrinkDepth, "")
	return json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"set": small,
			"cannot_express": map[string]any{"type": "array",
				"items": map[string]any{"type": "string"}},
		},
		"required":             []string{"set", "cannot_express"},
		"additionalProperties": false,
	})
}

// shrinker shrinks a schema against its definitions.
type shrinker struct {
	definitions map[string]any
}

// shrink is node cut to depth levels, a reference followed, and only
// the keys a server can use kept. At depth none, an object is any
// object. path is where the node sits, in names joined by slashes.
func (cut shrinker) shrink(node any, depth int, path string) any {
	table, ok := node.(map[string]any)
	if !ok {
		return node
	}
	if reference, ok := table["$ref"].(string); ok {
		table = cut.definition(reference)
	}
	if strings.HasSuffix(path, wakePath) {
		depth = wakeDepth
	}
	kept := map[string]any{}
	for _, key := range keptKeys {
		if value, found := table[key]; found {
			kept[key] = value
		}
	}
	if note, ok := table["description"].(string); ok {
		kept["description"] = trimmed(note)
	}
	if depth > nothing {
		cut.below(kept, table, depth-1, path)
	} else {
		delete(kept, "required")
	}
	return kept
}

// below adds what a node holds: its properties, items and the schema of
// its other properties.
func (cut shrinker) below(kept, table map[string]any, depth int,
	path string) {
	if properties, ok := table["properties"].(map[string]any); ok {
		held := map[string]any{}
		for name, property := range properties {
			held[name] = cut.shrink(property, depth, path+"/"+name)
		}
		kept["properties"] = held
	}
	if items, found := table["items"]; found {
		kept["items"] = cut.shrink(items, depth, path+"/items")
	}
	if more, found := table["additionalProperties"]; found {
		kept["additionalProperties"] = cut.shrink(more, depth, path+"/*")
	}
}

// definition is the schema a reference names, or any value when there is
// none by that name.
func (cut shrinker) definition(reference string) map[string]any {
	name := strings.TrimPrefix(reference, definitionPrefix)
	found := cut.definitions
	for key := range strings.SplitSeq(name, "/") {
		if strings.Contains(key, "~") {
			key = strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")
		}
		found, _ = found[key].(map[string]any)
	}
	return found
}

// trimmed is a note cut to the longest kept.
func trimmed(note string) string {
	if len(note) <= longestNote {
		return note
	}
	return note[:longestNote]
}

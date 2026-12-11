package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// repairSchemaGuidance follows the reader's actual failing schema location.
// An artist need not know a feature's schema name to get a precise retry.
func repairSchemaGuidance(raw []byte, problem error) string {
	var invalid *jsonschema.ValidationError
	if len(raw) == 0 || !errors.As(problem, &invalid) {
		return ""
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return ""
	}
	const maxBytes, maxNodes = 3600, 3
	var blocks strings.Builder
	seen := map[string]bool{}
	var visit func(*jsonschema.ValidationError)
	visit = func(failure *jsonschema.ValidationError) {
		if len(seen) >= maxNodes {
			return
		}
		if len(failure.Causes) > 0 {
			for _, cause := range failure.Causes {
				visit(cause)
			}
			return
		}
		loc, err := url.Parse(failure.SchemaURL)
		if err != nil || seen[loc.Fragment] || !strings.HasPrefix(loc.Fragment, "/") || len(failure.InstanceLocation) == 0 {
			return
		}
		node, ok := schemaPointer(root, loc.Fragment).(map[string]any)
		if !ok {
			return
		}
		defs, _ := root["$defs"].(map[string]any)
		referenced := map[string]any{}
		collectAuthorDefinitions(node, defs, referenced)
		var shape any = node
		if len(referenced) > 0 {
			shape = map[string]any{"allOf": []any{node}, "$defs": referenced}
		}
		address, _ := json.Marshal(failure.InstanceLocation)
		prefix := "\nChecked schema for the failing field at " + string(address) + ": "
		for depth := shrinkDepth; depth >= 0; depth-- {
			encoded, err := json.Marshal(shape)
			if err == nil && len(encoded) > 2 && blocks.Len()+len(prefix)+len(encoded) <= maxBytes {
				blocks.WriteString(prefix)
				blocks.Write(encoded)
				seen[loc.Fragment] = true
				return
			}
			shape = shrinker{definitions: defs}.shrink(node, depth, "")
			prefix = "\nField outline at " + string(address) + ": "
		}
	}
	visit(invalid)
	return blocks.String()
}

// schemaPointer resolves only a fragment inside the checked-out document.
func schemaPointer(root map[string]any, pointer string) any {
	var node any = root
	for key := range strings.SplitSeq(strings.TrimPrefix(pointer, "/"), "/") {
		switch value := node.(type) {
		case map[string]any:
			node = value[strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(value) {
				return nil
			}
			node = value[index]
		default:
			return nil
		}
	}
	return node
}

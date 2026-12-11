package main

import (
	"slices"

	"github.com/slayer-engine/manufactory/manufacture"
)

// nativeObject describes a closed JSON object response with the supplied properties.
func nativeObject(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{
		"type": "object", "properties": properties, "additionalProperties": false,
	}
	if len(required) != 0 {
		schema["required"] = required
	}
	return schema
}

// nativeString describes a string and optionally restricts its allowed values.
func nativeString(values []string) map[string]any {
	schema := map[string]any{"type": "string"}
	if len(values) > 0 {
		schema["enum"] = values
	}
	return schema
}

// nativeSelectionFormat constrains selection to the evidence identifiers and authored camera choices.
func nativeSelectionFormat(rows []nativeModelEvidence) map[string]any {
	var environments, assets []string
	cameras := []string{""}
	options := map[string]any{}
	for _, row := range rows {
		if row.Kind == nativeSet {
			environments = append(environments, row.ID)
			cameras = append(cameras, row.Cameras...)
			continue
		}
		assets = append(assets, row.ID)
		for name := range row.Options {
			options[name] = nativeString(nil)
		}
	}
	slices.Sort(cameras)
	placement := nativeObject(map[string]any{
		"asset": nativeString(assets), "name": nativeString(nil),
		"complexity": nativeString(manufacture.Complexities()),
		"seed":       map[string]any{"type": "integer", "minimum": 0},
		"options":    nativeObject(options),
	}, "asset", "name")
	maxPlacements := nativeMaxPlacements
	if len(assets) == 0 {
		maxPlacements = 0
	}
	return nativeObject(map[string]any{
		"environment": nativeString(environments), "camera": nativeString(slices.Compact(cameras)),
		"placements": map[string]any{"type": "array", "maxItems": maxPlacements, "items": placement},
		"unresolved": map[string]any{"type": "array", "maxItems": 8, "items": nativeString(nil)},
	}, "environment", "camera", "placements", "unresolved")
}

// nativeLayoutFormat constrains layout response fields and coordinate ranges for the named placements.
func nativeLayoutFormat(names []string) map[string]any {
	coordinate := map[string]any{"type": "number", "minimum": -1e6, "maximum": 1e6}
	row := nativeObject(map[string]any{
		"name": nativeString(names),
		"east": coordinate, "north": coordinate, "up": coordinate,
		"heading": map[string]any{"type": "number", "minimum": 0, "exclusiveMaximum": 360},
	}, "name", "east", "north", "up", "heading")
	return nativeObject(map[string]any{"placements": map[string]any{
		"type": "array", "items": row, "minItems": len(names), "maxItems": len(names),
	}}, "placements")
}

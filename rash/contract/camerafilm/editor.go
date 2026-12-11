// Package camerafilm applies a bounded edit to one authored film setting.
package camerafilm

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"

	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// Name and Version identify the signed-operand training protocol.
const Name = "camera-film"
const Version = 1
const instruction = "Return one JSON Slayer film edit with field, op and value. Fields: width and height in pixels, wide as field of view in degrees, rays along each pixel side, exposure as a multiplier. Operations: set replaces a value; add adds a signed amount; multiply uses a factor. Change only the requested field. The scene and camera stay fixed."

var fields = []string{"width", "height", "rays", "wide", "exposure"}
var operations = []string{"set", "add", "multiply"}

// The native training fixture bounds updates to these ranges.
type limits struct {
	low, high float64
	integer   bool
}

var bounds = map[string]limits{"width": {64, 2048, true}, "height": {64, 2048, true}, "rays": {1, 8, true}, "wide": {16, 100, false}, "exposure": {0.01, 8, false}}

// Editor reads and edits the explicit film block in a set document.
type Editor struct{}

// Name identifies the contract in the routing manifest.
func (Editor) Name() string { return Name }

// Version identifies the signed-operand wire format.
func (Editor) Version() int { return Version }

// Instruction returns the exact film instruction used for training.
func (Editor) Instruction() string { return instruction }

// fieldPath addresses the authored film setting in a set document.
func fieldPath(field string) *setdoc.Path {
	path, _ := setdoc.NewPath("scene", "film", field)
	return path
}

// Cut reads the five explicit numeric settings used in the training fixture.
func (Editor) Cut(doc *setdoc.Document) (*contract.State, error) {
	values := make(map[string]float64, len(fields))
	for _, field := range fields {
		value, err := doc.Number(fieldPath(field))
		if err != nil {
			return nil, fmt.Errorf("camera-film needs an explicit numeric scene.film.%s: %w", field, err)
		}
		values[field] = value
	}
	return contract.NewState(values)
}

// Schema gives the action schema accepted by this editor.
func (Editor) Schema(_ *contract.State) ([]byte, error) {
	return json.Marshal(map[string]any{"oneOf": []any{
		map[string]any{"type": "object", "maxProperties": 0},
		map[string]any{"type": "object", "required": []string{"field", "op", "value"}, "additionalProperties": false,
			"properties": map[string]any{"field": map[string]any{"enum": fields}, "op": map[string]any{"enum": operations}, "value": map[string]string{"type": "number"}}}}}, json.Deterministic(true))
}

type edit struct {
	Field     string   `json:"field"`
	Operation string   `json:"op"`
	Value     *float64 `json:"value"`
	raw       []byte
}

// Empty reports a proposal to leave the film unchanged.
func (e *edit) Empty() bool { return e.Field == "" }

// JSON returns a copy of the canonical action bytes.
func (e *edit) JSON() []byte { return slices.Clone(e.raw) }

// Line formats the proposed operation in working units.
func (e *edit) Line() string {
	if e.Empty() {
		return "no film edit"
	}
	return fmt.Sprintf("%s %s %g", e.Field, e.Operation, *e.Value)
}

// Parse checks a single strict proposal before inspecting its arithmetic.
func (Editor) Parse(raw []byte, _ *contract.State) (contract.Action, error) {
	canonical := jsontext.Value(bytes.Clone(raw))
	if err := canonical.Canonicalize(); err != nil {
		return nil, fmt.Errorf("camera-film expects one JSON object: %w", err)
	}
	if canonical.Kind() != '{' {
		return nil, fmt.Errorf("camera-film expects an object")
	}
	answer := &edit{raw: canonical}
	if string(canonical) == "{}" {
		return answer, nil
	}
	if err := json.Unmarshal(canonical, answer, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if _, ok := bounds[answer.Field]; !ok || !slices.Contains(operations, answer.Operation) || answer.Value == nil {
		return nil, fmt.Errorf("camera-film needs one supported field, operation and numeric value")
	}
	return answer, nil
}

// Resolve applies the proposed arithmetic to the current authored value.
func (Editor) Resolve(doc *setdoc.Document, action contract.Action) (*setdoc.Document, []string, error) {
	answer, ok := action.(*edit)
	if !ok || answer == nil {
		return nil, nil, fmt.Errorf("camera-film needs its own parsed action")
	}
	if answer.Empty() {
		return doc, nil, nil
	}
	path := fieldPath(answer.Field)
	before, err := doc.Number(path)
	if err != nil {
		return nil, nil, err
	}
	value := *answer.Value
	switch answer.Operation {
	case "add":
		value = before + value
	case "multiply":
		value = before * value
	}
	limit := bounds[answer.Field]
	if value < limit.low || value > limit.high || limit.integer && math.Trunc(value) != value {
		return nil, nil, fmt.Errorf("camera-film %s would become %g, outside the allowed film settings", answer.Field, value)
	}
	result, err := doc.WithNumber(path, value)
	if err != nil {
		return nil, nil, err
	}
	return result, []string{path.String()}, nil
}

// Package humanpatch applies the absolute dimension replies of the
// downloaded 4B extractor to checked native human recipes.
package humanpatch

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

// Name identifies the absolute human-dimension extraction contract.
const Name = "human-patch"

// Version identifies its seven optional absolute fields and empty decline.
const Version = 1

const instruction = "Extract only explicit requests for adult human dimensions as one JSON object. " +
	"The allowed fields are stature_m, reference_chart_diameter_mm, " +
	"left_reference_chart_diameter_mm, right_reference_chart_diameter_mm, " +
	"shoulder_breadth_ratio, hip_breadth_ratio and nasal_breadth_ratio. " +
	"Use metres for stature, millimetres for canonical areola chart diameters, " +
	"and factors for breadth relative to the reference. Omit untouched fields. " +
	"Keep left and right anatomical. Do not convert diameter to radius."

// Editor applies the downloaded extractor's absolute constructor patch.
// Reader reads every set file the editor checks. A nil Reader reads with
// slayer's own, set.DefaultReader, so the zero Editor is ready to use.
type Editor struct {
	Reader set.Reader
}

// reader is the Reader the editor reads set files with.
func (editor Editor) reader() set.Reader {
	if editor.Reader == nil {
		return set.DefaultReader()
	}
	return editor.Reader
}

// Name is the name recorded with a model turn.
func (Editor) Name() string { return Name }

// Version is the version of the extracted reply shape.
func (Editor) Version() int { return Version }

// Instruction is the extractor's fixed, qualified prompt.
func (Editor) Instruction() string { return instruction }

// Cut reports the writable controls and their current constructor values.
func (editor Editor) Cut(doc *setdoc.Document) (*contract.State, error) {
	slots, err := locate(doc, editor.reader())
	if err != nil {
		return nil, err
	}
	values := make(map[string]*float64, len(slots))
	for name, slot := range slots {
		if slot.current == nil {
			values[name] = nil
			continue
		}
		value := *slot.current * slot.control.scale
		values[name] = &value
	}
	return contract.NewState(values)
}

// Schema describes the optional numeric fields available from this source.
func (Editor) Schema(state *contract.State) ([]byte, error) {
	controls, err := available(state)
	if err != nil {
		return nil, err
	}
	properties := make(map[string]any, len(controls))
	for name, entry := range controls {
		properties[name] = map[string]any{"type": "number", "minimum": entry.low, "maximum": entry.high}
	}
	schema := map[string]any{
		"type": "object", "properties": properties, "additionalProperties": false,
		"not": map[string]any{"required": []string{chartCommon}, "anyOf": []any{
			map[string]any{"required": []string{chartLeft}},
			map[string]any{"required": []string{chartRight}},
		}},
	}
	return json.Marshal(schema, json.Deterministic(true))
}

// available returns the closed fields, filtered to a scene when supplied.
func available(state *contract.State) (map[string]control, error) {
	var values map[string]*float64
	if state != nil {
		if err := json.Unmarshal(state.JSON(), &values); err != nil {
			return nil, fmt.Errorf("human-patch state needs named numeric controls: %w", err)
		}
	}
	allowed := make(map[string]control, len(controls))
	for _, entry := range controls {
		if _, present := values[entry.name]; state == nil || present {
			allowed[entry.name] = entry
		}
	}
	return allowed, nil
}

// edit is the validated absolute patch. Only Parse makes one.
type edit struct {
	values map[string]float64
	wire   jsontext.Value
}

// Empty reports the model's decline.
func (answer *edit) Empty() bool { return len(answer.values) == 0 }

// JSON returns the action's canonical spelling.
func (answer *edit) JSON() []byte { return slices.Clone(answer.wire) }

// Line gives the proposed values with their wire field names.
func (answer *edit) Line() string {
	if answer.Empty() {
		return "no human edit"
	}
	parts := make([]string, 0, len(answer.values))
	for _, entry := range controls {
		if value, requested := answer.values[entry.name]; requested {
			parts = append(parts, fmt.Sprintf("%s set %g", entry.name, value))
		}
	}
	return strings.Join(parts, ", ")
}

// Parse reads an exact JSON object, refusing unknown fields, nonnumbers,
// out-of-range dimensions and overlapping shared and side chart edits.
// Nil state validates the extractor's wire without a working set.
func (Editor) Parse(raw []byte, state *contract.State) (contract.Action, error) {
	wire := jsontext.Value(bytes.Clone(bytes.TrimSpace(raw)))
	if err := wire.Canonicalize(); err != nil {
		return nil, fmt.Errorf("human-patch needs one JSON object with unique keys: %w", err)
	}
	var fields map[string]jsontext.Value
	if wire.Kind() != '{' || json.Unmarshal(wire, &fields) != nil {
		return nil, fmt.Errorf("human-patch needs a JSON object")
	}
	allowed, err := available(state)
	if err != nil {
		return nil, err
	}
	values, err := checkedValues(fields, allowed)
	if err != nil {
		return nil, err
	}
	return &edit{values: values, wire: wire}, nil
}

// checkedValues verifies wire units by their named fields and ranges.
func checkedValues(fields map[string]jsontext.Value,
	allowed map[string]control) (map[string]float64, error) {
	_, shared := fields[chartCommon]
	_, left := fields[chartLeft]
	_, right := fields[chartRight]
	if shared && (left || right) {
		return nil, fmt.Errorf("human-patch cannot combine a shared chart diameter with either side")
	}
	values := make(map[string]float64, len(fields))
	for name, raw := range fields {
		entry, found := allowed[name]
		if !found {
			return nil, fmt.Errorf("human-patch field %s is unavailable in this set or unknown", name)
		}
		var value float64
		if raw.Kind() != '0' || json.Unmarshal(raw, &value) != nil {
			return nil, fmt.Errorf("human-patch %s needs a finite number", name)
		}
		if value < entry.low || value > entry.high {
			return nil, fmt.Errorf("human-patch %s must be %g to %g %s", name, entry.low, entry.high, entry.unit)
		}
		values[name] = value
	}
	return values, nil
}

// Resolve applies every admissible value atomically and returns the
// actual paths changed, including a formerly empty parent mapping. It
// reads the result through the editor's Reader and refuses what that
// reader refuses.
func (editor Editor) Resolve(doc *setdoc.Document, action contract.Action) (*setdoc.Document, []string, error) {
	answer, ok := action.(*edit)
	if !ok || answer == nil {
		return nil, nil, fmt.Errorf("human-patch needs its own parsed action")
	}
	if answer.Empty() {
		return doc, nil, nil
	}
	slots, err := locate(doc, editor.reader())
	if err != nil {
		return nil, nil, err
	}
	written, err := apply(doc, slots, answer)
	if err != nil {
		return nil, nil, err
	}
	paths, err := doc.Changed(written)
	if err != nil {
		return nil, nil, err
	}
	_, err = editor.reader().Read(written.Name(), written.Bytes())
	if err != nil {
		return nil, nil, err
	}
	return written, paths, nil
}

// apply uses setdoc to splice scalar changes while preserving other bytes.
func apply(doc *setdoc.Document, slots map[string]location, answer *edit) (*setdoc.Document, error) {
	for _, entry := range controls {
		value, requested := answer.values[entry.name]
		if !requested {
			continue
		}
		slot, found := slots[entry.name]
		if !found {
			return nil, fmt.Errorf("human-patch cannot address %s in the working set", entry.name)
		}
		value /= entry.scale
		if slot.current != nil && *slot.current == value {
			continue
		}
		written, err := doc.WithNumber(slot.path, value)
		if err != nil {
			return nil, err
		}
		doc = written
	}
	return doc, nil
}

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// promptEvidence is an island with a camera, a constructor and a vehicle.
func promptEvidence() []nativeEvidence {
	return []nativeEvidence{
		{ID: "islet", Kind: nativeSet, Cameras: []string{"front"}},
		{ID: "constructor/pebble", Kind: nativeConstructor, Name: "pebble"},
		{ID: "ship", Kind: nativeVehicle, Name: "ship"},
	}
}

// TestNativeSelectionRefusesWhatTheEvidenceDoesNotOffer
//
//	tests: readNativeSelection
//	behaviour: bad JSON, too many rows, bad keeps, repeated names, wrong kinds and bad options each refuse
//	added: 2026-12-11
func TestNativeSelectionRefusesWhatTheEvidenceDoesNotOffer(t *testing.T) {
	var many []string
	for index := range nativeMaxPlacements + 1 {
		many = append(many, fmt.Sprintf(`{"asset":"constructor/pebble","name":"p%d"}`, index))
	}
	for name, reply := range map[string]string{
		"bad json":       "not json",
		"too many":       `{"environment":"islet","placements":[` + strings.Join(many, ",") + `],"unresolved":[]}`,
		"bad keep":       `{"environment":"islet","keep":["ghost"],"placements":[],"unresolved":[]}`,
		"repeated name":  `{"environment":"islet","placements":[{"asset":"constructor/pebble","name":"a"},{"asset":"constructor/pebble","name":"a"}],"unresolved":[]}`,
		"capital name":   `{"environment":"islet","placements":[{"asset":"constructor/pebble","name":"West"}],"unresolved":[]}`,
		"set as asset":   `{"environment":"islet","placements":[{"asset":"islet","name":"a"}],"unresolved":[]}`,
		"vehicle option": `{"environment":"islet","placements":[{"asset":"ship","name":"a","options":{"pose":"x"}}],"unresolved":[]}`,
		"unknown option": `{"environment":"islet","placements":[{"asset":"constructor/pebble","name":"a","options":{"nope":"x"}}],"unresolved":[]}`,
		"not a set":      `{"environment":"ship","placements":[],"unresolved":[]}`,
	} {
		if _, _, err := readNativeSelection(reply, promptEvidence()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestNativeSelectionAcceptsOfferedHandlesOnce
//
//	tests: readNativeSelection
//	behaviour: an offered set, camera, constructor and vehicle are accepted and listed once
//	added: 2026-12-11
//	anti-test of: TestNativeSelectionRefusesWhatTheEvidenceDoesNotOffer
func TestNativeSelectionAcceptsOfferedHandlesOnce(t *testing.T) {
	// A broken implementation that refuses every selection passes the
	// positive test and fails here.
	reply := `{"environment":"islet","camera":"front","placements":[{"asset":"constructor/pebble","name":"a"},{"asset":"ship","name":"b"},{"asset":"constructor/pebble","name":"c"}],"unresolved":[]}`
	plan, chosen, err := readNativeSelection(reply, promptEvidence())
	if err != nil || len(plan.Placements) != 3 || len(chosen) != 3 {
		t.Fatalf("plan %+v, chosen %d, error %v", plan, len(chosen), err)
	}
}

// TestNativeLayoutReplyRefusesWhatIsNotOneRowPerName
//
//	tests: readNativeLayoutRows, applyNativeLayout
//	behaviour: an extra envelope key, broken JSON, a wrong count, a missing number and a bad range refuse
//	added: 2026-12-11
func TestNativeLayoutReplyRefusesWhatIsNotOneRowPerName(t *testing.T) {
	selected := nativePlan{Placements: []nativePlacement{{Name: "west"}}}
	for name, reply := range map[string]string{
		"envelope key":   `{"placements":[],"extra":1}`,
		"broken":         `[`,
		"two rows":       `{"placements":{"west":{"east":1,"north":1,"up":1,"heading":1},"east":{"east":1,"north":1,"up":1,"heading":1}}}`,
		"unknown name":   `{"placements":{"east":{"east":1,"north":1,"up":1,"heading":1}}}`,
		"missing number": `{"placements":{"west":{"east":1,"north":1,"up":1}}}`,
		"heading":        `{"placements":{"west":{"east":1,"north":1,"up":1,"heading":360}}}`,
		"distance":       `{"placements":[{"name":"west","east":2e6,"north":1,"up":1,"heading":1}]}`,
		"bad array":      `[{"name":"west","other":1}]`,
	} {
		if _, err := applyNativeLayout(reply, selected); !errors.Is(err, errNativeWire) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestNativeLayoutReplyReadsArraysAndKeyedRows
//
//	tests: readNativeLayoutRows, applyNativeLayout
//	behaviour: array rows and keyed rows each place the named subject
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutReplyRefusesWhatIsNotOneRowPerName
func TestNativeLayoutReplyReadsArraysAndKeyedRows(t *testing.T) {
	// A broken implementation that refuses every layout passes the
	// positive test and fails here.
	selected := nativePlan{Placements: []nativePlacement{{Name: "west"}}}
	for _, reply := range []string{
		`{"placements":[{"name":"west","east":1,"north":2,"up":3,"heading":4}]}`,
		`{"placements":{"west":{"east":1,"north":2,"up":3,"heading":4}}}`,
	} {
		plan, err := applyNativeLayout(reply, selected)
		if err != nil || plan.Placements[0].Up != 3 || plan.Placements[0].Heading != 4 {
			t.Errorf("%s: %+v, %v", reply, plan, err)
		}
	}
}

// TestNativePlacementSchemaRefusesAMissingOrEmptySchema
//
//	tests: nativePlacementSchema
//	behaviour: an absent file, broken JSON and a schema with no thing properties each refuse
//	added: 2026-12-11
func TestNativePlacementSchemaRefusesAMissingOrEmptySchema(t *testing.T) {
	absent := t.TempDir()
	broken, empty := t.TempDir(), t.TempDir()
	put(t, broken, setSchemaFile, "{")
	put(t, empty, setSchemaFile, `{"$defs":{"thing":{"properties":{}}}}`)
	for name, root := range map[string]string{"absent": absent, "broken": broken, "empty": empty} {
		if _, err := nativePlacementSchema(root); err == nil {
			t.Errorf("%s: a schema was read", name)
		}
	}
}

// TestNativePlacementSchemaKeepsOnlyTheAllowedThingFields
//
//	tests: nativePlacementSchema
//	behaviour: Slayer's own schema gives the placement fields and nothing else
//	added: 2026-12-11
//	anti-test of: TestNativePlacementSchemaRefusesAMissingOrEmptySchema
func TestNativePlacementSchemaKeepsOnlyTheAllowedThingFields(t *testing.T) {
	// A broken implementation that refuses every schema passes the
	// positive test and fails here.
	root := t.TempDir()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	allowed, err := nativePlacementSchema(root)
	if err != nil || allowed["seed"] == nil || allowed["recipe"] != nil {
		t.Fatalf("allowed fields %v, %v", allowed, err)
	}
}

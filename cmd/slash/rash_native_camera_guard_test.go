package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// guardCameraText is a space scene with one camera, with the place and aim
// that the test fills in.
const guardCameraText = "$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json\nscene:\n  name: guard\n  setting: space\n  light: none\n  seed: 1\n  film: {width: 60, height: 30}\n  cameras:\n    a: {location: {at: %s}, orientation: {look_at: [0, 10, 1]}}\n"

// guardCameraSource reads a scene whose only camera stands at the place.
func guardCameraSource(t *testing.T, place string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("guard.yaml", []byte(strings.Replace(guardCameraText, "%s", place, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestAuthoredCameraCatalogRefusesPlacesThatCannotBeNumbers
//
//	tests: authoredCameraCatalog, rashLoop.suggestAuthoredCamera
//	behaviour: a camera at an infinite, undefined or too far place is refused before any prompt is made
//	added: 2026-12-11
func TestAuthoredCameraCatalogRefusesPlacesThatCannotBeNumbers(t *testing.T) {
	// The prompt keeps no marshal check because the reader refuses every
	// place that is not a number within 1e13 metres of the origin.
	for _, place := range []string{"[.inf, 0, 1]", "[0, .nan, 1]", "[0, 0, -.inf]", "[1e14, 0, 1]"} {
		source := guardCameraSource(t, place)
		if options, err := authoredCameraCatalog(source, []string{"a"}); err == nil || options != nil {
			t.Errorf("%s: catalog %v, %v", place, options, err)
		}
		name, checkpoint, err := (&rashLoop{}).suggestAuthoredCamera(t.Context(), source, []string{"a"}, "lower the camera")
		if err == nil || strings.Contains(err.Error(), "local model") || name != "" || checkpoint != "" {
			t.Errorf("%s: suggestion %q %q, %v", place, name, checkpoint, err)
		}
	}
}

// TestAuthoredCameraCatalogCarriesTheFarthestFinitePlaceToThePrompt
//
//	tests: authoredCameraCatalog, rashLoop.suggestAuthoredCamera
//	behaviour: a camera at the farthest allowed place is listed, marshals, and the prompt is made
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraCatalogRefusesPlacesThatCannotBeNumbers
func TestAuthoredCameraCatalogCarriesTheFarthestFinitePlaceToThePrompt(t *testing.T) {
	// A broken implementation that refuses every place passes the
	// refusal test and fails here.
	source := guardCameraSource(t, "[1e13, -1e13, 1]")
	options, err := authoredCameraCatalog(source, []string{"a"})
	if err != nil || len(options) != 1 {
		t.Fatalf("catalog %v, %v", options, err)
	}
	if _, err := json.Marshal(options); err != nil {
		t.Fatalf("the catalog did not marshal: %v", err)
	}
	// With no local model the suggestion stops after the prompt is made.
	_, _, err = (&rashLoop{}).suggestAuthoredCamera(t.Context(), source, []string{"a"}, "lower the camera")
	if err == nil || !strings.Contains(err.Error(), "local model") {
		t.Fatalf("the suggestion stopped early: %v", err)
	}
}

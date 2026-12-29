package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNativeSelectionFormatOffersConstructorOptionsAndPlacements
//
//	tests: nativeSelectionFormat, nativeLayoutFormat
//	behaviour: a set and a constructor with options give the enums, the option names and a placement limit
//	added: 2026-12-11
func TestNativeSelectionFormatOffersConstructorOptionsAndPlacements(t *testing.T) {
	format := nativeSelectionFormat([]nativeModelEvidence{
		{ID: "islet", Kind: nativeSet, Cameras: []string{"front", "back"}},
		{ID: "constructor/orca", Kind: nativeConstructor, Options: map[string]string{"pose": "swim, dive"}},
	})
	raw, err := json.Marshal(format)
	text := string(raw)
	if err != nil || !strings.Contains(text, `"islet"`) || !strings.Contains(text, `"constructor/orca"`) ||
		!strings.Contains(text, `"pose"`) || !strings.Contains(text, `"maxItems":32`) {
		t.Fatalf("format %s, %v", raw, err)
	}
	layout, err := json.Marshal(nativeLayoutFormat([]string{"one", "two"}))
	if err != nil || !strings.Contains(string(layout), `"minItems":2`) {
		t.Fatalf("layout format %s, %v", layout, err)
	}
}

// TestNativeSelectionFormatAllowsNoPlacementsWithoutAssets
//
//	tests: nativeSelectionFormat
//	behaviour: with only a set offered the placements array may hold nothing
//	added: 2026-12-11
//	anti-test of: TestNativeSelectionFormatOffersConstructorOptionsAndPlacements
func TestNativeSelectionFormatAllowsNoPlacementsWithoutAssets(t *testing.T) {
	// A broken implementation that always allows the full limit passes
	// the positive test and fails here.
	raw, err := json.Marshal(nativeSelectionFormat([]nativeModelEvidence{{ID: "islet", Kind: nativeSet}}))
	if err != nil || !strings.Contains(string(raw), `"maxItems":0`) || strings.Contains(string(raw), `"maxItems":32`) {
		t.Fatalf("format %s, %v", raw, err)
	}
}

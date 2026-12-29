package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// authoredFields is the clay ball as the fields of a reply and as JSON,
// after change has altered its scene.
func authoredFields(t *testing.T, change func(scene map[string]any)) (map[string]any, []byte) {
	t.Helper()
	fields := clayBall(t)
	change(fields["scene"].(map[string]any))
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return fields, raw
}

// TestAnExactReplyKeepsTheSetAndItsOmissions
//
//	tests: exactAuthorAnswer, authorFields, authorOmissions
//	behaviour: a reply of exactly the set and the omissions is read into both
//	added: 2026-12-11
func TestAnExactReplyKeepsTheSetAndItsOmissions(t *testing.T) {
	reply, ok := exactAuthorAnswer(`{"set":{"scene":{}},"cannot_express":["rain"]}`)
	if !ok || reply.Set["scene"] == nil || len(reply.Cannot) != 1 || reply.Cannot[0] != "rain" {
		t.Fatalf("got %+v, %v", reply, ok)
	}
}

// TestRepliesThatAreNotExactlyTheSetAndTheOmissionsAreRefused
//
//	tests: exactAuthorAnswer, authorFields, authorOmissions
//	behaviour: text that is not one object of the two keys, once each, is refused
//	added: 2026-12-11
//	anti-test of: TestAnExactReplyKeepsTheSetAndItsOmissions
func TestRepliesThatAreNotExactlyTheSetAndTheOmissionsAreRefused(t *testing.T) {
	// A reader that accepted any text which is JSON passes the positive test
	// and fails here.
	for _, text := range []string{
		"[]", "not json", `{1:2}`, `{"set":}`,
		`{"set":{},"cannot_express":[]`,
		`{"set":{},"set":{}}`, `{"set":{}}`,
		`{"set":null,"cannot_express":[]}`,
		`{"set":{},"cannot_express":[null]}`,
		`{"set":{},"cannot_express":null}`,
		`{"set":{},"cannot_express":[]} {}`,
	} {
		if reply, ok := exactAuthorAnswer(text); ok {
			t.Errorf("%q was accepted as %+v", text, reply)
		}
	}
	if fields, err := authorFields(json.NewDecoder(strings.NewReader("]"))); err == nil {
		t.Errorf("a stray closing bracket gave the fields %v", fields)
	}
}

// TestASelfContainedSceneNeverAsksForAnAsset
//
//	tests: checkAuthoredSet, hasAuthoredPath
//	behaviour: a scene with no outside file passes, and a nested path is found only where it is
//	added: 2026-12-11
func TestASelfContainedSceneNeverAsksForAnAsset(t *testing.T) {
	fields, raw := authoredFields(t, func(map[string]any) {})
	if err := checkAuthoredSet(fields, raw); err != nil {
		t.Fatal(err)
	}
	table := map[string]any{"world": map[string]any{"voxels": true}}
	if !hasAuthoredPath(table, []string{"world", "voxels"}) || !hasAuthoredPath(table, []string{"world"}) {
		t.Fatal("a present path was not found")
	}
}

// TestAnAssetAGroundSceneOrAnUndrawnKeyIsRefused
//
//	tests: checkAuthoredSet, hasAuthoredPath, denyAuthorAsset
//	behaviour: an outside file, a ground scene with no terrain and an undrawn key each refuse
//	added: 2026-12-11
//	anti-test of: TestASelfContainedSceneNeverAsksForAnAsset
func TestAnAssetAGroundSceneOrAnUndrawnKeyIsRefused(t *testing.T) {
	// A checker that passed every set the reader reads passes the positive
	// test and fails here.
	for _, trial := range []struct {
		name, message string
		change        func(scene map[string]any)
	}{
		{"outside file", "external asset reference at scene.world.voxels", func(scene map[string]any) {
			scene["world"].(map[string]any)["voxels"] = "outside.vox"
		}},
		{"ground without terrain", "needs scene.terrain", func(scene map[string]any) {
			delete(scene, "setting")
			delete(scene, "world")
			scene["set"] = map[string]any{"assets": map[string]any{"house": map[string]any{"name": "box"}}}
		}},
		{"undrawn key", "the renderer cannot draw", func(scene map[string]any) {
			scene["set"] = map[string]any{"assets": map[string]any{"house": map[string]any{"name": "box", "autogen": true}}}
		}},
	} {
		t.Run(trial.name, func(t *testing.T) {
			fields, raw := authoredFields(t, trial.change)
			err := checkAuthoredSet(fields, raw)
			if err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
		})
	}
	if _, body, err := denyAuthorAsset("any.yaml"); err == nil || body != nil {
		t.Fatalf("an asset was given: %v", err)
	}
}

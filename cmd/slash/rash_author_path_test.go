package main

import "testing"

// TestAnEmptyPathIsNeverAuthored
//
//	tests: hasAuthoredPath
//	behaviour: an empty or missing path is not authored in a table, an empty one or none at all
//	added: 2026-12-11
func TestAnEmptyPathIsNeverAuthored(t *testing.T) {
	table := map[string]any{"world": map[string]any{"voxels": true}}
	for _, keys := range [][]string{nil, {}} {
		if hasAuthoredPath(table, keys) || hasAuthoredPath(nil, keys) {
			t.Errorf("the path %v was found", keys)
		}
	}
}

// TestAPathEndingOnAnyValueTheTableHoldsIsAuthored
//
//	tests: hasAuthoredPath
//	behaviour: a key holding false or an empty table counts as authored, and a key below text does not
//	added: 2026-12-11
//	anti-test of: TestAnEmptyPathIsNeverAuthored
func TestAPathEndingOnAnyValueTheTableHoldsIsAuthored(t *testing.T) {
	// A finder that said no to every path, as the empty path is refused,
	// passes the positive test and fails here.
	table := map[string]any{"off": false, "world": map[string]any{"empty": map[string]any{}}, "name": "text"}
	for _, keys := range [][]string{{"off"}, {"world", "empty"}, {"world"}} {
		if !hasAuthoredPath(table, keys) {
			t.Errorf("the path %v was not found", keys)
		}
	}
	if hasAuthoredPath(table, []string{"name", "below"}) {
		t.Error("a key below text was found")
	}
}

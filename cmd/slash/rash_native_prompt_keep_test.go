package main

import "testing"

// TestNativeSelectionRefusesKeptNamesThatAreNotOneExistingInstance
//
//	tests: readNativeSelection
//	behaviour: keeping a subject the set lacks, or the same subject twice, is refused
//	added: 2026-12-11
func TestNativeSelectionRefusesKeptNamesThatAreNotOneExistingInstance(t *testing.T) {
	cards := []nativeEvidence{{ID: "islet", Kind: nativeSet, Instances: []nativeInstance{{Name: "cairn"}}}}
	for _, reply := range []string{
		`{"environment":"islet","keep":["ghost"],"placements":[]}`,
		`{"environment":"islet","keep":["cairn","cairn"],"placements":[]}`,
	} {
		if _, _, err := readNativeSelection(reply, cards); err == nil {
			t.Errorf("accepted %s", reply)
		}
	}
}

// TestNativeSelectionKeepsAnExistingInstanceOnce
//
//	tests: readNativeSelection
//	behaviour: keeping one subject the set holds gives a plan that keeps it
//	added: 2026-12-11
//	anti-test of: TestNativeSelectionRefusesKeptNamesThatAreNotOneExistingInstance
func TestNativeSelectionKeepsAnExistingInstanceOnce(t *testing.T) {
	// A broken implementation that refuses every kept name passes the
	// positive test and fails here.
	cards := []nativeEvidence{{ID: "islet", Kind: nativeSet, Instances: []nativeInstance{{Name: "cairn"}}}}
	plan, _, err := readNativeSelection(`{"environment":"islet","keep":["cairn"],"placements":[]}`, cards)
	if err != nil || len(plan.Kept) != 1 {
		t.Fatalf("kept %v: %v", plan.Kept, err)
	}
}

// TestNativeLayoutRowsRefuseKeyedCoordinatesThatAreNotNumbers
//
//	tests: readNativeLayoutRows
//	behaviour: a keyed layout whose coordinate is text is refused
//	added: 2026-12-11
func TestNativeLayoutRowsRefuseKeyedCoordinatesThatAreNotNumbers(t *testing.T) {
	if _, err := readNativeLayoutRows(`{"west":{"east":"far"}}`); err == nil {
		t.Fatal("a text coordinate was accepted")
	}
}

// TestNativeLayoutRowsReadKeyedCoordinates
//
//	tests: readNativeLayoutRows
//	behaviour: a keyed layout of numbers gives one named row
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutRowsRefuseKeyedCoordinatesThatAreNotNumbers
func TestNativeLayoutRowsReadKeyedCoordinates(t *testing.T) {
	// A broken implementation that refuses every keyed layout passes
	// the positive test and fails here.
	rows, err := readNativeLayoutRows(`{"west":{"east":1,"north":2,"up":0,"heading":90}}`)
	if err != nil || len(rows) != 1 || rows[0].Name != "west" {
		t.Fatalf("rows %v: %v", rows, err)
	}
}

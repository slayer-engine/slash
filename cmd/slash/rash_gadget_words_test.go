package main

import "testing"

// TestBareAskForPartsIsTheScenePartsAction
//
//	tests: readGadgetWords
//	behaviour: asking what parts or to list parts, with no gadget named, is the parts action
//	added: 2026-12-11
func TestBareAskForPartsIsTheScenePartsAction(t *testing.T) {
	for _, line := range []string{"what parts", "List parts.", "Please list parts"} {
		got := readGadgetWords(line)
		if got.action != "parts" || got.target != "" {
			t.Errorf("%q: got %+v", line, got)
		}
	}
}

// TestNearMissesOfTheBareAskForPartsAreNoAction
//
//	tests: readGadgetWords
//	behaviour: words close to the bare parts ask give no gadget action at all
//	added: 2026-12-11
//	anti-test of: TestBareAskForPartsIsTheScenePartsAction
func TestNearMissesOfTheBareAskForPartsAreNoAction(t *testing.T) {
	// A reader that took any line beginning with "what part" or "list part"
	// passes the bare ask test and fails here.
	for _, line := range []string{"what part", "list parties", "what parts now"} {
		if got := readGadgetWords(line); got != (gadgetWords{}) {
			t.Errorf("%q: got %+v, want nothing", line, got)
		}
	}
}

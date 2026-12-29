package main

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// unreadableFiles is a file system whose folders list but whose files do
// not read.
type unreadableFiles struct{ fstest.MapFS }

// ReadFile always refuses.
func (unreadableFiles) ReadFile(string) ([]byte, error) { return nil, errBookRefused }

// inventoryOf replaces the shipped inventory with the items and the error
// until the test ends. A test that uses it does not use t.Parallel.
func inventoryOf(t *testing.T, items []gadgetSpecimen, err error) {
	t.Helper()
	was := gadgetInventory
	mock := NewMockgadgetSpecimens(gomock.NewController(t))
	mock.EXPECT().Specimens().Return(items, err).AnyTimes()
	gadgetInventory = mock
	t.Cleanup(func() { gadgetInventory = was })
}

// profileOf is the text of a native gadget profile that names itself.
func profileOf(version, name, title string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("version: " + version + "\nname: " + name + "\ntitle: " + title + "\n")}
}

// TestAnInventoryListsTheProfilesWhoseVersionAndNameAgree
//
//	tests: readGadgetInventory
//	behaviour: only the native assembly profiles that name themselves are listed, with their files
//	added: 2026-12-11
func TestAnInventoryListsTheProfilesWhoseVersionAndNameAgree(t *testing.T) {
	assets := fstest.MapFS{
		"propulsion/alpha.yaml":          profileOf("gadget-assembly/v1", "alpha", "Alpha"),
		"propulsion/library.yaml":        profileOf("gadget-library/v1", "library", "Library"),
		"propulsion/notes.txt":           {Data: []byte("not yaml")},
		"propulsion/libraries/beta.yaml": profileOf("gadget-assembly/v1", "beta", "Beta"),
	}
	items, err := readGadgetInventory(assets)
	if err != nil || len(items) != 1 || items[0].ID != "alpha" || items[0].file != "propulsion/alpha.yaml" {
		t.Fatalf("items %+v: %v", items, err)
	}
}

// TestAnInventoryThatCannotBeReadOrIdentifiedIsRefused
//
//	tests: readGadgetInventory
//	behaviour: a missing folder, an unreadable or malformed file and a profile with the wrong name refuse
//	added: 2026-12-11
//	anti-test of: TestAnInventoryListsTheProfilesWhoseVersionAndNameAgree
func TestAnInventoryThatCannotBeReadOrIdentifiedIsRefused(t *testing.T) {
	// An inventory that listed whatever it found passes the positive test
	// and fails here.
	good := profileOf("gadget-assembly/v1", "alpha", "Alpha")
	for _, trial := range []struct {
		name    string
		assets  fs.FS
		message string
	}{
		{"no folder", fstest.MapFS{}, "propulsion"},
		{"unreadable file", unreadableFiles{fstest.MapFS{"propulsion/alpha.yaml": good}}, errBookRefused.Error()},
		{"malformed file", fstest.MapFS{"propulsion/alpha.yaml": {Data: []byte("version: [")}}, "read gadget catalogue metadata"},
		{"wrong name", fstest.MapFS{"propulsion/other.yaml": good}, "does not identify"},
		{"no title", fstest.MapFS{"propulsion/alpha.yaml": profileOf("gadget-assembly/v1", "alpha", `""`)}, "does not identify"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if _, err := readGadgetInventory(trial.assets); err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
		})
	}
}

// TestAFamilyAskIsAnsweredFromWhateverTheInventoryHolds
//
//	tests: gadgetCatalogSelection
//	behaviour: a family of the rotary engines is listed from an inventory that holds exactly its profiles
//	added: 2026-12-11
func TestAFamilyAskIsAnsweredFromWhateverTheInventoryHolds(t *testing.T) {
	var items []gadgetSpecimen
	for _, id := range gadgetFamilies["rotary"] {
		items = append(items, gadgetSpecimen{ID: id, Title: id})
	}
	inventoryOf(t, items, nil)
	choice, err := gadgetCatalogSelection("list rotary engines")
	if err != nil || !choice.claimed || len(choice.choices) != len(items) {
		t.Fatalf("choice %+v: %v", choice, err)
	}
}

// TestAnInventoryThatFailsOrLacksAProfileStopsEveryWayOfAskingForIt
//
//	tests: gadgetCatalogSelection, rashLoop.gadgetCatalogueCommand, shell.sketchAuthoredGadget
//	behaviour: an unreadable or short inventory is an error for a family, a full list and a sketch
//	added: 2026-12-11
//	anti-test of: TestAFamilyAskIsAnsweredFromWhateverTheInventoryHolds
func TestAnInventoryThatFailsOrLacksAProfileStopsEveryWayOfAskingForIt(t *testing.T) {
	// A listing that skipped what the inventory lacked passes the positive
	// test and fails here.
	inventoryOf(t, nil, errBookRefused)
	if _, err := gadgetCatalogSelection("list rotary engines"); !errors.Is(err, errBookRefused) {
		t.Errorf("an unreadable inventory gave %v", err)
	}
	if found, err := (&shell{}).sketchAuthoredGadget(t.Context(), interp.HandlerContext{}, rashLocal,
		request{words: "list rotary engines"}); !found || !errors.Is(err, errBookRefused) {
		t.Errorf("the sketch gave %v, %v", found, err)
	}
	rig := gadgetRig(t, planetaryFixture)
	if !rig.loop.gadgetCatalogueCommand(t.Context(), "list rotary engines") {
		t.Error("the catalogue command did not claim the line")
	}
	wants(t, rig.out.String(), errBookRefused.Error())
	inventoryOf(t, nil, nil)
	for _, words := range []string{"list rotary engines", "list all gadget specimens"} {
		if _, err := gadgetCatalogSelection(words); err == nil || !strings.Contains(err.Error(), "no authored profile") {
			t.Errorf("%q with no profiles gave %v", words, err)
		}
	}
}

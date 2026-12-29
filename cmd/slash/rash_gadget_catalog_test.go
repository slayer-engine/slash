package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAMotorWordedLikeAnEngineGetsAnExplanationNotASpecimen
//
//	tests: gadgetCatalogSelection
//	behaviour: radial, rotary and electric motor asks are claimed with a note and open no specimen
//	added: 2026-12-11
func TestAMotorWordedLikeAnEngineGetsAnExplanationNotASpecimen(t *testing.T) {
	for _, one := range []struct{ words, note string }{
		{"show me a radial motor", "no verified radial motor specimen"},
		{"an electric motor", "no verified standalone electric motor"},
	} {
		choice, err := gadgetCatalogSelection(one.words)
		if err != nil || !choice.claimed || choice.chosen.ID != "" || !strings.Contains(choice.note, one.note) {
			t.Errorf("%q gave %+v, %v", one.words, choice, err)
		}
	}
}

// TestAnEngineWordOpensItsSpecimenWithNoExplanation
//
//	tests: gadgetCatalogSelection
//	behaviour: a radial engine ask chooses the Shvetsov specimen and carries no note
//	added: 2026-12-11
//	anti-test of: TestAMotorWordedLikeAnEngineGetsAnExplanationNotASpecimen
func TestAnEngineWordOpensItsSpecimenWithNoExplanation(t *testing.T) {
	// A catalogue that explained every ask passes the motor test and fails here.
	choice, err := gadgetCatalogSelection("show me a radial engine")
	if err != nil || choice.chosen.ID != "shvetsov-ash-73tk-power-unit" || choice.note != "" {
		t.Fatalf("got %+v, %v", choice, err)
	}
}

// TestAWordThatNamesNoSpecimenOrFamilyIsNotClaimed
//
//	tests: gadgetCatalogSelection
//	behaviour: a volcano and a listing of volcanoes match nothing and are left unclaimed
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueResolvesExactNamesAndSeparatesFamilies
func TestAWordThatNamesNoSpecimenOrFamilyIsNotClaimed(t *testing.T) {
	// A catalogue that claimed every ask passes the resolving test and fails here.
	for _, words := range []string{"a volcano", "list volcanoes"} {
		choice, err := gadgetCatalogSelection(words)
		if err != nil || choice.claimed || choice.chosen.ID != "" || len(choice.choices) != 0 {
			t.Errorf("%q gave %+v, %v", words, choice, err)
		}
	}
}

// TestNativeGadgetCatalogueResolvesExactNamesAndSeparatesFamilies
//
//	tests: gadgetCatalogSelection, catalogueFamilyMembers
//	behaviour: exact names choose one specimen and family words list their members in order
//	added: 2026-12-11
func TestNativeGadgetCatalogueResolvesExactNamesAndSeparatesFamilies(t *testing.T) {
	for _, one := range []struct{ words, id string }{
		{"Show me a radial engine", "shvetsov-ash-73tk-power-unit"},
		{"Can you open Mazda 13B?", "mazda-13b-power-unit"},
		{"GE LM2500", "ge-lm2500"},
		{"open the L28E engine", "nissan-l28e"},
		{"Napier Deltic", "napier-deltic"},
		{"open NS Savannah", "ns-savannah"},
	} {
		choice, err := gadgetCatalogSelection(one.words)
		if err != nil || choice.chosen.ID != one.id {
			t.Errorf("%q chose %+v, %v", one.words, choice, err)
		}
	}
	for _, one := range []struct {
		words string
		ids   []string
	}{
		{"rotary engine", []string{"mazda-13b-power-unit", "mazda-20b-power-unit"}},
		{"list rotary engines", []string{"mazda-13b-power-unit", "mazda-20b-power-unit"}},
		{"turbine", gadgetFamilies["turbine"]},
		{"list turbines", gadgetFamilies["turbine"]},
		{"list radial engines", []string{"shvetsov-ash-73tk-power-unit"}},
		{"reciprocating engine", gadgetFamilies["reciprocating"]},
		{"nuclear power", gadgetFamilies["nuclear"]},
		{"list rocket exhibits", gadgetFamilies["rocket"]},
		{"list other displays", gadgetFamilies["other"]},
	} {
		choice, err := gadgetCatalogSelection(one.words)
		var ids []string
		for _, option := range choice.choices {
			ids = append(ids, option.ID)
		}
		if err != nil || choice.chosen.ID != "" || !slices.Equal(ids, one.ids) {
			t.Errorf("%q lists %v, %v", one.words, ids, err)
		}
	}
	families, err := gadgetCatalogSelection("list gadget families")
	if err != nil || !families.claimed || !strings.Contains(families.note, "reciprocating engine") {
		t.Errorf("family list unavailable: %+v, %v", families, err)
	}
	motor, err := gadgetCatalogSelection("build a rotary motor")
	if err != nil || !motor.claimed || motor.chosen.ID != "" || !strings.Contains(motor.note, "no verified standalone electric motor") {
		t.Errorf("rotary motor was mistaken for an engine: %+v, %v", motor, err)
	}
	catalog, err := gadgetCatalogSelection("list all gadget specimens")
	if err != nil || len(catalog.choices) < 50 {
		t.Fatalf("catalogue did not list the shipped inventory: %d, %v", len(catalog.choices), err)
	}
}

// TestAFamilyListingRefusesAProfileTheInventoryLacks
//
//	tests: catalogueFamilyMembers
//	behaviour: a family naming an id the shipped inventory does not hold is refused by that id
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueClassifiesEveryShippedProfileOnce
func TestAFamilyListingRefusesAProfileTheInventoryLacks(t *testing.T) {
	// A listing that skipped unknown ids passes the classification test and
	// fails here.
	items, err := gadgetInventory.Specimens()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalogueFamilyMembers(items, []string{"no-such-profile"}); err == nil || !strings.Contains(err.Error(), "no-such-profile") {
		t.Fatalf("got %v", err)
	}
}

// TestNativeGadgetCatalogueClassifiesEveryShippedProfileOnce
//
//	tests: gadgetCatalogSelection
//	behaviour: every shipped profile is in exactly one primary family and the full list holds them all
//	added: 2026-12-11
func TestNativeGadgetCatalogueClassifiesEveryShippedProfileOnce(t *testing.T) {
	items, err := gadgetInventory.Specimens()
	if err != nil {
		t.Fatal(err)
	}
	remaining := make(map[string]bool, len(items))
	for _, item := range items {
		remaining[item.ID] = true
	}
	for _, family := range gadgetPrimaryFamilies {
		for _, id := range gadgetFamilies[family] {
			if !remaining[id] {
				t.Errorf("%s has repeated or unshipped profile %s", family, id)
			}
			delete(remaining, id)
		}
	}
	if len(remaining) != 0 {
		t.Errorf("profiles absent from the primary catalogue %v", remaining)
	}
	for _, id := range gadgetFamilies["radial"] {
		if !slices.Contains(gadgetFamilies["reciprocating"], id) {
			t.Errorf("radial profile %s has no reciprocating category", id)
		}
	}
	all, err := gadgetCatalogSelection("list all gadget specimens")
	if err != nil || len(all.choices) != len(items) || all.choices[0].ID != "ge-genx-2b-display" {
		t.Fatalf("full catalogue size or civil lead is wrong: %d of %d, %v", len(all.choices), len(items), err)
	}
	t.Logf("%d shipped profiles partitioned into gas turbine %d, reciprocating %d, rotary %d, civil nuclear %d, rocket %d, other %d",
		len(items), len(gadgetFamilies["turbine"]), len(gadgetFamilies["reciprocating"]), len(gadgetFamilies["rotary"]),
		len(gadgetFamilies["nuclear"]), len(gadgetFamilies["rocket"]), len(gadgetFamilies["other"]))
}

// TestACheckoutThatCannotBeInspectedRefusesTheAuthoredSpecimen
//
//	tests: saveCatalogueSpecimen
//	behaviour: a checkout that is a file, not a folder, is refused instead of falling back to the bundle
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueStagesAuthoredAndEmbeddedProfiles
func TestACheckoutThatCannotBeInspectedRefusesTheAuthoredSpecimen(t *testing.T) {
	// A saver that fell back to the bundle on any stat failure passes the
	// staging test and fails here.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := saveCatalogueSpecimen(file, t.TempDir(), "words", gadgetSpecimen{ID: "nissan-l28e"}); err == nil {
		t.Fatal("a checkout that is a file was accepted")
	}
}

// TestNativeGadgetCatalogueStagesAuthoredAndEmbeddedProfiles
//
//	tests: saveCatalogueSpecimen
//	behaviour: a specimen is staged from the checkout's authored set or from the bundle with its provenance
//	added: 2026-12-11
func TestNativeGadgetCatalogueStagesAuthoredAndEmbeddedProfiles(t *testing.T) {
	checkout := realRoot(t)
	for _, one := range []struct {
		title, checkout, origin string
		minPaths                int
	}{
		{"Mazda 13B", t.TempDir(), "manufactory/manufacture/propulsion/mazda-13b-power-unit.yaml", 2},
		{"L28E", checkout, authoredGadgetSets["nissan-l28e"], 1},
		{"GE LM2500", checkout, authoredGadgetSets["ge-lm2500"], 1},
		{"radial engine", checkout, authoredGadgetSets["shvetsov-ash-73tk-power-unit"], 1},
		{"NS Savannah", t.TempDir(), "manufactory/manufacture/propulsion/ns-savannah.yaml", 2},
	} {
		t.Run(one.title, func(t *testing.T) {
			choice, err := gadgetCatalogSelection(one.title)
			if err != nil {
				t.Fatal(err)
			}
			renders := t.TempDir()
			path, err := saveCatalogueSpecimen(one.checkout, renders, one.title, choice.chosen)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := readRenderSource(path)
			if err != nil || len(checked.paths) < one.minPaths {
				t.Fatalf("checked source closure %v, %v", checked.paths, err)
			}
			for _, dep := range checked.paths {
				rel, err := filepath.Rel(renders, dep)
				if err != nil || !filepath.IsLocal(rel) {
					t.Fatalf("nonportable dependency %s: %v", dep, err)
				}
			}
			raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), gadgetSketchReceipt))
			var got gadgetSketchOrigin
			if err != nil || json.Unmarshal(raw, &got) != nil || got.Source != one.origin {
				t.Fatalf("wrong catalogue provenance %s: %v", raw, err)
			}
		})
	}
}

// TestAProfileThatIsNotInTheBundleIsRefused
//
//	tests: readGadgetProfile
//	behaviour: a specimen whose profile file is not bundled is refused
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueUsesOnlyReadableShippedProfiles
func TestAProfileThatIsNotInTheBundleIsRefused(t *testing.T) {
	// A reader that gave an empty profile for a missing file passes the
	// shipped profiles test and fails here.
	if _, _, err := readGadgetProfile(gadgetSpecimen{Title: "none", file: "propulsion/absent.yaml"}); err == nil {
		t.Fatal("a missing profile was read")
	}
}

// TestNativeGadgetCatalogueUsesOnlyReadableShippedProfiles
//
//	tests: readGadgetProfile
//	behaviour: every shipped specimen's profile opens through the native reader with checked bounds
//	added: 2026-12-11
func TestNativeGadgetCatalogueUsesOnlyReadableShippedProfiles(t *testing.T) {
	items, err := gadgetInventory.Specimens()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if _, _, err := readGadgetProfile(item); err != nil {
			t.Errorf("%s cannot open its authored profile: %v", item.ID, err)
		}
	}
	t.Logf("checked %d shipped propulsion profiles", len(items))
}

// TestAnExactReplyWithNoSketchStarterOnlySaysHowToOpenIt
//
//	tests: rashLoop.gadgetCatalogueCommand
//	behaviour: with no way to start a sketch, an exact specimen name says to open a new sketch
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueOpensAnExactReplyFromAnActiveScene
func TestAnExactReplyWithNoSketchStarterOnlySaysHowToOpenIt(t *testing.T) {
	// A shell that opened a scene it could not start passes the opening test
	// and fails here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "Mazda 13B")
	wants(t, rig.out.String(), "Open a new local sketch to load that authored specimen.")
	if rig.loop.folder != rig.folder {
		t.Fatal("the working scene changed")
	}
}

// TestNativeGadgetCatalogueOpensAnExactReplyFromAnActiveScene
//
//	tests: rashLoop.gadgetCatalogueCommand
//	behaviour: a family query only lists, and an exact name opens a new working scene
//	added: 2026-12-11
func TestNativeGadgetCatalogueOpensAnExactReplyFromAnActiveScene(t *testing.T) {
	rig, next := newRig(t), newRig(t)
	var requested []string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		requested = append(requested, words)
		return next.loop, nil
	}
	rig.loop.command(t.Context(), "list rotary engines")
	wants(t, rig.out.String(), "Mazda 13B", "Mazda 20B")
	if len(requested) != 0 {
		t.Fatal("the family query opened an unchosen specimen")
	}
	rig.loop.command(t.Context(), "Mazda 13B")
	if !slices.Equal(requested, []string{"Mazda 13B"}) || rig.loop.folder != next.folder {
		t.Fatalf("the exact reply did not open its own working scene: %v", requested)
	}
	wants(t, rig.out.String(), "Previous working set")
}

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

func TestNativeGadgetCatalogueClassifiesEveryShippedProfileOnce(t *testing.T) {
	items, err := gadgetInventory()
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

func TestNativeGadgetCatalogueUsesOnlyReadableShippedProfiles(t *testing.T) {
	items, err := gadgetInventory()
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

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	yaml "gopkg.in/yaml.v3"
)

// TestNativeGadgetCatalogueSelectsRotaryExhibitByCount
//
//	tests: gadgetCatalogSelection, rotaryExhibit
//	behaviour: two and three rotor asks, in digits or words, choose the 13B and the 20B exhibits
//	added: 2026-12-11
func TestNativeGadgetCatalogueSelectsRotaryExhibitByCount(t *testing.T) {
	for _, one := range []struct{ words, id string }{
		{"show me a three rotor rotary engine", "mazda-20b-power-unit"},
		{"Open a 3-rotor Wankel engine.", "mazda-20b-power-unit"},
		{"Could you show a Wankel engine with two rotors?", "mazda-13b-power-unit"},
		{"2-rotor rotary combustion engine", "mazda-13b-power-unit"},
	} {
		choice, err := gadgetCatalogSelection(one.words)
		if err != nil || !choice.claimed || choice.chosen.ID != one.id {
			t.Errorf("%q chose %+v, %v", one.words, choice, err)
		}
	}
}

// TestRotaryAsksToDesignBuildOrCountSeveralEnginesAreNotClaimed
//
//	tests: gadgetCatalogSelection, rotaryExhibit
//	behaviour: design, create, build, stage and plural rotary asks are left for the other routes
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueSelectsRotaryExhibitByCount
func TestRotaryAsksToDesignBuildOrCountSeveralEnginesAreNotClaimed(t *testing.T) {
	// A catalogue that opened an exhibit for any rotor count passes the
	// selecting test and fails here.
	for _, words := range []string{
		"design a new three-rotor rotary engine",
		"create a 3-rotor rotary engine",
		"make a two-rotor rotary engine",
		"build a rotary engine with 3 rotors",
		"show me a three-stage steam turbine",
		"show me three rotary engines",
	} {
		choice, err := gadgetCatalogSelection(words)
		if err != nil || choice.claimed {
			t.Errorf("%q was claimed by the catalog: %+v, %v", words, choice, err)
		}
	}
}

// TestTheTwoAndThreeRotorExhibitsAreDistinctShippedProfiles
//
//	tests: gadgetCatalogSelection
//	behaviour: the two and three rotor asks choose different profiles with different titles
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueRotaryCountMatchesShippedGeometry
func TestTheTwoAndThreeRotorExhibitsAreDistinctShippedProfiles(t *testing.T) {
	// A catalogue that titled both exhibits alike passes the geometry test
	// and fails here.
	two, errTwo := gadgetCatalogSelection("show me a 2-rotor rotary engine")
	three, errThree := gadgetCatalogSelection("show me a 3-rotor rotary engine")
	if errTwo != nil || errThree != nil || two.chosen.ID == three.chosen.ID || two.chosen.Title == three.chosen.Title ||
		two.chosen.file == three.chosen.file {
		t.Fatalf("got %+v and %+v", two.chosen, three.chosen)
	}
}

// TestNativeGadgetCatalogueRotaryCountMatchesShippedGeometry
//
//	tests: readGadgetProfile
//	behaviour: each rotor count's profile holds that many rotor solids and names its layout
//	added: 2026-12-11
func TestNativeGadgetCatalogueRotaryCountMatchesShippedGeometry(t *testing.T) {
	for _, count := range []int{2, 3} {
		choice, err := gadgetCatalogSelection(fmt.Sprintf("show me a %d-rotor rotary engine", count))
		if err != nil {
			t.Fatal(err)
		}
		files, _, err := readGadgetProfile(choice.chosen)
		if err != nil {
			t.Fatal(err)
		}
		var profile struct {
			Notes string                `yaml:"geometry-notes"`
			Parts []testRotarySolidPart `yaml:"parts"`
		}
		if err := yaml.Unmarshal(files[choice.chosen.file], &profile); err != nil {
			t.Fatal(err)
		}
		tag := fmt.Sprintf("%d-rotor layout", count)
		if actual := countTestRotarySolids(profile.Parts); actual != count || !strings.Contains(profile.Notes, tag) {
			t.Fatalf("%s contains %d rotor solids and notes %q, wanted %q", choice.chosen.ID, actual, profile.Notes, tag)
		}
	}
}

type testRotarySolidPart struct {
	Parts []testRotarySolidPart `yaml:"parts"`
	Solid struct {
		Kind string `yaml:"kind"`
	} `yaml:"solid"`
}

func countTestRotarySolids(parts []testRotarySolidPart) int {
	total := 0
	for _, part := range parts {
		if part.Solid.Kind == "rotary-rotor" {
			total++
		}
		total += countTestRotarySolids(part.Parts)
	}
	return total
}

// TestAnExactRotaryExhibitWithNoSketchStarterOnlySaysHowToOpenIt
//
//	tests: rashLoop.gadgetCatalogueCommand
//	behaviour: with no way to start a sketch, a three rotor ask says to open a new sketch and moves nothing
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCatalogueRotaryKeepsActiveSceneUntilCountMatches
func TestAnExactRotaryExhibitWithNoSketchStarterOnlySaysHowToOpenIt(t *testing.T) {
	// A shell that moved its working scene with nothing to start passes the
	// keeping test and fails here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "show me a three rotor rotary engine")
	wants(t, rig.out.String(), "Open a new local sketch to load that authored specimen.")
	if rig.loop.folder != rig.folder {
		t.Fatal("the working scene changed")
	}
}

// TestNativeGadgetCatalogueRotaryKeepsActiveSceneUntilCountMatches
//
//	tests: rashLoop.gadgetCatalogueCommand
//	behaviour: a four rotor ask keeps the scene and says so, and a three rotor ask opens its own scene
//	added: 2026-12-11
func TestNativeGadgetCatalogueRotaryKeepsActiveSceneUntilCountMatches(t *testing.T) {
	rig, next := newRig(t), newRig(t)
	var requested []string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		requested = append(requested, words)
		return next.loop, nil
	}
	rig.loop.command(t.Context(), "open a four-rotor rotary engine")
	wants(t, rig.out.String(), "No packaged rotary exhibit matches that rotor count", "list rotary engines")
	if len(requested) != 0 || rig.loop.folder != rig.folder {
		t.Fatalf("an unavailable rotor count opened a new scene: %v", requested)
	}
	const words = "show me a three rotor rotary engine"
	rig.loop.command(t.Context(), words)
	if !slices.Equal(requested, []string{words}) || rig.loop.folder != next.folder {
		t.Fatalf("the exact exhibit request failed to open its own scene: %v", requested)
	}
	wants(t, rig.out.String(), "Previous working set")
}

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const openWaterDayBrief = "Stage one surfaced orca beside one wooden sampan on the open sea in daylight, with clear separation and both subjects plainly visible from a side-quarter view."

// TestNativeEnvironmentCues
//
//	tests: nativeEnvironmentFor
//	behaviour: open water, dry studio, day and night are read from the words of a brief
//	added: 2026-12-09
func TestNativeEnvironmentCues(t *testing.T) {
	for _, example := range []struct {
		brief string
		want  nativeEnvironmentNeed
	}{
		{openWaterDayBrief, nativeEnvironmentNeed{OpenWater: true, Day: true}},
		{"Show a boat at sea after dark", nativeEnvironmentNeed{OpenWater: true, Night: true}},
		{"A dry studio rather than open water", nativeEnvironmentNeed{DryStudio: true}},
		{"Paint a night heron in daylight", nativeEnvironmentNeed{Day: true}},
		{"A sea lion on a dry rock without moonlight", nativeEnvironmentNeed{}},
		{"Place an indoor studio diorama without any open water", nativeEnvironmentNeed{DryStudio: true}},
	} {
		if got := nativeEnvironmentFor(example.brief); got != example.want {
			t.Errorf("%q: %+v, want %+v", example.brief, got, example.want)
		}
	}
}

// TestNativeEnvironmentFiltersAuthoredDaylightAndPublishesStagedNames
//
//	tests: nativeCard, shortlistNative, nativePromptEvidence, readNativeSelection
//	behaviour: only sets with matching authored facts are offered, and staged names cannot be reused
//	added: 2026-12-09
func TestNativeEnvironmentFiltersAuthoredDaylightAndPublishesStagedNames(t *testing.T) {
	root, err := os.OpenRoot("testdata")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	discover := func(path string) nativeEvidence {
		card, ok := nativeCard(root, "testdata", "fixture", path, nil)
		if !ok {
			t.Fatalf("discovery failed for %s", path)
		}
		return card
	}
	sea := discover("harbor-seal-sea.yaml")
	if got := *sea.Environment; got != (nativeEnvironmentFacts{OpenWater: true, Light: nativeLightDay}) {
		t.Fatalf("authored sea facts %+v", got)
	}
	studio := discover("clay-ball.yaml")
	if got := *studio.Environment; got != (nativeEnvironmentFacts{DryStudio: true, Light: nativeLightStudio}) {
		t.Fatalf("authored studio facts %+v", got)
	}
	// Stronger subject-name matches cannot outrank contradictory facts.
	studio.Name = "Surfaced Orca and Wooden Sampan in Daylight"
	night := sea
	night.ID, night.Name = "fixture/night-sea", "Orca and wooden sampan"
	night.Environment = &nativeEnvironmentFacts{OpenWater: true, Light: nativeLightNight}
	orca := nativeEvidence{ID: "constructor/orca", Kind: nativeConstructor, Name: "orca", Domain: "bioforms"}
	sampan := nativeEvidence{ID: "constructor/sampan", Kind: nativeConstructor, Name: "sampan", Domain: "boats"}
	cards := []nativeEvidence{sea, studio, night, orca, sampan}
	shortlist := shortlistNative(openWaterDayBrief, cards)
	var offeredSets []string
	for _, card := range shortlist.Evidence {
		if card.Kind == nativeSet {
			offeredSets = append(offeredSets, card.ID)
		}
	}
	if !shortlist.Load.High || !slices.Equal(offeredSets, []string{sea.ID}) {
		t.Fatalf("unexpected shortlist %+v", shortlist)
	}
	if picked := shortlistNative("A boat at sea after dark", cards); !slices.ContainsFunc(picked.Evidence,
		func(card nativeEvidence) bool { return card.ID == night.ID }) {
		t.Fatalf("explicit night had no compatible offer: %+v", picked)
	}
	wire := nativePromptEvidence([]nativeEvidence{sea}, false)[0]
	if !slices.Equal(wire.Instances, []nativeInstance{{Name: "seal", Kind: "harbor-seal"}}) ||
		!slices.Equal(wire.RecipeKeys, []string{"profile-harbor-swimming"}) {
		t.Fatalf("wrong staged names or recipes: %+v", wire)
	}
	raw, err := json.Marshal(wire)
	placed := nativePromptEvidence([]nativeEvidence{sea}, true)[0].Instances[0]
	if placed.Position == nil || *placed.Position != [3]float64{0, 0, -0.13} ||
		placed.Heading == nil || *placed.Heading != 0 {
		t.Fatalf("lost the authored water-relative position and zero heading: %+v", placed)
	}
	if err != nil || strings.Contains(string(raw), sea.Source) {
		t.Fatalf("unexpected model evidence: %s %v", raw, err)
	}
	for _, name := range []string{"seal", "profile-harbor-swimming", "visitor"} {
		selection, err := json.Marshal(map[string]any{
			"environment": sea.ID, "camera": "swell",
			"placements": []map[string]string{{"asset": orca.ID, "name": name}},
		})
		if err != nil {
			t.Fatal(err)
		}
		plan, _, err := readNativeSelection(string(selection), cards)
		if name == "visitor" {
			if err != nil || len(plan.Placements) != 1 || plan.Placements[0].Asset != orca.ID {
				t.Fatalf("new placement lost or substituted: %+v %v", plan, err)
			}
		} else if !errors.Is(err, errNativeWire) || !strings.Contains(err.Error(), name) {
			t.Fatalf("no named collision for %q: %v", name, err)
		}
	}
}

// TestNativeEnvironmentRechecksSourceBeforeComposition
//
//	tests: executeNativePlan, checkNativeEnvironment
//	behaviour: catalogue evidence that no longer matches the scene source is refused before composing
//	added: 2026-12-09
//	anti-test of: TestNativeEnvironmentFiltersAuthoredDaylightAndPublishesStagedNames
func TestNativeEnvironmentRechecksSourceBeforeComposition(t *testing.T) {
	// A broken implementation that trusts the catalogue card alone
	// passes the filter test and composes a stale scene here.
	raw, err := os.ReadFile("testdata/clay-ball.yaml")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "set.yaml")
	if err := os.WriteFile(source, raw, 0600); err != nil {
		t.Fatal(err)
	}
	plan := nativePlan{Environment: "coast", requirements: nativeEnvironmentNeed{OpenWater: true, Day: true}}
	evidence := []nativeEvidence{{
		ID: plan.Environment, Kind: nativeSet, Source: source,
		Environment: &nativeEnvironmentFacts{OpenWater: true, Light: nativeLightDay},
	}}
	if _, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir()); err == nil ||
		!strings.Contains(err.Error(), "no longer provides open water and daylight") {
		t.Fatalf("stale catalogue evidence was accepted: %v", err)
	}
}

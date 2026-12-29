package main

import (
	"os"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

// placedFrom reads the text as a set and as a document, and lists its
// placed gadgets.
func placedFrom(t *testing.T, text string) []placedGadget {
	t.Helper()
	scene, err := set.Read("placed.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	document, err := setdoc.NewDocument("placed.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return gadgetPlacements(document, &scene)
}

// planetaryText is the planetary gearbox set as text.
func planetaryText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(planetaryFixture)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestAGadgetWithNoViewNamedIsPlacedAsAssembledAndAStandSharesItsRecipe
//
//	tests: gadgetPlacements
//	behaviour: a recipe with no component is assembled, and a stand of the same recipe makes it shared
//	added: 2026-12-11
func TestAGadgetWithNoViewNamedIsPlacedAsAssembledAndAStandSharesItsRecipe(t *testing.T) {
	text := strings.Replace(planetaryText(t), "name: planetary-stage-study, component: cutaway", "name: planetary-stage-study", 1)
	text = strings.Replace(text, "  set:\n", "  set:\n    stands:\n      grove: {recipe: reduction, count: 1, seed: 2}\n", 1)
	placed := placedFrom(t, text)
	if len(placed) != 2 || placed[0].name != "reduction" || placed[0].current != "assembled" || !placed[0].shared {
		t.Fatalf("placements %+v", placed)
	}
}

// TestAThingWithNoFileInTheDocumentOrNoGadgetRecipeIsNotPlaced
//
//	tests: gadgetPlacements
//	behaviour: a thing whose recipe is not a gadget, or whose document names no file, is left out
//	added: 2026-12-11
//	anti-test of: TestAGadgetWithNoViewNamedIsPlacedAsAssembledAndAStandSharesItsRecipe
func TestAThingWithNoFileInTheDocumentOrNoGadgetRecipeIsNotPlaced(t *testing.T) {
	// A lister that placed every thing passes the positive test and fails
	// here.
	text := planetaryText(t)
	scene, err := set.Read("placed.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	unnamed := strings.ReplaceAll(text, "name: planetary-stage-study, ", "")
	document, err := setdoc.NewDocument("placed.yaml", []byte(unnamed))
	if err != nil {
		t.Fatal(err)
	}
	if placed := gadgetPlacements(document, &scene); len(placed) != 0 {
		t.Errorf("a document that names no file placed %+v", placed)
	}
	const fern = "plant: {family: fern, species: fern}"
	plants := strings.ReplaceAll(text, "gadget-assembly: {name: planetary-stage-study, component: cutaway}", fern)
	plants = strings.ReplaceAll(plants, "gadget-assembly: {name: planetary-stage-study, component: exploded}", fern)
	if placed := placedFrom(t, plants); len(placed) != 0 {
		t.Errorf("a fern was placed as a gadget: %+v", placed)
	}
}

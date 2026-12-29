package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/set"
)

// speciesListed swaps the species the hints look through for these
// names and puts the real list back when the test ends.
func speciesListed(t *testing.T, names ...string) {
	t.Helper()
	real := authorSpecies
	authorSpecies = func() []string { return names }
	t.Cleanup(func() { authorSpecies = real })
}

// TestLocalAuthorUsesTheEmbeddedSpeciesRecipes
//
//	tests: authorRecipeHints, readConstructorHint
//	behaviour: a brief naming an orca and a valley oak gets each one's recipe and its option placement
//	added: 2026-12-09
func TestLocalAuthorUsesTheEmbeddedSpeciesRecipes(t *testing.T) {
	help := authorRecipeHints("Show an orca in a spy-hop pose beside a valley oak in autumn.")
	wants(t, help, `"species":"orca"`, `"species":"valley-oak"`, `"family":"whale"`, `"family":"seasonal"`, `"recipe":"orca"`, `"recipe":"valley-oak"`,
		"pose option goes inside", "season option goes beside")
	if strings.Contains(help, "complexity: quick") || strings.Contains(help, "giant-sequoia") || authorRecipeHints("a stainless-steel bowl") != "" {
		t.Fatal(help)
	}
}

// TestASpeciesThatHasNoRecipeIsLeftOutOfTheHints
//
//	tests: authorRecipeHints
//	behaviour: a listed species whose constructor gives no recipe adds no hint, and no heading either
//	added: 2026-12-11
//	anti-test of: TestLocalAuthorUsesTheEmbeddedSpeciesRecipes
func TestASpeciesThatHasNoRecipeIsLeftOutOfTheHints(t *testing.T) {
	// A hint writer that adds a line for every species the brief names,
	// recipe or not, passes the positive and fails here.
	speciesListed(t, "imaginary beast")
	if got := authorRecipeHints("show an imaginary beast"); got != "" {
		t.Errorf("got %q", got)
	}
}

// budgetOfHints is the most characters the species hints may take, as
// the hint writer holds it, and the heading and the line that may follow.
const budgetOfHints = 2800 + 200

// TestABriefNamingEverySpeciesStopsAtTheBudget
//
//	tests: authorRecipeHints
//	behaviour: a brief that names every species gets some of their hints, cut at the character budget
//	added: 2026-12-11
func TestABriefNamingEverySpeciesStopsAtTheBudget(t *testing.T) {
	names := speciesOwned()
	help := authorRecipeHints(strings.Join(names, " "))
	got := strings.Count(help, "\nFor ")
	if got < 1 || got >= len(names) || len(help) > budgetOfHints {
		t.Errorf("%d hints of %d species, %d characters", got, len(names),
			len(help))
	}
}

// speciesOwned is the names of the species the registry holds, sorted.
func speciesOwned() []string {
	return authorSpecies()
}

// TestABriefNamingTwoSpeciesKeepsBothHints
//
//	tests: authorRecipeHints
//	behaviour: a brief naming two species is under the budget and keeps the hint of each
//	added: 2026-12-11
//	anti-test of: TestABriefNamingEverySpeciesStopsAtTheBudget
func TestABriefNamingTwoSpeciesKeepsBothHints(t *testing.T) {
	// A writer that always cuts after the first hint passes the positive
	// and fails here.
	help := authorRecipeHints("an orca beside a valley oak")
	if strings.Count(help, "\nFor ") != 2 {
		t.Errorf("got %q", help)
	}
}

// TestNativeEvidenceSeparatesGeometryFromThePreviewFilm
//
//	tests: constructorPlacementHint
//	behaviour: a constructor's evidence has its placement and rungs and no quick geometry or film
//	added: 2026-12-09
func TestNativeEvidenceSeparatesGeometryFromThePreviewFilm(t *testing.T) {
	rows := nativePromptEvidence([]nativeEvidence{{ID: "constructor/spruce", Name: "spruce", Kind: nativeConstructor}}, true)
	if len(rows) != 1 || len(rows[0].Detail) == 0 || rows[0].Detail[len(rows[0].Detail)-1] != "demo" {
		t.Fatalf("missing detailed foliage option: %+v", rows)
	}
	if !strings.Contains(rows[0].Example, "things:") || strings.Contains(rows[0].Example, "quick") || strings.Contains(rows[0].Example, "film:") {
		t.Fatal(rows[0].Example)
	}
}

// TestAConstructorWhoseStanzaDoesNotReadGivesNoPlacementHint
//
//	tests: constructorPlacementHint, readConstructorHint
//	behaviour: a constructor whose stanza is not YAML gives no example and no rungs
//	added: 2026-12-11
//	anti-test of: TestNativeEvidenceSeparatesGeometryFromThePreviewFilm
func TestAConstructorWhoseStanzaDoesNotReadGivesNoPlacementHint(t *testing.T) {
	// A writer that sends on whatever the constructor gives passes the
	// positive and fails here.
	for _, kind := range []string{"[unclosed", " a"} {
		example, rungs := constructorPlacementHint(set.Constructor{Kind: kind})
		if example != "" || rungs != nil {
			t.Errorf("%q: got %q, %v", kind, example, rungs)
		}
	}
}

// TestAManufacturedKindWithNoRecipeBlockGivesItsRungs
//
//	tests: constructorPlacementHint
//	behaviour: a manufactured kind that has no recipe block gets a placement and the rungs of its kind
//	added: 2026-12-11
func TestAManufacturedKindWithNoRecipeBlockGivesItsRungs(t *testing.T) {
	for _, name := range manufacture.KindNames() {
		constructor := set.ConstructorOf(name)
		if len(constructor.Params) != 0 {
			continue
		}
		example, rungs := constructorPlacementHint(constructor)
		if !strings.Contains(example, "things:") || len(rungs) == 0 {
			t.Errorf("%s: got %q, %v", name, example, rungs)
		}
		return
	}
	t.Fatal("no manufactured kind without a recipe block was found")
}

// TestAKindTheManufactoryDoesNotKnowGivesAPlacementAndNoRungs
//
//	tests: constructorPlacementHint
//	behaviour: a kind that is neither a species nor manufactured gets a placement and no rungs
//	added: 2026-12-11
//	anti-test of: TestAManufacturedKindWithNoRecipeBlockGivesItsRungs
func TestAKindTheManufactoryDoesNotKnowGivesAPlacementAndNoRungs(t *testing.T) {
	// A writer that invents rungs for every kind passes the positive and
	// fails here.
	example, rungs := constructorPlacementHint(set.ConstructorOf("no-such-kind"))
	if !strings.Contains(example, "no-such-kind") || len(rungs) != 0 {
		t.Errorf("got %q, %v", example, rungs)
	}
}

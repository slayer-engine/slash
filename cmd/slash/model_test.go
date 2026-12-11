package main

import (
	"reflect"
	"strings"
	"testing"
)

// manufactory is a small manufactory: two packages with profile books,
// one that names a kind and says nothing of it, and a testdata folder
// that must never answer.
func manufactory(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "manufactory/manufacture/PACKAGE.md",
		"# manufacture\n\nrg search terms: manufactory, kind\n")
	put(t, root, "manufactory/manufacture/animals/whales/PACKAGE.md",
		"# manufacture/animals/whales\n\nrg search terms: whale, "+
			"orca, cetacean\n")
	put(t, root, "manufactory/manufacture/animals/whales/profiles.yaml",
		"profiles:\n  - kind: orca\n    form: orca\n")
	put(t, root, "manufactory/manufacture/animals/seals/PACKAGE.md",
		"# manufacture/animals/seals\n\nrg search terms: seal, walrus\n")
	put(t, root, "manufactory/manufacture/animals/seals/profiles.yaml",
		"profiles:\n  - kind: harbor-seal\n  - kind: walrus\n")
	put(t, root, "manufactory/manufacture/animals/pups/PACKAGE.md",
		"# manufacture/animals/pups\n\nrg search terms: pinniped\n")
	put(t, root, "manufactory/manufacture/animals/pups/pup-profiles.yaml",
		"profiles:\n  - kind: walrus-pup\n")
	put(t, root, "manufactory/manufacture/testdata/PACKAGE.md",
		"# testdata\n\nrg search terms: cetacean\n")
	return root
}

// TestModelsByTerms: a term in a package's search terms gives that
// package and every kind its book holds.
func TestModelsByTerms(t *testing.T) {
	got, err := models(manufactory(t), "Cetacean", nil)
	want := []section{{"animals/whales", []string{"orca"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsByKind: a package that matches by one of its kinds alone
// gives only the kinds that match; one that matches by its terms gives
// all of them.
func TestModelsByKind(t *testing.T) {
	got, err := models(manufactory(t), "walrus", nil)
	want := []section{{"animals/pups", []string{"walrus-pup"}},
		{"animals/seals", []string{"harbor-seal", "walrus"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsKindNames: kind names the code gives that no book holds are
// the manufactory's own, and only those that hold the term.
func TestModelsKindNames(t *testing.T) {
	names := []string{"boat-ferry", "boat-sampan", "tower"}
	got, err := models(manufactory(t), "boat", names)
	want := []section{{manufactureLabel, []string{"boat-ferry",
		"boat-sampan"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsNothing says what it says when nothing matches. testdata
// holds "cetacean" and is not asked.
func TestModelsNothing(t *testing.T) {
	got, err := models(manufactory(t), "zeppelin", nil)
	none := `nothing in the manufactory says "zeppelin"`
	if err != nil || render(got, none) != none+"\n" {
		t.Fatalf("models = %v, %v; want nothing", got, err)
	}
	answers, err := models(manufactory(t), "cetacean", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range answers {
		if strings.Contains(each.label, testdataFolder) {
			t.Errorf("testdata answered: %v", each)
		}
	}
}

// TestModelsBadBook refuses a broken profile book without publishing
// matches from the earlier part of the search.
func TestModelsBadBook(t *testing.T) {
	root := manufactory(t)
	put(t, root, "manufactory/manufacture/animals/whales/profiles.yaml",
		"profiles: [unclosed\n")
	got, err := models(root, "walrus", nil)
	if err == nil || got != nil {
		t.Fatalf("models with a broken profile book = %v, %v", got, err)
	}
}

// TestRender prints a section as the brief shows it.
func TestRender(t *testing.T) {
	got := render([]section{{"animals/whales", []string{"orca"}},
		{"lonely", nil}}, "none")
	want := "animals/whales: has\n- orca\n" +
		"lonely: matches, and names no kinds\n"
	if got != want {
		t.Fatalf("render = %q; want %q", got, want)
	}
}

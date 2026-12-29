package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// manufactory is a small manufactory: two packages with profile books,
// one that names a kind and says nothing of it, and a testdata folder
// that must never answer.
func manufactory(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "manufacture/PACKAGE.md",
		"# manufacture\n\nrg search terms: manufactory, kind\n")
	put(t, root, "manufacture/animals/whales/PACKAGE.md",
		"# manufacture/animals/whales\n\nrg search terms: whale, "+
			"orca, cetacean\n")
	put(t, root, "manufacture/animals/whales/profiles.yaml",
		"profiles:\n  - kind: orca\n    form: orca\n")
	put(t, root, "manufacture/animals/seals/PACKAGE.md",
		"# manufacture/animals/seals\n\nrg search terms: seal, walrus\n")
	put(t, root, "manufacture/animals/seals/profiles.yaml",
		"profiles:\n  - kind: harbor-seal\n  - kind: walrus\n")
	put(t, root, "manufacture/animals/pups/PACKAGE.md",
		"# manufacture/animals/pups\n\nrg search terms: pinniped\n")
	put(t, root, "manufacture/animals/pups/pup-profiles.yaml",
		"profiles:\n  - kind: walrus-pup\n")
	put(t, root, "manufacture/testdata/PACKAGE.md",
		"# testdata\n\nrg search terms: cetacean\n")
	return root
}

// TestModelsByTerms
//
//	tests: models, finder.ask
//	behaviour: a term in a package's search terms gives that package and its kinds
//	added: 2026-12-09
func TestModelsByTerms(t *testing.T) {
	got, err := models(manufactory(t), "Cetacean", nil)
	want := []section{{"animals/whales", []string{"orca"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsByKind
//
//	tests: models, finder.ask
//	behaviour: a package matching by a kind alone gives only the kinds that match
//	added: 2026-12-09
func TestModelsByKind(t *testing.T) {
	got, err := models(manufactory(t), "walrus", nil)
	want := []section{{"animals/pups", []string{"walrus-pup"}},
		{"animals/seals", []string{"harbor-seal", "walrus"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsKindNames
//
//	tests: models, matching
//	behaviour: kind names no book holds are the manufactory's own, when they hold the term
//	added: 2026-12-09
func TestModelsKindNames(t *testing.T) {
	names := []string{"boat-ferry", "boat-sampan", "tower"}
	got, err := models(manufactory(t), "boat", names)
	want := []section{{manufactureLabel, []string{"boat-ferry",
		"boat-sampan"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, %v; want %v", got, err, want)
	}
}

// TestModelsNothing
//
//	tests: models, render
//	behaviour: a term nothing holds gives no answer, and testdata is never asked
//	added: 2026-12-09
//	anti-test of: TestModelsByTerms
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

// TestModelsBadBook
//
//	tests: models, profileKinds
//	behaviour: the walrus query that finds matches is refused with none once a book is broken
//	added: 2026-12-09
//	anti-test of: TestModelsByKind
func TestModelsBadBook(t *testing.T) {
	// A models that skipped a book it could not read passes the positive
	// and returns matches here.
	root := manufactory(t)
	if found, err := models(root, "walrus", nil); err != nil || found == nil {
		t.Fatalf("the unbroken query gave %v, %v", found, err)
	}
	put(t, root, "manufacture/animals/whales/profiles.yaml",
		"profiles: [unclosed\n")
	got, err := models(root, "walrus", nil)
	if err == nil || got != nil {
		t.Fatalf("models with a broken profile book = %v, %v", got, err)
	}
	if _, err := models(filepath.Join(root, "nothing"), "walrus", nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("models of a missing manufactory gave %v", err)
	}
	if _, err := profileKinds(filepath.Join(root, "[")); !errors.Is(err, filepath.ErrBadPattern) {
		t.Errorf("profileKinds of a bad pattern gave %v", err)
	}
	put(t, root, "manufacture/shut/x-profiles.yaml/keep", "x\n")
	if _, err := profileKinds(filepath.Join(root, "manufacture", "shut")); err == nil {
		t.Error("profileKinds read a folder as a book")
	}
}

// TestRender
//
//	tests: render
//	behaviour: a section prints as its label and items, or as matching with no kinds
//	added: 2026-12-09
func TestRender(t *testing.T) {
	got := render([]section{{"animals/whales", []string{"orca"}},
		{"lonely", nil}}, "none")
	want := "animals/whales: has\n- orca\n" +
		"lonely: matches, and names no kinds\n"
	if got != want {
		t.Fatalf("render = %q; want %q", got, want)
	}
}

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/slayer-engine/slayer/scene/named"
	"github.com/slayer-engine/slayer/scene/smoke"
	"go.uber.org/mock/gomock"
)

// TestReadPackageReadsInsideTheCheckout
//
//	tests: readPackage
//	behaviour: the package file of a folder inside the checkout is read
//	added: 2026-12-11
func TestReadPackageReadsInsideTheCheckout(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a/PACKAGE.md", "# a\n")
	raw, err := readPackage(root, filepath.Join(root, "a"))
	if err != nil || string(raw) != "# a\n" {
		t.Errorf("readPackage gave %q, %v", raw, err)
	}
}

// TestReadPackageRefusesOutsideTheCheckout
//
//	tests: readPackage
//	behaviour: the package file of a folder outside the checkout is not read
//	added: 2026-12-11
//	anti-test of: TestReadPackageReadsInsideTheCheckout
func TestReadPackageRefusesOutsideTheCheckout(t *testing.T) {
	outside := t.TempDir()
	put(t, outside, "PACKAGE.md", "# outside\n")
	if _, err := readPackage(t.TempDir(), outside); !errors.Is(err, os.ErrPermission) {
		t.Errorf("readPackage gave %v", err)
	}
}

// TestModelsKindNamesThatNoTermHolds
//
//	tests: models, matching
//	behaviour: kind names that do not hold the term make no answer of the manufactory's own
//	added: 2026-12-11
//	anti-test of: TestModelsKindNames
func TestModelsKindNamesThatNoTermHolds(t *testing.T) {
	names := []string{"boat-ferry", "tower"}
	got, err := models(manufactory(t), "cutter", names)
	if err != nil || len(got) != 0 {
		t.Errorf("models = %v, %v; want nothing", got, err)
	}
}

// TestRenderSaysTheLineWhenThereAreNoSections
//
//	tests: render
//	behaviour: no sections at all print the line given and nothing else
//	added: 2026-12-11
//	anti-test of: TestRender
func TestRenderSaysTheLineWhenThereAreNoSections(t *testing.T) {
	if got := render(nil, "none here"); got != "none here\n" {
		t.Errorf("render = %q", got)
	}
}

// TestSetFilesRefusesAMissingFolderAndAnUnreadableFile
//
//	tests: setFiles
//	behaviour: a checkout with no sets folder, and a set file that will not open, are errors; not as root
//	added: 2026-12-11
//	anti-test of: TestSetFilesByNameAndComment
func TestSetFilesRefusesAMissingFolderAndAnUnreadableFile(t *testing.T) {
	if _, err := setFiles(t.TempDir(), "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("setFiles of no folder gave %v", err)
	}
	root := t.TempDir()
	put(t, root, "sets/shut.yaml", "# shut\n")
	if err := os.Chmod(filepath.Join(root, "sets", "shut.yaml"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := setFiles(root, "shut"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("setFiles of an unreadable file gave %v", err)
	}
}

// TestTopCommentIsEmptyWithoutAComment
//
//	tests: topComment
//	behaviour: a file that starts with code has no top comment, and a missing file is an error
//	added: 2026-12-11
//	anti-test of: TestTopCommentStops
func TestTopCommentIsEmptyWithoutAComment(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.yaml", "key: 1\n# later\n")
	if got, err := topComment(root + "/a.yaml"); err != nil || got != "" {
		t.Errorf("topComment = %q, %v", got, err)
	}
	if _, err := topComment(root + "/missing.yaml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("topComment of a missing file gave %v", err)
	}
}

// TestSmokeLinesNeedsTheWholeNumber
//
//	tests: smokeLines
//	behaviour: part of a number does not find a smoke, and no smokes give no lines
//	added: 2026-12-11
//	anti-test of: TestSmokeLines
func TestSmokeLinesNeedsTheWholeNumber(t *testing.T) {
	smokes := []smoke.Smoke{{Number: 12, Name: "moon lake"}}
	if got := smokeLines("1", smokes); got != nil {
		t.Errorf("smokeLines(1) = %v", got)
	}
	if got := smokeLines("moon", nil); got != nil {
		t.Errorf("smokeLines of no smokes = %v", got)
	}
}

// TestNamedMatchesIsEmptyForAnotherName
//
//	tests: namedMatches
//	behaviour: a term no scene's name holds finds nothing
//	added: 2026-12-11
//	anti-test of: TestNamedMatches
func TestNamedMatchesIsEmptyForAnotherName(t *testing.T) {
	control := gomock.NewController(t)
	first, second := NewMockListed(control), NewMockListed(control)
	first.EXPECT().Name().Return("zappy")
	second.EXPECT().Name().Return("dunes")
	if got := namedMatches("boat", []named.Listed{first, second}); got != nil {
		t.Errorf("namedMatches = %v", got)
	}
}

// TestScenesKeepsEveryPlaceThatHoldsTheTerm
//
//	tests: scenes
//	behaviour: scenes gives the named, set and smoke places in order, and an error with none
//	added: 2026-12-11
//	anti-test of: TestScenesLeavesOutEmptyPlaces
func TestScenesKeepsEveryPlaceThatHoldsTheTerm(t *testing.T) {
	listed := NewMockListed(gomock.NewController(t))
	listed.EXPECT().Name().Return("zappy")
	smokes := []smoke.Smoke{{Number: 3, Name: "cola"}}
	got, err := scenes(setsFolderOf(t), "a", []named.Listed{listed}, smokes)
	want := []section{{namedLabel, []string{"zappy"}},
		{setsLabel, []string{"dawn.yaml", "plain.yaml", "sub/lake.yml"}},
		{smokeLabel, []string{"3 cola"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("scenes = %v, %v; want %v", got, err, want)
	}
	if _, err := scenes(t.TempDir(), "a", nil, nil); err == nil {
		t.Error("scenes of a checkout with no sets folder gave no error")
	}
}

// TestObservedTreeRefusesAConstructorItDoesNotHave
//
//	tests: newTaxaView, shell.viewRun
//	behaviour: a name no real taxon holds is refused in the real view
//	added: 2026-12-11
//	anti-test of: TestObservedTreeConstructorsInTaxa
func TestObservedTreeRefusesAConstructorItDoesNotHave(t *testing.T) {
	root := realRoot(t)
	out := inView(t, root, newTaxaView(root, realLookup(root)),
		"taxa\ncd seasonal\n./nonesuch --help 2>&1\n")
	wants(t, out, "./nonesuch: no such item in taxa")
}

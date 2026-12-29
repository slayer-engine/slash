package main

import (
	"reflect"
	"testing"

	"github.com/slayer-engine/slayer/scene/named"
	"github.com/slayer-engine/slayer/scene/smoke"
	"go.uber.org/mock/gomock"
)

// setsFolderOf is a root with a few set files, a text file and a
// testdata folder.
func setsFolderOf(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "sets/dawn.yaml", "# a boat at dawn\nkey: 1\n")
	put(t, root, "sets/plain.yaml", "key: 1\n")
	put(t, root, "sets/sub/lake.yml", "\n# lake, then more\n# lines\nx: 1\n")
	put(t, root, "sets/notes.txt", "# a boat in a text file\n")
	put(t, root, "sets/testdata/boat.yaml", "# a boat\n")
	return root
}

// TestSetFilesByNameAndComment
//
//	tests: setFiles
//	behaviour: a set file is found by name and top comment; not-YAML and testdata are left out
//	added: 2026-12-09
func TestSetFilesByNameAndComment(t *testing.T) {
	root := setsFolderOf(t)
	for term, want := range map[string][]string{
		"boat":  {"dawn.yaml"},
		"lake":  {"sub/lake.yml"},
		"lines": {"sub/lake.yml"},
		"plain": {"plain.yaml"},
		"nope":  nil,
	} {
		got, err := setFiles(root, term)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("setFiles(%q) = %v, %v; want %v", term, got, err,
				want)
		}
	}
}

// TestTopCommentStops
//
//	tests: topComment
//	behaviour: the top comment ends at the first line that is not one
//	added: 2026-12-09
func TestTopCommentStops(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.yaml", "# one\n# two\nkey: 1\n# three\n")
	got, err := topComment(root + "/a.yaml")
	if err != nil || got != "one two" {
		t.Fatalf("topComment = %q, %v; want %q", got, err, "one two")
	}
}

// TestSmokeLines
//
//	tests: smokeLines
//	behaviour: a smoke is found by name, by its whole number or by group
//	added: 2026-12-09
func TestSmokeLines(t *testing.T) {
	smokes := []smoke.Smoke{{Number: 12, Name: "moon lake"},
		{Number: 3, Name: "cola"}}
	for term, want := range map[string][]string{
		"moon": {"12 moon lake"},
		"12":   {"12 moon lake"},
		"COLA": {"3 cola"},
		"zzz":  nil,
	} {
		if got := smokeLines(term, smokes); !reflect.DeepEqual(got, want) {
			t.Errorf("smokeLines(%q) = %v; want %v", term, got, want)
		}
	}
}

// TestNamedMatches
//
//	tests: namedMatches
//	behaviour: a named scene is found by its name and not by what it says it is
//	added: 2026-12-09
func TestNamedMatches(t *testing.T) {
	control := gomock.NewController(t)
	match, other := NewMockListed(control), NewMockListed(control)
	match.EXPECT().Name().Return("zappy")
	other.EXPECT().Name().Return("dunes")
	listed := []named.Listed{match, other}
	got := namedMatches("zappy", listed)
	if !reflect.DeepEqual(got, []string{"zappy"}) {
		t.Fatalf("namedMatches = %v", got)
	}
}

// TestScenesLeavesOutEmptyPlaces
//
//	tests: scenes
//	behaviour: scenes gives only the places that hold the term, grouped by source
//	added: 2026-12-09
func TestScenesLeavesOutEmptyPlaces(t *testing.T) {
	other := NewMockListed(gomock.NewController(t))
	other.EXPECT().Name().Return("zappy")
	got, err := scenes(setsFolderOf(t), "dawn", []named.Listed{other}, nil)
	want := []section{{setsLabel, []string{"dawn.yaml"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("scenes = %v, %v; want %v", got, err, want)
	}
}

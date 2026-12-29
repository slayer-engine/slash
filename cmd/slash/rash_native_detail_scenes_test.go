package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// detailPlace is a placement the detail scenes give their extra things.
const detailPlace = "position: {east: {value: 5, unit: m}, north: {value: 6, unit: m}, up: {value: 0, unit: m}}"

// detailScenery is the detail fixture with a stand of spruce, a whale and a
// point of light added, none of which the plain fixture has.
func detailScenery() []string {
	return []string{
		"  recipes:\n", "  recipes:\n    orca-profile: {animal: {family: whale, species: orca, pose: swim}}\n",
		"  set:\n    things:\n", "  set:\n    stands:\n      grove: {recipe: spruce-profile, count: 3, seed: 2}\n    things:\n",
		"      marker: {", "      whale: {recipe: orca-profile, seed: 9, " + detailPlace + "}\n" +
			"      anchor: {kind: point, seed: 8, " + detailPlace + "}\n      marker: {",
	}
}

// detailScene reads the detail fixture with each old and new text pair
// replaced, in the folder that holds its profile book.
func detailScene(t *testing.T, pairs ...string) (set.Set, []nativeDetailSubject) {
	t.Helper()
	source, _, _ := nativeDetailFixture(t)
	raw := detailFixture
	for index := 0; index < len(pairs); index += 2 {
		if !strings.Contains(raw, pairs[index]) {
			t.Fatalf("the fixture lacks %q", pairs[index])
		}
		raw = strings.Replace(raw, pairs[index], pairs[index+1], 1)
	}
	if err := os.WriteFile(source, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	scene, err := set.DefaultReader().Read(source, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return scene, detailSubjects(scene)
}

// detailNames is the names of the subjects, in order.
func detailNames(subjects []nativeDetailSubject) []string {
	var names []string
	for _, subject := range subjects {
		names = append(names, subject.name)
	}
	return names
}

// TestNativeDetailSubjectsIncludeStandsAndAnimals
//
//	tests: detailSubjects
//	behaviour: a stand, a whale and the placed spruce are subjects, and the whale is labelled an animal
//	added: 2026-12-11
func TestNativeDetailSubjectsIncludeStandsAndAnimals(t *testing.T) {
	_, subjects := detailScene(t, detailScenery()...)
	names := detailNames(subjects)
	for _, want := range []string{"cabin-spruce", "grove", "whale", "marker"} {
		if !slices.Contains(names, want) {
			t.Errorf("subjects %v lack %q", names, want)
		}
	}
	for _, subject := range subjects {
		switch subject.name {
		case "grove":
			if subject.branch != "stands" || subject.position != nil {
				t.Errorf("the stand was %+v", subject)
			}
		case "whale":
			if !slices.Contains(subject.labels, "animal") {
				t.Errorf("the whale was labelled %v", subject.labels)
			}
		}
	}
}

// TestNativeDetailSubjectsSkipKindsWithoutALadder
//
//	tests: detailSubjects
//	behaviour: a point of light has no detail ladder and is not a subject
//	added: 2026-12-11
//	anti-test of: TestNativeDetailSubjectsIncludeStandsAndAnimals
func TestNativeDetailSubjectsSkipKindsWithoutALadder(t *testing.T) {
	// A broken implementation that makes every thing a subject, with no
	// rungs, passes the positive test and fails here.
	_, subjects := detailScene(t, detailScenery()...)
	if names := detailNames(subjects); slices.Contains(names, "anchor") {
		t.Errorf("a point of light was a subject: %v", names)
	}
}

// TestNativeDetailSelectsANameWrittenWithSpaces
//
//	tests: selectDetailSubjects, detailExactNames
//	behaviour: a name spoken with spaces and a capital selects the one subject whose name it matches
//	added: 2026-12-11
func TestNativeDetailSelectsANameWrittenWithSpaces(t *testing.T) {
	scene, subjects := detailScene(t)
	picked, err := selectDetailSubjects(scene, subjects, "the Spruce East")
	if err != nil || !slices.Equal(detailNames(picked), []string{"spruce-east"}) {
		t.Fatalf("picked %v: %v", detailNames(picked), err)
	}
}

// TestNativeDetailExactNamesLeaveGroupsAlone
//
//	tests: detailExactNames
//	behaviour: only a whole normalized name matches, and a word within several names matches none
//	added: 2026-12-11
//	anti-test of: TestNativeDetailSelectsANameWrittenWithSpaces
func TestNativeDetailExactNamesLeaveGroupsAlone(t *testing.T) {
	// A broken implementation that matches any name containing the
	// words passes the positive test and fails here.
	_, subjects := detailScene(t)
	if got := detailNames(detailExactNames(subjects, "spruce east")); !slices.Equal(got, []string{"spruce-east"}) {
		t.Errorf("a whole name matched %v", got)
	}
	if got := detailExactNames(subjects, "spruce"); len(got) != 0 {
		t.Errorf("a word within names matched %v", detailNames(got))
	}
}

// detailOffThing is the dock camera standing off one spruce and aimed at another.
var detailOffThing = []string{
	"    dock:\n      location: {at: [0, -8, 3]}\n      orientation: {look_at: [0, 2, 2]}",
	"    dock:\n      location: {loc_relative: {object: cabin-spruce, standoff_x: 0, standoff_y: -8, standoff_z: 3}}\n" +
		"      orientation: {point_to: spruce-east, alpha: 0}",
}

// TestNativeDetailSpatialRequestsReadCamerasPlacedByThings
//
//	tests: spatialDetailSubjects, selectDetailSubjects
//	behaviour: a camera that stands off one subject and aims at another still ranks the subjects
//	added: 2026-12-11
func TestNativeDetailSpatialRequestsReadCamerasPlacedByThings(t *testing.T) {
	scene, subjects := detailScene(t, detailOffThing...)
	picked, err := selectDetailSubjects(scene, subjects, "nearest spruce")
	if err != nil || !slices.Equal(detailNames(picked), []string{"cabin-spruce"}) {
		t.Fatalf("picked %v: %v", detailNames(picked), err)
	}
}

// TestNativeDetailSpatialRequestsRefuseWhatTheCameraCannotResolve
//
//	tests: spatialDetailSubjects
//	behaviour: no camera, a camera aimed at a missing subject and a subject with no place each refuse
//	added: 2026-12-11
//	anti-test of: TestNativeDetailSpatialRequestsReadCamerasPlacedByThings
func TestNativeDetailSpatialRequestsRefuseWhatTheCameraCannotResolve(t *testing.T) {
	// A broken implementation that guesses a place for every subject
	// passes the positive test and fails here.
	// The first schema version does not insist on cameras.
	const cameraless = "scene:\n  name: cameraless\n  set:\n    things:\n      stone: {kind: pebble, seed: 1, east: 1, north: 1}\n"
	none, err := set.DefaultReader().Read("cameraless.yaml", []byte(cameraless))
	if err != nil {
		t.Fatal(err)
	}
	noneRows := detailSubjects(none)
	if _, err := spatialDetailSubjects(none, noneRows, "pebble", "nearest"); err == nil ||
		!strings.Contains(err.Error(), "choose exact subject names") {
		t.Errorf("a scene with no camera ranked subjects: %v", err)
	}
	scene, subjects := detailScene(t, detailOffThing...)
	without := slices.DeleteFunc(slices.Clone(subjects), func(subject nativeDetailSubject) bool {
		return subject.name == "spruce-east"
	})
	if _, err := spatialDetailSubjects(scene, without, "spruce", "nearest"); err == nil ||
		!strings.Contains(err.Error(), "static view") {
		t.Errorf("a camera aimed at a missing subject ranked subjects: %v", err)
	}
	unplaced, unplacedRows := detailScene(t,
		"      marker: {kind: pebble, seed: 44, position: {east: {value: 3, unit: m}, north: {value: 4, unit: m}, up: {value: 0, unit: m}}}",
		"      marker: {kind: pebble, seed: 44, east: 3, north: 4}")
	if _, err := spatialDetailSubjects(unplaced, unplacedRows, "pebble", "nearest"); err == nil ||
		!strings.Contains(err.Error(), "unresolved") {
		t.Errorf("a subject with no place was ranked: %v", err)
	}
}

// TestNativeDetailEditWritesTheRequestedLevel
//
//	tests: editNativeDetail
//	behaviour: a level request writes the level into the document and names the change
//	added: 2026-12-11
func TestNativeDetailEditWritesTheRequestedLevel(t *testing.T) {
	scene, _ := detailScene(t)
	source, err := setdoc.NewDocument("detail.yaml", []byte(detailFixture))
	if err != nil {
		t.Fatal(err)
	}
	edited, changes, err := editNativeDetail(source, scene, nativeDetailRequest{target: "cabin-spruce", level: "demo"})
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0], "→ demo") {
		t.Fatalf("changes %v: %v", changes, err)
	}
	assertNativeDetailPaths(t, source, edited, "cabin-spruce")
}

// TestNativeDetailEditRefusesWhatTheDocumentCannotTake
//
//	tests: editNativeDetail
//	behaviour: a subject with an empty name and a document that lacks the subject each refuse the edit
//	added: 2026-12-11
//	anti-test of: TestNativeDetailEditWritesTheRequestedLevel
func TestNativeDetailEditRefusesWhatTheDocumentCannotTake(t *testing.T) {
	// A broken implementation that edits whatever it is given, and
	// reports a change it did not write, passes the positive test and
	// fails here.
	scene, _ := detailScene(t)
	bare, err := setdoc.NewDocument("bare.yaml", []byte("scene:\n  name: bare\n"))
	if err != nil {
		t.Fatal(err)
	}
	ask := nativeDetailRequest{target: "cabin-spruce", level: "demo"}
	if edited, changes, err := editNativeDetail(bare, scene, ask); err == nil || edited != nil || changes != nil {
		t.Errorf("a document without the subject was edited: %v", err)
	}
	nameless, _ := detailScene(t, "      marker: {", "      \"\": {recipe: spruce-profile, seed: 7, "+detailPlace+"}\n      marker: {")
	source, err := setdoc.NewDocument("detail.yaml", []byte(detailFixture))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := editNativeDetail(source, nameless, nativeDetailRequest{target: `""`, level: "demo"}); err == nil {
		t.Error("a subject with no name was edited")
	}
}

// TestNativeDetailProposalNamesWhatTheJudgeChecked
//
//	tests: rashLoop.proposeNativeDetail
//	behaviour: a detail request Slayer accepts becomes a waiting proposal that lists its change
//	added: 2026-12-11
func TestNativeDetailProposalNamesWhatTheJudgeChecked(t *testing.T) {
	rig := detailRig(t, false)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "use demo detail for cabin-spruce")
	if rig.loop.pending == nil {
		t.Fatal("an accepted detail request left no proposal")
	}
	wants(t, rig.out.String(), "Checked native detail proposal", "cabin-spruce  quick → demo")
}

// TestNativeDetailProposalStopsOnAnUnknownTargetOrARefusingJudge
//
//	tests: rashLoop.proposeNativeDetail
//	behaviour: a target no subject matches and a proposal the judge refuses each leave nothing waiting
//	added: 2026-12-11
//	anti-test of: TestNativeDetailProposalNamesWhatTheJudgeChecked
func TestNativeDetailProposalStopsOnAnUnknownTargetOrARefusingJudge(t *testing.T) {
	// A broken implementation that waits on every request, whatever the
	// target or the judge says, passes the positive test and fails here.
	rig := detailRig(t, false)
	rig.loop.command(t.Context(), "give nowhere more detail")
	wants(t, rig.out.String(), "no native subject matches")
	rig.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(errors.New("not drawable")).AnyTimes()
	rig.loop.command(t.Context(), "use demo detail for cabin-spruce")
	if rig.loop.pending != nil || strings.Contains(rig.out.String(), "Checked native detail proposal") {
		t.Errorf("a refused request was proposed:\n%s", rig.out.String())
	}
	if len(rig.loop.session.Turns()) != 0 {
		t.Error("a refused request left a turn")
	}
}

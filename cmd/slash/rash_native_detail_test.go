package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

const detailFixture = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: spruce detail
  setting: space
  seed: 17
  light: none
  recipes:
    spruce-profile:
      plant: {family: conifer, species: spruce, file: conifers.yaml}
  set:
    things:
      # The sidecar, root, seed and heading are artist authored.
      cabin-spruce:
        recipe: spruce-profile
        seed: 41
        position: {east: {value: -2, unit: m}, north: {value: 0, unit: m}, up: {value: 0, unit: m}}
        heading: {value: 36, unit: deg}
      spruce-east: {recipe: spruce-profile, seed: 42, position: {east: {value: 2, unit: m}, north: {value: 18, unit: m}, up: {value: 0, unit: m}}, complexity: quick}
      spruce-west: {recipe: spruce-profile, seed: 43, position: {east: {value: -1, unit: m}, north: {value: 19, unit: m}, up: {value: 0, unit: m}}, complexity: quick}
      marker: {kind: pebble, seed: 44, position: {east: {value: 3, unit: m}, north: {value: 4, unit: m}, up: {value: 0, unit: m}}}
  film:
    width: 160
    height: 120
    rays: 2
    wide: 50
    exposure: 1
  cameras:
    dock:
      location: {at: [0, -8, 3]}
      orientation: {look_at: [0, 2, 2]}
    ridge:
      location: {at: [0, 29, 3]}
      orientation: {look_at: [0, 12, 2]}
  world:
    unit: 1
`

func nativeDetailFixture(t *testing.T) (string, string, []byte) {
	t.Helper()
	root := t.TempDir()
	scene := filepath.Join(root, "detail.yaml")
	if err := os.WriteFile(scene, []byte(detailFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	_, authored, err := manufacture.EmbeddedPlantBook("conifer")
	if err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(root, "conifers.yaml")
	if err := os.WriteFile(book, authored, 0o600); err != nil {
		t.Fatal(err)
	}
	return scene, book, authored
}

// TestNativeDetailArtistProposalRetainsSidecarAndUndoes
//
//	tests: rashLoop.nativeDetailCommand, rashLoop.proposeNativeDetail, editNativeDetail
//	behaviour: a detail request proposes one checked change, keeps the sidecar, and undoes exactly
//	added: 2026-12-09
func TestNativeDetailArtistProposalRetainsSidecarAndUndoes(t *testing.T) {
	source, book, originalBook := nativeDetailFixture(t)
	noSettings(t)
	inputs, err := readInputs(filepath.Dir(source), &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, source); err != nil {
		t.Fatal(err)
	}
	rig.loop.localSketch = func() (rashSession, string, error) {
		t.Fatal("a bounded native detail request called the model")
		return rashSession{}, "", nil
	}
	original := rig.loop.session.Document()
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "Could you use demo detail for the nearest spruce?")
	if rig.loop.pending == nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatal("the proposal did not stay pending")
	}
	wants(t, rig.out.String(), "Checked native detail proposal", "cabin-spruce  quick → demo", "Type accept")
	rig.loop.command(t.Context(), "accept")
	active := rig.loop.session.Document()
	assertNativeDetailPaths(t, original, active, "cabin-spruce")
	checked, err := set.Read(active.Name(), active.Bytes())
	if err != nil || checked.Things()[0].Complexity() != "demo" {
		t.Fatalf("candidate cannot read the original sidecar or detail: %v", err)
	}
	if got, err := os.ReadFile(book); err != nil || !slices.Equal(got, originalBook) {
		t.Fatalf("the authored profile was affected: %v", err)
	}
	rig.loop.command(t.Context(), "give cabin-spruce more detail")
	if rig.loop.pending != nil || len(rig.loop.session.Turns()) != 1 {
		t.Fatal("a no-op generated a proposal")
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatalf("undo did not restore the exact scene: %v", err)
	}
}

// TestNativeDetailUsesSelectedCameraAndBindsPluralFamilies
//
//	tests: parseNativeDetail, editNativeDetail, detailSubjects, selectDetailSubjects
//	behaviour: plural and spatial subjects are chosen from the selected camera and their detail changes
//	added: 2026-12-09
func TestNativeDetailUsesSelectedCameraAndBindsPluralFamilies(t *testing.T) {
	source, _, _ := nativeDetailFixture(t)
	edit := func(raw []byte, words string, want ...string) {
		t.Helper()
		before, err := setdoc.NewDocument(source, raw)
		if err != nil {
			t.Fatal(err)
		}
		scene, err := set.Read(source, raw)
		if err != nil {
			t.Fatal(err)
		}
		request, handled := parseNativeDetail(words)
		if !handled {
			t.Fatalf("did not recognize %q", words)
		}
		after, _, err := editNativeDetail(before, scene, request)
		if err != nil {
			t.Fatal(err)
		}
		assertNativeDetailPaths(t, before, after, want...)
	}
	edit([]byte(detailFixture), "give the trees more detail", "cabin-spruce", "spruce-east", "spruce-west")
	edit([]byte(detailFixture), "use clumps for the background conifers", "spruce-east", "spruce-west")
	edit([]byte(detailFixture), "change the detail of cabin-spruce to demo", "cabin-spruce")
	reversed, err := preferAuthoredCamera([]byte(detailFixture), "ridge")
	if err != nil {
		t.Fatal(err)
	}
	edit(reversed, "use demo detail for the nearest spruce", "spruce-west")
	edit(reversed, "use clumps for the background conifers", "cabin-spruce")
}

// TestNativeDetailRejectsAmbiguityAndUnsupportedTargets
//
//	tests: parseNativeDetail, editNativeDetail
//	behaviour: ambiguous, unknown and unsupported detail targets and levels are refused with a reason
//	added: 2026-12-09
//	anti-test of: TestNativeDetailArtistProposalRetainsSidecarAndUndoes
func TestNativeDetailRejectsAmbiguityAndUnsupportedTargets(t *testing.T) {
	// A broken implementation that edits the first match of any request
	// passes the proposal test and fails here.
	source, _, _ := nativeDetailFixture(t)
	before, err := setdoc.NewDocument(source, []byte(detailFixture))
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.Read(source, before.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for words, evidence := range map[string]string{
		"use demo detail for the spruce":          "matches several",
		"use demo detail for imported pine ridge": "no native subject",
		"use demo detail for marker":              "offers these native detail levels: quick",
		"use ultra detail for cabin-spruce":       "choose a native detail level",
	} {
		request, handled := parseNativeDetail(words)
		after, _, err := editNativeDetail(before, scene, request)
		if !handled || after != nil || err == nil {
			t.Fatalf("%q accepted: %v", words, err)
		}
		wants(t, err.Error(), evidence)
	}
	for _, unrelated := range []string{"use warm lighting for the scene", "change the lens to 55mm", "show the camera"} {
		if _, handled := parseNativeDetail(unrelated); handled {
			t.Errorf("detail route captured %q", unrelated)
		}
	}
}

func assertNativeDetailPaths(t *testing.T, before, after *setdoc.Document, names ...string) {
	t.Helper()
	var want []string
	for _, name := range names {
		want = append(want, "scene.set.things."+name+".complexity")
	}
	paths, err := before.Changed(after)
	if err != nil || !slices.Equal(paths, want) {
		t.Fatalf("changed %v, want %v: %v", paths, want, err)
	}
}

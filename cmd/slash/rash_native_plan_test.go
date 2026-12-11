package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

func TestNativeCompositionUsesRealConstructorsAndRetainsImportClosure(t *testing.T) {
	slayerRoot := realRoot(t)
	linked := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(slayerRoot, linked); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(linked, "sets", "oakland-larson", "set.yaml")
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	evidence := []nativeEvidence{
		{ID: "harbor", Kind: "set", Source: source},
		{ID: "whale", Name: "orca", Kind: "constructor"},
		{ID: "airliner", Kind: "vehicle", Source: filepath.Join(filepath.Dir(slayerRoot), "manufactory", "manufacture", "vehicles", "747-8.yaml")},
	}
	plan := nativePlan{Environment: "harbor", Camera: "arrival", Placements: []nativePlacement{
		{Asset: "whale", Name: "visitor-orca", East: 2, North: -3, Up: -4, Heading: 20, Seed: 11, Complexity: "demo", Options: map[string]string{"pose": "swim"}},
		{Asset: "airliner", Name: "survey-plane", East: 8, North: 50, Up: 12, Heading: 290},
	}}
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := executeNativePlan(t.Context(), plan, evidence, work)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.Read(filepath.Join(work, "composed.yaml"), raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scene.Recipe("visitor-orca"); !ok || !bytes.Contains(raw, []byte("pose: swim")) {
		t.Fatalf("native species options lost: %v", ok)
	}
	things := scene.Things()
	i := slices.IndexFunc(things, func(obj set.Thing) bool { return obj.Name() == "visitor-orca" })
	if i < 0 {
		t.Fatal("placed animal missing")
	}
	position, ok := things[i].Position()
	if !ok || position.East() != 2 || position.North() != -3 || position.Up() != -4 || things[i].Seed() != 11 || things[i].Complexity() != "demo" {
		t.Fatalf("wrong placement for %v", things[i].Name())
	}
	if _, ok := scene.Recipe("survey-plane"); !ok || len(scene.ImportSources()) == 0 {
		t.Fatal("expected both the authored vehicle and original imported geometry")
	}
	for path := range scene.ImportSources() {
		rel, err := filepath.Rel(work, path)
		if err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("import escaped the sketch: %s", path)
		}
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("author's environment changed")
	}
}

func TestNativeCompositionRefusesInventedIDsCollisionsAndOptions(t *testing.T) {
	source, err := filepath.Abs("../../../assets/sets/oakland-larson/set.yaml")
	if err != nil {
		t.Fatal(err)
	}
	evidence := []nativeEvidence{{ID: "pad", Kind: "set", Source: source}, {ID: "animal", Kind: "constructor", Name: "orca"}}
	for name, plan := range map[string]nativePlan{
		"invented world":         {Environment: "elsewhere"},
		"invented asset":         {Environment: "pad", Placements: []nativePlacement{{Name: "animal", Asset: "missing"}}},
		"existing object":        {Environment: "pad", Placements: []nativePlacement{{Name: "larson", Asset: "animal"}}},
		"external option":        {Environment: "pad", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Options: map[string]string{"file": "another.yaml"}}}},
		"invalid pose":           {Environment: "pad", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Options: map[string]string{"pose": "cartwheel"}}}},
		"invalid representation": {Environment: "pad", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Complexity: "invented"}}},
		"unknown camera":         {Environment: "pad", Camera: "invented"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir()); err == nil {
				t.Fatal("expected a refusal")
			}
		})
	}
}

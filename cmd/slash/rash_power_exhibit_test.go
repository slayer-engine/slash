package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/vaults/authoring"
	"mvdan.cc/sh/v3/interp"
)

const testPowerScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: Exhibit source fixture
  setting: space
  light: none
  film: {width: 160, height: 120, rays: 2, wide: 40, exposure: 1}
  cameras:
    site: {location: {at: [4, -6, 3]}, orientation: {look_at: [0, 0, 0]}}
    turbine: {location: {at: [3, -4, 2]}, orientation: {look_at: [0, 0, 0]}}
  recipes:
    fixture: {gadget-assembly: {file: profiles/gallery.yaml, component: assembled}}
  set:
    things:
      exemplar: {recipe: fixture, seed: 1, complexity: quick, east: 0, north: 0}
  world:
    unit: 1
`

const testPowerProfile = `version: gadget-assembly/v1
name: gallery-fixture
title: Gallery fixture
sources: [https://example.org/gallery-fixture]
geometry-notes: A simple block for the copy check.
drives: {inspection: {hz: 1}}
parts:
  - {id: plinth, solid: {kind: box, finish: concrete, size: [2, 2, 2]}}
`

func TestAuthoredPowerRoutesOnlyKnownExhibits(t *testing.T) {
	for _, each := range []struct{ words, view string }{
		{"Show me a nuclear power station", "site"},
		{"Could you show me the San Onofre site?", "site"},
		{"show me a turbine-generator exhibit", "turbine"},
		{"draw a nuclear generated steam turbine", "turbine"},
		{"can you create a new nuclear turbine", "turbine"},
		{"a nuclear-generated steam turbine", "turbine"},
		{"Could you show me a nuclear-powered steam turbine?", "turbine"},
		{"steam turbine", "turbine"},
		{"a nuclear reactor", ""}, {"inspect a wind turbine", ""},
		{"draw a gas turbine", ""}, {"design a new two-stage turbine", ""},
		{"add a nuclear-powered steam turbine beside this turbine", ""},
		{"how do I design a nuclear-powered steam turbine", ""},
	} {
		view, ok := authoredPowerSubject(each.words)
		if ok != (each.view != "") || view.view != each.view {
			t.Errorf("%q picked %q, want %q", each.words, view.view, each.view)
		}
	}
}

func fixturePowerBundle(t *testing.T, assets string) []byte {
	t.Helper()
	// a .yaz is a zip of yaz.yaml and the files it lists by SHA-256
	source := fstest.MapFS{
		"scenes/site.yaml":             {Data: []byte(testPowerScene)},
		"scenes/cutaway.yaml":          {Data: []byte(testPowerScene)},
		"scenes/profiles/gallery.yaml": {Data: []byte(testPowerProfile)},
		"unrelated.yaml":               {Data: []byte("an unused artifact\n")},
	}
	files := map[authoring.AssetPath]authoring.BundledFile{}
	for name, file := range source {
		sum := sha256.Sum256(file.Data)
		files[authoring.AssetPath(name)] = authoring.BundledFile{SHA256: hex.EncodeToString(sum[:])}
	}
	bundle := authoring.Document{Version: authoring.Version, World: "san-onofre", Scene: "scenes/site.yaml",
		Cameras: map[string]authoring.Camera{
			"site": {Name: "site"}, "turbine": {Name: "turbine", Scene: "scenes/cutaway.yaml"},
		}, Files: files}
	var raw bytes.Buffer
	if err := authoring.EncodeYAZ(&raw, bundle, source); err != nil {
		t.Fatal(err)
	}
	put(t, assets, powerExhibitArchive, raw.String())
	return raw.Bytes()
}

func TestAuthoredPowerExhibitSnapshotPreservesViewsAndRelativeBytes(t *testing.T) {
	assets, renders := t.TempDir(), t.TempDir()
	raw := fixturePowerBundle(t, assets)
	snapshots := map[string]string{}
	for _, view := range []powerExhibit{{"site", "site"}, {"turbine", "turbine"}} {
		file, err := savePowerExhibit(assets, renders, view)
		if err != nil {
			t.Fatal(err)
		}
		snapshots[view.view] = file
	}
	original, err := os.ReadFile(filepath.Join(assets, powerExhibitArchive))
	if err != nil || !bytes.Equal(original, raw) {
		t.Fatalf("the source archive changed: %v", err)
	}
	if err := os.Rename(filepath.Join(assets, "san-onofre"), filepath.Join(assets, "offline")); err != nil {
		t.Fatal(err)
	}
	for view, file := range snapshots {
		t.Run(view, func(t *testing.T) {
			snapshot, err := readRenderSource(file)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"site", "turbine"}
			if view == "turbine" {
				want[0], want[1] = want[1], want[0]
			}
			if !slices.Equal(snapshot.scene.Cameras(), want) {
				t.Fatalf("cameras %v, want %v", snapshot.scene.Cameras(), want)
			}
			staged, err := os.ReadFile(file)
			if err != nil || view == "site" && string(staged) != testPowerScene {
				t.Fatalf("the site should preserve the authored bytes: %v", err)
			}
			profile, err := os.ReadFile(filepath.Join(filepath.Dir(file), "profiles", "gallery.yaml"))
			if err != nil || string(profile) != testPowerProfile {
				t.Fatalf("the portable profile changed: %v", err)
			}
			directory := filepath.Dir(filepath.Dir(file))
			data, err := os.ReadFile(filepath.Join(directory, gadgetSketchReceipt))
			if err != nil {
				t.Fatal(err)
			}
			var stamp powerExhibitOrigin
			if err := json.Unmarshal(data, &stamp); err != nil {
				t.Fatal(err)
			}
			if stamp.View != view || stamp.Camera != view || stamp.BundleHash != fmt.Sprintf("%x", sha256.Sum256(raw)) ||
				stamp.Files["scenes/profiles/gallery.yaml"] != fmt.Sprintf("%x", sha256.Sum256(profile)) || len(stamp.Files) != 2 {
				t.Fatalf("wrong view or incomplete exact provenance: %+v", stamp)
			}
		})
	}
}

const steamArtistWords = "draw a nuclear generated steam turbine"

func TestSteamTurbineOpensTheAuthoredCutawayThroughSketch(t *testing.T) {
	t.Setenv(checkoutEnvironment, realRoot(t))
	settings := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(settings, []byte("rash-local-endpoint unavailable\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	t.Setenv("SLAYER_SETS", assets)
	t.Setenv(renderHomeVariable, t.TempDir())
	t.Setenv(queueVariable, "")
	var out, errs bytes.Buffer
	work := workflow{ctx: t.Context(), stderr: &errs}
	code := toolFor(work).RunWith([]string{"sketch", steamArtistWords}, strings.NewReader(""), &out, &errs)
	if code != 0 {
		t.Fatalf("exit %d, sketch %q, errors %q", code, &out, &errs)
	}
	wants(t, errs.String(), "Opened the authored San Onofre steam turbine-generator cutaway", powerExhibitArchive)
	checked, err := readRenderSource(strings.TrimSpace(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	if cameras := checked.scene.Cameras(); !slices.Equal(cameras, []string{"turbine", "site"}) {
		t.Fatalf("sketch did not select the authored cutaway: %v", cameras)
	}
}

func TestSteamTurbineAtRefineStartsASeparateWorkingSet(t *testing.T) {
	for _, words := range []string{steamArtistWords, "can you create a new nuclear turbine"} {
		t.Run(words, func(t *testing.T) {
			old, next := newRig(t), newRig(t)
			previous := filepath.Join(old.loop.folder, edits.SceneFile)
			before, err := os.ReadFile(previous)
			if err != nil {
				t.Fatal(err)
			}
			old.loop.startSketch = func(_ context.Context, got string) (*rashLoop, error) {
				if got != words {
					t.Fatalf("new sketch received %q, want %q", got, words)
				}
				return next.loop, nil
			}
			old.loop.command(t.Context(), words)
			if old.loop.session != next.loop.session || old.loop.folder == filepath.Dir(previous) {
				t.Fatal("the request did not open an independent working set")
			}
			after, err := os.ReadFile(previous)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("the previous working set changed: %v", err)
			}
		})
	}
}

func TestSteamTurbineWithAnExplicitSourceKeepsTheRevisionRoute(t *testing.T) {
	doc, err := setdoc.NewDocument("source.yaml", []byte(testPowerScene))
	if err != nil {
		t.Fatal(err)
	}
	inside := &shell{}
	claimed, err := inside.sketchMachinery(t.Context(), interp.HandlerContext{}, rashLocal, request{words: steamArtistWords, source: doc})
	if claimed || err != nil {
		t.Fatalf("an explicit scene revision was claimed as a start: %t, %v", claimed, err)
	}
}

func TestAuthoredPowerExhibitsReportAnOfflineBundle(t *testing.T) {
	for _, assets := range []string{"", "github.com/owner/slayer-sets@v1", t.TempDir()} {
		_, err := savePowerExhibit(assets, t.TempDir(), powerExhibit{"site", "site"})
		if err == nil || !strings.Contains(err.Error(), "SLAYER_SETS") || !strings.Contains(err.Error(), powerExhibitArchive) {
			t.Errorf("assets %q got %v", assets, err)
		}
	}
}

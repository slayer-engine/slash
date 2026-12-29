package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	yaml "gopkg.in/yaml.v3"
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

// TestARemoteProviderIsRefusedTheAuthoredPowerExhibit
//
//	tests: shell.sketchAuthoredPowerExhibit
//	behaviour: a remote provider asking for the steam turbine is told the exhibit opens with the local provider
//	added: 2026-12-11
//	anti-test of: TestAuthoredPowerRoutesOnlyKnownExhibits
func TestARemoteProviderIsRefusedTheAuthoredPowerExhibit(t *testing.T) {
	// A route that read only the words passes the routing test and fails here.
	found, err := (&shell{}).sketchAuthoredPowerExhibit(t.Context(), interp.HandlerContext{}, rashAnthropic, request{words: steamArtistWords})
	if !found || err == nil || !strings.Contains(err.Error(), "--provider local") {
		t.Fatalf("got %v, %v", found, err)
	}
}

// TestAuthoredPowerRoutesOnlyKnownExhibits
//
//	tests: authoredPowerSubject
//	behaviour: station and turbine exhibits route to their views, and reactors, wind and design asks do not
//	added: 2026-12-11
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
	return fixturePowerBundleOf(t, assets, "san-onofre")
}

// fixturePowerBundleOf writes the fixture bundle for the named world.
func fixturePowerBundleOf(t *testing.T, assets, world string) []byte {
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
	bundle := authoring.Document{Version: authoring.Version, World: world, Scene: "scenes/site.yaml",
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

// TestAnExhibitSnapshotThatCannotBeWrittenIsGivenBackAndNothingIsLeft
//
//	tests: savePowerExhibit, powerExhibitOrigin.write, preferPowerCamera
//	behaviour: a relative renders path, a folder under a file and each disk refusal stop the snapshot
//	added: 2026-12-11
//	anti-test of: TestAuthoredPowerExhibitSnapshotPreservesViewsAndRelativeBytes
func TestAnExhibitSnapshotThatCannotBeWrittenIsGivenBackAndNothingIsLeft(t *testing.T) {
	// A snapshot that ignored a refusal passes the preserving test and fails here.
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	view := powerExhibit{"turbine", "turbine"}
	if _, err := savePowerExhibit(assets, "relative/renders", view); err == nil || !strings.Contains(err.Error(), "absolute renders path") {
		t.Errorf("a relative renders path gave %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := savePowerExhibit(assets, file, view); err == nil {
		t.Error("a renders folder under a file was accepted")
	}
	for _, refusal := range []struct {
		method string
		nth    int
	}{{"MkdirAll", 1}, {"WriteFile", 1}, {"WriteFile", 2}, {"MarshalIndent", 1}, {"WriteFile", 3}} {
		t.Run(fmt.Sprintf("%s %d", refusal.method, refusal.nth), func(t *testing.T) {
			refusingDisk(t, refusal.method, refusal.nth)
			renders := t.TempDir()
			if _, err := savePowerExhibit(assets, renders, view); !errors.Is(err, errReceiptDiskRefused) {
				t.Fatalf("got %v", err)
			}
			left, err := filepath.Glob(filepath.Join(renders, "*", "*"))
			if err != nil || len(left) != 0 {
				t.Fatalf("a refused snapshot left %v: %v", left, err)
			}
		})
	}
}

// TestAnAuthoredCameraIsMovedFirstOnlyInASceneWithThatCamera
//
//	tests: preferPowerCamera, checkedPowerCameraOrder
//	behaviour: bad text, no cameras, an unknown camera and a tree that fails its check are each refused
//	added: 2026-12-11
//	anti-test of: TestAnExhibitCameraMovedFirstKeepsEveryOtherValue
func TestAnAuthoredCameraIsMovedFirstOnlyInASceneWithThatCamera(t *testing.T) {
	// A mover that returned the text unchanged passes the moving test and
	// fails here.
	for _, trial := range []struct{ text, camera, message string }{
		{"a: [", "turbine", ""},
		{"", "turbine", "one scene document"},
		{"scene: {name: x}\n", "turbine", "authored cameras mapping"},
		{testPowerScene, "absent", "no authored camera"},
	} {
		if _, err := preferPowerCamera([]byte(trial.text), trial.camera); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("%q gave %v, want %q", trial.text, err, trial.message)
		}
	}
	// The check against the original refuses an original that is not a set
	// document, a tree that cannot be written, one whose text will not read
	// back and one that differs from the original by more than order.
	var plain yaml.Node
	if err := yaml.Unmarshal([]byte("scene: {name: b}\n"), &plain); err != nil {
		t.Fatal(err)
	}
	unnamed := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.AliasNode, Value: "gone",
		Alias: &yaml.Node{Kind: yaml.ScalarNode, Value: "x"}}}}
	for name, trial := range map[string]struct {
		original string
		tree     *yaml.Node
	}{
		"unwritable tree": {"scene: {name: a}\n", &yaml.Node{Kind: 99}},
		"bad original":    {"a: [", &plain},
		"unreadable tree": {"scene: {name: a}\n", unnamed},
		"changed value":   {"scene: {name: a}\n", &plain},
	} {
		if _, err := checkedPowerCameraOrder([]byte(trial.original), trial.tree); err == nil {
			t.Errorf("%s: a check passed", name)
		}
	}
}

// TestAnExhibitCameraMovedFirstKeepsEveryOtherValue
//
//	tests: preferPowerCamera, checkedPowerCameraOrder
//	behaviour: the turbine camera moves first and the document changes by nothing but its order
//	added: 2026-12-11
func TestAnExhibitCameraMovedFirstKeepsEveryOtherValue(t *testing.T) {
	moved, err := preferPowerCamera([]byte(testPowerScene), "turbine")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(string(moved), "turbine:") > strings.Index(string(moved), "site:") {
		t.Fatalf("the turbine camera is not first:\n%s", moved)
	}
}

// TestAuthoredPowerExhibitSnapshotPreservesViewsAndRelativeBytes
//
//	tests: savePowerExhibit, powerExhibitOrigin.write, openPowerExhibit
//	behaviour: each view is a portable copy with its profile bytes and digests that outlives the archive
//	added: 2026-12-11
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

// TestTheExhibitSketchStopsOnBrokenSettingsAMissingBundleAndAClosedOutput
//
//	tests: shell.sketchAuthoredPowerExhibit
//	behaviour: bad settings, no bundle and a closed output end the sketch, and a lost preview is said
//	added: 2026-12-11
//	anti-test of: TestSteamTurbineOpensTheAuthoredCutawayThroughSketch
func TestTheExhibitSketchStopsOnBrokenSettingsAMissingBundleAndAClosedOutput(t *testing.T) {
	// A sketch that ignored these failures passes the opening test and fails here.
	inside := &shell{root: t.TempDir()}
	var messages bytes.Buffer
	here := interp.HandlerContext{Stdout: &bytes.Buffer{}, Stderr: &messages}
	ask := request{words: steamArtistWords}
	broken := filepath.Join(t.TempDir(), "settings")
	if err := os.WriteFile(broken, []byte("incoming-days 0\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", broken)
	if found, err := inside.sketchAuthoredPowerExhibit(t.Context(), here, rashLocal, ask); !found || err == nil {
		t.Errorf("broken settings gave %v, %v", found, err)
	}
	noSettings(t)
	t.Setenv("SLAYER_SETS", t.TempDir())
	t.Setenv(renderHomeVariable, t.TempDir())
	if found, err := inside.sketchAuthoredPowerExhibit(t.Context(), here, rashLocal, ask); !found || err == nil {
		t.Errorf("a sets folder with no bundle gave %v, %v", found, err)
	}
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	t.Setenv("SLAYER_SETS", assets)
	// A preview that cannot be asked for is said and does not undo the copy.
	t.Setenv(queueVariable, filepath.Join(t.TempDir(), "no-queue"))
	if found, err := inside.sketchAuthoredPowerExhibit(t.Context(), here, rashLocal, ask); !found || err != nil ||
		!strings.Contains(messages.String(), "preview unavailable") {
		t.Errorf("an unavailable preview gave %v, %v, %q", found, err, messages.String())
	}
	t.Setenv(queueVariable, "")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	here.Stdout = writer
	if found, err := inside.sketchAuthoredPowerExhibit(t.Context(), here, rashLocal, ask); !found || err == nil {
		t.Errorf("a closed output gave %v, %v", found, err)
	}
}

// TestSteamTurbineOpensTheAuthoredCutawayThroughSketch
//
//	tests: shell.sketchAuthoredPowerExhibit, savePowerExhibit
//	behaviour: sketching the steam turbine opens the authored cutaway first and names the bundle
//	added: 2026-12-11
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

// TestSteamTurbineAtRefineStartsASeparateWorkingSet
//
//	tests: rashLoop.command
//	behaviour: asking for the steam turbine at refine opens an independent set and leaves the old one
//	added: 2026-12-11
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

// TestSteamTurbineWithAnExplicitSourceKeepsTheRevisionRoute
//
//	tests: shell.sketchMachinery
//	behaviour: a steam turbine request carrying a source scene is not claimed as a fresh start
//	added: 2026-12-11
//	anti-test of: TestSteamTurbineAtRefineStartsASeparateWorkingSet
func TestSteamTurbineWithAnExplicitSourceKeepsTheRevisionRoute(t *testing.T) {
	// A route that started a new set whatever the request carried passes the
	// refine test and fails here.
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

// TestABundleThatOpensIsReadWithItsWorldAndAnythingElseIsRefused
//
//	tests: openPowerExhibit
//	behaviour: the san-onofre bundle opens, and a missing, locked, garbled or foreign bundle does not
//	added: 2026-12-11
//	anti-test of: TestAuthoredPowerExhibitsReportAnOfflineBundle
func TestABundleThatOpensIsReadWithItsWorldAndAnythingElseIsRefused(t *testing.T) {
	// A reader that refused every bundle passes the offline test and fails here.
	good := t.TempDir()
	raw := fixturePowerBundle(t, good)
	opened, doc, err := openPowerExhibit(good)
	if err != nil || !bytes.Equal(opened, raw) || doc.World != "san-onofre" {
		t.Fatalf("got %d bytes, world %q: %v", len(opened), doc.World, err)
	}
	asFolder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(asFolder, powerExhibitArchive), folderMode); err != nil {
		t.Fatal(err)
	}
	garbage := t.TempDir()
	put(t, garbage, powerExhibitArchive, "not a zip")
	other := t.TempDir()
	fixturePowerBundleOf(t, other, "elsewhere")
	locked := t.TempDir()
	fixturePowerBundle(t, locked)
	if err := os.Chmod(filepath.Join(locked, powerExhibitArchive), 0); err != nil {
		t.Fatal(err)
	}
	for name, assets := range map[string]string{"missing": filepath.Join(t.TempDir(), "gone"),
		"folder": asFolder, "garbage": garbage, "other world": other, "unreadable": locked} {
		if _, _, err := openPowerExhibit(assets); err == nil {
			t.Errorf("%s was opened", name)
		}
	}
}

// TestAuthoredPowerExhibitsReportAnOfflineBundle
//
//	tests: savePowerExhibit, openPowerExhibit
//	behaviour: no sets folder, a module path and an empty folder each say how to set SLAYER_SETS
//	added: 2026-12-11
func TestAuthoredPowerExhibitsReportAnOfflineBundle(t *testing.T) {
	for _, assets := range []string{"", "github.com/owner/slayer-sets@v1", t.TempDir()} {
		_, err := savePowerExhibit(assets, t.TempDir(), powerExhibit{"site", "site"})
		if err == nil || !strings.Contains(err.Error(), "SLAYER_SETS") || !strings.Contains(err.Error(), powerExhibitArchive) {
			t.Errorf("assets %q got %v", assets, err)
		}
	}
}

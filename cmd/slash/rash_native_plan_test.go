package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
	"gopkg.in/yaml.v3"
)

// nativeVehicleText is a small authored vehicle, written into fixtures so
// that no test reads a file from outside its own folders.
const nativeVehicleText = `version: 1
name: tatra
base-truck: tatra
mounts:
  installation/engine: {at: [0,1.42,4.03]}
power-units:
  - {kind: tatra-t3c928-display, count: 1}
bays:
  - {name: engine-bay, host-mount: installation/engine, guest: tatra-t3c928-display, guest-mount: case-datum, min: [-0.58,-0.3,-0.76], max: [0.58,0.67,0.76], wall: 0.045, clearance: 0.018}
parts: []
`

// nativeHarborText is an authored environment that imports the vehicle
// library one folder above it. Its first camera is shore.
const nativeHarborText = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: harbor
  setting: space
  light: none
  world: {unit: 1}
  film: {width: 64, height: 64, rays: 1}
  cameras:
    shore: {location: {at: [0, -40, 1]}, orientation: {look_at: [0, 0, 1]}}
    arrival: {location: {at: [20, -40, 3]}, orientation: {look_at: [0, 0, 1]}}
  recipes:
    aircraft: {vehicle: {file: ../civil.yaml}}
  set:
    things:
      transport: {recipe: aircraft, east: 0, north: 0, seed: 1}
`

// nativeHarbor writes the harbor environment and its vehicle library into
// a folder of the test's own and gives the environment's evidence card and
// the card of a vehicle taken from the same library.
func nativeHarbor(t *testing.T) (harbor, airliner nativeEvidence) {
	t.Helper()
	collection := t.TempDir()
	put(t, collection, "civil.yaml", nativeVehicleText)
	put(t, collection, "island/harbor.yaml", nativeHarborText)
	return nativeEvidence{ID: "harbor", Kind: "set", Source: filepath.Join(collection, "island", "harbor.yaml")},
		nativeEvidence{ID: "airliner", Kind: "vehicle", Source: filepath.Join(collection, "civil.yaml")}
}

// writeVehicle writes the fixture vehicle into a folder of the test's own
// and gives its path.
func writeVehicle(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	put(t, folder, "vehicle.yaml", nativeVehicleText)
	return filepath.Join(folder, "vehicle.yaml")
}

// sceneBranch parses text and gives its scene mapping.
func sceneBranch(t *testing.T, text string) (*yaml.Node, *yaml.Node) {
	t.Helper()
	var tree yaml.Node
	if err := yaml.Unmarshal([]byte(text), &tree); err != nil {
		t.Fatal(err)
	}
	return &tree, powerYAMLValue(tree.Content[0], "scene")
}

// TestNativeCompositionUsesRealConstructorsAndRetainsImportClosure
//
//	tests: executeNativePlan, nativePlacementRecipe, addNativePlacement
//	behaviour: a constructor and a vehicle are placed in a copied environment whose imports stay inside it
//	added: 2026-12-09
func TestNativeCompositionUsesRealConstructorsAndRetainsImportClosure(t *testing.T) {
	harbor, airliner := nativeHarbor(t)
	original, err := os.ReadFile(harbor.Source)
	if err != nil {
		t.Fatal(err)
	}
	evidence := []nativeEvidence{harbor, {ID: "whale", Name: "orca", Kind: "constructor"}, airliner}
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
	scene, err := set.DefaultReader().Read(filepath.Join(work, "composed.yaml"), raw)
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
	sources, err := scene.ProfileSources()
	if _, ok := scene.Recipe("survey-plane"); !ok || err != nil || len(sources) == 0 {
		t.Fatalf("expected both the authored vehicle and the original library: %v", err)
	}
	for path := range sources {
		rel, err := filepath.Rel(work, path)
		if err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("import escaped the sketch: %s", path)
		}
	}
	after, err := os.ReadFile(harbor.Source)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("author's environment changed")
	}
	names, err := cameraNames(raw)
	if err != nil || names[0] != "arrival" {
		t.Fatalf("the chosen camera was not made first: %v, %v", names, err)
	}
}

// TestNativeCompositionWithNoPlacementsLeavesTheEnvironmentAlone
//
//	tests: executeNativePlan
//	behaviour: a plan with no placements adds no things and writes no vehicle asset folder
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionUsesRealConstructorsAndRetainsImportClosure
func TestNativeCompositionWithNoPlacementsLeavesTheEnvironmentAlone(t *testing.T) {
	// A broken implementation that always adds a placement or an asset
	// folder passes the positive test and fails here.
	harbor, _ := nativeHarbor(t)
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, []nativeEvidence{harbor}, work)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.DefaultReader().Read(filepath.Join(work, setFileName), raw)
	if err != nil || len(scene.Things()) != 1 {
		t.Fatalf("things changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "rash-assets")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an asset folder appeared: %v", err)
	}
}

// TestNativeCompositionRefusesInventedIDsCollisionsAndOptions
//
//	tests: executeNativePlan
//	behaviour: invented ids, name collisions, bad options, bad pose and bad camera each refuse
//	added: 2026-12-09
func TestNativeCompositionRefusesInventedIDsCollisionsAndOptions(t *testing.T) {
	harbor, _ := nativeHarbor(t)
	evidence := []nativeEvidence{harbor, {ID: "animal", Kind: "constructor", Name: "orca"}}
	for name, plan := range map[string]nativePlan{
		"invented world":         {Environment: "elsewhere"},
		"invented asset":         {Environment: "harbor", Placements: []nativePlacement{{Name: "animal", Asset: "missing"}}},
		"existing object":        {Environment: "harbor", Placements: []nativePlacement{{Name: "transport", Asset: "animal"}}},
		"existing recipe":        {Environment: "harbor", Placements: []nativePlacement{{Name: "aircraft", Asset: "animal"}}},
		"external option":        {Environment: "harbor", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Options: map[string]string{"file": "another.yaml"}}}},
		"invalid pose":           {Environment: "harbor", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Options: map[string]string{"pose": "cartwheel"}}}},
		"invalid representation": {Environment: "harbor", Placements: []nativePlacement{{Name: "orca", Asset: "animal", Complexity: "invented"}}},
		"unknown camera":         {Environment: "harbor", Camera: "invented"},
		"too many placements":    {Environment: "harbor", Placements: make([]nativePlacement, 65)},
		"kept instance missing":  {Environment: "harbor", Kept: []nativeInstance{{Name: "ghost", Kind: "orca"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir()); err == nil {
				t.Fatal("expected a refusal")
			}
		})
	}
	if _, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, append(evidence, evidence[0]), t.TempDir()); err == nil ||
		!strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("a repeated catalog id was accepted: %v", err)
	}
	if _, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"},
		[]nativeEvidence{{ID: "harbor", Kind: "set", Source: filepath.Join(t.TempDir(), "absent.yaml")}}, t.TempDir()); err == nil {
		t.Fatal("an absent environment source was composed")
	}
}

// TestNativeCompositionAcceptsOfferedNamesOptionsAndCameras
//
//	tests: executeNativePlan
//	behaviour: an offered camera, a fresh name, a valid pose and a valid representation are accepted
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionRefusesInventedIDsCollisionsAndOptions
func TestNativeCompositionAcceptsOfferedNamesOptionsAndCameras(t *testing.T) {
	// A broken implementation that refuses every plan passes the
	// positive test and fails here.
	harbor, _ := nativeHarbor(t)
	evidence := []nativeEvidence{harbor, {ID: "animal", Kind: "constructor", Name: "orca"}}
	plan := nativePlan{Environment: "harbor", Camera: "shore", Placements: []nativePlacement{{
		Name: "orca", Asset: "animal", Complexity: "demo", Options: map[string]string{"pose": "swim"},
	}}}
	if _, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir()); err != nil {
		t.Fatalf("a valid plan was refused: %v", err)
	}
}

// TestNativeCompositionStopsWhenTheRequestIsCancelled
//
//	tests: executeNativePlan
//	behaviour: a cancelled request stops the composition before any placement is added
//	added: 2026-12-11
func TestNativeCompositionStopsWhenTheRequestIsCancelled(t *testing.T) {
	harbor, _ := nativeHarbor(t)
	evidence := []nativeEvidence{harbor, {ID: "animal", Kind: "constructor", Name: "orca"}}
	ctx := cancelledContext(t)
	plan := nativePlan{Environment: "harbor", Placements: []nativePlacement{{Name: "orca", Asset: "animal"}}}
	if _, err := executeNativePlan(ctx, plan, evidence, t.TempDir()); !errors.Is(err, ctx.Err()) {
		t.Fatalf("a cancelled request composed a scene: %v", err)
	}
}

// TestNativeCompositionRunsToTheEndWhenTheRequestIsLive
//
//	tests: executeNativePlan
//	behaviour: the same plan under a live request composes a scene with the placement
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionStopsWhenTheRequestIsCancelled
func TestNativeCompositionRunsToTheEndWhenTheRequestIsLive(t *testing.T) {
	// A broken implementation that always stops as cancelled passes the
	// positive test and fails here.
	harbor, _ := nativeHarbor(t)
	evidence := []nativeEvidence{harbor, {ID: "animal", Kind: "constructor", Name: "orca"}}
	plan := nativePlan{Environment: "harbor", Placements: []nativePlacement{{Name: "orca", Asset: "animal"}}}
	raw, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir())
	if err != nil || !bytes.Contains(raw, []byte("orca")) {
		t.Fatalf("a live request did not compose: %v", err)
	}
}

// TestNativeCompositionRefusesWhatSlayerRefuses
//
//	tests: executeNativePlan
//	behaviour: a composed scene that Slayer's reader refuses is reported with Slayer's reason
//	added: 2026-12-11
func TestNativeCompositionRefusesWhatSlayerRefuses(t *testing.T) {
	harbor, _ := nativeHarbor(t)
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("slayer says no"))
	useSetReader(t, reader)
	_, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, []nativeEvidence{harbor}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "refused by Slayer") || !strings.Contains(err.Error(), "slayer says no") {
		t.Fatalf("Slayer's refusal was not reported: %v", err)
	}
}

// TestNativeCompositionKeepsWhatSlayerAccepts
//
//	tests: executeNativePlan
//	behaviour: the same environment read by Slayer's own reader composes without error
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionRefusesWhatSlayerRefuses
func TestNativeCompositionKeepsWhatSlayerAccepts(t *testing.T) {
	// A broken implementation that treats every read as a refusal
	// passes the positive test and fails here.
	harbor, _ := nativeHarbor(t)
	if _, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, []nativeEvidence{harbor}, t.TempDir()); err != nil {
		t.Fatalf("a readable environment was refused: %v", err)
	}
}

// TestNativePlacementRefusesWhatCannotBeAddedToTheScene
//
//	tests: addNativePlacement, nativeMapping, nativePlacementRecipe
//	behaviour: bad names, malformed scene branches, vehicle options and unwritable assets all refuse
//	added: 2026-12-11
func TestNativePlacementRefusesWhatCannotBeAddedToTheScene(t *testing.T) {
	constructor := nativeEvidence{Kind: nativeConstructor, Name: "orca"}
	vehicle := nativeEvidence{Kind: nativeVehicle, Source: writeVehicle(t)}
	absent := nativeEvidence{Kind: nativeVehicle, Source: filepath.Join(t.TempDir(), "absent.yaml")}
	place := func(text, name string, item nativeEvidence) error {
		_, scene := sceneBranch(t, text)
		return addNativePlacement(scene, nativePlacement{Name: name}, item, t.TempDir())
	}
	blocked := t.TempDir()
	digest := sha256.Sum256([]byte(nativeVehicleText))
	if err := os.MkdirAll(filepath.Join(blocked, "rash-assets", fmt.Sprintf("%x.vehicle.yaml", digest)), 0o700); err != nil {
		t.Fatal(err)
	}
	notFolder := t.TempDir()
	put(t, notFolder, "rash-assets", "a file where the asset folder must go")
	for name, err := range map[string]error{
		"long name":           place("scene: {}\n", "Not Short", constructor),
		"set is a list":       place("scene: {set: [1]}\n", "okay", constructor),
		"things is a list":    place("scene: {set: {things: [1]}}\n", "okay", constructor),
		"thing exists":        place("scene: {set: {things: {okay: {}}}}\n", "okay", constructor),
		"recipes is a list":   place("scene: {recipes: [1]}\n", "okay", vehicle),
		"recipe exists":       place("scene: {recipes: {okay: {}}}\n", "okay", vehicle),
		"vehicle source gone": place("scene: {}\n", "okay", absent),
		"no scene":            addNativePlacement(nil, nativePlacement{Name: "okay"}, constructor, t.TempDir()),
		"vehicle options": func() error {
			_, err := nativePlacementRecipe(vehicle, map[string]string{"pose": "x"}, 1, t.TempDir())
			return err
		}(),
		"asset folder blocked": func() error {
			_, err := nativePlacementRecipe(vehicle, nil, 1, notFolder)
			return err
		}(),
		"asset file blocked": func() error {
			_, err := nativePlacementRecipe(vehicle, nil, 1, blocked)
			return err
		}(),
		"not placeable": func() error {
			_, err := nativePlacementRecipe(nativeEvidence{Kind: nativeSet}, nil, 1, t.TempDir())
			return err
		}(),
		"seed option": func() error {
			_, err := nativePlacementRecipe(constructor, map[string]string{"seed": "1"}, 1, t.TempDir())
			return err
		}(),
	} {
		if err == nil {
			t.Errorf("%s: expected a refusal", name)
		}
	}
}

// TestNativePlacementAddsAVehicleRecipeAndAConstructorInstance
//
//	tests: addNativePlacement, nativePlacementRecipe, nativeMapping
//	behaviour: a vehicle gets a recipe and an asset copy, and a constructor gets a thing of its kind
//	added: 2026-12-11
//	anti-test of: TestNativePlacementRefusesWhatCannotBeAddedToTheScene
func TestNativePlacementAddsAVehicleRecipeAndAConstructorInstance(t *testing.T) {
	// A broken implementation that refuses every placement passes the
	// positive test and fails here.
	tree, scene := sceneBranch(t, "scene: {}\n")
	folder := t.TempDir()
	if err := addNativePlacement(scene, nativePlacement{Name: "plane"}, nativeEvidence{Kind: nativeVehicle, Source: writeVehicle(t)}, folder); err != nil {
		t.Fatal(err)
	}
	if err := addNativePlacement(scene, nativePlacement{Name: "stone"}, nativeEvidence{Kind: nativeConstructor, Name: "pebble"}, folder); err != nil {
		t.Fatal(err)
	}
	text, err := yaml.Marshal(tree)
	if err != nil || !strings.Contains(string(text), "plane") || !strings.Contains(string(text), "stone") {
		t.Fatalf("placements missing: %s, %v", text, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "rash-assets")); err != nil {
		t.Fatalf("the vehicle asset was not copied: %v", err)
	}
}

// TestNativeCameraNamesRefuseWhatIsNotASceneDocument
//
//	tests: cameraNames, preferAuthoredCamera
//	behaviour: bad YAML, an empty document and an unknown camera are each refused
//	added: 2026-12-11
func TestNativeCameraNamesRefuseWhatIsNotASceneDocument(t *testing.T) {
	if _, err := cameraNames([]byte("a: [")); err == nil {
		t.Error("broken YAML was read")
	}
	if _, err := cameraNames(nil); err == nil {
		t.Error("an empty document was read")
	}
	if _, err := preferAuthoredCamera([]byte("a: ["), "front"); err == nil {
		t.Error("a broken document was reordered")
	}
	if _, err := preferAuthoredCamera([]byte("scene: {cameras: {a: {}}}\n"), "b"); err == nil {
		t.Error("an unknown camera was preferred")
	}
}

// TestNativeCameraNamesListSceneCamerasInOrder
//
//	tests: cameraNames, preferAuthoredCamera
//	behaviour: cameras are listed in authored order, none when there are none, and a first camera stays
//	added: 2026-12-11
//	anti-test of: TestNativeCameraNamesRefuseWhatIsNotASceneDocument
func TestNativeCameraNamesListSceneCamerasInOrder(t *testing.T) {
	// A broken implementation that refuses every document passes the
	// positive test and fails here.
	names, err := cameraNames([]byte("scene: {cameras: {b: {}, a: {}}}\n"))
	if err != nil || !slices.Equal(names, []string{"b", "a"}) {
		t.Fatalf("names %v, %v", names, err)
	}
	if none, err := cameraNames([]byte("scene: {name: x}\n")); err != nil || none != nil {
		t.Fatalf("names %v, %v", none, err)
	}
	same, err := preferAuthoredCamera([]byte("scene: {cameras: {b: {}, a: {}}}\n"), "b")
	if err != nil || !strings.Contains(string(same), "b: {}") {
		t.Fatalf("first camera changed: %s, %v", same, err)
	}
}

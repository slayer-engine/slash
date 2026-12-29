package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
)

// nativeTugText is a vehicle with one part, enough to be a vehicle card.
const nativeTugText = "name: tug\nkind: boat\nparts: [{a: 1}]\n"

// nativeBayText is a scene with terrain and a thing made by a known kind.
const nativeBayText = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: bay
  setting: sea
  light: day
  terrain: {shape: dune}
  recipes:
    stone: {kind: pebble}
  set:
    things:
      rock: {kind: pebble, seed: 1}
`

// manufactoryBeside is a lookup that finds a manufactory in a folder of its
// own, beside the checkout and never inside it, and the folder it found.
func manufactoryBeside(t *testing.T, vehicles map[string]string) (*manufactoryLookup, string) {
	t.Helper()
	folder := t.TempDir()
	for name, text := range vehicles {
		put(t, filepath.Join(folder, nativeVehicleFolder), name, text)
	}
	tools := fixtureTools(t, folder)
	return newManufactoryLookup(t.TempDir(), &tools), folder
}

// vehicleIDs are the identifiers of the vehicle cards.
func vehicleIDs(cards []nativeEvidence) []string {
	var ids []string
	for _, card := range cards {
		if card.Kind == nativeVehicle {
			ids = append(ids, card.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

// TestNativeEvidenceFindsBuiltInVehiclesWhereTheManufactoryLives
//
//	tests: discoverNativeEvidence, manufactoryLookup.where
//	behaviour: built-in vehicles come from the manufactory folder the go command names, beside the checkout
//	added: 2026-12-11
func TestNativeEvidenceFindsBuiltInVehiclesWhereTheManufactoryLives(t *testing.T) {
	checkout := t.TempDir()
	lookup, folder := manufactoryBeside(t, map[string]string{"tug.yaml": nativeTugText})
	if strings.HasPrefix(folder, checkout) {
		t.Fatalf("the fixture manufactory %s is inside the checkout %s", folder, checkout)
	}
	cards, err := discoverNativeEvidence(t.Context(), checkout, lookup, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := vehicleIDs(cards); !slices.Equal(got, []string{"built-in-vehicle/vehicle/tug"}) {
		t.Fatalf("vehicle cards %v", got)
	}
}

// TestNativeEvidenceIgnoresVehiclesLeftInTheOldCheckoutLayout
//
//	tests: discoverNativeEvidence
//	behaviour: a vehicle at checkout/manufactory/manufacture/vehicles is not found when the module is elsewhere
//	added: 2026-12-11
//	anti-test of: TestNativeEvidenceFindsBuiltInVehiclesWhereTheManufactoryLives
func TestNativeEvidenceIgnoresVehiclesLeftInTheOldCheckoutLayout(t *testing.T) {
	// A broken implementation that still reads the fixed checkout layout
	// passes the positive test (nothing is there) and finds the old tug here.
	checkout := t.TempDir()
	put(t, filepath.Join(checkout, "manufactory", nativeVehicleFolder), "tug.yaml", nativeTugText)
	lookup, _ := manufactoryBeside(t, nil)
	cards, err := discoverNativeEvidence(t.Context(), checkout, lookup, "")
	if err != nil || len(vehicleIDs(cards)) != 0 {
		t.Fatalf("the old layout was read: %v, %v", vehicleIDs(cards), err)
	}
}

// TestNativeEvidenceRefusesWhenTheManufactoryIsNotFound
//
//	tests: discoverNativeEvidence, manufactoryLookup.where
//	behaviour: a go command that cannot find the manufactory, or finds nothing, stops discovery
//	added: 2026-12-11
func TestNativeEvidenceRefusesWhenTheManufactoryIsNotFound(t *testing.T) {
	runner := modelmocks.NewMockRunner(gomock.NewController(t))
	runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(), manufactoryCommand, gomock.Any()).
		Return(nil, errors.New("no module")).Times(1)
	tools := loopTools(func() (model.Runner, model.Opener) { return runner, nil })
	if _, err := discoverNativeEvidence(t.Context(), t.TempDir(), newManufactoryLookup(t.TempDir(), &tools), ""); err == nil ||
		!strings.Contains(err.Error(), "manufactory is not found") {
		t.Fatalf("a missing manufactory was not refused: %v", err)
	}
	empty := fixtureTools(t, "")
	if _, err := discoverNativeEvidence(t.Context(), t.TempDir(), newManufactoryLookup(t.TempDir(), &empty), ""); !errors.Is(err, errNoManufactory) {
		t.Fatalf("an empty answer was not refused: %v", err)
	}
}

// TestNativeEvidenceListsConstructorsWithoutAnyVehicles
//
//	tests: discoverNativeEvidence
//	behaviour: with the manufactory found, every constructor is listed and a missing collection is skipped
//	added: 2026-12-11
//	anti-test of: TestNativeEvidenceRefusesWhenTheManufactoryIsNotFound
func TestNativeEvidenceListsConstructorsWithoutAnyVehicles(t *testing.T) {
	// A broken implementation that refuses every lookup passes the
	// positive test and fails here.
	lookup, _ := manufactoryBeside(t, nil)
	cards, err := discoverNativeEvidence(t.Context(), t.TempDir(), lookup, filepath.Join(t.TempDir(), "absent"))
	if err != nil || !slices.ContainsFunc(cards, func(card nativeEvidence) bool { return card.Kind == nativeConstructor }) {
		t.Fatalf("constructors missing: %v", err)
	}
}

// TestNativeCollectionReadsScenesVehiclesAndSidecars
//
//	tests: nativeCollection, nativeCard, extendNativeCard, nativeSceneTerms, nativeText
//	behaviour: scenes, vehicles and sidecars become cards, and broken, huge or hidden files do not
//	added: 2026-12-11
func TestNativeCollectionReadsScenesVehiclesAndSidecars(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "tug.vehicle.yaml", nativeTugText)
	put(t, folder, "plain.yaml", nativeTugText)
	put(t, folder, "bay.yaml", nativeBayText)
	put(t, folder, "bay.native.yaml", "size_m: [1, 2, 3]\ntags: [dune]\nsummary: A bay\n")
	put(t, folder, "other.yaml", nativeBayText)
	put(t, folder, "other.native.yaml", "a: [")
	put(t, folder, "broken.yaml", "a: [")
	put(t, folder, "huge.yaml", "a: "+strings.Repeat("x", nativeCatalogBytes+10)+"\n")
	put(t, folder, ".hidden/bay.yaml", nativeBayText)
	put(t, folder, "closed.yaml", nativeBayText)
	if err := os.Chmod(filepath.Join(folder, "closed.yaml"), 0); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{"pebble": moduleName + "/domain/pebbles"}
	cards, err := nativeCollection(t.Context(), folder, "authored", kinds)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]nativeEvidence{}
	for _, card := range cards {
		found[card.ID] = card
	}
	bay := found["authored/bay"]
	if !slices.Equal(bay.SizeMetres, []float64{1, 2, 3}) || !slices.Contains(bay.Terms, "terrain") ||
		!slices.Contains(bay.Terms, "domain/pebbles") || bay.Summary != "A bay" {
		t.Fatalf("bay card %+v", bay)
	}
	if found["authored/vehicle/tug"].Kind != nativeVehicle || found["authored/vehicle/tug"].Domain != nativeVehicle {
		t.Fatalf("tug card %+v", found["authored/vehicle/tug"])
	}
	if found["authored/other"].Summary != "" || found["authored/other"].ID == "" {
		t.Fatalf("a bad sidecar changed its card: %+v", found["authored/other"])
	}
	for _, absent := range []string{"authored/plain", "authored/broken", "authored/huge", "authored/.hidden/bay", "authored/closed"} {
		if found[absent].ID != "" {
			t.Errorf("%s became a card", absent)
		}
	}
	if got := nativeText("a\x01b  c", 10); got != "ab c" {
		t.Errorf("control characters survived: %q", got)
	}
}

// TestNativeCollectionRefusesAnUnreadableCollection
//
//	tests: nativeCollection
//	behaviour: a collection that is a file, a cancelled walk and an unreadable folder each refuse
//	added: 2026-12-11
//	anti-test of: TestNativeCollectionReadsScenesVehiclesAndSidecars
func TestNativeCollectionRefusesAnUnreadableCollection(t *testing.T) {
	// A broken implementation that skips every problem passes the
	// positive test and returns no error here.
	file := t.TempDir()
	put(t, file, "plain", "not a folder")
	if _, err := nativeCollection(t.Context(), filepath.Join(file, "plain"), "authored", nil); err == nil {
		t.Error("a file was opened as a collection")
	}
	folder := t.TempDir()
	put(t, folder, "bay.yaml", nativeBayText)
	if _, err := nativeCollection(cancelledContext(t), folder, "authored", nil); !errors.Is(err, context.Canceled) {
		t.Error("a cancelled walk finished")
	}
	locked := t.TempDir()
	if err := os.Mkdir(filepath.Join(locked, "shut"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, locked, "shut/bay.yaml", nativeBayText)
	if err := os.Chmod(filepath.Join(locked, "shut"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(locked, "shut"), 0o700) })
	if _, err := nativeCollection(t.Context(), locked, "authored", nil); err == nil {
		t.Error("an unreadable folder was walked")
	}
}

// TestNativeCollectionStopsAtTheCatalogFileLimit
//
//	tests: nativeCollection
//	behaviour: a collection with more files than the limit is cut off without an error
//	added: 2026-12-11
func TestNativeCollectionStopsAtTheCatalogFileLimit(t *testing.T) {
	folder := t.TempDir()
	for index := range nativeCatalogFiles + 1 {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("n%04d.yaml", index)), []byte("a: b\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := nativeCollection(t.Context(), folder, "authored", nil); err != nil {
		t.Fatalf("a long collection was an error: %v", err)
	}
}

// TestNativeCollectionWithNoFolderGivesNothing
//
//	tests: nativeCollection
//	behaviour: an empty folder name and a missing folder give no cards and no error
//	added: 2026-12-11
//	anti-test of: TestNativeCollectionStopsAtTheCatalogFileLimit
func TestNativeCollectionWithNoFolderGivesNothing(t *testing.T) {
	// A broken implementation that counts files it never read passes
	// the positive test; one that errors on absence fails here.
	for _, directory := range []string{"", filepath.Join(t.TempDir(), "absent")} {
		cards, err := nativeCollection(t.Context(), directory, "authored", nil)
		if err != nil || cards != nil {
			t.Fatalf("%q gave %v, %v", directory, cards, err)
		}
	}
}

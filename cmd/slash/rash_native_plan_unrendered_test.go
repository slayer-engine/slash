package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nativeUnrenderedText is the harbor with a key Slayer reads and does not
// draw yet.
var nativeUnrenderedText = strings.Replace(nativeHarborText, "  set:\n",
	"  set:\n    assets:\n      house: {name: house, autogen: true}\n", 1)

// unrenderedHarbor is the harbor environment card, with the text given.
func unrenderedHarbor(t *testing.T, text string) nativeEvidence {
	t.Helper()
	collection := t.TempDir()
	put(t, collection, "civil.yaml", nativeVehicleText)
	put(t, collection, "island/harbor.yaml", text)
	return nativeEvidence{ID: "harbor", Kind: "set", Source: filepath.Join(collection, "island", "harbor.yaml")}
}

// TestNativeCompositionRefusesItemsSlayerCannotDraw
//
//	tests: executeNativePlan
//	behaviour: an environment holding a key Slayer reads and does not draw is refused by name
//	added: 2026-12-11
func TestNativeCompositionRefusesItemsSlayerCannotDraw(t *testing.T) {
	harbor := unrenderedHarbor(t, nativeUnrenderedText)
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, []nativeEvidence{harbor}, work)
	if err == nil || !strings.Contains(err.Error(), "cannot draw") || !strings.Contains(err.Error(), "autogen") {
		t.Fatalf("an undrawable item was accepted: %v", err)
	}
}

// TestNativeCompositionKeepsAnEnvironmentWithNothingUndrawn
//
//	tests: executeNativePlan
//	behaviour: the harbor without that key is composed and written
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionRefusesItemsSlayerCannotDraw
func TestNativeCompositionKeepsAnEnvironmentWithNothingUndrawn(t *testing.T) {
	// A broken implementation that refuses every environment passes the
	// positive test and fails here.
	harbor := unrenderedHarbor(t, nativeHarborText)
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := executeNativePlan(t.Context(), nativePlan{Environment: "harbor"}, []nativeEvidence{harbor}, work)
	if err != nil || len(raw) == 0 {
		t.Fatalf("the harbor was refused: %v", err)
	}
}

// TestNativeEnvironmentRefusesADestinationItCannotWrite
//
//	tests: copyNativeEnvironment
//	behaviour: a library that cannot be copied into the destination refuses the whole scene
//	added: 2026-12-11
func TestNativeEnvironmentRefusesADestinationItCannotWrite(t *testing.T) {
	collection := t.TempDir()
	put(t, collection, "civil.yaml", nativeVehicleText)
	put(t, collection, "island/harbor.yaml", nativeLibraryScene)
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("a file, not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := copyNativeEnvironment(t.Context(), filepath.Join(collection, "island", "harbor.yaml"), blocked); err == nil {
		t.Fatal("a destination that is a file took the library")
	}
}

// TestNativeEnvironmentCopiesIntoAFolder
//
//	tests: copyNativeEnvironment
//	behaviour: the same scene copied into a folder gives its text back
//	added: 2026-12-11
//	anti-test of: TestNativeEnvironmentRefusesADestinationItCannotWrite
func TestNativeEnvironmentCopiesIntoAFolder(t *testing.T) {
	// A broken implementation that refuses every destination passes the
	// positive test and fails here.
	collection := t.TempDir()
	put(t, collection, "civil.yaml", nativeVehicleText)
	put(t, collection, "island/harbor.yaml", nativeLibraryScene)
	raw, err := copyNativeEnvironment(t.Context(), filepath.Join(collection, "island", "harbor.yaml"), t.TempDir())
	if err != nil || len(raw) == 0 {
		t.Fatalf("copy failed: %v", err)
	}
}

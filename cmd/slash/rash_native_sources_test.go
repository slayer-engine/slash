package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// nativeLibraryScene is an environment that reads a vehicle library from
// the folder above it.
const nativeLibraryScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: waterfront
  setting: space
  light: none
  world: {unit: 1}
  film: {width: 64, height: 64, rays: 1}
  cameras:
    shore: {location: {at: [0, -40, 1]}, orientation: {look_at: [0, 0, 1]}}
  recipes:
    aircraft: {vehicle: {file: ../civil.yaml}}
  set:
    things:
      transport: {recipe: aircraft, east: 0, north: 0, seed: 1}
`

// TestNativeEnvironmentCarriesSiblingLibrariesThroughRelocation
//
//	tests: copyNativeEnvironment, relocateNativeRefs, nativeWithin
//	behaviour: a library beside the scene is copied in and the copy stays readable after the original moves
//	added: 2026-12-09
func TestNativeEnvironmentCarriesSiblingLibrariesThroughRelocation(t *testing.T) {
	collection := t.TempDir()
	sceneDir := filepath.Join(collection, "island")
	if err := os.Mkdir(sceneDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(collection, "civil.yaml"), []byte(nativeVehicleText), 0600); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(sceneDir, "harbor.yaml")
	if err := os.WriteFile(src, []byte(nativeLibraryScene), 0600); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	raw, err := copyNativeEnvironment(t.Context(), src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("../civil.yaml")) {
		t.Fatal("copied reference still points outside sketch")
	}
	if err := os.Rename(collection, collection+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Rename(collection+"-moved", collection) })
	got, err := set.DefaultReader().Read(filepath.Join(dst, "set.yaml"), raw)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := got.ProfileSources()
	if err != nil || len(sources) != 1 {
		t.Fatalf("copied source closure %v: %v", sources, err)
	}
	for path := range sources {
		if !nativeWithin(dst, path) {
			t.Fatalf("depends on external %s", path)
		}
	}
}

// TestNativeEnvironmentRefusesWhatItCannotCopyWhole
//
//	tests: copyNativeEnvironment
//	behaviour: a missing folder or file, an unreadable scene, a bad scene and a cancelled request refuse
//	added: 2026-12-11
//	anti-test of: TestNativeEnvironmentCarriesSiblingLibrariesThroughRelocation
func TestNativeEnvironmentRefusesWhatItCannotCopyWhole(t *testing.T) {
	// A broken implementation that copies whatever it is given passes
	// the positive test and fails here.
	folder := t.TempDir()
	put(t, folder, "bad.yaml", "scene: [")
	put(t, folder, "civil.yaml", nativeVehicleText)
	put(t, folder, "island/harbor.yaml", nativeLibraryScene)
	if _, err := copyNativeEnvironment(t.Context(), filepath.Join(folder, "absent", "x.yaml"), t.TempDir()); err == nil {
		t.Error("a scene in a missing folder was copied")
	}
	if _, err := copyNativeEnvironment(t.Context(), filepath.Join(folder, "missing.yaml"), t.TempDir()); err == nil {
		t.Error("a missing scene was copied")
	}
	if _, err := copyNativeEnvironment(t.Context(), filepath.Join(folder, "bad.yaml"), t.TempDir()); err == nil {
		t.Error("a scene that does not read was copied")
	}
	if _, err := copyNativeEnvironment(cancelledContext(t), filepath.Join(folder, "island", "harbor.yaml"), t.TempDir()); err == nil {
		t.Error("a cancelled request copied the library")
	}
	closed := t.TempDir()
	put(t, closed, "scene.yaml", nativeHarborScene)
	if err := os.Chmod(closed, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	if _, err := copyNativeEnvironment(t.Context(), filepath.Join(closed, "scene.yaml"), t.TempDir()); err == nil {
		t.Error("a folder that cannot be opened was copied")
	}
}

// nativeHarborScene is an environment with no outside files.
const nativeHarborScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: lone
  setting: space
  light: none
  world: {unit: 1}
  film: {width: 64, height: 64, rays: 1}
  cameras:
    shore: {location: {at: [0, -40, 1]}, orientation: {look_at: [0, 0, 1]}}
`

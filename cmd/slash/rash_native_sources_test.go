package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

func TestNativeEnvironmentCarriesSiblingLibrariesThroughRelocation(t *testing.T) {
	collection := t.TempDir()
	sceneDir := filepath.Join(collection, "island")
	if err := os.Mkdir(sceneDir, 0700); err != nil {
		t.Fatal(err)
	}
	vehicle, err := os.ReadFile("../../../manufactory/manufacture/vehicles/747-8.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(collection, "civil.yaml"), vehicle, 0600); err != nil {
		t.Fatal(err)
	}
	scene := []byte(`$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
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
`)
	src := filepath.Join(sceneDir, "harbor.yaml")
	if err := os.WriteFile(src, scene, 0600); err != nil {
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
	got, err := set.Read(filepath.Join(dst, "set.yaml"), raw)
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

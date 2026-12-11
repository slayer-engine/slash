package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNativeRegistryFollowsTheSourceAndSurvivesQueueing(t *testing.T) {
	catalog, checkout := t.TempDir(), t.TempDir()
	source := filepath.Join(catalog, "bay", "ocean.yaml")
	put(t, catalog, "bay/ocean.yaml", "example scene")
	put(t, checkout, nativeRegistryFile, "checkout registry")
	put(t, catalog, nativeRegistryFile, "artist registry")
	for _, tc := range []struct{ want, from string }{
		{"artist registry", catalog}, {"checkout registry", checkout},
	} {
		dir := t.TempDir()
		record, err := preserveNativeRegistry(source, catalog, checkout, dir)
		if err != nil || record == nil || record.Path != filepath.Join(tc.from, nativeRegistryFile) {
			t.Fatalf("registry %+v: %v", record, err)
		}
		local := filepath.Join(dir, nativeRegistryFile)
		raw, err := os.ReadFile(local)
		if err != nil || string(raw) != tc.want {
			t.Fatalf("carried %s: %v", raw, err)
		}
		input := renderSource{path: filepath.Join(dir, "rash.yaml")}
		if !slices.Contains(input.renderInputs(filepath.Join(dir, "snapshot.yaml")), local) {
			t.Fatal("registry missing from queued fingerprint")
		}
		if err := os.Remove(record.Path); err != nil {
			t.Fatal(err)
		}
	}
}

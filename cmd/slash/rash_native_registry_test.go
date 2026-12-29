package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestNativeRegistryFollowsTheSourceAndSurvivesQueueing
//
//	tests: preserveNativeRegistry, copyNativeRegistry
//	behaviour: the registry beside the source is carried into the sketch and joins the queued inputs
//	added: 2026-12-09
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
	dir := t.TempDir()
	if record, err := preserveNativeRegistry(source, catalog, checkout, dir); err != nil || record != nil {
		t.Fatalf("a missing registry was invented: %+v, %v", record, err)
	}
}

// TestNativeRegistryRefusesWhatItCannotCarryExactly
//
//	tests: copyNativeRegistry
//	behaviour: unreadable, irregular, unopenable, differing and unwritable registries each refuse
//	added: 2026-12-11
//	anti-test of: TestNativeRegistryFollowsTheSourceAndSurvivesQueueing
func TestNativeRegistryRefusesWhatItCannotCarryExactly(t *testing.T) {
	// A broken implementation that carries any registry it finds, or
	// overwrites a different one, passes the positive test and fails here.
	file := t.TempDir()
	put(t, file, "plain", "a file, not a folder")
	if _, err := copyNativeRegistry(filepath.Join(file, "plain", "below"), t.TempDir()); err == nil {
		t.Error("a path below a file was read")
	}
	irregular := t.TempDir()
	if err := os.Mkdir(filepath.Join(irregular, nativeRegistryFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := copyNativeRegistry(irregular, t.TempDir()); err == nil {
		t.Error("a folder was carried as a registry")
	}
	closed := t.TempDir()
	put(t, closed, nativeRegistryFile, "registry")
	if err := os.Chmod(filepath.Join(closed, nativeRegistryFile), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := copyNativeRegistry(closed, t.TempDir()); err == nil {
		t.Error("an unreadable registry was carried")
	}
	hidden := t.TempDir()
	put(t, hidden, nativeRegistryFile, "registry")
	if err := os.Chmod(hidden, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(hidden, 0o700) })
	if _, err := copyNativeRegistry(hidden, t.TempDir()); err == nil {
		t.Error("an unopenable folder was carried")
	}
	source := t.TempDir()
	put(t, source, nativeRegistryFile, "registry")
	different := t.TempDir()
	put(t, different, nativeRegistryFile, "another registry")
	if _, err := copyNativeRegistry(source, different); err == nil {
		t.Error("a differing registry was overwritten")
	}
	blocked := t.TempDir()
	if err := os.Mkdir(filepath.Join(blocked, nativeRegistryFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := copyNativeRegistry(source, blocked); err == nil {
		t.Error("a destination folder was read as a registry")
	}
	if _, err := copyNativeRegistry(source, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("an absent destination was written")
	}
	same := t.TempDir()
	put(t, same, nativeRegistryFile, "registry")
	if record, err := copyNativeRegistry(source, same); err != nil || record == nil {
		t.Errorf("an identical registry was refused: %v", err)
	}
}

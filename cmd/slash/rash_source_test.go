package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestRashWorkingSetKeepsRelativeSidecarsFromOriginal
//
//	tests: rememberSource, newWorkingDocument, readRenderSource
//	behaviour: a working copy with its source record resolves relative sidecars from the original
//	added: 2026-12-09
func TestRashWorkingSetKeepsRelativeSidecarsFromOriginal(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "authoring", "hatz-standing.yaml")
	working := filepath.Join(root, "session", sceneName)
	const profile = "hatz-standing-profiles.yaml"
	for _, name := range []string{filepath.Base(original), profile} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, filepath.Join("authoring", name), string(raw))
	}
	raw, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), "width: 64", "width: 96", 1)
	put(t, root, filepath.Join("session", sceneName), changed)
	if _, err := readRenderSource(working); err == nil {
		t.Fatal("a working copy without its source record unexpectedly found the relative sidecar")
	}
	if err := rememberSource(filepath.Dir(working), original); err != nil {
		t.Fatal(err)
	}
	downstream, err := newWorkingDocument(working, []byte(changed))
	if err != nil || downstream.Name() != original || string(downstream.Bytes()) != changed {
		t.Fatalf("a second refinement lost its source or edited bytes: %v", err)
	}
	draw, err := readRenderSource(working)
	if err != nil {
		t.Fatal(err)
	}
	if draw.path != original || string(draw.raw) != changed {
		t.Error("the final request lost the original base or current bytes")
	}
	if !slices.Contains(draw.renderInputs("snapshot.yaml"), filepath.Join(filepath.Dir(original), profile)) {
		t.Fatal("the final request did not fingerprint its relative profile")
	}
}

// TestRashRefusesInvalidSourceMetadata
//
//	tests: workingSource
//	behaviour: a relative source record is refused and an ordinary file is not given one
//	added: 2026-12-09
//	anti-test of: TestRashWorkingSetKeepsRelativeSidecarsFromOriginal
func TestRashRefusesInvalidSourceMetadata(t *testing.T) {
	root := t.TempDir()
	put(t, root, sourceRecord, `"../../another.yaml"`)
	if _, err := workingSource(filepath.Join(root, candidateFile)); err == nil {
		t.Fatal("assessment accepted relative source metadata")
	}
	ordinary := filepath.Join(root, "other.yaml")
	if got, err := workingSource(ordinary); err != nil || got != ordinary {
		t.Errorf("unrelated file used Rash source metadata: %q, %v", got, err)
	}
}

package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

// TestDelticStudySavesAPortableScene
//
//	tests: buildDelticStudy, saveGeneratedEngine
//	behaviour: a seven-sided study saves a scene that refers only to its own saved mechanism
//	added: 2026-12-09
func TestDelticStudySavesAPortableScene(t *testing.T) {
	const count = 7
	mechanism, source, err := buildDelticStudy(count)
	if err != nil {
		t.Fatal(err)
	}
	wants(t, string(source), fmt.Sprintf("%d-sided opposed-piston concept", count), generatedMechanismFile)
	path, err := saveGeneratedEngine(t.TempDir(), mechanism, source, []byte("{}\n"), []byte("{}\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := readRenderSource(path)
	if err != nil || len(checked.paths) != 2 || !slices.Contains(checked.paths, filepath.Join(filepath.Dir(path), generatedMechanismFile)) {
		t.Fatalf("the checked studio should refer to just its saved mechanism: %v, %v", checked.paths, err)
	}
}

// TestDelticStudyRefusesSidesOutsideTheSupportedRange
//
//	tests: buildDelticStudy
//	behaviour: a count of sides below or above the supported range gives an error and no files
//	added: 2026-12-11
//	anti-test of: TestDelticStudySavesAPortableScene
func TestDelticStudyRefusesSidesOutsideTheSupportedRange(t *testing.T) {
	const tooFew, tooMany = 2, 13 // chosen: one outside each end, three to twelve
	for _, count := range []int{tooFew, tooMany} {
		mechanism, scene, err := buildDelticStudy(count)
		if err == nil || mechanism != nil || scene != nil {
			t.Errorf("%d sides: %v, %d, %d bytes", count, err,
				len(mechanism), len(scene))
		}
	}
}

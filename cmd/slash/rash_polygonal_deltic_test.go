package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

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

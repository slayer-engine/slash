package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// renderFilm is a job that draws a film, with the outputs line given.
func renderFilm(outputs string) string {
	return "$schema: https://github.com/janearc/slayer/schemas/job-v1.json\n" +
		"scene: {smoke: 1}\nfps: 12\nduration: {value: 1, unit: s}\n" + outputs
}

// renderFilmPaths is the outputs that a final of the film job gives.
func renderFilmPaths(t *testing.T, outputs string) []string {
	t.Helper()
	folder := t.TempDir()
	put(t, folder, "film.yaml", renderFilm(outputs))
	draw, err := readRenderSource(filepath.Join(folder, "film.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	made, err := draw.prepare(filepath.Join(folder, "final.png"), finalRender, renderSize{})
	if err != nil {
		t.Fatal(err)
	}
	return made.outputs
}

// TestSlashFinalPutsFilmOutputsBesideTheTarget
//
//	tests: renderSource.prepare, renderSource.relocate, filmPaths
//	behaviour: a film final keeps the frames, movie and gif it asked for, and a bare film gets a movie
//	added: 2026-12-11
func TestSlashFinalPutsFilmOutputsBesideTheTarget(t *testing.T) {
	for _, trial := range []struct{ outputs, want string }{
		{"outputs: {gif: sample.gif, frames: frames}\n", "frames final.gif"},
		{"outputs: {movie: clip.mp4}\n", "final.mp4"},
		{"", "final.mp4"},
	} {
		var got []string
		for _, path := range renderFilmPaths(t, trial.outputs) {
			got = append(got, filepath.Base(path))
		}
		if strings.Join(got, " ") != trial.want {
			t.Errorf("outputs %q gave %v, want %q", trial.outputs, got, trial.want)
		}
	}
}

// TestSlashPreviewRefusesAFilmJob
//
//	tests: renderSource.prepare
//	behaviour: a preview of a film job is refused and points to final
//	added: 2026-12-11
//	anti-test of: TestSlashFinalPutsFilmOutputsBesideTheTarget
func TestSlashPreviewRefusesAFilmJob(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "film.yaml", renderFilm(""))
	draw, err := readRenderSource(filepath.Join(folder, "film.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = draw.prepare(filepath.Join(folder, "preview.png"), previewRender, renderSize{})
	if err == nil || !strings.Contains(err.Error(), "use final for films") {
		t.Fatalf("got %v", err)
	}
}

// TestSlashRenderSourceReadsASetFileAsAStill
//
//	tests: readRenderSource, renderSource.readSetInputs
//	behaviour: a plain set file is read as a still with no job document, and a job's set is followed
//	added: 2026-12-11
//	anti-test of: TestSlashRenderRefusesAnInvalidDocumentBeforeMakingARequest
func TestSlashRenderSourceReadsASetFileAsAStill(t *testing.T) {
	folder := t.TempDir()
	clay, err := os.ReadFile(filepath.Join("testdata", "clay-ball.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, folder, "clay-ball.yaml", string(clay))
	still, err := readRenderSource(filepath.Join(folder, "clay-ball.yaml"))
	if err != nil || still.document != nil || still.renderLane() != "tests" {
		t.Fatalf("still %+v, %v", still, err)
	}
	set := filepath.Join(folder, "clay-ball.yaml")
	put(t, folder, "job.yaml", strings.Replace(slashCheckJob, "scene: {smoke: 1}",
		"scene: {set: "+set+"}", 1))
	draw, err := readRenderSource(filepath.Join(folder, "job.yaml"))
	if err != nil || !slices.Contains(draw.paths, set) {
		t.Fatalf("paths %v, %v", draw.paths, err)
	}
}

// TestSlashRenderSourceRefusesSequencePlansAndUnreadableSets
//
//	tests: readRenderSource, renderSource.readSetInputs
//	behaviour: a sequence plan, a missing file, and a job whose set is absent or broken are refused
//	added: 2026-12-11
func TestSlashRenderSourceRefusesSequencePlansAndUnreadableSets(t *testing.T) {
	folder := t.TempDir()
	if _, err := readRenderSource(filepath.Join(folder, "missing.yaml")); err == nil {
		t.Error("a missing file was read")
	}
	put(t, folder, "plan.yaml",
		"$schema: https://github.com/janearc/slayer/schemas/sequence-v1.json\nshots: []\n")
	if _, err := readRenderSource(filepath.Join(folder, "plan.yaml")); err == nil ||
		!strings.Contains(err.Error(), "sequence plan") {
		t.Errorf("a sequence plan gave %v", err)
	}
	put(t, folder, "unknown.yaml", slashCheckJob+"no-such-field: 1\n")
	if _, err := readRenderSource(filepath.Join(folder, "unknown.yaml")); err == nil {
		t.Error("a job with an unknown field was read")
	}
	put(t, folder, "copy/"+edits.SceneFile, "scene: {}\n")
	put(t, folder, "copy/"+sourceRecord, "7")
	if _, err := readRenderSource(filepath.Join(folder, "copy", edits.SceneFile)); err == nil {
		t.Error("a working copy with a bad record was read")
	}
	for name, content := range map[string]string{"absent.yaml": "", "broken.yaml": "{{ not a set"} {
		set := filepath.Join(folder, "set-"+name)
		if content != "" {
			put(t, folder, "set-"+name, content)
		}
		put(t, folder, name, strings.Replace(slashCheckJob, "scene: {smoke: 1}",
			"scene: {set: "+set+"}", 1))
		if _, err := readRenderSource(filepath.Join(folder, name)); err == nil {
			t.Errorf("%s was read", name)
		}
	}
}

// TestSlashRenderSourceTakesASetFileAndAJobWhoseSetIsFound
//
//	tests: readRenderSource
//	behaviour: a job whose set is a real file is read with that set among its inputs
//	added: 2026-12-11
//	anti-test of: TestSlashRenderSourceRefusesSequencePlansAndUnreadableSets
func TestSlashRenderSourceTakesASetFileAndAJobWhoseSetIsFound(t *testing.T) {
	folder := t.TempDir()
	clay, err := os.ReadFile(filepath.Join("testdata", "clay-ball.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, folder, "set.yaml", string(clay))
	set := filepath.Join(folder, "set.yaml")
	put(t, folder, "job.yaml", strings.Replace(slashCheckJob, "scene: {smoke: 1}",
		"scene: {set: "+set+"}", 1))
	draw, err := readRenderSource(filepath.Join(folder, "job.yaml"))
	if err != nil || !slices.Contains(draw.renderInputs(filepath.Join(folder, "source.yaml")), set) {
		t.Fatalf("inputs %v, %v", draw.paths, err)
	}
}

// TestSlashRenderInputsStayMinimalWithoutASetOrManifest
//
//	tests: renderSource.renderInputs
//	behaviour: with no original path only the snapshot and sidecars are listed, once each
//	added: 2026-12-11
//	anti-test of: TestSlashRenderPinsSetAndRelativeProfileFromTheJobDirectory
func TestSlashRenderInputsStayMinimalWithoutASetOrManifest(t *testing.T) {
	snapshot := filepath.Join(t.TempDir(), "source.yaml")
	side := filepath.Join(t.TempDir(), "side.yaml")
	draw := renderSource{paths: []string{side, side}}
	if got := draw.renderInputs(snapshot); !slices.Equal(got, slices.Sorted(slices.Values([]string{snapshot, side}))) {
		t.Fatalf("inputs %v", got)
	}
	folder := t.TempDir()
	put(t, folder, nativeRegistryFile, "sources: []\n")
	original := filepath.Join(folder, "scene.yaml")
	draw = renderSource{path: original, paths: []string{original}}
	got := draw.renderInputs(snapshot)
	if slices.Contains(got, original) || !slices.Contains(got, filepath.Join(folder, nativeRegistryFile)) {
		t.Fatalf("inputs %v", got)
	}
}

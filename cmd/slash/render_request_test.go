package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const slashCheckJob = `$schema: https://github.com/janearc/slayer/schemas/job-v1.json
scene: {smoke: 1}
renderer: cpu
film: {width: 160, height: 90, rays: 1}
at: {value: 0, unit: s}
outputs:
  picture: prior.png
  raw: prior.pfm
`

func TestSlashPreviewUsesFreshPathsAndBoundedDimensions(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "source.yaml")
	put(t, folder, "source.yaml", slashCheckJob)
	draw, err := readRenderSource(file)
	if err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(folder, "preview.png")
	made, err := draw.prepare(png, previewRender, renderSize{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(made.flags, []string{"--width", "320", "--height", "180", "--rays", "2"}) ||
		!reflect.DeepEqual(made.outputs, []string{png}) || made.lane != "tests" {
		t.Fatalf("unexpected preview: %#v", made)
	}
	if strings.Contains(string(made.source), "prior.") {
		t.Fatalf("preview retained authored output paths: %s", made.source)
	}
}

func TestSlashFinalPreservesAuthoredQualityAndMovesAllOutputs(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "source.yaml", strings.Replace(slashCheckJob, "renderer: cpu", "renderer: gpu-native", 1))
	draw, err := readRenderSource(filepath.Join(folder, "source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	png, pfm := filepath.Join(folder, "final.png"), filepath.Join(folder, "final.pfm")
	made, err := draw.prepare(png, finalRender, renderSize{})
	if err != nil {
		t.Fatal(err)
	}
	if len(made.flags) != 0 || made.lane != "gpu" || !slices.Equal(made.outputs, []string{png, pfm}) {
		t.Fatalf("unexpected final: %#v", made)
	}
	if strings.Contains(string(made.source), "prior.") || !strings.Contains(string(made.source), "rays: 1") {
		t.Fatalf("final changed quality or retained old paths: %s", made.source)
	}
}

func TestSlashRenderRefusesAnInvalidDocumentBeforeMakingARequest(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "source.yaml", "this is: [")
	if _, err := readRenderSource(filepath.Join(folder, "source.yaml")); err == nil {
		t.Fatal("invalid document accepted")
	}
}

func TestSlashRenderPinsSetAndRelativeProfileFromTheJobDirectory(t *testing.T) {
	root := t.TempDir()
	const setFixture = "hatz-standing.yaml"
	const profileFixture = "hatz-standing-profiles.yaml"
	for _, name := range []string{setFixture, profileFixture} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, filepath.Join("authoring", name), string(raw))
	}
	file := filepath.Join(root, "authoring", "scene.job.yaml")
	put(t, root, "authoring/scene.job.yaml", strings.Replace(slashCheckJob,
		"scene: {smoke: 1}", "scene: {set: "+setFixture+"}", 1))
	draw, err := readRenderSource(file)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(root, "render", "source.yaml")
	want := []string{filepath.Join(root, "authoring", profileFixture),
		filepath.Join(root, "authoring", setFixture), snapshot}
	if got := draw.renderInputs(snapshot); !slices.Equal(got, want) {
		t.Errorf("fingerprinted paths %v, want %v", got, want)
	}
}

func TestSlashRenderStatusSelectsOnlyTheRequestedJob(t *testing.T) {
	const rows = `{"jobs":[{"sequence":1,"state":"succeeded"},{"sequence":2,"state":"failed","result":{"reason":"stale"}}]}`
	status, err := receiptFor([]byte(rows), 2)
	if err != nil || status.State != "failed" || status.Result.Reason != "stale" {
		t.Errorf("read status %+v, error %v", status, err)
	}
	if _, err := receiptFor([]byte(rows), 3); err == nil {
		t.Error("an unknown job was accepted")
	}
}

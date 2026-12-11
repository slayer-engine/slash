package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/janearc/puzzlemouth/yamlfile"
	"github.com/slayer-engine/slayer/job"
	"github.com/slayer-engine/slayer/set"
	yaml "gopkg.in/yaml.v3"
)

const slashJobSchema = "https://github.com/janearc/slayer/schemas/job-v1.json"

// renderMode selects the authored settings or a bounded still preview.
type renderMode string

const (
	previewRender renderMode = "preview"
	finalRender   renderMode = "final"
)

// renderSize is an optional preview size already chosen by a caller.
type renderSize struct{ width, height, rays int }

// renderSource holds one checked input and the bytes to freeze for workers.
type renderSource struct {
	path     string
	raw      []byte
	document map[string]any
	job      job.Job
	scene    set.Set
	paths    []string
}

// renderPlan is the private snapshot and the corresponding worker request.
type renderPlan struct {
	source         []byte
	flags, outputs []string
	lane           string
	cpuWorkers     string
}

// readRenderSource checks one set or job with Slayer's readers.
func readRenderSource(path string) (renderSource, error) {
	original, err := workingSource(path)
	if err != nil {
		return renderSource{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return renderSource{}, err
	}
	var document map[string]any
	if err := yamlfile.Read(path, raw, &document); err != nil {
		return renderSource{}, err
	}
	const sequenceSchema = "https://github.com/janearc/slayer/schemas/sequence-v1.json"
	var checked job.Job
	switch document["$schema"] {
	case slashJobSchema:
		checked, err = job.ReadSource(original, raw)
	case sequenceSchema:
		return renderSource{}, fmt.Errorf("%s is a sequence plan; give a set or job", path)
	default:
		checked, err = job.StillFrom(original, raw)
		document = nil
	}
	if err != nil {
		return renderSource{}, err
	}
	draw := renderSource{path: original, raw: raw, document: document, job: checked}
	if err := draw.readSetInputs(); err != nil {
		return renderSource{}, err
	}
	return draw, nil
}

// readSetInputs collects the set's sidecars even where the original job
// defers loading its set until the worker starts drawing.
func (draw *renderSource) readSetInputs() error {
	for _, path := range draw.job.Inputs() {
		draw.paths = append(draw.paths, path)
	}
	if scene, found := draw.job.ImportedSet(); found {
		draw.scene = scene
		return nil
	}
	path, found := draw.job.Scene().Set()
	if !found {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	wrapped, err := job.StillFrom(path, raw)
	if err != nil {
		return err
	}
	draw.scene, _ = wrapped.ImportedSet()
	for _, input := range wrapped.Inputs() {
		draw.paths = append(draw.paths, input)
	}
	return nil
}

// renderLane selects the Azazel lane from the effective Slayer renderer.
func (draw renderSource) renderLane() string {
	renderer, explicit := draw.job.Renderer()
	if !explicit {
		renderer = draw.scene.Renderer()
	}
	if renderer == "" || renderer == "cpu" {
		return "tests"
	}
	return "gpu"
}

// previewFlags fits the job's film or the set's film to the preview box.
func (draw renderSource) previewFlags(size renderSize) []string {
	if size.width == 0 {
		film := draw.job.Film()
		width, hasWidth := film.Width()
		height, hasHeight := film.Height()
		if setFilm, said := draw.scene.Film(); said {
			setWidth, setHeight, _ := setFilm.Size()
			if !hasWidth {
				width = setWidth
			}
			if !hasHeight {
				height = setHeight
			}
		}
		size.width, size.height = fitFilm(float64(width), float64(height))
		size.rays = previewRays
	}
	return []string{"--width", strconv.Itoa(size.width), "--height",
		strconv.Itoa(size.height), "--rays", strconv.Itoa(size.rays)}
}

// prepare places each output under the fresh render folder. A set has
// no output paths, so it keeps its exact bytes and gets a single --out.
func (draw renderSource) prepare(target string, mode renderMode,
	size renderSize) (renderPlan, error) {
	made := renderPlan{source: draw.raw, lane: draw.renderLane()}
	if mode == previewRender {
		if !draw.job.Clock().Still() {
			return renderPlan{}, fmt.Errorf("%s is a film job; use final for films", draw.path)
		}
		made.flags = draw.previewFlags(size)
	}
	if draw.document == nil {
		made.flags = append(made.flags, "--out", target)
		made.outputs = []string{target}
		return made, nil
	}
	return draw.relocate(made, target, mode)
}

// relocate replaces the output destinations while retaining the job's
// authored camera, timing and final quality. Preview keeps only its PNG.
func (draw renderSource) relocate(made renderPlan, target string,
	mode renderMode) (renderPlan, error) {
	paths := map[string]string{}
	if draw.job.Clock().Still() {
		paths["picture"] = target
		if _, hasRaw := draw.job.Outputs().Raw(); hasRaw && mode == finalRender {
			paths["raw"] = strings.TrimSuffix(target, filepath.Ext(target)) + ".pfm"
		}
	} else {
		paths = filmPaths(draw.job.Outputs(), filepath.Dir(target))
	}
	for _, name := range []string{"picture", "raw", "frames", "movie", "gif"} {
		if path := paths[name]; path != "" {
			made.outputs = append(made.outputs, path)
		}
	}
	document := make(map[string]any, len(draw.document))
	for name, value := range draw.document {
		document[name] = value
	}
	document["outputs"] = paths
	if mode == previewRender {
		if film, ok := document["film"].(map[string]any); ok {
			preview := make(map[string]any, len(film))
			for name, value := range film {
				preview[name] = value
			}
			delete(preview, "samples")
			document["film"] = preview
		}
	}
	var err error
	made.source, err = yaml.Marshal(document)
	return made, err
}

// filmPaths preserves the film's requested output types. Slayer's
// default for a film that names no output is an MP4.
func filmPaths(outputs job.Outputs, folder string) map[string]string {
	paths := map[string]string{}
	if _, asked := outputs.Frames(); asked {
		paths["frames"] = filepath.Join(folder, "frames")
	}
	if _, asked := outputs.Movie(); asked {
		paths["movie"] = filepath.Join(folder, "final.mp4")
	}
	if _, asked := outputs.GIF(); asked {
		paths["gif"] = filepath.Join(folder, "final.gif")
	}
	if len(paths) == 0 {
		paths["movie"] = filepath.Join(folder, "final.mp4")
	}
	return paths
}

// renderInputs orders the fingerprinted inputs and uses the frozen
// document itself for a set whose original path may be edited later.
func (draw renderSource) renderInputs(snapshot string) []string {
	paths := []string{snapshot}
	if draw.path != "" {
		manifest := filepath.Join(filepath.Dir(draw.path), nativeRegistryFile)
		if info, err := os.Stat(manifest); err == nil && info.Mode().IsRegular() {
			paths = append(paths, manifest)
		}
	}
	for _, path := range draw.paths {
		if path != draw.path {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

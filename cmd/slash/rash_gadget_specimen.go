package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
)

// These specimens have their own authored sets with established cameras.
var authoredGadgetSets = map[string]string{
	"ge-lm2500":                    "session/testdata/propulsion/ge-lm2500.yaml",
	"napier-deltic":                "session/testdata/propulsion/napier-deltic.yaml",
	"nissan-l28e":                  "set/testdata/propulsion/nissan-l28e.yaml",
	"nhra-top-fuel-500":            "session/testdata/propulsion/nhra-top-fuel-500.yaml",
	"shvetsov-ash-73tk-power-unit": "set/testdata/propulsion/shvetsov-ash-73tk-power-unit.yaml",
	"mutsu":                        "set/testdata/propulsion/mutsu.yaml",
}

var embeddedGearbox = gadgetSpecimen{ID: "planetary-gearbox", Title: "Fixed-ring planetary reduction",
	file: "propulsion/libraries/planetary-stage-study.yaml"}

// saveCatalogueSpecimen prefers an authored set when the checkout provides it.
// A native profile in the binary needs only a framing scene and its libraries.
func saveCatalogueSpecimen(checkout, renders, words string, item gadgetSpecimen) (string, error) {
	if selected := authoredGadgetSets[item.ID]; selected != "" {
		if _, err := os.Stat(filepath.Join(checkout, selected)); err == nil {
			return saveAuthoredGadgetSet(checkout, renders, words, selected)
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return saveEmbeddedGadget(renders, words, item)
}

// readGadgetProfile retains only the assets the native reader actually opens.
func readGadgetProfile(item gadgetSpecimen) (map[string][]byte, maths.Box, error) {
	assets := manufacture.GadgetAssemblyAssets()
	raw, err := fs.ReadFile(assets, item.file)
	if err != nil {
		return nil, maths.Box{}, err
	}
	files := map[string][]byte{item.file: raw}
	kind, err := manufacture.ReadGadgetAssemblyWithLibraries(item.file, raw, "assembled", func(name string) ([]byte, error) {
		selected := path.Join(path.Dir(item.file), name)
		data, err := fs.ReadFile(assets, selected)
		if err == nil {
			files[selected] = data
		}
		return data, err
	})
	if err != nil {
		return nil, maths.Box{}, err
	}
	provider, err := manufacture.GadgetAssemblyProvider(kind)
	if err != nil {
		return nil, maths.Box{}, err
	}
	geometry, err := provider.MountsAndBounds(0, 0)
	if err != nil {
		return nil, maths.Box{}, err
	}
	if !geometry.BoundKnown {
		return nil, maths.Box{}, fmt.Errorf("%s has no checked bounds for an opening camera", item.Title)
	}
	return files, geometry.Bounds, nil
}

// saveEmbeddedGadget copies a bundled gadget specimen and its assets into the render area.
func saveEmbeddedGadget(renders, words string, item gadgetSpecimen) (_ string, err error) {
	files, bounds, err := readGadgetProfile(item)
	if err != nil {
		return "", err
	}
	scene, err := frameGadgetSpecimen(item, bounds)
	if err != nil {
		return "", err
	}
	const setFile = "specimen.set.yaml"
	files[setFile] = scene
	folder, err := newRenderFolder(renders, true, "gadget")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	origin := gadgetSketchOrigin{Request: words, Source: path.Join("manufactory", "manufacture", item.file), Files: map[string]string{}}
	for local, raw := range files {
		target := filepath.Join(folder, filepath.FromSlash(local))
		if err := os.MkdirAll(filepath.Dir(target), folderMode); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, raw, fileMode); err != nil {
			return "", err
		}
		origin.Files[local] = fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	setPath := filepath.Join(folder, setFile)
	if _, err := readRenderSource(setPath); err != nil {
		return "", fmt.Errorf("check the framed specimen: %w", err)
	}
	if err := writeGadgetOrigin(setPath, origin); err != nil {
		return "", err
	}
	return setPath, nil
}

// frameGadgetSpecimen builds a viewing scene around the existing native geometry.
func frameGadgetSpecimen(item gadgetSpecimen, box maths.Box) ([]byte, error) {
	x, y, z := box.Max.X-box.Min.X, box.Max.Y-box.Min.Y, box.Max.Z-box.Min.Z
	diameter := math.Hypot(math.Hypot(x, y), z)
	if !(diameter > 0) || math.IsInf(diameter, 0) || x < 0 || y < 0 || z < 0 {
		return nil, fmt.Errorf("%s has invalid authored bounds", item.Title)
	}
	centre := box.Min.Add(box.Max).Scale(0.5)
	eye := centre.Add(maths.V(0.8, -1.55, 0.68).Scale(diameter))
	return fmt.Appendf(nil, specimenStudio, item.Title, eye.X, eye.Y, eye.Z,
		centre.X, centre.Y, centre.Z, item.file), nil
}

const specimenStudio = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: %q
  setting: space
  light: none
  seed: 1
  film: {width: 840, height: 620, rays: 2, wide: 45, exposure: 1.16}
  cameras:
    display:
      location: {at: [%g, %g, %g]}
      orientation: {look_at: [%g, %g, %g]}
  recipes:
    specimen: {gadget-assembly: {file: %q, component: assembled}}
  set:
    things:
      specimen: {recipe: specimen, seed: 1, complexity: quick, east: 0, north: 0}
  world:
    unit: 1
    suns:
      key:
        toward: [-1.4, -1.1, 2.5]
        colour: {srgb_linear: [1.9, 1.73, 1.57]}
        source: eye
      fill:
        toward: [1, -0.9, 1.3]
        colour: {srgb_linear: [0.78, 0.92, 1.13]}
        source: eye
    sky:
      horizon: {srgb_linear: [0.083, 0.095, 0.118]}
      zenith: {srgb_linear: [0.083, 0.095, 0.118]}
      ground: {srgb_linear: [0.083, 0.095, 0.118]}
      source: eye
`

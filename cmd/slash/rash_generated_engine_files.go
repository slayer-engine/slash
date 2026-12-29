package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const generatedMechanismFile = "engine.mechanism.yaml"

const generatedEngineStudio = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: %q
  setting: space
  light: none
  seed: 1
  film: {width: 680, height: 480, wide: 40, rays: 2, exposure: 1.12}
  cameras:
    studio:
      location: {at: [%.9g, %.9g, %.9g]}
      orientation: {look_at: [%.9g, %.9g, %.9g]}
  recipes:
    %q: {gadget-assembly: {file: %s, component: assembled}}
  set:
    things:
      %q: {recipe: %q, seed: 1, complexity: quick, east: 0, north: 0}
  world:
    unit: 1
    suns:
      key: {toward: [-1.3, 1.1, 2.4], colour: {srgb_linear: [1.8, 1.62, 1.43]}, source: eye}
      fill: {toward: [1.2, -0.7, 1.6], colour: {srgb_linear: [0.85, 0.95, 1.14]}, source: eye}
    sky:
      horizon: {srgb_linear: [0.083, 0.095, 0.118]}
      zenith: {srgb_linear: [0.083, 0.095, 0.118]}
      ground: {srgb_linear: [0.083, 0.095, 0.118]}
      source: eye
`

// sceneBuilder builds the studio set that frames a generated engine. It is
// an interface so a test can have the builder refuse, which the real one
// does only for points no study makes.
type sceneBuilder interface {
	// Scene is the studio set titled title, placing the recipe named
	// placement, seen from camera and looking at lookAt.
	Scene(title, placement string, camera, lookAt [3]float64) ([]byte, error)
}

// studioSceneBuilder is the scene builder the engine studies use.
type studioSceneBuilder struct{}

// Scene is generatedEngineScene.
func (studioSceneBuilder) Scene(title, placement string, camera,
	lookAt [3]float64) ([]byte, error) {
	return generatedEngineScene(title, placement, camera, lookAt)
}

// engineScenes builds the scene of every engine study. A test swaps in a
// generated mock and puts this one back when it ends.
var engineScenes sceneBuilder = studioSceneBuilder{}

// generatedEngineScene keeps the portable studio and mechanism reference
// identical across generated engine sketches. Camera arrays are authored
// east, north and up, in metres.
func generatedEngineScene(title, placement string, camera, lookAt [3]float64) ([]byte, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(placement) == "" || camera == lookAt {
		return nil, fmt.Errorf("the engine studio needs a title, placement and a camera aimed at a distinct point")
	}
	for _, point := range [][3]float64{camera, lookAt} {
		for _, axis := range point {
			if math.IsNaN(axis) || math.IsInf(axis, 0) {
				return nil, fmt.Errorf("the engine studio camera points must be finite")
			}
		}
	}
	return []byte(fmt.Sprintf(generatedEngineStudio, title,
		camera[0], camera[1], camera[2], lookAt[0], lookAt[1], lookAt[2],
		placement, generatedMechanismFile, placement, placement)), nil
}

// inlineEngineScene builds the set that displays the generated inline engine.
func inlineEngineScene(design inlineEngineDesign) ([]byte, error) {
	bore := engineMillimetres(design.Bore)
	span := float64(design.Cylinders-1)*engineMillimetres(design.Pitch) + bore
	low := -.7 * bore // the flywheel rim below the shaft
	high := engineMillimetres(design.Rod) + engineMillimetres(design.Stroke)/2 + .45*bore
	center := (low + high) / 2
	distance := max(.60, 2.2*max(span, high-low))
	return generatedEngineScene("Generated inline piston engine study", "inline-engine",
		[3]float64{distance * .48, -distance * .82, center + distance*.54},
		[3]float64{0, 0, center})
}

// saveGeneratedEngine exposes a new folder only after the regular set
// reader resolves and checks the generated relative mechanism.
func saveGeneratedEngine(renders string, mechanism, scene, choices, provenance []byte) (_ string, err error) {
	return saveEnginePacket(renders, mechanism, scene, "model-choice.json", choices, provenance)
}

// saveEnginePacket writes the checked mechanism, scene and authoring records together.
func saveEnginePacket(renders string, mechanism, scene []byte, choiceFile string, choices, provenance []byte) (_ string, err error) {
	folder, err := newRenderFolder(renders, true, "engine")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	const sceneName = "engine.set.yaml"
	for name, data := range map[string][]byte{
		generatedMechanismFile:   mechanism,
		sceneName:                scene,
		choiceFile:               choices,
		"engine-provenance.json": provenance,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), data, fileMode); err != nil {
			return "", err
		}
	}
	path := filepath.Join(folder, sceneName)
	if _, err := readRenderSource(path); err != nil {
		return "", fmt.Errorf("check the generated engine set: %w", err)
	}
	return path, nil
}

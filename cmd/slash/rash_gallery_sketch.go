package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/job"
	"mvdan.cc/sh/v3/interp"
)

const (
	galleryLibraryFile = "gallery-mounts.yaml"
	// galleryLibraryFolder is where the assets repository keeps the
	// gallery mounts, under its root.
	galleryLibraryFolder = "models/built/mounts/gallery"
	// galleryLibrarySource is the library's path under the assets root,
	// as the receipt records it.
	galleryLibrarySource = galleryLibraryFolder + "/" + galleryLibraryFile
	// galleryAssetsKey is the settings key that names the assets checkout.
	galleryAssetsKey    = "assets"
	gallerySetFile      = "gallery-display.set.yaml"
	galleryBeforeFile   = "gallery-before.set.yaml"
	galleryAssemblyFile = "gallery-display.assembly.yaml"
	galleryName         = "gallery-display"
	galleryView         = "assembled"
	galleryPlinth       = "plinth"
	galleryLabel        = "label"
	galleryPlinthStock  = "gallery-plinth"
	galleryLabelStock   = "curatorial-label"
	galleryPart         = `(?:(?:a|an|the) )?(gallery plinth|plinth|curatorial label|label) (?:on|to) (?:the )?(left|right)`
)

var galleryRequest = regexp.MustCompile(`^(?:(?:gadget|gallery) )?display (?:with|using|of) ` + galleryPart + ` (?:and|with) ` + galleryPart + `$`)

// gallerySubject identifies the two-stock request and its intended left part.
func gallerySubject(words string) (left string, display bool) {
	name := gadgetSubject(words)
	parts := galleryRequest.FindStringSubmatch(name)
	if parts == nil {
		return "", dispatch.Mentions(name, "gadget display", "gallery display") ||
			dispatch.Mentions(name, "display") && dispatch.Mentions(name, "gallery plinth", "curatorial label")
	}
	first := galleryID(parts[1])
	second := galleryID(parts[3])
	if first == second || parts[2] == parts[4] {
		return "", true
	}
	if parts[2] == "left" {
		return first, true
	}
	return second, true
}

// galleryID translates the accepted names to the native instance IDs.
func galleryID(name string) string {
	if name == "gallery plinth" || name == galleryPlinth {
		return galleryPlinth
	}
	return galleryLabel
}

const galleryInstruction = `Compose one small museum display in Slayer. Return exactly one JSON object and no other text.
Use name "gallery-display", view "assembled", and exactly two parts. The ID "plinth" uses template "gallery-plinth". The ID "label" uses template "curatorial-label". Each part has exactly id, template and at, with at an array of three numbers in metres.
Choose each part's x coordinate on its requested side as seen by the viewer. Left is negative and right is positive. Choose absolute x between 0.12 and 0.32. Write zero for y and z. The two parts go on opposite sides. Follow the request for which part is on which side.
For example, a label on the left and a plinth on the right could be {"name":"gallery-display","view":"assembled","parts":[{"id":"label","template":"curatorial-label","at":[-0.20,0,0]},{"id":"plinth","template":"gallery-plinth","at":[0.19,0,0]}]}.`

// galleryReply is the narrow two-part layout sent back by the local model.
type galleryReply struct {
	Name  string             `json:"name"`
	View  string             `json:"view"`
	Parts []galleryReplyPart `json:"parts"`
}

type galleryReplyPart struct {
	ID       string     `json:"id"`
	Template string     `json:"template"`
	At       []*float64 `json:"at"`
}

// galleryInstance is the checked native assembly representation.
type galleryInstance struct {
	ID  string     `json:"id"`
	Use string     `json:"use"`
	At  [3]float64 `json:"at"`
}

// galleryParts checks the exact wire and the placement named by the artist.
func galleryParts(raw string, left string) ([]galleryInstance, error) {
	var reply galleryReply
	if err := jsonv2.Unmarshal([]byte(raw), &reply, jsonv2.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("the gallery model reply needs the exact layout JSON: %w", err)
	}
	if reply.Name != galleryName || reply.View != galleryView || len(reply.Parts) != 2 {
		return nil, fmt.Errorf("the gallery reply needs one assembled display with exactly two parts")
	}
	want := map[string]string{galleryPlinth: galleryPlinthStock, galleryLabel: galleryLabelStock}
	parts := make([]galleryInstance, 0, 2)
	for _, part := range reply.Parts {
		if want[part.ID] == "" || want[part.ID] != part.Template {
			return nil, fmt.Errorf("the gallery reply must pair plinth and label with their exact stock templates")
		}
		delete(want, part.ID)
		if err := checkGalleryPlace(part, left); err != nil {
			return nil, err
		}
		parts = append(parts, galleryInstance{ID: part.ID, Use: part.Template,
			At: [3]float64{*part.At[0], 0, 0}})
	}
	return parts, nil
}

// checkGalleryPlace confines each stock part to its requested floor position.
func checkGalleryPlace(part galleryReplyPart, left string) error {
	if len(part.At) != 3 || part.At[0] == nil || part.At[1] == nil || part.At[2] == nil {
		return fmt.Errorf("the gallery position of %s needs three numbers", part.ID)
	}
	x, y, z := *part.At[0], *part.At[1], *part.At[2]
	if (x < 0) != (part.ID == left) {
		return fmt.Errorf("the gallery model placed %s on the wrong side", part.ID)
	}
	if math.Abs(x) < 0.12 || math.Abs(x) > 0.32 || y != 0 || z != 0 {
		return fmt.Errorf("the gallery position of %s is outside the display bounds", part.ID)
	}
	return nil
}

// buildGallery asks the configured local model for one constrained layout.
func buildGallery(ctx context.Context, renders string, here interp.HandlerContext,
	settings slayerconfig.Settings, words, left string) (path, note string, err error) {
	if settings.Assets == "" {
		return "", "", fmt.Errorf("the gallery library is read from the assets "+
			"checkout, and the settings have no %s key; it needs a line %q",
			galleryAssetsKey, galleryAssetsKey+" /absolute/path/to/the/assets/checkout")
	}
	if !filepath.IsAbs(renders) {
		return "", "", fmt.Errorf("set an absolute renders path with %s or the renders key", renderHomeVariable)
	}
	target, err := authorTarget(here.Dir, rashLocal, settings)
	if err != nil {
		return "", "", err
	}
	chat := rashSession{target: target, model: newModeller(target),
		readier: localReadier{directory: here.Dir}, out: here.Stderr}
	if err := chat.ready(ctx); err != nil {
		return "", "", err
	}
	reply, err := chat.model.Complete(ctx, galleryInstruction, words)
	if err != nil {
		return "", "", err
	}
	parts, err := galleryParts(reply, left)
	if err != nil {
		return "", "", err
	}
	path, err = saveGallery(settings.Assets, renders, words, target.model, reply, parts)
	return path, "Placed the gallery parts with " + safeRashText(target.model, false) + ".", err
}

const galleryScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: Gallery display
  setting: space
  light: none
  seed: 1
  film: {width: 640, height: 480, rays: 2, wide: 45, exposure: 1.16}
  cameras:
    front:
      location: {at: [0, -1.12, 0.48]}
      orientation: {look_at: [0, 0, 0.015]}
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

const galleryPlacement = `  recipes:
    display: {gadget-assembly: {file: gallery-display.assembly.yaml, component: assembled}}
  set:
    things:
      display: {recipe: display, seed: 1, complexity: quick, east: 0, north: 0}
`

// saveGallery writes the portable source closure and rechecks both scenes.
// The library is read from the assets checkout the settings name.
func saveGallery(assets, renders, words, model, reply string,
	parts []galleryInstance) (_ string, err error) {
	library, err := os.ReadFile(filepath.Join(assets, galleryLibrarySource))
	if err != nil {
		return "", fmt.Errorf("read the gallery library from the %s key %s: %w",
			galleryAssetsKey, assets, err)
	}
	assembly, err := json.MarshalIndent(map[string]any{
		"version": "gadget-assembly/v1", "name": galleryName, "title": "Gallery display",
		"sources":        []string{"https://github.com/janearc/slayer"},
		"geometry-notes": "Two authored gallery templates at validated local model placements.",
		"drives":         map[string]any{"display-driver": map[string]float64{"hz": 1}},
		"libraries":      []string{galleryLibraryFile}, "parts": parts,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	folder, err := newRenderFolder(renders, true, "gallery")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	files := map[string][]byte{galleryLibraryFile: library, galleryAssemblyFile: assembly,
		galleryBeforeFile: []byte(galleryScene), gallerySetFile: []byte(galleryScene + galleryPlacement),
		"model-reply.json": []byte(reply)}
	digests := make(map[string]string, len(files))
	for file, raw := range files {
		if err := os.WriteFile(filepath.Join(folder, file), raw, fileMode); err != nil {
			return "", err
		}
		digests[file] = fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	for _, file := range []string{galleryBeforeFile, gallerySetFile} {
		if _, err := job.StillOf(filepath.Join(folder, file)); err != nil {
			return "", fmt.Errorf("check gallery %s: %w", file, err)
		}
	}
	origin, err := json.MarshalIndent(map[string]any{"request": words, "model": model, "protocol": "two-part-gallery-v1",
		"source": galleryLibrarySource, "files_sha256": digests}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(folder, gadgetSketchReceipt), origin, fileMode); err != nil {
		return "", err
	}
	return filepath.Join(folder, gallerySetFile), nil
}

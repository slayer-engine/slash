package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/job"
	"mvdan.cc/sh/v3/interp"
)

const planetarySketchSource = "set/testdata/planetary-gearbox.yaml"
const gadgetSketchReceipt = "sketch-provenance.json"

var gadgetSketchOpening = regexp.MustCompile(`^(?:(?:please|(?:can|could|would) you) )*(?:(?:make|show|sketch|draw|render|create|build|open|load)(?: me)? )?(?:(?:a|an|the|one) )?`)

// gadgetSubject removes a conversational opening and normalizes spaces.
func gadgetSubject(words string) string {
	name := strings.ToLower(strings.TrimSpace(words))
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "-", " ")), " ")
	name = strings.TrimSpace(strings.TrimRight(name, "?.!"))
	name = gadgetSketchOpening.ReplaceAllString(name, "")
	return strings.TrimSuffix(name, " please")
}

// gadgetSketch selects the exact stock specimen, or identifies a request
// for a gadget that needs an authored set of its own.
func gadgetSketch(words string) (matches, gadget bool) {
	name := gadgetSubject(words)
	switch name {
	case "planetary gearbox", "planetary gear box", "planetary gear set", "planetary gearset",
		"planetary reduction", "fixed ring planetary reduction", "fixed ring planetary gearbox",
		"epicyclic gearbox", "planetary gearbox cutaway", "cutaway of a planetary gearbox":
		return true, true
	}
	return false, name == "engine" || dispatch.Mentions(name, "gearbox", "gearboxes", "gear box", "gear train",
		"gearset", "gear set", "planetary reduction", "epicyclic", "gadget", "gadget assembly",
		"jet engine", "radial engine", "piston engine", "combustion engine", "differential gearbox")
}

// sketchAuthoredGadget starts an exact native specimen on the blank local
// route. It handles refusals as well as successful sketches.
func (inside *shell) sketchAuthoredGadget(ctx context.Context,
	here interp.HandlerContext, provider rashProvider, asked request) (bool, error) {
	if provider != rashLocal || asked.source != nil || asked.given != nil {
		return false, nil
	}
	choice, err := gadgetCatalogSelection(asked.words)
	if err != nil {
		return true, err
	}
	if choice.claimed && choice.chosen.ID == "" {
		showGadgetSelection(here.Stdout, inside.rashPainterFor(here.Stdin, here.Stdout), choice)
		return true, nil
	}
	matches, gadget := gadgetSketch(asked.words)
	left, display := gallerySubject(asked.words)
	if !choice.claimed && !gadget && !display {
		return false, nil
	}
	if display && left == "" {
		return true, fmt.Errorf("for a gallery display, put one gallery plinth and one label on opposite sides. Try 'sketch make a gadget display with a gallery plinth on the left and a label on the right'")
	}
	if !choice.claimed && !matches && !display {
		return true, fmt.Errorf("choose a native specimen from 'gadget catalog', such as Slayer's fixed-ring planetary gearbox. For a custom assembly, open its authored set with 'refine FILE'")
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return true, err
	}
	renders := setting(renderHomeVariable, settings.Renders)
	var path string
	note := "Started from Slayer's fixed-ring planetary gearbox."
	if choice.chosen.ID != "" {
		path, err = saveCatalogueSpecimen(inside.root, renders, asked.words, choice.chosen)
		note = "Opened the authored specimen " + safeRashText(choice.chosen.Title, false) + "."
	} else if display {
		path, note, err = buildGallery(ctx, renders, here, settings, asked.words, left)
	} else {
		path, err = saveGadgetSketch(inside.root, renders, asked.words)
	}
	if err != nil {
		return true, err
	}
	if _, err := fmt.Fprintln(here.Stdout, path); err != nil {
		return true, err
	}
	fmt.Fprintln(here.Stderr, note)
	chat := rashSession{out: here.Stderr, drawer: queueDrawer{root: inside.root, settings: settings}}
	return true, chat.sketchPreview(ctx, path)
}

// gadgetSketchOrigin records the authored source and its checked file hashes.
type gadgetSketchOrigin struct {
	Request string            `json:"request"`
	Source  string            `json:"source"`
	Files   map[string]string `json:"files_sha256"`
}

// saveGadgetSketch keeps the original layout so relatives in the set and
// nested library paths keep their exact meaning in the portable sketch.
func saveGadgetSketch(checkout, renders, words string) (_ string, err error) {
	path, err := saveAuthoredGadgetSet(checkout, renders, words, planetarySketchSource)
	if errors.Is(err, os.ErrNotExist) {
		return saveEmbeddedGadget(renders, words, embeddedGearbox)
	}
	return path, err
}

// saveAuthoredGadgetSet copies one checked set while keeping its source layout.
func saveAuthoredGadgetSet(checkout, renders, words, sourcePath string) (_ string, err error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return "", err
	}
	defer root.Close()
	source, err := root.ReadFile(sourcePath)
	if err != nil {
		return "", fmt.Errorf("read authored gadget set %s: %w", sourcePath, err)
	}
	file := filepath.Join(checkout, sourcePath)
	checked, err := job.StillFrom(file, source)
	if err != nil {
		return "", fmt.Errorf("check authored gadget set %s: %w", sourcePath, err)
	}
	var form struct {
		Inputs map[string]string `json:"inputs"`
	}
	// Slayer's canonical form names its inputs as strings, so decoding it
	// into a map of strings cannot fail.
	_ = json.Unmarshal(checked.Canonical(), &form)
	folder, err := newRenderFolder(renders, true, "gadget")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	origin := gadgetSketchOrigin{Request: words, Source: filepath.ToSlash(sourcePath), Files: map[string]string{}}
	if err := copyGadgetInputs(root, checkout, folder, checked.Inputs(), form.Inputs, origin.Files); err != nil {
		return "", err
	}
	path := filepath.Join(folder, sourcePath)
	if _, err := readRenderSource(path); err != nil {
		return "", fmt.Errorf("check the copied gadget set: %w", err)
	}
	if err := writeGadgetOrigin(path, origin); err != nil {
		return "", err
	}
	return path, nil
}

// copyGadgetInputs copies each input that lies inside the checkout into
// the folder, and records its digest in files under its relative path.
func copyGadgetInputs(root *os.Root, checkout, folder string, inputs, digests, files map[string]string) error {
	for name, input := range inputs {
		relative, err := filepath.Rel(checkout, input)
		if err != nil || !filepath.IsLocal(relative) {
			return fmt.Errorf("gadget input %s is outside its source library", input)
		}
		digest := digests[name]
		if err := copyGadgetInput(root, folder, relative, digest); err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = digest
	}
	return nil
}

// writeGadgetOrigin writes the selected gadget’s source and authoring provenance.
func writeGadgetOrigin(path string, origin gadgetSketchOrigin) error {
	raw, err := receiptDisk.MarshalIndent(origin, "", "  ")
	if err != nil {
		return err
	}
	return receiptDisk.WriteFile(filepath.Join(filepath.Dir(path), gadgetSketchReceipt), raw, fileMode)
}

// copyGadgetInput requires the asset bytes Slayer checked before publishing them.
func copyGadgetInput(root *os.Root, folder, relative, digest string) error {
	raw, err := root.ReadFile(relative)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return fmt.Errorf("gadget source changed while copying %s", relative)
	}
	target := filepath.Join(folder, relative)
	if err := receiptDisk.MkdirAll(filepath.Dir(target), folderMode); err != nil {
		return err
	}
	return receiptDisk.WriteFile(target, raw, fileMode)
}

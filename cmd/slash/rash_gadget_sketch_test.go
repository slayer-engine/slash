package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"mvdan.cc/sh/v3/interp"
)

// runGadgetSketch runs the local sketch command on words with the real
// checkout, writing into a new renders folder, and gives the exit code
// and what it printed.
func runGadgetSketch(t *testing.T, words string, stdout *os.File) (int, string, string) {
	t.Helper()
	noSettings(t)
	t.Setenv(checkoutEnvironment, realRoot(t))
	t.Setenv(renderHomeVariable, t.TempDir())
	t.Setenv(queueVariable, "")
	var out, errs bytes.Buffer
	work := workflow{ctx: t.Context(), stderr: &errs}
	if stdout != nil {
		code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", words}, strings.NewReader(""), stdout, &errs)
		return code, "", errs.String()
	}
	code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", words}, strings.NewReader(""), &out, &errs)
	return code, out.String(), errs.String()
}

// TestAnExactSpecimenIsOpenedAsAPortableCopyAndSaidSo
//
//	tests: shell.sketchAuthoredGadget, saveCatalogueSpecimen, saveEmbeddedGadget
//	behaviour: asking for the Mazda 13B writes its set and profile beside a receipt and says so
//	added: 2026-12-11
func TestAnExactSpecimenIsOpenedAsAPortableCopyAndSaidSo(t *testing.T) {
	code, out, errs := runGadgetSketch(t, "open the Mazda 13B", nil)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	wants(t, errs, "Opened the authored specimen")
	path := strings.TrimSpace(out)
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), gadgetSketchReceipt)); err != nil {
		t.Fatal(err)
	}
}

// TestAFamilyAskIsAnsweredWithItsChoicesAndWritesNothing
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: asking for the rotary engines lists the exhibits and writes no scene
//	added: 2026-12-11
//	anti-test of: TestAnExactSpecimenIsOpenedAsAPortableCopyAndSaidSo
func TestAFamilyAskIsAnsweredWithItsChoicesAndWritesNothing(t *testing.T) {
	// A sketch that opened the first family member passes the exact specimen
	// test and fails here.
	code, out, errs := runGadgetSketch(t, "list rotary engines", nil)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	wants(t, out, "Mazda 13B", "Mazda 20B")
	if strings.Contains(out, ".yaml\n") && filepath.IsAbs(strings.TrimSpace(out)) {
		t.Fatalf("a scene path was printed: %q", out)
	}
}

// TestTheSketchStopsWhenTheSettingsTheRendersFolderOrTheOutputRefuse
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: broken settings, a renders folder under a file and a closed output each end the sketch
//	added: 2026-12-11
//	anti-test of: TestGadgetSketchWritesAPortableCheckedAssembly
func TestTheSketchStopsWhenTheSettingsTheRendersFolderOrTheOutputRefuse(t *testing.T) {
	// A sketch that ignored these failures passes the portable assembly test
	// and fails here.
	noSettings(t)
	broken := filepath.Join(t.TempDir(), "settings")
	if err := os.WriteFile(broken, []byte("incoming-days 0\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", broken)
	t.Setenv(checkoutEnvironment, realRoot(t))
	var out, errs bytes.Buffer
	work := workflow{ctx: t.Context(), stderr: &errs}
	if code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", "show me a planetary gearbox"},
		strings.NewReader(""), &out, &errs); code == 0 {
		t.Fatal("broken settings were accepted")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "none"))
	t.Setenv(renderHomeVariable, file)
	if code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", "open the Mazda 13B"},
		strings.NewReader(""), &out, &errs); code == 0 {
		t.Fatal("a renders folder under a file was accepted")
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	if code, _, _ := runGadgetSketch(t, "show me a planetary gearbox", writer); code == 0 {
		t.Fatal("a closed output was accepted")
	}
}

// TestAnAuthoredSetIsCopiedWithItsInputsAndAnEmptyCheckoutGetsTheEmbeddedOne
//
//	tests: saveGadgetSketch, saveAuthoredGadgetSet, writeGadgetOrigin, copyGadgetInput, copyGadgetInputs
//	behaviour: the checkout's set is copied with a receipt, and an empty checkout gets the bundled gearbox
//	added: 2026-12-11
func TestAnAuthoredSetIsCopiedWithItsInputsAndAnEmptyCheckoutGetsTheEmbeddedOne(t *testing.T) {
	path, err := saveGadgetSketch(realRoot(t), t.TempDir(), "words")
	if err != nil || !strings.HasSuffix(path, planetarySketchSource) {
		t.Fatalf("saved %q: %v", path, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), gadgetSketchReceipt)); err != nil {
		t.Fatal(err)
	}
	embedded, err := saveGadgetSketch(t.TempDir(), t.TempDir(), "words")
	if err != nil || filepath.Base(embedded) != "specimen.set.yaml" {
		t.Fatalf("saved %q: %v", embedded, err)
	}
}

// TestAnAuthoredSetThatIsMissingUncheckedUnwritableOrUncopiedIsRefused
//
//	tests: saveAuthoredGadgetSet, writeGadgetOrigin, copyGadgetInput, copyGadgetInputs
//	behaviour: a missing file, bad YAML, a bad folder, a lost file and each disk refusal stop the copy
//	added: 2026-12-11
//	anti-test of: TestAnAuthoredSetIsCopiedWithItsInputsAndAnEmptyCheckoutGetsTheEmbeddedOne
func TestAnAuthoredSetThatIsMissingUncheckedUnwritableOrUncopiedIsRefused(t *testing.T) {
	// A copier that went on after any of these passes the copy test and
	// fails here.
	renders := t.TempDir()
	if _, err := saveAuthoredGadgetSet(filepath.Join(t.TempDir(), "gone"), renders, "w", planetarySketchSource); err == nil {
		t.Error("a checkout that is not there was accepted")
	}
	if _, err := saveAuthoredGadgetSet(t.TempDir(), renders, "w", planetarySketchSource); !errors.Is(err, os.ErrNotExist) ||
		!strings.Contains(err.Error(), "read authored gadget set") {
		t.Errorf("a set that is not there gave %v", err)
	}
	bad := t.TempDir()
	put(t, bad, "bad.yaml", "scene: [")
	if _, err := saveAuthoredGadgetSet(bad, renders, "w", "bad.yaml"); err == nil || !strings.Contains(err.Error(), "check authored gadget set") {
		t.Errorf("bad YAML gave %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	checkout := realRoot(t)
	if _, err := saveAuthoredGadgetSet(checkout, file, "w", planetarySketchSource); err == nil {
		t.Error("a renders folder under a file was accepted")
	}
	for _, refusal := range []struct {
		method string
		nth    int
	}{{"MkdirAll", 1}, {"WriteFile", 1}, {"MarshalIndent", 1}, {"WriteFile", 2}} {
		t.Run(fmt.Sprintf("%s %d", refusal.method, refusal.nth), func(t *testing.T) {
			refusingDisk(t, refusal.method, refusal.nth)
			if _, err := saveAuthoredGadgetSet(checkout, t.TempDir(), "w", planetarySketchSource); !errors.Is(err, errReceiptDiskRefused) {
				t.Fatalf("got %v", err)
			}
		})
	}
	t.Run("a copy that lost its files", func(t *testing.T) {
		forgetfulDisk(t, ".yaml")
		if _, err := saveAuthoredGadgetSet(checkout, t.TempDir(), "w", planetarySketchSource); err == nil ||
			!strings.Contains(err.Error(), "check the copied gadget set") {
			t.Fatalf("got %v", err)
		}
	})
	outside := map[string]string{"lib": "/elsewhere/lib.yaml"}
	if err := copyGadgetInputs(nil, "/checkout", t.TempDir(), outside, nil, map[string]string{}); err == nil ||
		!strings.Contains(err.Error(), "outside its source library") {
		t.Errorf("an input outside the checkout gave %v", err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := copyGadgetInput(root, t.TempDir(), "absent.yaml", "digest"); err == nil {
		t.Error("an input that is not there was copied")
	}
	if err := os.WriteFile(filepath.Join(root.Name(), "input.yaml"), []byte("x"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := copyGadgetInput(root, t.TempDir(), "input.yaml", "wrong"); err == nil || !strings.Contains(err.Error(), "changed while copying") {
		t.Errorf("a changed input gave %v", err)
	}
}

// TestAGalleryDisplayWithNoSidesIsRefusedWithAnExample
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: a gadget display that names no plinth side is refused with the words to try
//	added: 2026-12-11
//	anti-test of: TestGadgetSketchRefusesUnsupportedControls
func TestAGalleryDisplayWithNoSidesIsRefusedWithAnExample(t *testing.T) {
	// A sketch that refused only the gearbox controls passes the controls
	// test and fails here.
	code, _, errs := runGadgetSketch(t, "make a gadget display", nil)
	if code == 0 || !strings.Contains(errs, "gallery plinth and one label on opposite sides") {
		t.Fatalf("exit %d: %s", code, errs)
	}
}

// TestOrdinaryWordsAreNotTakenForAGadgetSketch
//
//	tests: gadgetSketch
//	behaviour: a clay ball and a planetary landscape are neither the gearbox nor a refused ask
//	added: 2026-12-11
//	anti-test of: TestGadgetSketchRecognizesTheAuthoredSpecimen
func TestOrdinaryWordsAreNotTakenForAGadgetSketch(t *testing.T) {
	// A recognizer that took every request passes the recognizing test and
	// fails here.
	for _, words := range []string{"a clay ball under soft light", "a light on a planetary landscape", ""} {
		if exact, owns := gadgetSketch(words); exact || owns {
			t.Errorf("took %q", words)
		}
	}
}

// TestALocalRequestForAnUnsupportedGearboxIsRefusedBeforeAnySetting
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: plain words for a gearbox with 48 teeth are claimed and refused with the catalogue hint
//	added: 2026-12-11
//	anti-test of: TestGadgetSketchKeepsTheOtherAuthoringRoutes
func TestALocalRequestForAnUnsupportedGearboxIsRefusedBeforeAnySetting(t *testing.T) {
	// A sketch that let every local request through passes the routes test
	// and fails here.
	found, err := (&shell{}).sketchAuthoredGadget(t.Context(), interp.HandlerContext{}, rashLocal,
		request{words: "show a planetary gearbox with 48 teeth"})
	if !found || err == nil || !strings.Contains(err.Error(), "fixed-ring planetary gearbox") {
		t.Fatalf("got %v, %v", found, err)
	}
}

// TestGadgetSketchRecognizesTheAuthoredSpecimen
//
//	tests: gadgetSketch
//	behaviour: gearbox words are exact, gearbox variants are owned but refused, other words are neither
//	added: 2026-12-11
func TestGadgetSketchRecognizesTheAuthoredSpecimen(t *testing.T) {
	for _, words := range []string{"make me a planetary gearbox", "Show me an epicyclic gearbox.",
		"Could you please show me a fixed-ring planetary reduction?", "sketch a cutaway of a planetary gearbox"} {
		if exact, owns := gadgetSketch(words); !exact || !owns {
			t.Errorf("did not recognize %q", words)
		}
	}
	for _, words := range []string{"make a gadget", "make a new gearbox", "make two planetary gearboxes",
		"show a planetary gearbox with 48 teeth", "make a radial engine", "make an engine"} {
		if exact, owns := gadgetSketch(words); exact || !owns {
			t.Errorf("did not refuse %q", words)
		}
	}
	for _, words := range []string{"a clay ball under soft light", "a light on a planetary landscape"} {
		if exact, owns := gadgetSketch(words); exact || owns {
			t.Errorf("intercepted %q", words)
		}
	}
}

// TestGadgetSketchKeepsTheOtherAuthoringRoutes
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: a remote provider, a source scene or a given stanza is never taken by the gadget sketch
//	added: 2026-12-11
func TestGadgetSketchKeepsTheOtherAuthoringRoutes(t *testing.T) {
	const words = "Make a planetary gearbox"
	inside := &shell{}
	set, err := setdoc.NewDocument("source.yaml", []byte("scene: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range []struct {
		provider rashProvider
		asked    request
	}{
		{rashAnthropic, request{words: words}},
		{rashOpenAI, request{words: words}},
		{rashLocal, request{words: words, source: set}},
		{rashLocal, request{words: words, given: map[string]any{"orca": true}}},
	} {
		if found, err := inside.sketchAuthoredGadget(t.Context(), interp.HandlerContext{}, one.provider, one.asked); found || err != nil {
			t.Fatalf("intercepted an explicit authoring route: %v %v", found, err)
		}
	}
}

// TestGadgetSketchWritesAPortableCheckedAssembly
//
//	tests: shell.sketchAuthoredGadget, saveAuthoredGadgetSet
//	behaviour: a planetary gearbox sketch is a portable folder whose inputs match their recorded digests
//	added: 2026-12-11
func TestGadgetSketchWritesAPortableCheckedAssembly(t *testing.T) {
	noSettings(t)
	t.Setenv(checkoutEnvironment, realRoot(t))
	t.Setenv(renderHomeVariable, t.TempDir())
	t.Setenv(queueVariable, "")
	const words = "show me a planetary gearbox"
	var out, errs bytes.Buffer
	work := workflow{ctx: t.Context(), stderr: &errs}
	code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", words}, strings.NewReader(""), &out, &errs)
	if code != 0 {
		t.Fatalf("exit %d, sketch %q, errors %q", code, &out, &errs)
	}
	wants(t, errs.String(), "Started from Slayer's fixed-ring planetary gearbox", "Preview skipped")
	path := strings.TrimSpace(out.String())
	folder := filepath.Clean(strings.TrimSuffix(path, filepath.FromSlash(planetarySketchSource)))
	portable := filepath.Join(t.TempDir(), "portable")
	if err := os.Rename(folder, portable); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(portable, planetarySketchSource)
	checked, err := readRenderSource(path)
	if err != nil {
		t.Fatal(err)
	}
	originBytes, err := os.ReadFile(filepath.Join(filepath.Dir(path), gadgetSketchReceipt))
	if err != nil {
		t.Fatal(err)
	}
	var origin gadgetSketchOrigin
	if err := json.Unmarshal(originBytes, &origin); err != nil {
		t.Fatal(err)
	}
	if origin.Request != words || origin.Source != planetarySketchSource || len(checked.paths) != 1 || len(origin.Files) != 1 {
		t.Fatalf("incorrect provenance %+v for %q", origin, checked.paths)
	}
	for _, input := range checked.paths {
		relative, err := filepath.Rel(portable, input)
		if err != nil || !filepath.IsLocal(relative) {
			t.Fatalf("nonportable input %q: %v", input, err)
		}
		raw, err := os.ReadFile(input)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != origin.Files[filepath.ToSlash(relative)] {
			t.Fatalf("wrong bytes or provenance for %s: %v", input, err)
		}
	}
}

// TestGadgetSketchRefusesUnsupportedControls
//
//	tests: shell.sketchAuthoredGadget
//	behaviour: a gearbox with 48 teeth is refused with no output and a pointer to the fixed-ring one
//	added: 2026-12-11
func TestGadgetSketchRefusesUnsupportedControls(t *testing.T) {
	noSettings(t)
	t.Setenv(checkoutEnvironment, realRoot(t))
	var out, errs bytes.Buffer
	code := tool().RunWith([]string{"sketch", "make a planetary gearbox with 48 teeth"}, strings.NewReader(""), &out, &errs)
	if code == 0 || out.Len() != 0 || !strings.Contains(errs.String(), "fixed-ring planetary gearbox") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &errs)
	}
}

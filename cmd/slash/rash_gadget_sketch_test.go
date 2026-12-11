package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"mvdan.cc/sh/v3/interp"
)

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

func TestGadgetSketchRefusesUnsupportedControls(t *testing.T) {
	noSettings(t)
	t.Setenv(checkoutEnvironment, realRoot(t))
	var out, errs bytes.Buffer
	code := tool().RunWith([]string{"sketch", "make a planetary gearbox with 48 teeth"}, strings.NewReader(""), &out, &errs)
	if code == 0 || out.Len() != 0 || !strings.Contains(errs.String(), "fixed-ring planetary gearbox") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &errs)
	}
}

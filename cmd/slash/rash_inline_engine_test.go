package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	yaml "gopkg.in/yaml.v3"
)

const inlineEngineFixture = `{"cylinders":3,"bore_mm":74,"stroke_mm":61,"rod_mm":121,"pitch_mm":92,"phase_degrees":[15,163,287],"sleeve_finish":"brass"}`

func TestInlineEngineRequestScope(t *testing.T) {
	for _, words := range []string{
		"Design a new inline piston engine cutaway with three cylinders.",
		"Make an inline-five engine.",
		"Make a new four-cylinder in-line engine.",
		"Build a four cylinder engine with brass sleeves.",
		"Invent an engine with six cylinders.",
	} {
		if !wantsGeneratedInlineEngine(words) {
			t.Errorf("missed inline request %q", words)
		}
	}
	for _, words := range []string{
		"Make a twin-spool turbofan", "Make a radial piston engine",
		"Make a voxel inline piston engine", "Show a planetary gearbox",
		"Open the Nissan L28E inline engine", "Show an inline-five engine",
		"Please, open the new 3-cylinder engine in the catalog.",
		"Could you load the new inline 3-cylinder engine?",
		"How would you design a three-cylinder engine?",
		"Design a new engine.",
		"Design a new 3-cylinder V engine.",
		"Design a new 3-cylinder V-3 engine.",
		"Design a new V6 engine with six cylinders.",
		"Design a new 4-cylinder boxer engine.",
		"Design a new flat-four engine with four cylinders.",
		"Design a new 3-cylinder radial engine.",
		"Design a new 3-cylinder rotary engine.",
		"Design a new 3-cylinder engine with two banks.",
		"Design a new 3-cylinder engine, no inline layout.",
	} {
		if wantsGeneratedInlineEngine(words) {
			t.Errorf("intercepted another family %q", words)
		}
	}
}

func TestInlineEngineDefaultsToInlineAndPreservesRequestedCount(t *testing.T) {
	const words = "design a new 3-cylinder engine"
	root := smallCheckout(t)
	prompts := fixtureSketchFollowup(t, root, inlineEngineFixture)
	t.Chdir(root)
	out, errs, failed := runSketchProvider(t, root, true, []string{"sketch", words})
	if failed {
		t.Fatalf("count-only sketch failed: %s", errs)
	}
	wants(t, errs, "Using an inline layout for the requested 3 cylinders.", "Model design  3 cylinders")
	select {
	case prompt := <-prompts:
		if prompt != words {
			t.Fatalf("model prompt changed: %q", prompt)
		}
	default:
		t.Fatal("no model request was captured")
	}
	provenanceDir := filepath.Dir(strings.TrimSpace(out))
	raw, err := os.ReadFile(filepath.Join(provenanceDir, "engine-provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var origin inlineEngineOrigin
	if err := json.Unmarshal(raw, &origin); err != nil {
		t.Fatal(err)
	}
	if origin.Request != words || origin.Design.Cylinders != 3 || origin.Checks.Cylinders != 3 {
		t.Fatalf("lost the request or cylinder count: %+v", origin)
	}
}

func TestInlineEngineChecksClosedModelChoicesAndLiteralCount(t *testing.T) {
	if _, err := readInlineEngine(inlineEngineFixture, 3); err != nil {
		t.Fatal(err)
	}
	fenced := "```json\n" + inlineEngineFixture + "\n```"
	if _, err := readInlineEngine(fenced, 3); err != nil || inlineEngineJSON(fenced) != inlineEngineFixture {
		t.Fatalf("a single JSON fence changed the model's choices: %v", err)
	}
	for _, answer := range []string{
		strings.Replace(inlineEngineFixture, "121", "38", 1),
		strings.Replace(inlineEngineFixture, "92", "74", 1),
		strings.Replace(inlineEngineFixture, "163", "null", 1),
		strings.Replace(inlineEngineFixture, "brass", "unlisted", 1),
		strings.Replace(inlineEngineFixture, "}", `,"file":"foreign.yaml"}`, 1),
		strings.Replace(inlineEngineFixture, "}", `,"cylinders":3}`, 1),
		fenced + "\nanother reply",
	} {
		if _, err := readInlineEngine(answer, 3); err == nil {
			t.Errorf("accepted bad answer %s", answer)
		}
	}
	if _, err := readInlineEngine(inlineEngineFixture, 5); err == nil {
		t.Fatal("accepted the wrong explicit cylinder count")
	}
}

func TestInlineEngineCompilesAndWitnessesNativePinPoses(t *testing.T) {
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	mechanism := inlineEngineAssembly(design)
	raw, err := yaml.Marshal(mechanism)
	if err != nil {
		t.Fatal(err)
	}
	check, err := verifyInlineEngine(raw, design)
	if err != nil || check.Cylinders != 3 || check.Samples != 24 {
		t.Fatalf("unverified inline engine %+v: %v", check, err)
	}
	scene, err := inlineEngineScene(design)
	if err != nil {
		t.Fatal(err)
	}
	path, err := saveGeneratedEngine(t.TempDir(), raw, scene,
		[]byte(inlineEngineFixture), []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(filepath.Dir(path), "model-choice.json"))
	if err != nil || !bytes.Equal(saved, []byte(inlineEngineFixture)) {
		t.Fatalf("model choices changed: %v", err)
	}
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := set.Read(path, scene)
	if err != nil {
		t.Fatal(err)
	}
	shot, err := loaded.Shot("studio", nil)
	if err != nil || shot.Focus().Y <= 0 || shot.Focus().Z != 0 {
		t.Fatalf("inline studio did not aim above the crankshaft: %+v, %v", shot.Focus(), err)
	}
	// Move the first crankpin off its orbit without touching either rod joint.
	crankpin := &mechanism.Parts[0].Parts[0].Parts[1].Parts[0]
	crankpin.At[1] *= 0.9
	broken, err := yaml.Marshal(mechanism)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyInlineEngine(broken, design); err == nil {
		t.Fatal("a disconnected crankpin passed native verification")
	}
}

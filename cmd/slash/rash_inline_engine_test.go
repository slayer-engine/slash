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
	"mvdan.cc/sh/v3/interp"
)

const inlineEngineFixture = `{"cylinders":3,"bore_mm":74,"stroke_mm":61,"rod_mm":121,"pitch_mm":92,"phase_degrees":[15,163,287],"sleeve_finish":"brass"}`

// TestAnInlineEngineBriefOutsideTwoToSixCylindersIsRefusedBeforeAnyModel
//
//	tests: shell.sketchGeneratedEngine
//	behaviour: an inline engine brief for eight cylinders is refused with no model opened
//	added: 2026-12-11
//	anti-test of: TestInlineEngineRequestScope
func TestAnInlineEngineBriefOutsideTwoToSixCylindersIsRefusedBeforeAnyModel(t *testing.T) {
	// A shell that accepted any cylinder count passes the scope test and
	// fails here.
	found, err := (&shell{}).sketchGeneratedEngine(t.Context(), interp.HandlerContext{}, rashLocal,
		request{words: "Design a new inline piston engine cutaway with 8 cylinders."})
	if !found || err == nil || !strings.Contains(err.Error(), "two to six cylinders") {
		t.Fatalf("got %v, %v", found, err)
	}
}

// TestInlineEngineRequestScope
//
//	tests: wantsGeneratedInlineEngine
//	behaviour: new inline engine briefs are recognized and other engine families and questions are not
//	added: 2026-12-11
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

// TestTheInlineEngineRouteLeavesRemoteProvidersAndSourcesAlone
//
//	tests: shell.sketchGeneratedEngine
//	behaviour: a remote provider, a source scene or a given stanza is not taken by the inline engine route
//	added: 2026-12-11
//	anti-test of: TestInlineEngineDefaultsToInlineAndPreservesRequestedCount
func TestTheInlineEngineRouteLeavesRemoteProvidersAndSourcesAlone(t *testing.T) {
	// A route that took every provider passes the local sketch test and fails here.
	const words = "Design a new inline piston engine cutaway with three cylinders."
	for _, trial := range []struct {
		provider rashProvider
		asked    request
	}{
		{rashAnthropic, request{words: words}},
		{rashLocal, request{words: words, given: map[string]any{"orca": true}}},
		{rashLocal, request{words: "a clay ball"}},
	} {
		if found, err := (&shell{}).sketchGeneratedEngine(t.Context(), interp.HandlerContext{}, trial.provider, trial.asked); found || err != nil {
			t.Errorf("%+v: took the request: %v, %v", trial, found, err)
		}
	}
}

// TestInlineEngineDefaultsToInlineAndPreservesRequestedCount
//
//	tests: shell.sketchGeneratedEngine, rashSession.finishInlineEngine
//	behaviour: a count-only brief becomes a saved inline engine of that count, with its provenance
//	added: 2026-12-11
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

// TestADesignOfTheWrongShapeRangeOrPhasingIsRefusedByName
//
//	tests: readInlineEngine, inlineEngineDesign.check
//	behaviour: an oversize reply, a text number, a bad phase list or finish and each range is refused
//	added: 2026-12-11
//	anti-test of: TestInlineEngineChecksClosedModelChoicesAndLiteralCount
func TestADesignOfTheWrongShapeRangeOrPhasingIsRefusedByName(t *testing.T) {
	// A reader that took any JSON object of the seven names passes the
	// closed choices test and fails here.
	for _, trial := range []struct{ reply, message string }{
		{strings.Repeat(" ", 4100) + inlineEngineFixture, "one compact JSON design"},
		{strings.Replace(inlineEngineFixture, `"bore_mm":74`, `"bore_mm":"wide"`, 1), "bore_mm must be an integer"},
		{strings.Replace(inlineEngineFixture, `[15,163,287]`, `"none"`, 1), "phase_degrees must list"},
		{strings.Replace(inlineEngineFixture, `"brass"`, `7`, 1), "sleeve_finish must be"},
		{strings.Replace(inlineEngineFixture, `"cylinders":3`, `"cylinders":9`, 1), "between two and six"},
		{strings.Replace(inlineEngineFixture, `"bore_mm":74`, `"bore_mm":20`, 1), "bore of 40 to 110"},
		{strings.Replace(inlineEngineFixture, `[15,163,287]`, `[15,15,15]`, 1), "at least two different phases"},
		{strings.Replace(inlineEngineFixture, `[15,163,287]`, `[15,163]`, 1), "one crank phase per cylinder"},
	} {
		if _, err := readInlineEngine(trial.reply, 0); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("%.60q: got %v, want %q", trial.reply, err, trial.message)
		}
	}
}

// TestInlineEngineChecksClosedModelChoicesAndLiteralCount
//
//	tests: readInlineEngine, inlineEngineDesign.check
//	behaviour: a design of closed choices passes, and a bad rod, pitch, phase, finish or count does not
//	added: 2026-12-11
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

// TestAnAssemblyThatDoesNotMatchTheDesignFailsNativeVerification
//
//	tests: verifyInlineEngine, inlineEngineWitness
//	behaviour: unreadable text, a wrong sleeve count, wrong phases and a missing cylinder each fail
//	added: 2026-12-11
//	anti-test of: TestInlineEngineCompilesAndWitnessesNativePinPoses
func TestAnAssemblyThatDoesNotMatchTheDesignFailsNativeVerification(t *testing.T) {
	// A verifier that trusted the design passes the witness test and fails here.
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(inlineEngineAssembly(design))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyInlineEngine([]byte("nope: ["), design); err == nil {
		t.Error("unreadable text was verified")
	}
	four := design
	four.Cylinders = 4
	if _, err := verifyInlineEngine(raw, four); err == nil || !strings.Contains(err.Error(), "sleeves") {
		t.Errorf("a wrong sleeve count gave %v", err)
	}
	phased := design
	phased.Phases = []int{0, 0, 0}
	if _, err := verifyInlineEngine(raw, phased); err == nil || !strings.Contains(err.Error(), "selected phase") {
		t.Errorf("wrong phases gave %v", err)
	}
	extra := design
	extra.Phases = append([]int{}, design.Phases...)
	extra.Phases = append(extra.Phases, 5)
	if _, err := verifyInlineEngine(raw, extra); err == nil || !strings.Contains(err.Error(), "lacks") {
		t.Errorf("a missing cylinder gave %v", err)
	}
}

// TestInlineEngineCompilesAndWitnessesNativePinPoses
//
//	tests: verifyInlineEngine, inlineEngineWitness, saveGeneratedEngine
//	behaviour: a design compiles to an assembly whose pins witness at 24 samples and a broken crankpin fails
//	added: 2026-12-11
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

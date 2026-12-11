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

	"mvdan.cc/sh/v3/interp"
)

func TestMachineStudyPlansExplicitCountsAcrossPhrasing(t *testing.T) {
	for _, test := range []struct {
		request, family, unit string
		count                 int
	}{
		{"I want a 16 rotor rotary", "wankel", "rotor", 16},
		{"show me a 16 rotor rotary engine", "wankel", "rotor", 16},
		{"Build a Wankel cutaway with twenty-eight rotors.", "wankel", "rotor", 28},
		{"design a new three rotor rotary engine", "wankel", "rotor", 3},
		{"Wankel with thirty six rotors", "wankel", "rotor", 36},
		{"a 7-sided Napier Deltic", "deltic", "side", 7},
		{"I'd like a Napier Deltic-inspired opposed-piston study with eight sides.", "deltic", "side", 8},
		{"make a twelve-sided opposed-piston cutaway", "deltic", "side", 12},
	} {
		got, spec, err := planMachineStudy(test.request)
		if err != nil || spec == nil || !requestedMachineStudy(test.request) ||
			got.Family != test.family || got.Unit != test.unit || got.Count != test.count || got.Layout == "" {
			t.Errorf("%q produced %+v, %v", test.request, got, err)
		}
	}
}

func TestMachineStudyRefusesAmbiguousAndUnsupportedLiteralCounts(t *testing.T) {
	for _, test := range []struct{ request, message string }{
		{"a Wankel with 37 rotors", "1 to 36"},
		{"a Wankel with ninety-six rotors", "1 to 36"},
		{"make a zero-rotor rotary", "1 to 36"},
		{"make a −5-rotor Wankel", "1 to 36"},
		{"a 2-sided Napier Deltic", "3 to 12"},
		{"an opposed-piston Deltic with minus seven sides", "3 to 12"},
		{"a Deltic with 7.5 sides", "whole number"},
		{"a Deltic with 13 sides", "3 to 12"},
		{"a Wankel with one hundred and sixteen rotors", "1 to 36"},
		{"a Wankel with 99999999999999999999 rotors", "1 to 36"},
		{"make a 16-20 rotor Wankel", "whole number"},
		{"a rotary engine with sixteen or twenty rotors", "whole number"},
		{"make a 7-sided Deltic with 8 sides", "one count"},
		{"make a Wankel with sixteen rotors and a Deltic with seven sides", "one machine study"},
	} {
		_, spec, err := planMachineStudy(test.request)
		if spec == nil || !requestedMachineStudy(test.request) || err == nil || !strings.Contains(err.Error(), test.message) {
			t.Errorf("%q was not refused as %q: %v", test.request, test.message, err)
		}
	}
}

func TestMachineStudyLeavesCatalogAndOtherSubjectsOnTheirRoutes(t *testing.T) {
	for _, request := range []string{
		"show me a three rotor rotary engine", "open the Mazda 13B",
		"show a two-rotor Wankel engine", "list rotary engines", "open the Napier Deltic",
		"what is a 7-sided Deltic?", "don't draw a 10-rotor Wankel",
		"design a new engine", "a radial engine", "show a six rotor electric motor",
		"design a rotary rocket engine with 16 rotors", "show a two-stage turbine",
	} {
		if requestedMachineStudy(request) {
			t.Errorf("intercepted %q", request)
		}
	}
}

func TestMachineStudyStagesBothNativePacketsWithoutModel(t *testing.T) {
	root := smallCheckout(t)
	prompts := fixtureSketchFollowup(t, root, "")
	inside := &shell{root: root}
	for _, test := range []struct {
		request, disclosure, family string
		count                       int
	}{
		{"I want a 16 rotor rotary", "Wankel cutaway with 16 rotors", "wankel", 16},
		{"a 7-sided Napier Deltic", "7-sided Deltic-inspired", "deltic", 7},
	} {
		var out, messages bytes.Buffer
		here := interp.HandlerContext{Dir: root, Stdout: &out, Stderr: &messages}
		handled, err := inside.sketchMachineStudy(t.Context(), here, rashLocal, request{words: test.request})
		if !handled || err != nil {
			t.Fatalf("%q was not staged: %v\n%s", test.request, err, messages.String())
		}
		wants(t, messages.String(), test.disclosure, "Azazel job 12")
		path := strings.TrimSpace(out.String())
		if !filepath.IsAbs(path) {
			t.Fatalf("expected a portable set path, got %q", path)
		}
		folder := filepath.Dir(path)
		var receipt machineStudyReceipt
		var plan machineStudyPlan
		readMachineProof(t, filepath.Join(folder, "engine-provenance.json"), &receipt)
		readMachineProof(t, filepath.Join(folder, "machine-plan.json"), &plan)
		if receipt.Request != test.request || receipt.PlanSource != "explicit-request" ||
			receipt.Plan != plan || plan.Count != test.count || plan.Family != test.family || receipt.Verified == "" {
			t.Fatalf("bad plan provenance %+v", receipt)
		}
		if plan.Family == "wankel" && (plan.Layout != "axial-cutaway" || !strings.Contains(receipt.Verified, "shared shaft")) {
			t.Fatalf("the rotary receipt describes a different engine layout: %+v", receipt)
		}
		for filename, expect := range map[string]string{path: receipt.SceneHash, filepath.Join(folder, generatedMechanismFile): receipt.MechanismHash} {
			file, err := os.ReadFile(filename)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(file)) != expect {
				t.Fatalf("file hash does not identify %s: %v", filename, err)
			}
		}
		if _, err := os.Stat(filepath.Join(folder, "model-choice.json")); !os.IsNotExist(err) {
			t.Fatalf("a deterministic packet included a model choice: %v", err)
		}
	}
	select {
	case <-prompts:
		t.Fatal("an explicit plan called the model")
	default:
	}
}

func readMachineProof(t *testing.T, file string, dest any) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		t.Fatal(err)
	}
}

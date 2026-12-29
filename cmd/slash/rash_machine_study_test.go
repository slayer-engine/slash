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

	"mvdan.cc/sh/v3/interp"
)

// TestAnOperandThatDoesNotFitTheNamedMachineIsIgnored
//
//	tests: planMachineStudy
//	behaviour: sides on a Wankel and rotors on a Deltic give no plan and no refusal
//	added: 2026-12-11
//	anti-test of: TestMachineStudyPlansExplicitCountsAcrossPhrasing
func TestAnOperandThatDoesNotFitTheNamedMachineIsIgnored(t *testing.T) {
	// A planner that took any count next to any unit passes the planning
	// test and fails here.
	for _, words := range []string{"a Wankel with five sides", "a Napier Deltic with five rotors"} {
		plan, spec, err := planMachineStudy(words)
		if plan != (machineStudyPlan{}) || spec != nil || err != nil {
			t.Errorf("%q gave %+v, %v, %v", words, plan, spec, err)
		}
	}
}

// TestMachineStudyPlansExplicitCountsAcrossPhrasing
//
//	tests: planMachineStudy, requestedMachineStudy
//	behaviour: rotor and side counts, in digits or words, give the Wankel or Deltic plan with that count
//	added: 2026-12-11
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

// TestTheLimitsOfEachMachineStudyCountAreAccepted
//
//	tests: planMachineStudy
//	behaviour: one and thirty six rotors, and three and twelve sides, are planned as asked
//	added: 2026-12-11
//	anti-test of: TestMachineStudyRefusesAmbiguousAndUnsupportedLiteralCounts
func TestTheLimitsOfEachMachineStudyCountAreAccepted(t *testing.T) {
	// A planner that refused every count passes the refusal test and fails here.
	for _, trial := range []struct {
		words string
		count int
	}{
		{"a 1 rotor Wankel", 1}, {"a 36 rotor Wankel", 36}, {"a 3-sided Napier Deltic", 3}, {"a 12-sided Napier Deltic", 12},
	} {
		plan, spec, err := planMachineStudy(trial.words)
		if err != nil || spec == nil || plan.Count != trial.count {
			t.Errorf("%q gave %+v, %v", trial.words, plan, err)
		}
	}
}

// TestMachineStudyRefusesAmbiguousAndUnsupportedLiteralCounts
//
//	tests: planMachineStudy
//	behaviour: counts out of range, fractional, doubled or mixed across machines are refused by name
//	added: 2026-12-11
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

// TestAnExplicitCountedMachineIsTheMachineStudysToTake
//
//	tests: requestedMachineStudy
//	behaviour: a sixteen rotor Wankel and a seven sided Deltic are taken by the machine study
//	added: 2026-12-11
//	anti-test of: TestMachineStudyLeavesCatalogAndOtherSubjectsOnTheirRoutes
func TestAnExplicitCountedMachineIsTheMachineStudysToTake(t *testing.T) {
	// A check that left every request to the catalogue passes the routes test
	// and fails here.
	for _, words := range []string{"a sixteen rotor Wankel", "a seven sided Napier Deltic"} {
		if !requestedMachineStudy(words) {
			t.Errorf("did not take %q", words)
		}
	}
}

// TestMachineStudyLeavesCatalogAndOtherSubjectsOnTheirRoutes
//
//	tests: requestedMachineStudy
//	behaviour: catalogue exhibits, questions, negations, motors and rockets are not taken
//	added: 2026-12-11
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

// TestAMachineStudyThatCannotBeBuiltEncodedOrWrittenIsGivenBack
//
//	tests: shell.sketchMachineStudy, saveMachineStudy
//	behaviour: a remote provider is left alone, and broken settings, a build, encodings and output refuse
//	added: 2026-12-11
//	anti-test of: TestMachineStudyStagesBothNativePacketsWithoutModel
func TestAMachineStudyThatCannotBeBuiltEncodedOrWrittenIsGivenBack(t *testing.T) {
	// A study that went on past any of these passes the staging test and
	// fails here.
	const words = "a 5 rotor Wankel"
	inside := &shell{root: t.TempDir()}
	if found, err := inside.sketchMachineStudy(t.Context(), interp.HandlerContext{}, rashAnthropic, request{words: words}); found || err != nil {
		t.Fatalf("a remote provider was taken: %v, %v", found, err)
	}
	noSettings(t)
	t.Setenv(renderHomeVariable, t.TempDir())
	broken := filepath.Join(t.TempDir(), "settings")
	if err := os.WriteFile(broken, []byte("incoming-days 0\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", broken)
	if found, err := inside.sketchMachineStudy(t.Context(), interp.HandlerContext{}, rashLocal, request{words: words}); !found || err == nil {
		t.Errorf("broken settings gave %v, %v", found, err)
	}
	noSettings(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv(renderHomeVariable, filepath.Join(file, "renders"))
	if found, err := inside.sketchMachineStudy(t.Context(), interp.HandlerContext{}, rashLocal, request{words: words}); !found || err == nil {
		t.Errorf("a renders folder under a file gave %v, %v", found, err)
	}
	t.Setenv(renderHomeVariable, t.TempDir())
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	var messages bytes.Buffer
	here := interp.HandlerContext{Stdout: writer, Stderr: &messages}
	if found, err := inside.sketchMachineStudy(t.Context(), here, rashLocal, request{words: words}); !found || err == nil {
		t.Errorf("a closed output gave %v, %v", found, err)
	}
	plan, spec, err := planMachineStudy(words)
	if err != nil || spec == nil {
		t.Fatalf("got %v", err)
	}
	broken3 := *spec
	broken3.build = func(int) ([]byte, []byte, error) { return nil, nil, errors.New("no build") }
	if _, err := saveMachineStudy(t.TempDir(), words, plan, broken3); err == nil || !strings.Contains(err.Error(), "no build") {
		t.Errorf("a failed build gave %v", err)
	}
	for nth := 1; nth <= 2; nth++ {
		t.Run(fmt.Sprintf("encoding %d", nth), func(t *testing.T) {
			refusingDisk(t, "MarshalIndent", nth)
			if _, err := saveMachineStudy(t.TempDir(), words, plan, *spec); !errors.Is(err, errReceiptDiskRefused) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// TestMachineStudyStagesBothNativePacketsWithoutModel
//
//	tests: shell.sketchMachineStudy, saveMachineStudy
//	behaviour: a rotor count and a side count each stage a hashed packet with no model call
//	added: 2026-12-11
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

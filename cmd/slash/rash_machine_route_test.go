package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"mvdan.cc/sh/v3/interp"
)

// TestAnOrdinarySceneIsNotAMachineStudy
//
//	tests: requestedMachineStudy
//	behaviour: scene words, and a rocket or motor with a count, are not machine studies
//	added: 2026-12-11
//	anti-test of: TestMachineStudyRouteRunsBeforeUnbuiltFamily
func TestAnOrdinarySceneIsNotAMachineStudy(t *testing.T) {
	// A check that took every request passes the positive, whose words are
	// a machine study, and takes these.
	for _, words := range []string{"a clay ball at dawn", "a rocket with 16 rotors", "an electric motor with 3 rotors"} {
		if requestedMachineStudy(words) {
			t.Errorf("took %q", words)
		}
	}
}

// TestMachineStudyRouteRunsBeforeUnbuiltFamily
//
//	tests: shell.runWorkflow, shell.sketchMachinery
//	behaviour: a sixteen rotor request through sketch is built and queued without asking a model
//	added: 2026-12-09
func TestMachineStudyRouteRunsBeforeUnbuiltFamily(t *testing.T) {
	root := smallCheckout(t)
	prompts := fixtureSketchFollowup(t, root, "")
	t.Chdir(root)
	const words = "design a new 16 rotor rotary engine"
	out, messages, failed := runSketchProvider(t, root, true, []string{"sketch", words})
	if failed {
		t.Fatalf("machine study did not run through sketch: %s", messages)
	}
	wants(t, messages, "Wankel cutaway with 16 rotors", "Azazel job 12")
	plan := filepath.Join(filepath.Dir(strings.TrimSpace(out)), "machine-plan.json")
	if _, err := os.Stat(plan); err != nil {
		t.Fatal(err)
	}
	select {
	case <-prompts:
		t.Fatal("an explicit machine study used the model")
	default:
	}
}

// TestANewSketchWaitsWhileAProposalIsPending
//
//	tests: rashLoop.startNewSketch
//	behaviour: with a proposal pending a new machine sketch is not opened and the wait is said
//	added: 2026-12-11
//	anti-test of: TestMachineStudyRouteOpensFromRashAndPreservesTheCatalog
func TestANewSketchWaitsWhileAProposalIsPending(t *testing.T) {
	// A loop that opened the sketch whatever was pending passes the
	// positive, which has nothing pending, and opens it here.
	rig := newRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		t.Error("a sketch was opened over a pending proposal")
		return nil, nil
	}
	if !rig.loop.startNewSketch(t.Context(), "new sketch a 7-sided Napier Deltic") {
		t.Error("the request was not taken")
	}
	wants(t, rig.out.String(), "awaiting review")
}

// TestMachineStudyRouteOpensFromRashAndPreservesTheCatalog
//
//	tests: rashLoop.startNewSketch, requestedMachineStudy, gadgetCatalogSelection
//	behaviour: machine requests open their own scene and a catalogue rotary keeps its specimen
//	added: 2026-12-09
func TestMachineStudyRouteOpensFromRashAndPreservesTheCatalog(t *testing.T) {
	for _, example := range []struct{ line, child, id string }{
		{"I want a 16 rotor rotary", "I want a 16 rotor rotary", ""},
		{"show me a 16 rotor rotary engine", "show me a 16 rotor rotary engine", ""},
		{"new sketch a 7-sided Napier Deltic", "a 7-sided Napier Deltic", ""},
		{"show me a three rotor rotary engine", "show me a three rotor rotary engine", "mazda-20b-power-unit"},
	} {
		rig, next := newRig(t), newRig(t)
		var started bool
		rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
			started = true
			if words != example.child || requestedMachineStudy(words) != (example.id == "") {
				t.Fatalf("wrong route for %q: %q", example.line, words)
			}
			if example.id != "" {
				choice, err := gadgetCatalogSelection(words)
				if err != nil || choice.chosen.ID != example.id {
					t.Fatalf("catalog specimen changed: %+v, %v", choice, err)
				}
			}
			return next.loop, nil
		}
		rig.loop.command(t.Context(), example.line)
		if !started || rig.loop.folder != next.folder {
			t.Fatalf("%q did not open its own working scene: %s", example.line, rig.out.String())
		}
	}
}

// TestMachineStudyRouteClaimsABareMachineRequest
//
//	tests: shell.sketchMachinery
//	behaviour: a machine request with no source or stanza is claimed and fails on broken settings
//	added: 2026-12-11
//	anti-test of: TestMachineStudyRouteLeavesExplicitSourcesAndStanzas
func TestMachineStudyRouteClaimsABareMachineRequest(t *testing.T) {
	// A route that claimed nothing passes the positive, which wants it to
	// leave supplied material alone, and leaves this too.
	noSettings(t)
	broken := filepath.Join(t.TempDir(), "settings")
	if err := os.WriteFile(broken, []byte("incoming-days 0\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", broken)
	inside := &shell{}
	handled, err := inside.sketchMachinery(t.Context(), interp.HandlerContext{}, rashLocal,
		request{words: "design a new 16 rotor rotary engine"})
	if !handled || err == nil {
		t.Errorf("machine routing gave %v, %v", handled, err)
	}
}

// TestMachineStudyRouteLeavesExplicitSourcesAndStanzas
//
//	tests: shell.sketchMachinery
//	behaviour: a machine request that comes with a scene source or a stanza is not claimed
//	added: 2026-12-09
func TestMachineStudyRouteLeavesExplicitSourcesAndStanzas(t *testing.T) {
	const words = "design a new 16 rotor rotary engine"
	for _, asked := range []request{
		{words: words, source: &setdoc.Document{}},
		{words: words, given: map[string]any{"name": "given"}},
	} {
		inside := &shell{}
		if handled, err := inside.sketchMachinery(t.Context(), interp.HandlerContext{}, rashLocal, asked); handled || err != nil {
			t.Fatalf("machine routing claimed the supplied material: %v, %v", handled, err)
		}
	}
}

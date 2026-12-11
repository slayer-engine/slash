package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"mvdan.cc/sh/v3/interp"
)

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

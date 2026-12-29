package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	yaml "gopkg.in/yaml.v3"
)

// TestNativeKeepSeparatesExistingAndNewRolesInModelRepair
//
//	tests: nativeKeepFor, nativeKeepRepair.apply, checkedNativeReply, readNativeSelection
//	behaviour: a name collision with an existing subject is repaired by keeping it and adding the new one
//	added: 2026-12-09
func TestNativeKeepSeparatesExistingAndNewRolesInModelRepair(t *testing.T) {
	env := nativeEvidence{
		ID: "water/day", Kind: nativeSet, Cameras: []string{"quay"},
		Instances: []nativeInstance{{Name: "sampan", Kind: "sampan"}},
	}
	evidence := []nativeEvidence{env, {ID: "constructor/sampan", Kind: nativeConstructor},
		{ID: "constructor/orca", Kind: nativeConstructor, Name: "orca"}}
	draft := `{"environment":"water/day","camera":"quay","placements":[{"asset":"constructor/sampan","name":"sampan","seed":1},{"asset":"constructor/orca","name":"orca","options":{"pose":"spy-hop"}}],"unresolved":[]}`
	var selected nativePlan
	var instructions []string
	call := func(_ context.Context, target rashTarget, instruction string, input any) (string, error) {
		instructions = append(instructions, instruction)
		if len(instructions) == 1 {
			return draft, nil
		}
		focus, ok := input.(nativeKeepPrompt)
		if !ok || focus.Environment != env.ID || focus.Camera != "quay" ||
			len(focus.Candidates) != 1 || focus.Candidates[0].Name != "sampan" ||
			!slices.Equal(focus.Additions, []nativeKeepAddition{{Name: "orca", ID: "constructor/orca"}}) ||
			target.replySchema == nil {
			t.Fatalf("unexpected keep question: %#v", input)
		}
		return `{"keep":["sampan"]}`, nil
	}
	used := false
	reply, rejections, err := checkedNativeReply(t.Context(), rashTarget{outputTokens: 100}, nativePlanInstructions,
		nativePlanningPrompt{Brief: openWaterDayBrief}, &used, &nativeReplyCapability{}, nil, call,
		func(reply string) error {
			var err error
			selected, _, err = readNativeSelection(reply, evidence)
			return err
		})
	if err != nil || !strings.Contains(reply, `"keep":["sampan"]`) || !used || len(rejections) != 1 ||
		len(instructions) != 2 || instructions[1] != nativeKeepInstructions {
		t.Fatalf("wrong model repair: %q %#v %v", reply, rejections, err)
	}
	if selected.Environment != env.ID || selected.Camera != "quay" || len(selected.Placements) != 1 ||
		selected.Placements[0].Name != "orca" || selected.Placements[0].Options["pose"] != "spy-hop" ||
		len(selected.Kept) != 1 || selected.Kept[0].Name != "sampan" || selected.Kept[0].Kind != "sampan" {
		t.Fatalf("wrong repaired plan: %+v", selected)
	}
}

// TestNativeKeepRequiresTheOnlyExistingIdenticalKindAndAnExactOne
//
//	tests: nativeKeepFor, nativeKeepRepair.apply, checkNativeKeptInstances
//	behaviour: unsafe counts, unmatched kinds and invalid keep decisions are refused
//	added: 2026-12-09
//	anti-test of: TestNativeKeepSeparatesExistingAndNewRolesInModelRepair
func TestNativeKeepRequiresTheOnlyExistingIdenticalKindAndAnExactOne(t *testing.T) {
	// A broken implementation that keeps whatever collides passes the
	// repair test and fails here.
	env := nativeEvidence{
		ID: "water/day", Kind: nativeSet,
		Instances: []nativeInstance{{Name: "sampan", Kind: "sampan"}},
	}
	evidence := []nativeEvidence{env, {ID: "constructor/sampan", Kind: nativeConstructor}}
	draft := `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`
	_, _, err := readNativeSelection(draft, evidence)
	var collision *nativeSelectionCollision
	if !errors.As(err, &collision) {
		t.Fatal(err)
	}
	for _, brief := range []string{"show two sampans", "show one or two sampans", "show one new sampan",
		"show one sampan and an extra sampan", "could you render one picture of a sampan", "show one sampan with seed 7"} {
		if _, ok := nativeKeepFor(brief, collision); ok {
			t.Errorf("unsafe keep for %q", brief)
		}
	}
	keep, ok := nativeKeepFor("show 1 wooden sampan", collision)
	if !ok {
		t.Fatal("clear counted request was refused")
	}
	for _, reply := range []string{`{"keep":[]}`, `{"keep":["another"]}`,
		`{"keep":["sampan"],"unresolved":["actual subject"]}`} {
		if err := keep.apply(reply, func(string) error {
			t.Fatal("invalid decision advanced")
			return nil
		}); err == nil {
			t.Errorf("invalid reply passed: %s", reply)
		}
	}
	for _, source := range []string{
		"scene: {set: {things: {sampan: {kind: boat}}}}",
		"scene: {set: {things: {sampan: {kind: sampan}, another: {kind: sampan}}}}",
	} {
		var tree yaml.Node
		if err := yaml.Unmarshal([]byte(source), &tree); err != nil {
			t.Fatal(err)
		}
		if err := checkNativeKeptInstances(env.Instances, tree.Content[0]); err == nil {
			t.Errorf("mismatched source passed: %s", source)
		}
	}
}

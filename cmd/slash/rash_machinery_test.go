package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"mvdan.cc/sh/v3/interp"
)

// scenery is a request no machinery route claims.
const scenery = "a quiet cove in fog"

// plannerHome points the settings at a native-models file with this
// content and gives a shell and a handler context in the same folder.
func plannerHome(t *testing.T, content string) (*shell, interp.HandlerContext) {
	t.Helper()
	root := t.TempDir()
	put(t, root, "native-models", content)
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	return &shell{root: root},
		interp.HandlerContext{Dir: root, Stdout: io.Discard, Stderr: io.Discard}
}

// TestSketchMachineryLeavesMLXToItsOwnRoute
//
//	tests: shell.sketchMachinery
//	behaviour: the mlx provider is never claimed by the machinery routes
//	added: 2026-12-11
func TestSketchMachineryLeavesMLXToItsOwnRoute(t *testing.T) {
	handled, err := (&shell{}).sketchMachinery(t.Context(), interp.HandlerContext{},
		rashMLX, request{words: "invent a new radial engine"})
	if handled || err != nil {
		t.Errorf("claimed an mlx request: %t, %v", handled, err)
	}
}

// TestSketchMachineryRefusesAnEngineItCannotBuild
//
//	tests: shell.sketchMachinery
//	behaviour: a radial or rotary design, or an engine of no family, is answered with what to ask
//	added: 2026-12-11
//	anti-test of: TestSketchMachineryLeavesMLXToItsOwnRoute
func TestSketchMachineryRefusesAnEngineItCannotBuild(t *testing.T) {
	// A router that ignored the provider passes the positive only if it
	// claimed nothing, and claims all three requests here.
	for _, item := range []struct{ words, want string }{
		{"invent a new radial engine", "original radial engine design"},
		{"design an original rotary engine", "original rotary engine design"},
		{"design a new engine", "choose an engine family"},
	} {
		handled, err := (&shell{}).sketchMachinery(t.Context(),
			interp.HandlerContext{}, rashLocal, request{words: item.words})
		if !handled || err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("for %q got %t, %v", item.words, handled, err)
		}
	}
}

// TestSketchMachineryReportsABadPlannerMode
//
//	tests: shell.sketchMachinery
//	behaviour: a request no route claims reaches the native planner, whose bad mode is an error
//	added: 2026-12-11
func TestSketchMachineryReportsABadPlannerMode(t *testing.T) {
	inside, here := plannerHome(t, "rash-planner-mode sideways\n")
	handled, err := inside.sketchMachinery(t.Context(), here, rashLocal,
		request{words: scenery})
	if !handled || err == nil || !strings.Contains(err.Error(), "rash-planner-mode") {
		t.Errorf("got %t, %v", handled, err)
	}
}

// TestSketchMachineryLeavesSceneryToWholeSetAuthoringWhenThePlannerIsOff
//
//	tests: shell.sketchMachinery
//	behaviour: with the planner off an ordinary scene request is left unclaimed and without error
//	added: 2026-12-11
//	anti-test of: TestSketchMachineryReportsABadPlannerMode
func TestSketchMachineryLeavesSceneryToWholeSetAuthoringWhenThePlannerIsOff(t *testing.T) {
	// A router that read the planner mode as an error whatever it is
	// passes the positive and claims the request here.
	inside, here := plannerHome(t, "rash-planner-mode off\n")
	handled, err := inside.sketchMachinery(t.Context(), here, rashLocal,
		request{words: scenery})
	if handled || err != nil {
		t.Errorf("got %t, %v", handled, err)
	}
}

// TestMachineryInstructionIsTheRequestInLowerCaseWithoutItsPunctuation
//
//	tests: machineryInstruction
//	behaviour: spacing, case and end punctuation are removed and the words are kept
//	added: 2026-12-11
func TestMachineryInstructionIsTheRequestInLowerCaseWithoutItsPunctuation(t *testing.T) {
	if got := machineryInstruction("  Design   an ENGINE ?! "); got != "design an engine" {
		t.Errorf("got %q", got)
	}
}

// TestMachineryInstructionKeepsTheInnerWordsAndPunctuation
//
//	tests: machineryInstruction
//	behaviour: punctuation inside the request stays as it was written
//	added: 2026-12-11
//	anti-test of: TestMachineryInstructionIsTheRequestInLowerCaseWithoutItsPunctuation
func TestMachineryInstructionKeepsTheInnerWordsAndPunctuation(t *testing.T) {
	// A normalizer that stripped all punctuation passes the positive and
	// loses the comma and the hyphen here.
	if got := machineryInstruction("Make a three-cylinder engine, please."); got !=
		"make a three-cylinder engine, please" {
		t.Errorf("got %q", got)
	}
}

// TestAsksForAnEngineRecognizesTheShortRequests
//
//	tests: asksForAnEngine
//	behaviour: each short request for an unspecified engine is recognized in any case and spacing
//	added: 2026-12-11
func TestAsksForAnEngineRecognizesTheShortRequests(t *testing.T) {
	for _, words := range []string{"design an engine", "Design a new engine.",
		"make me a new engine", "invent  an engine", "design an original engine"} {
		if !asksForAnEngine(words) {
			t.Errorf("did not recognize %q", words)
		}
	}
}

// TestAsksForAnEngineLeavesASpecificEngineAlone
//
//	tests: asksForAnEngine
//	behaviour: a request that names a kind or a purpose is not a request for any engine
//	added: 2026-12-11
//	anti-test of: TestAsksForAnEngineRecognizesTheShortRequests
func TestAsksForAnEngineLeavesASpecificEngineAlone(t *testing.T) {
	// A matcher that looked for the word engine passes the positive and
	// takes each request here.
	for _, words := range []string{"design a new inline engine",
		"design an engine for a boat", "show the engine"} {
		if asksForAnEngine(words) {
			t.Errorf("took %q for a request for any engine", words)
		}
	}
}

// TestUnbuiltEngineFamilyNamesTheFamilyAskedFor
//
//	tests: unbuiltEngineFamily
//	behaviour: a request to invent a radial or rotary engine gives that family
//	added: 2026-12-11
func TestUnbuiltEngineFamilyNamesTheFamilyAskedFor(t *testing.T) {
	for words, want := range map[string]string{
		"invent a new radial engine":        "radial",
		"design an original rotary engines": "rotary",
	} {
		if got := unbuiltEngineFamily(words); got != want {
			t.Errorf("for %q got %q, want %q", words, got, want)
		}
	}
}

// TestUnbuiltEngineFamilyIsEmptyWithoutAnEngineADesignWordAndAFamily
//
//	tests: unbuiltEngineFamily
//	behaviour: a missing engine, design word or family gives no family
//	added: 2026-12-11
//	anti-test of: TestUnbuiltEngineFamilyNamesTheFamilyAskedFor
func TestUnbuiltEngineFamilyIsEmptyWithoutAnEngineADesignWordAndAFamily(t *testing.T) {
	// A function that looked for the family word alone passes the positive
	// and names a family for each request here.
	for _, words := range []string{"design a new inline engine",
		"show a radial engine", "invent a new radial saw"} {
		if got := unbuiltEngineFamily(words); got != "" {
			t.Errorf("for %q got %q", words, got)
		}
	}
}

// TestMatchesOfferedFamilyAcceptsTheNameOrOneOmittedLetter
//
//	tests: matchesOfferedFamily
//	behaviour: the family name, or the name with one letter left out, is the offered family
//	added: 2026-12-11
func TestMatchesOfferedFamilyAcceptsTheNameOrOneOmittedLetter(t *testing.T) {
	for _, reply := range []string{"turbine", "tubine", "urbine", "turbin"} {
		if !matchesOfferedFamily(reply, "turbine") {
			t.Errorf("did not accept %q", reply)
		}
	}
}

// TestMatchesOfferedFamilyRefusesAnyOtherSpelling
//
//	tests: matchesOfferedFamily
//	behaviour: two letters left out, an extra letter or a changed letter is not the family
//	added: 2026-12-11
//	anti-test of: TestMatchesOfferedFamilyAcceptsTheNameOrOneOmittedLetter
func TestMatchesOfferedFamilyRefusesAnyOtherSpelling(t *testing.T) {
	// A matcher that compared lengths and not letters passes the positive
	// and accepts the changed letter here.
	for _, reply := range []string{"tubin", "turbines", "tarbin", "turbone", ""} {
		if matchesOfferedFamily(reply, "turbine") {
			t.Errorf("accepted %q", reply)
		}
	}
}

// TestEngineQuestionIsRefusedWhileAProposalAwaitsReview
//
//	tests: rashLoop.engineConversation
//	behaviour: with a proposal pending the engine question is not asked and the user is told why
//	added: 2026-12-11
func TestEngineQuestionIsRefusedWhileAProposalAwaitsReview(t *testing.T) {
	rig := newRig(t)
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		return nil, errors.New("finished routing")
	}
	rig.loop.pending = &edits.Revision{}
	if !rig.loop.engineConversation(t.Context(), "design a new engine") ||
		rig.loop.chooseEngine {
		t.Fatal("the question was asked over a pending proposal")
	}
	wants(t, rig.out.String(), "Type accept or discard on the current proposal")
}

// TestEngineQuestionIsAskedWhenNothingAwaitsReview
//
//	tests: rashLoop.engineConversation
//	behaviour: with no proposal pending the engine question is asked and its answer awaited
//	added: 2026-12-11
//	anti-test of: TestEngineQuestionIsRefusedWhileAProposalAwaitsReview
func TestEngineQuestionIsAskedWhenNothingAwaitsReview(t *testing.T) {
	// A conversation that refused the question whatever the state passes
	// the positive and never asks it here.
	rig := newRig(t)
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		return nil, errors.New("finished routing")
	}
	if !rig.loop.engineConversation(t.Context(), "design a new engine") ||
		!rig.loop.chooseEngine {
		t.Fatal("the question was not asked")
	}
	wants(t, rig.out.String(), "Which would you like to design")
}

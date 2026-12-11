package main

import (
	"context"
	"errors"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

func TestStartingANewSketchKeepsTheOldSetOnFailure(t *testing.T) {
	rig := newRig(t)
	current := rig.loop.session
	calls := 0
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		calls++
		if words != "an Amber voxel tower" {
			t.Fatalf("description changed to %q", words)
		}
		return nil, errors.New("could not draw tower")
	}
	rig.loop.command(t.Context(), "Start a new sketch of an Amber voxel tower")
	wants(t, rig.out.String(), "could not draw tower")
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "new sketch make a planetary gearbox")
	wants(t, rig.out.String(), "accept or discard")
	if calls != 1 || rig.loop.session != current {
		t.Fatal("the current set was replaced or a pending choice was lost")
	}
}

func TestSketchCanAskForItsSubjectAndListAWholeFamily(t *testing.T) {
	rig := newRig(t)
	old := rig.loop.session
	var launched []string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		launched = append(launched, words)
		return nil, errors.New("finished routing")
	}
	rig.loop.command(t.Context(), "new sketch")
	wants(t, rig.out.String(), "What would you like to sketch?")
	rig.loop.command(t.Context(), "turbine")
	wants(t, rig.out.String(), "Gas turbine displays (38)", "ge-lm2500")
	rig.out.Reset()
	rig.loop.command(t.Context(), "new sketch turbine")
	wants(t, rig.out.String(), "Gas turbine displays (38)")
	rig.loop.command(t.Context(), "new sketch")
	rig.loop.command(t.Context(), "cancel")
	rig.loop.command(t.Context(), "new sketch")
	rig.loop.command(t.Context(), "help")
	if len(launched) != 0 || rig.loop.session != old || rig.loop.awaitSketchSubject {
		t.Fatalf("a question, catalog or cancellation changed the scene: %v", launched)
	}
	rig.loop.command(t.Context(), "new sketch")
	rig.loop.command(t.Context(), "a quiet cove in fog")
	if len(launched) != 1 || launched[0] != "a quiet cove in fog" {
		t.Fatalf("new scene description reached %v", launched)
	}
}

func TestBareRashGadgetGoesThroughTheAuthoredRoute(t *testing.T) {
	chat, _, _, out := opened(t)
	chat.authorGadget = func(_ context.Context, asked request) (bool, error) {
		return asked.words == "show me a planetary gearbox", errors.New("assembly fixture missing")
	}
	err := chat.handle(t.Context(), request{words: "show me a planetary gearbox"})
	if err == nil {
		t.Fatal("gadget starter failure was lost")
	}
	wants(t, out.String(), "assembly fixture missing")
}

func TestOriginalEngineQuestionContinuesAtThePrompt(t *testing.T) {
	rig := newRig(t)
	var started []string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		started = append(started, words)
		return nil, errors.New("finished routing")
	}
	rig.loop.command(t.Context(), "design a new engine")
	wants(t, rig.out.String(), "Reply inline or turbine")
	rig.loop.command(t.Context(), "inline")
	if len(started) != 1 || started[0] != "design a new inline reciprocating engine" {
		t.Fatalf("unexpected engine choice %v", started)
	}
	rig.loop.command(t.Context(), "design a new engine")
	rig.loop.command(t.Context(), "help")
	if rig.loop.chooseEngine {
		t.Fatal("kept an expired family choice")
	}
	rig.loop.command(t.Context(), "what engines can you design?")
	wants(t, rig.out.String(), "original inline reciprocating engine", "gadget catalog")
}

func TestEngineChoiceRecognizesDroppedLetterOnlyInContext(t *testing.T) {
	rig := newRig(t)
	var launched []string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop, error) {
		launched = append(launched, words)
		return nil, errors.New("finished routing")
	}
	if rig.loop.engineConversation(t.Context(), "tubine") {
		t.Fatal("started an engine outside the family question")
	}
	rig.loop.command(t.Context(), "design a new engine")
	rig.loop.command(t.Context(), "tubine")
	if len(launched) != 1 || launched[0] != "design a new turbine" || rig.loop.chooseEngine {
		t.Fatalf("choice produced %v and pending=%t", launched, rig.loop.chooseEngine)
	}
}

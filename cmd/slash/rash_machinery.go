package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
	"mvdan.cc/sh/v3/interp"
)

// sketchMachinery serves the same artist requests from sketch, rash, and new sketch.
func (inside *shell) sketchMachinery(ctx context.Context, here interp.HandlerContext, provider rashProvider, asked request) (bool, error) {
	if provider == rashMLX {
		return false, nil
	}
	if handled, err := inside.sketchMachineStudy(ctx, here, provider, asked); handled || err != nil {
		return handled, err
	}
	if provider == rashLocal && asked.source == nil && asked.given == nil {
		if family := unbuiltEngineFamily(asked.words); family != "" {
			return true, fmt.Errorf("original %s engine design needs a qualified geometry builder. Type “list %s engines” to explore the authored examples", family, family)
		}
		if asksForAnEngine(asked.words) {
			return true, fmt.Errorf("choose an engine family. Try “design a new three-cylinder inline engine” or “design a new two-stage turbine”")
		}
	}
	for _, open := range []func(context.Context, interp.HandlerContext, rashProvider, request) (bool, error){
		inside.sketchFictionalPowerStation, inside.sketchAuthoredPowerExhibit, inside.sketchTurbineDesign, inside.sketchGeneratedEngine, inside.sketchWorkshop, inside.sketchAuthoredGadget,
	} {
		if handled, err := open(ctx, here, provider, asked); handled || err != nil {
			return handled, err
		}
	}
	if provider == rashLocal && asked.source == nil && asked.given == nil &&
		(wantsInlineSchemaAuthoring(asked.words) || tabletopStudy(asked)) {
		return false, nil
	}
	if handled, err := inside.sketchNativeStudy(ctx, here, provider, asked); handled || err != nil {
		return handled, err
	}
	return inside.sketchSceneryStudy(ctx, here, provider, asked)
}

// machineryInstruction normalizes a short machinery request for matching.
func machineryInstruction(words string) string {
	line := strings.Join(strings.Fields(words), " ")
	return strings.ToLower(strings.Trim(line, " .?!"))
}

// asksForAnEngine recognizes a short request for an engine without a specific subtype.
func asksForAnEngine(words string) bool {
	switch machineryInstruction(words) {
	case "design an engine", "design a new engine", "make a new engine", "make me a new engine", "invent an engine",
		"invent a new engine", "build a new engine", "design an original engine":
		return true
	}
	return false
}

// unbuiltEngineFamily identifies named engine families that lack a matching model.
func unbuiltEngineFamily(words string) string {
	if !dispatch.Mentions(words, "engine", "engines") || !dispatch.Mentions(words, "invent", "new", "original", "custom", "design") {
		return ""
	}
	for _, family := range []string{"radial", "rotary"} {
		if dispatch.Mentions(words, family) {
			return family
		}
	}
	return ""
}

// matchesOfferedFamily accepts one omitted letter in a displayed choice.
// It is used only in the reply to the engine-family question.
func matchesOfferedFamily(reply, family string) bool {
	if reply == family {
		return true
	}
	if len(reply)+1 != len(family) {
		return false
	}
	for i := range family {
		if reply == family[:i]+family[i+1:] {
			return true
		}
	}
	return false
}

// engineConversation handles direct artist requests before a general scene edit.
func (loop *rashLoop) engineConversation(ctx context.Context, line string) bool {
	choosing := loop.chooseEngine
	loop.chooseEngine = false
	if loop.startSketch == nil {
		return false
	}
	words := machineryInstruction(line)
	if choosing {
		switch {
		case matchesOfferedFamily(words, "inline"), words == "inline engine", words == "reciprocating", words == "reciprocating engine":
			return loop.startNewSketch(ctx, "new sketch design a new inline reciprocating engine")
		case matchesOfferedFamily(words, "turbine"), words == "power turbine":
			return loop.startNewSketch(ctx, "new sketch design a new turbine")
		}
	}
	if asksForAnEngine(strings.TrimPrefix(words, "new sketch ")) {
		if loop.pending != nil {
			loop.rashMessage(roleStatus, "Type accept or discard on the current proposal before starting another scene.")
			return true
		}
		loop.rashMessage(rolePlace, "Which would you like to design, an inline reciprocating engine or a turbine?")
		look := loop.paint
		fmt.Fprintln(loop.out, look.rashSpan(roleCount, "Reply ")+look.rashSpan(roleMarker, "inline")+
			look.rashSpan(roleCount, " or ")+look.rashSpan(roleMarker, "turbine")+look.rashSpan(roleCount, "."))
		loop.chooseEngine = true
		return true
	}
	switch words {
	case "what engines can you design", "what engines can you make", "what new engines can you make":
		fmt.Fprintln(loop.out, loop.paint.rashHints("I can design an original inline reciprocating engine or a staged inspection turbine.", roleCount))
		fmt.Fprintln(loop.out, loop.paint.rashHints("Try “design a new three-cylinder inline engine”. Type “gadget catalog” to see the authored machines.", roleCount))
		return true
	}
	if strings.HasPrefix(words, "new sketch ") {
		return false
	}
	_, station := authoredPowerSubject(line)
	if requestedMachineStudy(line) || wantsGeneratedInlineEngine(line) || wantsTurbineDesign(line) ||
		wantsFictionalPowerStation(line) || station || unbuiltEngineFamily(line) != "" {
		return loop.startNewSketch(ctx, "new sketch "+line)
	}
	return false
}

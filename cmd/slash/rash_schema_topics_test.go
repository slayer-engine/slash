package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// TestAReferenceToNoDefinitionFindsNothing
//
//	tests: shrinker.definition
//	behaviour: a reference to a definition the schema lacks gives an empty definition
//	added: 2026-12-11
//	anti-test of: TestLargePlanetSchemaStillExposesTheNativeConstructors
func TestAReferenceToNoDefinitionFindsNothing(t *testing.T) {
	// A lookup that returned the nearest definition passes the planet test
	// and fails here.
	var document map[string]any
	if err := json.Unmarshal(set.EcosystemV2Schema(), &document); err != nil {
		t.Fatal(err)
	}
	defs := document["$defs"].(map[string]any)
	if got := (shrinker{definitions: defs}).definition("#/$defs/planet/properties/no-such-deck"); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// TestLargePlanetSchemaStillExposesTheNativeConstructors
//
//	tests: authorSchemaGuidance, shrinker.definition
//	behaviour: a blue planet brief gets the body constructors within the budget and nested references resolve
//	added: 2026-12-11
func TestLargePlanetSchemaStillExposesTheNativeConstructors(t *testing.T) {
	grounding := realAuthorGrounding(t)
	guidance := authorSchemaGuidance(grounding, request{words: "a blue planet in orbit"})
	wants(t, guidance, "scene.world.bodies", "hot-jupiter", "template", "radius", "detail")
	if len(guidance) > maxAuthorGuidanceBytes {
		t.Fatal("planetary constructors exceeded the prompt budget")
	}
	raw := set.EcosystemV2Schema()
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	defs := document["$defs"].(map[string]any)
	if deck := (shrinker{definitions: defs}).definition("#/$defs/planet/properties/deck"); len(deck) == 0 {
		t.Fatal("planet deck schema disappeared at its nested reference")
	}
}

// TestASchemaWithNoInlineSectionsGroundsNothing
//
//	tests: authorSchemaGrounding, authorSchemaGuidance
//	behaviour: a schema with no scene sections gives no fragments and no guidance
//	added: 2026-12-11
//	anti-test of: TestAuthorGuidanceDiscoversNewInlineSections
func TestASchemaWithNoInlineSectionsGroundsNothing(t *testing.T) {
	// A grounder that invented a section passes the discovery test and fails here.
	fragments, err := authorSchemaGrounding([]byte(`{"properties":{}}`))
	if err != nil || len(fragments) != 0 || authorSchemaGuidance(fragments, request{words: "draw a tidal ribbon"}) != "" {
		t.Fatalf("got %v, %v", fragments, err)
	}
}

// TestAuthorGuidanceDiscoversNewInlineSections
//
//	tests: authorSchemaGrounding, authorSchemaGuidance
//	behaviour: a new world section in the schema reaches the prompt with its required fields
//	added: 2026-12-11
func TestAuthorGuidanceDiscoversNewInlineSections(t *testing.T) {
	schema := []byte(`{"properties":{"scene":{"$ref":"#/$defs/scene"}},"$defs":{"scene":{"properties":{"world":{"properties":{"tidal-ribbons":{"type":"object","required":["period"]}}}}}}}`)
	fragments, err := authorSchemaGrounding(schema)
	if err != nil {
		t.Fatal(err)
	}
	guidance := authorSchemaGuidance(fragments, request{words: "draw a tidal ribbon"})
	if !strings.Contains(guidance, "scene.world.tidal-ribbons") || !strings.Contains(guidance, "period") {
		t.Fatalf("new schema feature missing from the model prompt: %q", guidance)
	}
}

// TestATerrestrialBriefGetsNoPlanetaryRules
//
//	tests: compactWorldInstruction, wantsPlanetaryStudy
//	behaviour: stars over a mountain lake get no planetary instruction
//	added: 2026-12-11
//	anti-test of: TestPlanetaryPromptUsesAReaderCheckedNativeSet
func TestATerrestrialBriefGetsNoPlanetaryRules(t *testing.T) {
	// A router that gave planetary rules to any brief with stars passes the
	// planetary test and fails here.
	asked := request{words: "add stars over the mountain lake"}
	if got := compactWorldInstruction(asked, authorSchemaGuidance(realAuthorGrounding(t), asked)); strings.HasPrefix(got, compactPlanetRules) {
		t.Fatalf("got %.60q", got)
	}
}

// TestPlanetaryPromptUsesAReaderCheckedNativeSet
//
//	tests: compactWorldInstruction, wantsPlanetaryStudy
//	behaviour: a gas giant brief gets the planetary rules and a set the reader checks
//	added: 2026-12-11
func TestPlanetaryPromptUsesAReaderCheckedNativeSet(t *testing.T) {
	asked := request{words: "hey can you create a scene with a blue gas giant orbiting very close to a star"}
	guidance := authorSchemaGuidance(realAuthorGrounding(t), asked)
	text := compactWorldInstruction(asked, guidance)
	wants(t, text, "scene.world.bodies", "neptune", "hot-jupiter", "charon")
	if _, _, err := (rashSession{}).check(planetaryEnvelope, request{}); err != nil {
		t.Fatal(err)
	}
	if wantsPlanetaryStudy("add stars over the mountain lake") {
		t.Fatal("a terrestrial landscape selected planetary authoring")
	}
}

// TestAnUnrelatedRequestOffersNoNativeCard
//
//	tests: shortlistNative
//	behaviour: a request about a quiet lake offers no card for a can
//	added: 2026-12-11
//	anti-test of: TestPoliteArtistRequestDoesNotOfferAContainer
func TestAnUnrelatedRequestOffersNoNativeCard(t *testing.T) {
	// A shortlist that offered every card passes the polite request test and
	// fails here.
	cards := []nativeEvidence{{Name: "can", Kind: nativeConstructor, ID: "constructor/can"}}
	if list := shortlistNative("a quiet lake at dawn", cards); len(list.Evidence) != 0 {
		t.Fatalf("got %+v", list)
	}
}

// TestPoliteArtistRequestDoesNotOfferAContainer
//
//	tests: shortlistNative
//	behaviour: a polite can you is not a can, and a tin can still is
//	added: 2026-12-11
func TestPoliteArtistRequestDoesNotOfferAContainer(t *testing.T) {
	cards := []nativeEvidence{{Name: "can", Kind: nativeConstructor, ID: "constructor/can"}}
	if list := shortlistNative("Hey can you create a scene with a blue gas giant", cards); len(list.Evidence) != 0 {
		t.Fatalf("conversational can was interpreted as a physical subject: %+v", list)
	}
	if len(shortlistNative("Hey can you create a tin can", cards).Evidence) != 1 {
		t.Fatal("lost an actual can")
	}
}

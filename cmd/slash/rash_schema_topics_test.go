package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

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
func TestPoliteArtistRequestDoesNotOfferAContainer(t *testing.T) {
	cards := []nativeEvidence{{Name: "can", Kind: nativeConstructor, ID: "constructor/can"}}
	if list := shortlistNative("Hey can you create a scene with a blue gas giant", cards); len(list.Evidence) != 0 {
		t.Fatalf("conversational can was interpreted as a physical subject: %+v", list)
	}
	if len(shortlistNative("Hey can you create a tin can", cards).Evidence) != 1 {
		t.Fatal("lost an actual can")
	}
}

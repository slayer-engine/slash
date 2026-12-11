package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

func TestAuthorWorldExamplesUseTheCheckedSetReader(t *testing.T) {
	reply, ok := answerOf(plinthExample)
	if !ok {
		t.Fatal("invalid sample set envelope")
	}
	world := reply.Set["scene"].(map[string]any)["world"].(map[string]any)
	for _, path := range []string{"scene.world.sky", "scene.world.suns", "scene.world.cloud-decks"} {
		var value any
		if err := json.Unmarshal([]byte(authorWorldExample(path)), &value); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		world[strings.TrimPrefix(path, "scene.world.")] = value
	}
	body, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := (rashSession{}).check(string(body), request{}); err != nil {
		t.Fatal(err)
	}
}

func TestCompactWorldIncludesSelectedShapesAndKeepsOtherRoutes(t *testing.T) {
	fragments := realAuthorGrounding(t)
	ask := request{words: "A twilight view under a low directional sun and pink clouds."}
	instruction := compactWorldInstruction(ask, authorSchemaGuidance(fragments, ask))
	wants(t, instruction, `"space"`, `"cannot_express"`, "scene.world.suns", "scene.world.sky",
		"scene.world.cloud-decks", "Example JSON value at this path")
	if len(instruction) > maxAuthorGuidanceBytes+len(compactWorldRules)+len(plinthExample)+2 {
		t.Fatalf("compact prompt is %d bytes", len(instruction))
	}
	for _, unexpected := range []string{"surface-wake", "manufactory's kinds", "scene.world.fizzes"} {
		if strings.Contains(instruction, unexpected) {
			t.Errorf("compact prompt included %q", unexpected)
		}
	}
	source, err := setdoc.NewDocument("studio.yaml", []byte("scene: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []request{
		{words: "A twilight view."},
		{words: ask.words + " A sailing boat."},
		{words: ask.words, source: source},
	} {
		if got := compactWorldInstruction(other, authorSchemaGuidance(fragments, other)); got != "" {
			t.Errorf("compact prompt unexpectedly used for %q", other.words)
		}
	}
}

func TestCompactWorldRepairUsesSpecificPathsAndRestartsEnvelope(t *testing.T) {
	got := retryCompactWorld("Request: twilight",
		"rash.yaml:23: validation failed\n  - at '/scene/world/sky': missing property 'ground'\n"+
			"  - at '/scene/world/suns/key/toward': minItems: got 2, want 3")
	wants(t, got, "Request: twilight", "'ground'", "toward", "got 2", "scene inside set")
	if strings.Contains(got, "rash.yaml") {
		t.Error("repair retained a location with no actionable information")
	}
}

func TestAuthorWorldFindsOnlyNamedNativeKinds(t *testing.T) {
	hints := authorWorldKindHints("three boulders at sunrise")
	wants(t, hints, "mentioned in the brief: boulder.", `"kind":"boulder"`)
	if strings.Contains(hints, "cobble") || authorWorldKindHints("quiet salt, rose sky") != "" {
		t.Fatal("unrelated native kind was selected")
	}
}

func TestAuthorWorldRejectsBuriedOpaqueCamera(t *testing.T) {
	inside := strings.Replace(plinthExample, "[3, -5, 2.5]", "[0, 0, 0.3]", 1)
	inside = strings.Replace(inside, "[0, 0, 0.2]", "[0, 1, 0.2]", 1)
	for _, test := range []struct {
		name, json string
		inside     bool
	}{
		{"opaque box", inside, true},
		{"outside", plinthExample, false},
		{"clear box", strings.Replace(inside, `"limestone": {"colour"`,
			`"limestone": {"clear":{"through":1,"index":1.33,"gloss":1,"rank":0},"colour"`, 1), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, _, err := (rashSession{}).check(test.json, request{})
			if err != nil {
				t.Fatal(err)
			}
			err = checkCompactWorldEye([]byte(raw))
			if test.inside && (err == nil || !strings.Contains(err.Error(), "opaque scene.world.boxes.plinth")) {
				t.Fatalf("wanted actionable buried-camera refusal, got %v", err)
			}
			if !test.inside && err != nil {
				t.Fatal(err)
			}
		})
	}
}

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// TestAnUnlistedWorldPathHasNoExample
//
//	tests: authorWorldExample
//	behaviour: a path with no embedded example gives the empty text
//	added: 2026-12-11
//	anti-test of: TestAuthorWorldExamplesUseTheCheckedSetReader
func TestAnUnlistedWorldPathHasNoExample(t *testing.T) {
	// A lookup that answered the sky example for every path passes the
	// positive test and fails here.
	if got := authorWorldExample("scene.world.fizzes"); got != "" {
		t.Fatalf("got %q", got)
	}
}

// TestAuthorWorldExamplesUseTheCheckedSetReader
//
//	tests: authorWorldExample
//	behaviour: the sky, sun and cloud-deck examples each pass the set reader inside a reply
//	added: 2026-12-11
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

// TestStudioPlanetAndSeaBriefsTakeTheirOwnInstructions
//
//	tests: compactWorldInstruction
//	behaviour: a tabletop brief and a planet brief get their own rules, and a boat brief gets none
//	added: 2026-12-11
//	anti-test of: TestCompactWorldIncludesSelectedShapesAndKeepsOtherRoutes
func TestStudioPlanetAndSeaBriefsTakeTheirOwnInstructions(t *testing.T) {
	// An instruction that was always the compact world rules passes the
	// positive test and fails here.
	got := compactWorldInstruction(request{words: studioCheckBrief}, "")
	if !strings.HasPrefix(got, compactStudioRules) {
		t.Errorf("tabletop got %.60q", got)
	}
	got = compactWorldInstruction(request{words: "a gas giant"}, "\n\nscene.world.bodies\n")
	if !strings.HasPrefix(got, compactPlanetRules) {
		t.Errorf("planet got %.60q", got)
	}
	guidance := "\n\nscene.world.sky\n\n\nscene.world.suns\n"
	if got := compactWorldInstruction(request{words: "A sailing boat under a low sun."}, guidance); got != "" {
		t.Errorf("a boat got %.60q", got)
	}
}

// TestCompactWorldIncludesSelectedShapesAndKeepsOtherRoutes
//
//	tests: compactWorldInstruction, eligibleCompactWorld
//	behaviour: a sky, sun and cloud brief gets the compact rules with its shapes, others get none
//	added: 2026-12-11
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

// TestAReplyWithNoReportedPathGetsItsOwnTextBackBounded
//
//	tests: retryCompactWorld
//	behaviour: text with no path line comes back cut to a bound without a split letter, paths stop at five
//	added: 2026-12-11
//	anti-test of: TestCompactWorldRepairUsesSpecificPathsAndRestartsEnvelope
func TestAReplyWithNoReportedPathGetsItsOwnTextBackBounded(t *testing.T) {
	// A repair that only ever listed every path line passes the positive
	// test and fails here.
	got := retryCompactWorld("Request", "a"+strings.Repeat("é", 700))
	if !strings.Contains(got, "a"+strings.Repeat("é", 10)) || strings.ToValidUTF8(got, "") != got || len(got) > 1700 {
		t.Fatalf("the fallback is %d bytes: %.80q", len(got), got)
	}
	var lines []string
	for _, name := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} {
		lines = append(lines, "- at '/scene/world/"+name+"': bad")
	}
	got = retryCompactWorld("Request", strings.Join(lines, "\n"))
	if !strings.Contains(got, "/p5'") || strings.Contains(got, "/p6'") {
		t.Fatalf("paths were not capped at five: %q", got)
	}
}

// TestCompactWorldRepairUsesSpecificPathsAndRestartsEnvelope
//
//	tests: retryCompactWorld
//	behaviour: a repair lists the reader's failing paths and asks for a fresh whole reply
//	added: 2026-12-11
func TestCompactWorldRepairUsesSpecificPathsAndRestartsEnvelope(t *testing.T) {
	got := retryCompactWorld("Request: twilight",
		"rash.yaml:23: validation failed\n  - at '/scene/world/sky': missing property 'ground'\n"+
			"  - at '/scene/world/suns/key/toward': minItems: got 2, want 3")
	wants(t, got, "Request: twilight", "'ground'", "toward", "got 2", "scene inside set")
	if strings.Contains(got, "rash.yaml") {
		t.Error("repair retained a location with no actionable information")
	}
}

// TestNamedKindsStopAtTheLimitEvenWhenMoreAreMentioned
//
//	tests: authorWorldMentionedKinds
//	behaviour: two named kinds give one name under a limit of one and both under a limit of two
//	added: 2026-12-11
//	anti-test of: TestAuthorWorldFindsOnlyNamedNativeKinds
func TestNamedKindsStopAtTheLimitEvenWhenMoreAreMentioned(t *testing.T) {
	// A search that ignored the limit passes the positive test and fails here.
	const brief = "a boulder and a log"
	if got := authorWorldMentionedKinds(brief, 1); len(got) != 1 {
		t.Errorf("limit one gave %v", got)
	}
	if got := authorWorldMentionedKinds(brief, 2); len(got) != 2 {
		t.Errorf("limit two gave %v", got)
	}
}

// TestAuthorWorldFindsOnlyNamedNativeKinds
//
//	tests: authorWorldKindHints, authorWorldMentionedKinds
//	behaviour: a brief naming a boulder gets that kind's hint and no unrelated kind
//	added: 2026-12-11
func TestAuthorWorldFindsOnlyNamedNativeKinds(t *testing.T) {
	hints := authorWorldKindHints("three boulders at sunrise")
	wants(t, hints, "mentioned in the brief: boulder.", `"kind":"boulder"`)
	if strings.Contains(hints, "cobble") || authorWorldKindHints("quiet salt, rose sky") != "" {
		t.Fatal("unrelated native kind was selected")
	}
}

// plinthScene is the plinth example after change has altered its scene and
// world, in the form the checks take.
func plinthScene(t *testing.T, change func(scene, world map[string]any)) []byte {
	t.Helper()
	reply, ok := answerOf(plinthExample)
	if !ok {
		t.Fatal("invalid sample set envelope")
	}
	scene := reply.Set["scene"].(map[string]any)
	change(scene, scene["world"].(map[string]any))
	body, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := (rashSession{}).check(string(body), request{})
	if err != nil {
		t.Fatal(err)
	}
	return []byte(raw)
}

// TestAnEyeInsideAnOpaqueSphereIsRefusedButNotInsideAClearOne
//
//	tests: checkCompactWorldEye
//	behaviour: an eye inside an opaque sphere is refused, inside a clear one or with two cameras it is not
//	added: 2026-12-11
//	anti-test of: TestAuthorWorldRejectsBuriedOpaqueCamera
func TestAnEyeInsideAnOpaqueSphereIsRefusedButNotInsideAClearOne(t *testing.T) {
	// A check that looked at boxes only passes the positive test and fails here.
	ball := func(material string) func(scene, world map[string]any) {
		return func(scene, world map[string]any) {
			world["materials"].(map[string]any)["glass"] = map[string]any{
				"colour": map[string]any{"srgb_linear": []any{0.8, 0.9, 1}},
				"clear":  map[string]any{"through": 1, "index": 1.33, "gloss": 1, "rank": 0}, "source": "eye"}
			world["spheres"] = map[string]any{"ball": map[string]any{"middle": []any{3, -5, 2.5},
				"radius": 1, "material": material, "source": "eye"}}
		}
	}
	err := checkCompactWorldEye(plinthScene(t, ball("limestone")))
	if err == nil || !strings.Contains(err.Error(), "opaque scene.world.spheres.ball") {
		t.Fatalf("got %v", err)
	}
	if err := checkCompactWorldEye(plinthScene(t, ball("glass"))); err != nil {
		t.Fatalf("a clear sphere was refused: %v", err)
	}
	twoCameras := plinthScene(t, func(scene, world map[string]any) {
		ball("limestone")(scene, world)
		cameras := scene["cameras"].(map[string]any)
		for _, camera := range cameras {
			cameras["second"] = camera
			break
		}
	})
	if err := checkCompactWorldEye(twoCameras); err != nil {
		t.Fatalf("a scene with two cameras was checked: %v", err)
	}
	// A camera stood off a thing cannot be placed without the thing's
	// place, so there is no eye to find inside anything.
	placed := plinthScene(t, func(scene, world map[string]any) {
		ball("limestone")(scene, world)
		scene["recipes"] = map[string]any{"fern": map[string]any{"plant": map[string]any{"family": "fern", "species": "fern"}}}
		scene["set"] = map[string]any{"things": map[string]any{"fern": map[string]any{
			"recipe": "fern", "seed": 1, "complexity": "quick", "east": 0, "north": 0}}}
		scene["cameras"] = map[string]any{"only": map[string]any{
			"orientation": map[string]any{"point_to": "fern"},
			"location": map[string]any{"loc_relative": map[string]any{
				"object": "fern", "standoff_x": 3, "standoff_y": -5, "standoff_z": 2.5}}}}
	})
	if err := checkCompactWorldEye(placed); err != nil {
		t.Fatalf("a camera stood off a thing was checked: %v", err)
	}
	if err := checkCompactWorldEye([]byte("scene: [")); err == nil {
		t.Fatal("an unreadable set was accepted")
	}
}

// TestAuthorWorldRejectsBuriedOpaqueCamera
//
//	tests: checkCompactWorldEye
//	behaviour: an eye inside an opaque box is refused, one outside or inside a clear box is not
//	added: 2026-12-11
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

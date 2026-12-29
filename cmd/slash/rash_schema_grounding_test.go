package main

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

func realAuthorGrounding(t *testing.T) []authorSchemaFragment {
	t.Helper()
	fragments, err := authorSchemaGrounding(set.EcosystemV2Schema())
	if err != nil {
		t.Fatal(err)
	}
	return fragments
}

// TestUnreadableSchemaTextGivesNoGrounding
//
//	tests: authorSchemaGrounding
//	behaviour: text that is not JSON, or a section with an unnamed field, is refused, not grounded
//	added: 2026-12-11
//	anti-test of: TestAuthorGroundingUsesDeepCheckoutFieldsAndDefinitions
func TestUnreadableSchemaTextGivesNoGrounding(t *testing.T) {
	// A grounder that returned an empty list for any text passes the
	// grounding test and fails here.
	if fragments, err := authorSchemaGrounding([]byte("not json")); err == nil || fragments != nil {
		t.Fatalf("got %v, %v", fragments, err)
	}
	const unnamed = `{"properties":{"scene":{"properties":{"":{"type":"object"}}}}}`
	if fragments, err := authorSchemaGrounding([]byte(unnamed)); err == nil || fragments != nil {
		t.Fatalf("an unnamed field gave %v, %v", fragments, err)
	}
}

// TestAuthorGroundingUsesDeepCheckoutFieldsAndDefinitions
//
//	tests: authorSchemaGrounding, authorSchemaGuidance
//	behaviour: lettering, spotlight and camera words select their fields with required names and definitions
//	added: 2026-12-11
func TestAuthorGroundingUsesDeepCheckoutFieldsAndDefinitions(t *testing.T) {
	fragments := realAuthorGrounding(t)
	prompt := authorSchemaGuidance(fragments, request{words: "Use extruded lettering, one spotlight and a telephoto camera."})
	wants(t, prompt, "scene.set.texts", "scene.world.spots", "scene.cameras",
		`"required":["at","aim","cone","soft","temperature","strength","source"]`,
		`"$defs":`, `"focal_mm"`, `"equidistant"`, `"words"`, `"bevel"`)
	for _, unexpected := range []string{"scene.world.ocean", "scene.world.imports", "scene.world.spheres"} {
		if strings.Contains(prompt, unexpected) {
			t.Errorf("unrelated fragment %s was selected", unexpected)
		}
	}
}

// TestAFragmentTooBigForTheBudgetIsSkippedAndASmallOneKept
//
//	tests: authorSchemaGuidance
//	behaviour: a matching fragment over the byte budget is left out and a later small one is still given
//	added: 2026-12-11
//	anti-test of: TestAuthorGroundingFindsASourceNameAndCapsContext
func TestAFragmentTooBigForTheBudgetIsSkippedAndASmallOneKept(t *testing.T) {
	// A guidance that stopped at the first fragment over budget passes the
	// capping test and fails here.
	big, err := setdoc.NewPath("scene", "world", "big")
	if err != nil {
		t.Fatal(err)
	}
	small, err := setdoc.NewPath("scene", "world", "small")
	if err != nil {
		t.Fatal(err)
	}
	fragments := []authorSchemaFragment{
		{big, []string{"thing"}, strings.Repeat("x", maxAuthorGuidanceBytes)},
		{small, []string{"thing"}, "the small fragment"},
	}
	text := authorSchemaGuidance(fragments, request{words: "draw a thing"})
	if !strings.Contains(text, "the small fragment") || strings.Contains(text, "xxxx") {
		t.Fatalf("got %.80q", text)
	}
}

// TestAuthorGroundingFindsASourceNameAndCapsContext
//
//	tests: authorSchemaGuidance
//	behaviour: a lamp named in the source is grounded, unrelated words add nothing and context is bounded
//	added: 2026-12-11
func TestAuthorGroundingFindsASourceNameAndCapsContext(t *testing.T) {
	fragments := realAuthorGrounding(t)
	source, err := setdoc.NewDocument("studio.yaml", []byte("scene: {world: {lamps: {greeter: {}}}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if text := authorSchemaGuidance(fragments, request{words: "dim greeter", source: source}); !strings.Contains(text, "scene.world.lamps") {
		t.Fatalf("named existing lamp was not grounded: %s", text)
	}
	if text := authorSchemaGuidance(fragments, request{words: "increase the mood"}); text != "" {
		t.Fatalf("an unrelated request was padded: %s", text)
	}
	ask := request{words: "use scene text, HUD, spotlights, a cloud bank at sunset, a camera and an ocean boat wake"}
	first := authorSchemaGuidance(fragments, ask)
	if len(first) > maxAuthorGuidanceBytes || strings.Count(first, "\n\n") > maxAuthorFragments+1 ||
		first != authorSchemaGuidance(fragments, ask) {
		t.Fatalf("context must be bounded and deterministic: %d bytes", len(first))
	}
}

// TestNoGroundingFragmentsGiveNoGuidance
//
//	tests: authorSchemaGuidance
//	behaviour: with no fragments, even a cloud bank brief gets no guidance text
//	added: 2026-12-11
//	anti-test of: TestAuthorGroundingReachesLocalFallbackWithoutChangingHostedPrompt
func TestNoGroundingFragmentsGiveNoGuidance(t *testing.T) {
	// A guidance that always wrote its opening passes the fallback test and
	// fails here.
	if got := authorSchemaGuidance(nil, request{words: "a cloud bank over the horizon"}); got != "" {
		t.Fatalf("got %q", got)
	}
}

// TestAuthorGroundingReachesLocalFallbackWithoutChangingHostedPrompt
//
//	tests: authorSchemaGuidance, rashSession.proposeSketch
//	behaviour: the local prompt carries the cloud deck grounding and the hosted prompt does not
//	added: 2026-12-11
func TestAuthorGroundingReachesLocalFallbackWithoutChangingHostedPrompt(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(map[bool]string{false: "local", true: "hosted"}[remote], func(t *testing.T) {
			chat, model, _, _ := opened(t)
			chat.authorSchema = realAuthorGrounding(t)
			if remote {
				chat.target.service = rashAnthropic
			}
			yes := goodAnswer(t, []string{"cloud deck"})
			model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, instruction, prompt string) (string, error) {
					if strings.Contains(instruction, "scene.world.cloud-decks") == remote ||
						!strings.Contains(prompt, "cloud bank") {
						t.Fatalf("wrong prompt for remote=%t: %s\n%s", remote, instruction, prompt)
					}
					return yes, nil
				})
			if _, err := chat.proposeSketch(t.Context(), request{words: "a cloud bank over the horizon"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestAPlanetaryBriefIsAuthoredInlineAndAScenicOneIsNot
//
//	tests: wantsInlineSchemaAuthoring
//	behaviour: a gas giant brief is authored from the schema and a lake cabin brief is not
//	added: 2026-12-11
//	anti-test of: TestAuthorGroundingRoutesOriginalInlineBriefsBeforeBothScenePlanners
func TestAPlanetaryBriefIsAuthoredInlineAndAScenicOneIsNot(t *testing.T) {
	// A route that sent every brief to the schema author passes the routing
	// test and fails here.
	if !wantsInlineSchemaAuthoring("a gas giant") {
		t.Error("a planetary brief was not authored inline")
	}
	if wantsInlineSchemaAuthoring("a quiet lake with a cabin") {
		t.Error("a scenic brief was authored inline")
	}
}

// TestAuthorGroundingRoutesOriginalInlineBriefsBeforeBothScenePlanners
//
//	tests: wantsInlineSchemaAuthoring, startsInlineSchemaScene
//	behaviour: lettering and sky briefs stay with the whole-set author and no planner takes them
//	added: 2026-12-11
func TestAuthorGroundingRoutesOriginalInlineBriefsBeforeBothScenePlanners(t *testing.T) {
	root := t.TempDir()
	put(t, root, "native-models", "rash-planner-mode always\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	harness := &shell{root: root}
	here := interp.HandlerContext{Dir: root, Stdout: io.Discard, Stderr: io.Discard}
	for _, words := range []string{
		"Build freestanding brass lettering spelling TIDE on a slate plinth with a warm spotlight and blue fill",
		"Compose a twilight landscape with a directional sun, blue sky and a low band of pink clouds",
	} {
		if !wantsSceneryStudy(words) || !wantsInlineSchemaAuthoring(words) || !startsInlineSchemaScene(words) {
			t.Fatalf("test brief should reach whole-set authoring despite competing planners: %q", words)
		}
		if used, err := harness.sketchMachinery(t.Context(), here, rashLocal, request{words: words}); used || err != nil {
			t.Fatalf("a planner intercepted %q: %t, %v", words, used, err)
		}
	}
	if wantsInlineSchemaAuthoring("Build a distillery on an island with an arbor") ||
		startsInlineSchemaScene("Create a spotlight in this scene") {
		t.Fatal("the inline route replaced a scenery study or an edit to the active scene")
	}
}

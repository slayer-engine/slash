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

package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

const inlineTideBrief = "Make a small midnight gallery study. On a cream rectangular plinth, show the freestanding three-dimensional word TIDE in pale brass, facing the camera. A narrow warm spotlight illuminates it against a charcoal floor, with a restrained blue fill. Frame the entire word with some room around it."

// inlineFeatureAt is the inline author feature at a scene path.
func inlineFeatureAt(t *testing.T, path string) inlineAuthorFeature {
	t.Helper()
	for _, feature := range inlineAuthorFeatures {
		if feature.path == path {
			return feature
		}
	}
	t.Fatalf("no inline author feature at %s", path)
	return inlineAuthorFeature{}
}

// TestPlainWordsNameNoInlineFeatureAndAScreenOverlayIsGuidedToBeOmitted
//
//	tests: requestedInlineFeatures, inlineAuthorFeature.guidance
//	behaviour: plain words request nothing, and the overlay is told to be omitted while others get an example
//	added: 2026-12-11
//	anti-test of: TestInlineAuthorIntentRecognizesExplicitFeaturesAndNegation
func TestPlainWordsNameNoInlineFeatureAndAScreenOverlayIsGuidedToBeOmitted(t *testing.T) {
	// A reader that found a feature in every brief passes the recognizing
	// test and fails here.
	if got := requestedInlineFeatures(request{words: "A clay ball under soft light"}); len(got) != 0 {
		t.Fatalf("plain words requested %v", got)
	}
	overlay := inlineFeatureAt(t, "scene.hud.elements").guidance()
	wants(t, overlay, "Omit the HUD", "cannot_express")
	spots := inlineFeatureAt(t, "scene.world.spots").guidance()
	wants(t, spots, "Example value", "scene.world.spots")
}

// TestInlineAuthorIntentRecognizesExplicitFeaturesAndNegation
//
//	tests: requestedInlineFeatures
//	behaviour: explicit lettering, spotlight, cloud and overlay asks are found and negated ones are not
//	added: 2026-12-11
func TestInlineAuthorIntentRecognizesExplicitFeaturesAndNegation(t *testing.T) {
	source, err := setdoc.NewDocument("studio.yaml", []byte("scene: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct {
		words string
		from  *setdoc.Document
		want  []string
	}{
		{inlineTideBrief, nil, []string{"scene.set.texts", "scene.world.spots"}},
		{"Compose a twilight landscape with a directional sun and a low band of pink clouds", nil, []string{"scene.world.cloud-decks"}},
		{"Use a screen overlay and a spotlight", nil, []string{"scene.world.spots", "scene.hud.elements"}},
		{"Make a gallery with no lettering, HUD or spotlight", nil, nil},
		{"Make a gallery without lettering, but with a spotlight", nil, []string{"scene.world.spots"}},
		{"Make a gallery without lettering and add a spotlight", nil, []string{"scene.world.spots"}},
		{"Use a clear sky instead of a cloud deck", nil, nil},
		{"Place signs and labels on a pavement with soft mist", nil, nil},
		{"Spotlight the wall of a gallery", nil, nil},
		{"Brighten the floor around the lettering", nil, nil},
		{"Adjust exposure and add a spotlight", nil, []string{"scene.world.spots"}},
		{"Make a gallery with no more than one spotlight", nil, []string{"scene.world.spots"}},
		{"Change exposure around the spotlight", source, nil},
		{"Keep the lettering and add a spotlight", source, []string{"scene.world.spots"}},
		{"Add a sign that reads OPEN", source, []string{"scene.set.texts"}},
	} {
		var got []string
		for _, feature := range requestedInlineFeatures(request{words: example.words, source: example.from}) {
			got = append(got, feature.path)
		}
		if !slices.Equal(got, example.want) {
			t.Errorf("%q selected %v, want %v", example.words, got, example.want)
		}
	}
}

// TestAnOmissionThatNamesTheFeaturePathOrItsWordsCountsAsOmittingIt
//
//	tests: inlineAuthorFeature.omitted
//	behaviour: naming the scene path, or the feature's own words, in a cannot_express entry omits it
//	added: 2026-12-11
//	anti-test of: TestInlineAuthorIntentRepairsMissingBranchesAndAcceptsActualEntries
func TestAnOmissionThatNamesTheFeaturePathOrItsWordsCountsAsOmittingIt(t *testing.T) {
	// A check that ignored what the model said it left out passes the repair
	// test and fails here.
	texts := inlineFeatureAt(t, "scene.set.texts")
	if !texts.omitted([]string{"no SCENE.SET.TEXTS in a self-contained set"}) {
		t.Error("naming the path was not an omission")
	}
	if !texts.omitted([]string{"extruded lettering"}) {
		t.Error("naming the feature was not an omission")
	}
}

// TestAnOmissionAboutADetailOrAPossessiveDoesNotCountAsOmittingTheFeature
//
//	tests: inlineAuthorFeature.omitted
//	behaviour: glare on the spotlight, or the spotlight's colour, is not the spotlight left out
//	added: 2026-12-11
//	anti-test of: TestInlineAuthorIntentRequiresSpecificOmissionWithEmptyCollections
func TestAnOmissionAboutADetailOrAPossessiveDoesNotCountAsOmittingTheFeature(t *testing.T) {
	// A check that matched any mention of the words passes the empty
	// collections test and fails here.
	spots := inlineFeatureAt(t, "scene.world.spots")
	for _, omission := range []string{"glare on the spotlight", "the spotlight's colour", "the spotlight’s colour"} {
		if spots.omitted([]string{omission}) {
			t.Errorf("%q counted as omitting the spotlight", omission)
		}
	}
}

// TestInlineAuthorIntentRepairsMissingBranchesAndAcceptsActualEntries
//
//	tests: rashSession.proposeSketch
//	behaviour: a reply missing requested branches is sent back with their shapes and then accepted
//	added: 2026-12-11
func TestInlineAuthorIntentRepairsMissingBranchesAndAcceptsActualEntries(t *testing.T) {
	chat, mock, _, _ := opened(t)
	request := request{words: inlineTideBrief}
	start := clayBall(t)
	root := start["scene"].(map[string]any)
	set := root["set"].(map[string]any)
	set["things"] = map[string]any{
		"lettering": map[string]any{"kind": "adult-human-details", "seed": 17, "east": 1, "north": 1},
	}
	bad := answerJSON(t, start, []string{"glare on the spotlight"})
	good := inlineExampleAnswer(t)
	mock.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, instruction, _ string) (string, error) {
		wants(t, instruction, "scene.set.texts", "scene.world.spots")
		return bad, nil
	})
	mock.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, retry string) (string, error) {
		wants(t, retry, "missing requested inline features", "scene.set.texts", `"font":"go"`,
			"scene.world.spots", `"cone":12`, "cannot_express", "TIDE")
		return good, nil
	})
	accepted, err := chat.proposeSketch(t.Context(), request)
	if err != nil || !strings.Contains(accepted.text, "texts:") || !strings.Contains(accepted.text, "spots:") {
		t.Fatalf("the repaired checked candidate should include both capabilities: %v", err)
	}
}

// TestInlineAuthorIntentRequiresSpecificOmissionWithEmptyCollections
//
//	tests: rashSession.check
//	behaviour: empty requested branches need a specific omission, and borrowed theme files are refused
//	added: 2026-12-11
func TestInlineAuthorIntentRequiresSpecificOmissionWithEmptyCollections(t *testing.T) {
	chat, _, _, _ := opened(t)
	candidate := clayBall(t)
	scene := candidate["scene"].(map[string]any)
	scene["set"].(map[string]any)["texts"] = map[string]any{}
	scene["world"].(map[string]any)["spots"] = map[string]any{}
	for _, omissions := range [][]string{
		{}, {"metal reflections", "glare on the spotlight"},
	} {
		if _, _, err := chat.check(answerJSON(t, candidate, omissions), request{words: inlineTideBrief}); err == nil {
			t.Fatalf("empty branches passed with %v", omissions)
		}
	}
	if _, _, err := chat.check(answerJSON(t, candidate, []string{"extruded lettering", "spotlight"}), request{words: inlineTideBrief}); err != nil {
		t.Fatalf("specific disclosed omissions should pass: %v", err)
	}
	if _, _, err := chat.check(inlineExampleAnswer(t), request{words: "Add a pink cloud deck over the gallery"}); err != nil {
		t.Fatalf("authoritative cloud deck example failed the exact validator: %v", err)
	}
	if _, _, err := chat.check(goodAnswer(t, []string{"screen overlay"}), request{words: "Make a scene with a lower third"}); err != nil {
		t.Fatalf("a self-contained set can report the unavailable HUD overlay: %v", err)
	}
	scene["hud"] = map[string]any{"theme": "themes/not-in-this-set.css", "elements": map[string]any{"title": map[string]any{
		"kind": "text", "words": "OPEN", "across": .1, "down": .8, "ink": "ink",
	}}}
	if _, _, err := chat.check(answerJSON(t, candidate, []string{}), request{words: "Show a screen overlay"}); err == nil ||
		!strings.Contains(err.Error(), "scene.hud.theme") {
		t.Fatalf("a borrowed theme passed a self-contained author reply: %v", err)
	}
}

func inlineExampleAnswer(t *testing.T) string {
	t.Helper()
	scene := clayBall(t)
	for _, feature := range inlineAuthorFeatures {
		if feature.example == "" {
			continue
		}
		keys := strings.Split(feature.path, ".")
		node := scene
		for _, key := range keys[:len(keys)-1] {
			node = node[key].(map[string]any)
		}
		var example map[string]any
		if err := json.Unmarshal([]byte(feature.example), &example); err != nil {
			t.Fatal(err)
		}
		node[keys[len(keys)-1]] = example
	}
	return answerJSON(t, scene, []string{})
}

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// TestTabletopAuthorUsesInlineStudioGeometry
//
//	tests: tabletopStudy, compactWorldInstruction
//	behaviour: a tabletop or product brief takes the inline studio route, and a fixed or outdoor one does not
//	added: 2026-12-09
func TestTabletopAuthorUsesInlineStudioGeometry(t *testing.T) {
	for _, line := range []string{
		"Make a tabletop still life. Arrange five standing ivory dominoes in a gentle arc around a single amber glass marble.",
		"Create a product photograph of a blue perfume bottle with a long shadow.",
	} {
		asked := request{words: line}
		instruction := compactWorldInstruction(asked, "")
		if !tabletopStudy(asked) || !strings.Contains(instruction, "scene.world.boxes") ||
			!strings.Contains(instruction, `"clear":{"through":`) || !strings.Contains(instruction, studioEnvelope) {
			t.Fatalf("missing inline studio path for %q", line)
		}
	}
	if tabletopStudy(request{words: "Build an island with a marble pavilion"}) ||
		tabletopStudy(request{words: "Make a tabletop still life", given: map[string]any{"kind": "kept"}}) {
		t.Fatal("the studio route took an outdoor or fixed-stanza task")
	}
}

// TestATabletopWordIsNeededForTheStudioRoute
//
//	tests: tabletopStudy
//	behaviour: a brief with no tabletop or product words does not take the studio route
//	added: 2026-12-11
//	anti-test of: TestTabletopAuthorUsesInlineStudioGeometry
func TestATabletopWordIsNeededForTheStudioRoute(t *testing.T) {
	// A route that takes every brief passes the positive and fails here.
	if tabletopStudy(request{words: "Make a blue sphere over a red cube"}) {
		t.Error("the studio route took a brief with no tabletop word")
	}
}

// TestSceneryFallbackRequiresExhaustedLocalCompilerRefusals
//
//	tests: draftVisualPlan, canFallBackToWholeScene
//	behaviour: only a local author that used every attempt on compiler refusals may fall back to a whole set
//	added: 2026-12-09
func TestSceneryFallbackRequiresExhaustedLocalCompilerRefusals(t *testing.T) {
	chat, model, _, out := opened(t)
	const brief = "build two towers in a meadow"
	chat.trace = new([]sceneAuthorTurn)
	problem := errors.New("unknown element colour")
	model.EXPECT().Complete(gomock.Any(), "scenery wire", gomock.Any()).
		DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
			if !strings.HasPrefix(prompt, brief) {
				t.Fatalf("lost the original brief: %q", prompt)
			}
			return "raw draft", nil
		}).Times(rashAttempts)
	_, err := draftVisualPlan(t.Context(), chat, "fixture", "scenery", brief, "scenery wire", func(string) (int, error) {
		return 0, problem
	})
	if !errors.Is(err, problem) || !canFallBackToWholeScene(t.Context(), rashLocal, err) ||
		len(*chat.trace) != rashAttempts || strings.Count(out.String(), problem.Error()) != rashAttempts {
		t.Fatalf("missing fallback or attempt diagnostics: %v, %q", err, out.String())
	}
	if canFallBackToWholeScene(t.Context(), rashOpenAI, err) ||
		canFallBackToWholeScene(t.Context(), rashAnthropic, err) {
		t.Fatal("paid authoring fell through to another call")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if canFallBackToWholeScene(cancelled, rashLocal, err) {
		t.Fatal("cancelled operation fell through")
	}
	for _, failure := range []error{errors.New("queue failed"), errors.New("scene write failed"), problem, nil} {
		if canFallBackToWholeScene(t.Context(), rashLocal, failure) {
			t.Fatalf("unsupported fallback on %v", failure)
		}
	}
}

// TestSceneryInferenceFailurePreservesItsError
//
//	tests: draftVisualPlan, canFallBackToWholeScene
//	behaviour: a model call that fails returns its own error, runs no compiler and allows no fallback
//	added: 2026-12-09
//	anti-test of: TestSceneryFallbackRequiresExhaustedLocalCompilerRefusals
func TestSceneryInferenceFailurePreservesItsError(t *testing.T) {
	// A drafter that turns a transport error into a plan refusal passes
	// the positive and fails here.
	chat, model, _, _ := opened(t)
	want := errors.New("model server disconnected")
	model.EXPECT().Complete(gomock.Any(), "scenery wire", "brief").Return("", want)
	_, err := draftVisualPlan(t.Context(), chat, "fixture", "scenery", "brief", "scenery wire", func(string) (int, error) {
		t.Fatal("compiler ran for a failed model call")
		return 0, nil
	})
	if !errors.Is(err, want) || canFallBackToWholeScene(t.Context(), rashLocal, err) {
		t.Fatalf("transport error was mistaken for a compiler refusal: %v", err)
	}
}

// TestStudioCheckAcceptsNativeStudioAndQuestionsFloatingRow
//
//	tests: rashSession.check
//	behaviour: the native studio passes, a flat row of upright samples is questioned, and suspension is allowed
//	added: 2026-12-09
func TestStudioCheckAcceptsNativeStudioAndQuestionsFloatingRow(t *testing.T) {
	chat := rashSession{}
	asked := request{words: "Make a tabletop study of an upright glazed sample."}
	if _, _, err := chat.check(studioEnvelope, asked); err != nil {
		t.Fatal(err)
	}

	const sample = `"sample":{"middle":[0,0,0.025],"size":[0.04,0.012,0.05],"material":"ceramic","source":"eye"}`
	const row = `"left":{"middle":[-0.08,0,0.09],"size":[0.04,0.02,0.02],"material":"ceramic","source":"eye"},
"centre":{"middle":[0,0,0.09],"size":[0.04,0.02,0.02],"material":"ceramic","source":"eye"},
"right":{"middle":[0.08,0,0.09],"size":[0.04,0.02,0.02],"material":"ceramic","source":"eye"}`
	asked.words = "Make a tabletop study with three upright samples in an arc."
	_, _, err := chat.check(strings.Replace(studioEnvelope, sample, row, 1), asked)
	if err == nil {
		t.Fatal("accepted an unsupported flat row")
	}
	for _, hint := range []string{"rest these objects", "boxes upright", "boxes into an arc"} {
		if !strings.Contains(err.Error(), hint) {
			t.Errorf("missing %q from retry guidance: %s", hint, err)
		}
	}

	asked.words = "Make a tabletop study of a suspended sample."
	if _, _, err := chat.check(strings.Replace(studioEnvelope, sample, row, 1), asked); err != nil {
		t.Fatalf("rejected purposeful suspension: %s", err)
	}
}

// TestStudioCheckRefusesTextThatIsNotAnAuthorReply
//
//	tests: rashSession.check
//	behaviour: text that is not an author reply is refused whatever the brief
//	added: 2026-12-11
//	anti-test of: TestStudioCheckAcceptsNativeStudioAndQuestionsFloatingRow
func TestStudioCheckRefusesTextThatIsNotAnAuthorReply(t *testing.T) {
	// A check that accepts any text passes the positive and fails here.
	asked := request{words: "Make a tabletop study of an upright glazed sample."}
	if _, _, err := (rashSession{}).check("this is not a reply", asked); err == nil {
		t.Error("text that is not a reply was accepted")
	}
}

// TestStudioArrangementPlacesModelCountsAndClearAccent
//
//	tests: buildStudioArrangement, rashSession.check
//	behaviour: a proposal's counts become five tiles with pips, a clear accent and a support
//	added: 2026-12-09
func TestStudioArrangementPlacesModelCountsAndClearAccent(t *testing.T) {
	const proposal = `{"name":"small study","groups":[
{"name":"clear-sample","shape":"sphere","size_mm":[20],"count":1,"layout":"center","rgb":[0.7,0.34,0.08],"glass":true,"pips":false},
{"name":"tiles","shape":"box","size_mm":[24,8,45],"count":5,"layout":"arc","rgb":[0.84,0.8,0.74],"glass":false,"pips":true}],
"table_rgb":[0.04,0.04,0.05],"key_kelvin":3000,"cannot_express":[]}`
	reply, err := buildStudioArrangement(proposal)
	if err != nil {
		t.Fatal(err)
	}
	asked := request{words: "Make a tabletop study with five standing tiles in an arc around a glass sphere."}
	if _, _, err := (rashSession{}).check(reply, asked); err != nil {
		t.Fatal(err)
	}
	answer, ok := exactAuthorAnswer(reply)
	if !ok {
		t.Fatal("compiler did not produce an author reply")
	}
	world := answer.Set["scene"].(map[string]any)["world"].(map[string]any)
	boxes := world["boxes"].(map[string]any)
	spheres := world["spheres"].(map[string]any)
	if len(boxes) != 6 || len(spheres) != 13 {
		t.Fatalf("want five tiles and support, one accent and 12 pips, got %d boxes %d spheres", len(boxes), len(spheres))
	}
	materials := world["materials"].(map[string]any)
	if _, ok := materials["group-2"].(map[string]any)["clear"]; !ok {
		t.Fatal("glass became an opaque sphere")
	}
}

// TestAProposalThatIsNotJSONBuildsNoArrangement
//
//	tests: buildStudioArrangement
//	behaviour: a proposal that is not a JSON object is refused and builds no arrangement
//	added: 2026-12-11
//	anti-test of: TestStudioArrangementPlacesModelCountsAndClearAccent
func TestAProposalThatIsNotJSONBuildsNoArrangement(t *testing.T) {
	// A builder that makes an empty studio from any text passes the
	// positive and fails here.
	reply, err := buildStudioArrangement("five tiles and a sphere")
	if err == nil || reply != "" {
		t.Errorf("got %q, %v", reply, err)
	}
}

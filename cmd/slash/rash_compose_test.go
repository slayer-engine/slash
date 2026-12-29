package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// islandPlan is a plan a model might send for the island brief: a
// workshop and an arbor that overlap on land that is too small for them.
const islandPlan = `{"title":"Island workshop","ground":"water","light":"daylight","elements":[
{"name":"island","kind":"landform","at":[0,0,0],"size":[8,8,1.5],"color":"grass"},
{"name":"workshop","kind":"gabled-hall","at":[2,4,0],"size":[4,4,3],"color":"brick"},
{"name":"walk","kind":"arbor","at":[2,4,0],"size":[3,3,2.5],"color":"wood"}]}`

// islandBrief is the brief islandPlan answers.
const islandBrief = "a workshop on an island with an arbor"

// instructionSeen is the instruction the scenery study gives the model
// for a brief. The model fails at once, so nothing else happens.
func instructionSeen(t *testing.T, brief string) string {
	t.Helper()
	chat, model, _, _ := opened(t)
	var seen string
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), brief).DoAndReturn(
		func(_ context.Context, system, _ string) (string, error) {
			seen = system
			return "", errors.New("stop here")
		})
	if err := chat.composeScenery(t.Context(), "fixture", brief, io.Discard); err == nil {
		t.Fatal("the study went on after the model failed")
	}
	return seen
}

// TestCompositionBriefChoosesASeparateSet
//
//	tests: startsSceneryStudy, wantsSceneryStudy
//	behaviour: briefs that open with a build or compose request, or set a scene, choose a separate set
//	added: 2026-12-09
func TestCompositionBriefChoosesASeparateSet(t *testing.T) {
	for _, line := range []string{"okay let's build a distillery on an island with an arbor", "compose a signal yard",
		"draw a marble pavilion beside a gate with a watchtower", "stage an imaginary machine in a meadow"} {
		if !startsSceneryStudy(line) {
			t.Errorf("new set missed: %s", line)
		}
	}
	for _, line := range []string{"move the arbor left", "make the light warmer", "add a dome to the scene", "make a voxel arch"} {
		if startsSceneryStudy(line) {
			t.Errorf("current scene or voxel request claimed: %s", line)
		}
	}
}

// TestAnEditOrAVoxelBriefIsNotASceneryStudy
//
//	tests: wantsSceneryStudy
//	behaviour: an edit to the current scene, a voxel brief, or a relation alone is not a scenery study
//	added: 2026-12-11
//	anti-test of: TestCompositionBriefChoosesASeparateSet
func TestAnEditOrAVoxelBriefIsNotASceneryStudy(t *testing.T) {
	// A check that takes every brief with a scenic word passes the
	// positive and fails on every line here.
	for _, line := range []string{
		"my sky looks flat",
		"build a voxel harbour beside a pier",
		"a boat beside a pier",
	} {
		if wantsSceneryStudy(line) {
			t.Errorf("claimed as a study: %s", line)
		}
	}
}

// TestAScenicBriefWithARelationOrAnExhibitIsASceneryStudy
//
//	tests: wantsSceneryStudy
//	behaviour: a scenic setting with a relation, a nuclear rocket and an exhibit subject are each a study
//	added: 2026-12-11
func TestAScenicBriefWithARelationOrAnExhibitIsASceneryStudy(t *testing.T) {
	for _, line := range []string{
		"a harbour beside a lighthouse",
		"a nuclear rocket on a launch pad",
		"a retro-futurist sculpture",
		"a boat beside a pier with a crane",
	} {
		if !wantsSceneryStudy(line) {
			t.Errorf("missed as a study: %s", line)
		}
	}
}

// TestAScenicSettingWithNoOpeningOrRelationIsNotAStudy
//
//	tests: wantsSceneryStudy
//	behaviour: a scenic word with no opening request and no relation is left to the other authors
//	added: 2026-12-11
//	anti-test of: TestAScenicBriefWithARelationOrAnExhibitIsASceneryStudy
func TestAScenicSettingWithNoOpeningOrRelationIsNotAStudy(t *testing.T) {
	// A check that claims every scenic word passes the positive and fails
	// here.
	if wantsSceneryStudy("a quiet harbour") {
		t.Error("claimed a bare scenic phrase")
	}
}

// TestIslandBriefRequiresVisibleLandAndFitsTheBuildingGroup
//
//	tests: checkSceneryBrief, settleIsland, spaceSceneryGroups, buildSceneryStudy
//	behaviour: an island brief needs water around land, and the buildings are fitted onto the land and spaced
//	added: 2026-12-09
func TestIslandBriefRequiresVisibleLandAndFitsTheBuildingGroup(t *testing.T) {
	const brief = "a workshop on an island with an arbor"
	plan := sceneryPlan{Title: "Island workshop", Ground: "sand", Light: "daylight", Elements: []sceneryElement{
		{Name: "island", Kind: "landform", At: [3]float64{0, 0, 0}, Size: [3]float64{8, 8, 1.5}, Color: "grass"},
		{Name: "workshop", Kind: "gabled-hall", At: [3]float64{2, 4, 0}, Size: [3]float64{4, 4, 3}, Color: "brick"},
		{Name: "walk", Kind: "arbor", At: [3]float64{2, 4, 0}, Size: [3]float64{3, 3, 2.5}, Color: "wood"},
	}}
	if checkSceneryBrief(brief, plan) == nil {
		t.Fatal("sand was counted as surrounding water")
	}
	plan.Ground = "water"
	if !settleIsland(brief, &plan) || plan.Elements[1].At != [3]float64{2, 4, 1.5} {
		t.Fatal("failed to place the workshop on the island")
	}
	if moved := spaceSceneryGroups(&plan); !slices.Equal(moved, []string{"walk"}) {
		t.Fatalf("moved groups %v", moved)
	}
	settleIsland(brief, &plan)
	if err := checkSceneryBrief(brief, plan); err != nil {
		t.Fatal(err)
	}
	if _, err := buildSceneryStudy(plan); err != nil {
		t.Fatal(err)
	}
	if moved := spaceSceneryGroups(&plan); len(moved) > 0 {
		t.Fatalf("layout kept drifting: %v", moved)
	}
	if !fixedSceneryPlacement.MatchString("put the workshop exactly 2 metres west") {
		t.Fatal("an explicit measurement must skip spacing")
	}
}

// TestABriefWithNoIslandUnderTheBuildingsNeedsNoFitting
//
//	tests: settleIsland
//	behaviour: a brief that puts nothing on an island, or a plan with land for ground, is left as it is
//	added: 2026-12-11
//	anti-test of: TestIslandBriefRequiresVisibleLandAndFitsTheBuildingGroup
func TestABriefWithNoIslandUnderTheBuildingsNeedsNoFitting(t *testing.T) {
	// A fitter that always lifts the buildings passes the positive and
	// fails here.
	plan := sceneryPlan{Ground: "water", Elements: []sceneryElement{
		{Name: "island", Kind: "landform", Size: [3]float64{8, 8, 1.5}},
		{Name: "workshop", Kind: "gabled-hall", Size: [3]float64{4, 4, 3}},
	}}
	if settleIsland("a workshop beside an island", &plan) || plan.Elements[1].At[2] != 0 {
		t.Errorf("the plan was fitted: %+v", plan.Elements)
	}
	plan.Ground = "grass"
	if settleIsland(islandBrief, &plan) {
		t.Error("an island was fitted into a plan with no water")
	}
}

// TestASceneryStudyIsComposedFittedSavedAndSaysSo
//
//	tests: rashSession.composeScenery, rashSession.saveSceneryDraft, draftVisualPlan
//	behaviour: a good plan is fitted, saved with its plan and hash, previewed, and its path is given
//	added: 2026-12-11
func TestASceneryStudyIsComposedFittedSavedAndSaysSo(t *testing.T) {
	chat, model, drawer, said := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), islandBrief).
		DoAndReturn(func(_ context.Context, system, _ string) (string, error) {
			wants(t, system, "actual landform")
			return islandPlan, nil
		})
	var setPath string
	paints(t, drawer, &setPath)
	var path bytes.Buffer
	if err := chat.composeScenery(t.Context(), "fixture", islandBrief, &path); err != nil {
		t.Fatal(err)
	}
	wants(t, said.String(), "Composing scenery with fixture", "Island workshop — island, workshop, walk.",
		"Fitted the island terrain", "Spaced apart overlapping groups: walk.", "Preview")
	saved := strings.TrimSpace(path.String())
	record, err := os.ReadFile(filepath.Join(filepath.Dir(saved), sceneryPlanFile))
	if err != nil || setPath != saved {
		t.Fatalf("the plan was not saved beside the scene: %v, drawn %q, saved %q", err, setPath, saved)
	}
	wants(t, string(record), `"scene_sha256"`, `"fitted_island": true`)
}

// TestAModelThatFailsStopsTheStudyBeforeAnythingIsSaved
//
//	tests: rashSession.composeScenery
//	behaviour: a model that fails ends the study with its error, and nothing is saved or said as done
//	added: 2026-12-11
//	anti-test of: TestASceneryStudyIsComposedFittedSavedAndSaysSo
func TestAModelThatFailsStopsTheStudyBeforeAnythingIsSaved(t *testing.T) {
	// A study that saves whatever it has, or that treats an error as an
	// empty plan, passes the positive and fails here.
	chat, model, _, said := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), islandBrief).Return("", errors.New("model down"))
	var path bytes.Buffer
	err := chat.composeScenery(t.Context(), "fixture", islandBrief, &path)
	failWith(t, err, "model down")
	if path.Len() != 0 || strings.Contains(said.String(), "Preview") {
		t.Errorf("saved after a failure: %q, %q", path.String(), said.String())
	}
	if _, err := os.Stat(filepath.Join(chat.renders, stillsName)); err == nil {
		t.Error("a scene folder was made")
	}
}

// TestAnExhibitBriefIsGivenTheExhibitInstructions
//
//	tests: rashSession.composeScenery
//	behaviour: a rocket sculpture brief is given the exhibit instructions and no island wording
//	added: 2026-12-11
func TestAnExhibitBriefIsGivenTheExhibitInstructions(t *testing.T) {
	if got := instructionSeen(t, "a retro-futurist rocket sculpture"); got != sceneryExhibitInstructions {
		t.Errorf("got %q", got)
	}
}

// TestAScenicBriefWithARocketIsGivenTheSceneryInstructions
//
//	tests: rashSession.composeScenery
//	behaviour: a rocket on an island is given the scenery instructions with the island demand added
//	added: 2026-12-11
//	anti-test of: TestAnExhibitBriefIsGivenTheExhibitInstructions
func TestAScenicBriefWithARocketIsGivenTheSceneryInstructions(t *testing.T) {
	// A study that gives every brief the exhibit instructions passes the
	// positive and fails here.
	got := instructionSeen(t, "a rocket on an island")
	if !strings.HasPrefix(got, sceneryInstructions) || !strings.Contains(got, "actual landform") ||
		got == sceneryExhibitInstructions {
		t.Errorf("got %q", got)
	}
}

// TestAStudyThatCannotBeSavedIsRefusedBeforeAnythingIsGiven
//
//	tests: rashSession.saveSceneryDraft
//	behaviour: a renders folder that is a file, or a plan that cannot be written, is refused and names no path
//	added: 2026-12-11
func TestAStudyThatCannotBeSavedIsRefusedBeforeAnythingIsGiven(t *testing.T) {
	draft := sceneryDraft{Plan: sceneryPlan{Title: "study"}}
	chat, _, _, _ := opened(t)
	root := t.TempDir()
	put(t, root, "file", "not a folder")
	chat.renders = filepath.Join(root, "file")
	var path bytes.Buffer
	if err := chat.saveSceneryDraft(t.Context(), draft, []byte("scene"), &path); err == nil || path.Len() != 0 {
		t.Errorf("the scene was saved under a file: %v, %q", err, path.String())
	}
	mock := NewMockfileSystem(gomock.NewController(t))
	withFiles(t, mock)
	mock.EXPECT().MkdirAll(gomock.Any(), gomock.Any()).Return(nil)
	mock.EXPECT().MkdirTemp(gomock.Any(), gomock.Any()).Return(filepath.Join(t.TempDir(), "gone"), nil)
	mock.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	chat, _, _, _ = opened(t)
	if err := chat.saveSceneryDraft(t.Context(), draft, []byte("scene"), &path); err == nil || path.Len() != 0 {
		t.Errorf("the plan was written to a folder that is not there: %v, %q", err, path.String())
	}
}

// TestAStudyWhosePreviewFailsIsStillSavedAndNamed
//
//	tests: rashSession.saveSceneryDraft
//	behaviour: a preview that fails is reported, and the saved scene and plan stay and are named
//	added: 2026-12-11
//	anti-test of: TestAStudyThatCannotBeSavedIsRefusedBeforeAnythingIsGiven
func TestAStudyWhosePreviewFailsIsStillSavedAndNamed(t *testing.T) {
	// A save that removes its files when the preview fails passes the
	// positive and fails here.
	chat, _, drawer, _ := opened(t)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("no gpu"))
	var path bytes.Buffer
	draft := sceneryDraft{Plan: sceneryPlan{Title: "study"}}
	err := chat.saveSceneryDraft(t.Context(), draft, []byte("scene"), &path)
	failWith(t, err, "preview unavailable")
	saved := strings.TrimSpace(path.String())
	if _, err := os.Stat(filepath.Join(filepath.Dir(saved), sceneryPlanFile)); err != nil {
		t.Errorf("the plan is gone: %v", err)
	}
}

// TestAPlanRefusalNamesItsKindAndProblemAndUnwraps
//
//	tests: visualPlanRefusal.Error, visualPlanRefusal.Unwrap
//	behaviour: a plan refusal says which plan and why, and unwraps to its cause
//	added: 2026-12-11
func TestAPlanRefusalNamesItsKindAndProblemAndUnwraps(t *testing.T) {
	cause := errors.New("unknown element colour")
	refusal := visualPlanRefusal{kind: "scenery", problem: cause}
	if refusal.Error() != "could not build the scenery plan: unknown element colour" ||
		!errors.Is(refusal, cause) {
		t.Errorf("got %q", refusal.Error())
	}
}

// TestAPlainErrorIsNotAPlanRefusal
//
//	tests: canFallBackToWholeScene
//	behaviour: an error that is not a plan refusal does not allow the whole-scene fallback
//	added: 2026-12-11
//	anti-test of: TestAPlanRefusalNamesItsKindAndProblemAndUnwraps
func TestAPlainErrorIsNotAPlanRefusal(t *testing.T) {
	// A fallback that takes any error passes the positive and fails here.
	var refusal visualPlanRefusal
	plain := errors.New("unknown element colour")
	if errors.As(plain, &refusal) || canFallBackToWholeScene(t.Context(), rashLocal, plain) {
		t.Error("a plain error was taken for a plan refusal")
	}
}

// TestAPlanTheModelNeverGetsRightIsRefusedAfterEveryAttempt
//
//	tests: rashSession.composeScenery, draftVisualPlan
//	behaviour: a model that never sends a readable plan is refused as a plan refusal after three tries
//	added: 2026-12-11
func TestAPlanTheModelNeverGetsRightIsRefusedAfterEveryAttempt(t *testing.T) {
	chat, model, _, said := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return("not a plan", nil).Times(rashAttempts)
	var path bytes.Buffer
	err := chat.composeScenery(t.Context(), "fixture", islandBrief, &path)
	var refusal visualPlanRefusal
	if !errors.As(err, &refusal) || path.Len() != 0 ||
		strings.Count(said.String(), "scenery draft ") != rashAttempts {
		t.Errorf("got %v, %q, %q", err, path.String(), said.String())
	}
}

// TestAPlanTheModelCorrectsOnItsSecondTryIsKept
//
//	tests: rashSession.composeScenery, draftVisualPlan
//	behaviour: a plan that is wrong once and right when asked again is saved, and the retry carries the check
//	added: 2026-12-11
//	anti-test of: TestAPlanTheModelNeverGetsRightIsRefusedAfterEveryAttempt
func TestAPlanTheModelCorrectsOnItsSecondTryIsKept(t *testing.T) {
	// A drafter that gives up after one refusal passes the positive and
	// fails here.
	chat, model, drawer, _ := opened(t)
	first := model.EXPECT().Complete(gomock.Any(), gomock.Any(), islandBrief).Return("not a plan", nil)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).After(first).
		DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, "Your previous plan:", "not a plan", "Slayer's check:")
			return islandPlan, nil
		})
	var setPath string
	paints(t, drawer, &setPath)
	var path bytes.Buffer
	if err := chat.composeScenery(t.Context(), "fixture", islandBrief, &path); err != nil {
		t.Fatal(err)
	}
}

// TestAModelServerThatDoesNotAnswerStopsTheDraftBeforeAnyPrompt
//
//	tests: draftVisualPlan
//	behaviour: a model server that does not answer ends the draft with the readiness error, asking nothing
//	added: 2026-12-11
func TestAModelServerThatDoesNotAnswerStopsTheDraftBeforeAnyPrompt(t *testing.T) {
	chat, _, _, said := opened(t)
	down := mocks.NewMockReadier(gomock.NewController(t))
	down.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
	chat.readier = down
	_, err := draftVisualPlan(t.Context(), chat, "fixture", "scenery", "brief", "wire", func(string) (int, error) {
		t.Error("the compiler ran")
		return 0, nil
	})
	failWith(t, err, "does not answer")
	if strings.Contains(said.String(), "Composing") {
		t.Errorf("began composing: %q", said.String())
	}
}

// TestAModelServerThatAnswersIsAskedForItsDraft
//
//	tests: draftVisualPlan
//	behaviour: a model server that answers is asked once and its compiled plan is returned
//	added: 2026-12-11
//	anti-test of: TestAModelServerThatDoesNotAnswerStopsTheDraftBeforeAnyPrompt
func TestAModelServerThatAnswersIsAskedForItsDraft(t *testing.T) {
	// A drafter that never asks the model passes the positive and fails
	// here.
	chat, model, _, said := opened(t)
	model.EXPECT().Complete(gomock.Any(), "wire", "brief").Return("reply", nil)
	got, err := draftVisualPlan(t.Context(), chat, "fixture", "scenery", "brief", "wire", func(reply string) (string, error) {
		return reply + " compiled", nil
	})
	if err != nil || got != "reply compiled" {
		t.Errorf("got %q, %v", got, err)
	}
	wants(t, said.String(), "Composing scenery with fixture")
}

// TestAStudyWhosePathCannotBeGivenIsRefusedBeforeTheyPreview
//
//	tests: rashSession.saveSceneryDraft
//	behaviour: a writer that cannot take the path ends the save with its error, and nothing is previewed
//	added: 2026-12-11
func TestAStudyWhosePathCannotBeGivenIsRefusedBeforeTheyPreview(t *testing.T) {
	chat, _, _, _ := opened(t)
	closed := NewMockWriter(gomock.NewController(t))
	closed.EXPECT().Write(gomock.Any()).Return(0, errors.New("pipe closed"))
	err := chat.saveSceneryDraft(t.Context(), sceneryDraft{Plan: sceneryPlan{Title: "study"}}, []byte("scene"), closed)
	failWith(t, err, "pipe closed")
}

// sceneryShell is a shell and context set up for a scenery brief, whose
// model is a generated one that the test gives its answers.
func sceneryShell(t *testing.T, settings string) (*shell, interp.HandlerContext, *strings.Builder, *mocks.MockModeller) {
	t.Helper()
	model := mocks.NewMockModeller(gomock.NewController(t))
	serving(t, model)
	inside, here, out := rashHere(t, settings, "")
	return inside, here, out, model
}

// TestASceneryBriefIsComposedByTheShellAndItsPathGiven
//
//	tests: shell.sketchSceneryStudy
//	behaviour: a scenery brief is composed, saved and previewed, and the shell says it handled it
//	added: 2026-12-11
func TestASceneryBriefIsComposedByTheShellAndItsPathGiven(t *testing.T) {
	inside, here, out, model := sceneryShell(t, "rash-local-endpoint http://127.0.0.1:1")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), islandBrief).Return(islandPlan, nil)
	drawer := mocks.NewMockDrawer(gomock.NewController(t))
	var setPath string
	paints(t, drawer, &setPath)
	inside.drawer = drawer
	handled, err := inside.sketchSceneryStudy(t.Context(), here, rashLocal, request{words: islandBrief})
	if !handled || err != nil || setPath == "" || !strings.Contains(out.String(), setPath) {
		t.Errorf("got %v, %v, drawn %q, said %q", handled, err, setPath, out.String())
	}
}

// TestABriefThatIsNotSceneryOrCarriesASourceIsLeftAlone
//
//	tests: shell.sketchSceneryStudy
//	behaviour: a brief that is not scenery, or has a source or a stanza, is not handled and opens no session
//	added: 2026-12-11
//	anti-test of: TestASceneryBriefIsComposedByTheShellAndItsPathGiven
func TestABriefThatIsNotSceneryOrCarriesASourceIsLeftAlone(t *testing.T) {
	// A route that takes every brief passes the positive and fails here,
	// where the model must not be asked.
	inside, here, _, _ := sceneryShell(t, "rash-local-endpoint http://127.0.0.1:1")
	for _, asked := range []request{
		{words: "make my sky warmer"},
		{words: islandBrief, given: map[string]any{"orca": 1}},
	} {
		if handled, err := inside.sketchSceneryStudy(t.Context(), here, rashLocal, asked); handled || err != nil {
			t.Errorf("%+v: got %v, %v", asked, handled, err)
		}
	}
}

// TestAStudyThatCannotBeOpenedOrIsRefusedByAModelThatFailsEndsWithItsError
//
//	tests: shell.sketchSceneryStudy
//	behaviour: no usable settings, or a model that fails, ends the study with the error and no fallback
//	added: 2026-12-11
func TestAStudyThatCannotBeOpenedOrIsRefusedByAModelThatFailsEndsWithItsError(t *testing.T) {
	inside, here, _, model := sceneryShell(t, "rash-local-endpoint http://127.0.0.1:1")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), islandBrief).Return("", errors.New("model down"))
	handled, err := inside.sketchSceneryStudy(t.Context(), here, rashLocal, request{words: islandBrief})
	if !handled || err == nil || !strings.Contains(err.Error(), "model down") {
		t.Errorf("got %v, %v", handled, err)
	}
	inside, here, _, _ = sceneryShell(t, "")
	handled, err = inside.sketchSceneryStudy(t.Context(), here, rashOpenAI, request{words: islandBrief})
	if !handled || err == nil {
		t.Errorf("an author with no model was opened: %v, %v", handled, err)
	}
}

// TestAPaidAuthorWhosePlanIsRefusedDoesNotFallBack
//
//	tests: shell.sketchSceneryStudy
//	behaviour: a paid author whose plan is refused ends with the refusal and does not fall back to a local one
//	added: 2026-12-11
//	anti-test of: TestAStudyThatCannotBeOpenedOrIsRefusedByAModelThatFailsEndsWithItsError
func TestAPaidAuthorWhosePlanIsRefusedDoesNotFallBack(t *testing.T) {
	// A study that falls back for every refusal passes the positive and
	// fails here.
	inside, here, out, model := sceneryShell(t, "rash-openai-model fixture")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("not a plan", nil)
	handled, err := inside.sketchSceneryStudy(t.Context(), here, rashOpenAI, request{words: islandBrief})
	var refusal visualPlanRefusal
	if !handled || !errors.As(err, &refusal) || strings.Contains(out.String(), "Continuing with local") {
		t.Errorf("got %v, %v, %q", handled, err, out.String())
	}
}

// TestALocalPlanThatIsRefusedAndCannotBeKeptEndsWithBothErrors
//
//	tests: shell.sketchSceneryStudy
//	behaviour: a refused local plan whose turns cannot be saved ends with the refusal and the save failure
//	added: 2026-12-11
func TestALocalPlanThatIsRefusedAndCannotBeKeptEndsWithBothErrors(t *testing.T) {
	inside, here, _, model := sceneryShell(t, "rash-local-endpoint http://127.0.0.1:1")
	elsewhere := t.TempDir()
	put(t, elsewhere, "file", "not a folder")
	settings := os.Getenv("SLAYER_CONFIG")
	put(t, filepath.Dir(settings), filepath.Base(settings),
		"rash-local-endpoint http://127.0.0.1:1\nrenders "+filepath.Join(elsewhere, "file")+"\n")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("not a plan", nil).Times(rashAttempts)
	handled, err := inside.sketchSceneryStudy(t.Context(), here, rashLocal, request{words: islandBrief})
	var refusal visualPlanRefusal
	if !handled || !errors.As(err, &refusal) || len(strings.Split(err.Error(), "\n")) < 2 {
		t.Errorf("got %v, %v", handled, err)
	}
}

// TestALocalPlanThatIsRefusedFallsBackToTheWholeSet
//
//	tests: shell.sketchSceneryStudy
//	behaviour: a refused local plan whose turns are kept says so and hands the brief to whole-set authoring
//	added: 2026-12-11
//	anti-test of: TestALocalPlanThatIsRefusedAndCannotBeKeptEndsWithBothErrors
func TestALocalPlanThatIsRefusedFallsBackToTheWholeSet(t *testing.T) {
	// A study that never falls back, or that falls back and drops the
	// rejected turns, passes the positive and fails here.
	inside, here, out, model := sceneryShell(t, "rash-local-endpoint http://127.0.0.1:1")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("not a plan", nil).Times(rashAttempts)
	handled, err := inside.sketchSceneryStudy(t.Context(), here, rashLocal, request{words: islandBrief})
	if handled || err != nil {
		t.Fatalf("got %v, %v", handled, err)
	}
	wants(t, out.String(), "Continuing with local whole-set authoring using the original brief.")
}

// TestAStudyWhosePathIsGivenIsPreviewedAfterwards
//
//	tests: rashSession.saveSceneryDraft
//	behaviour: a writer that takes the path is followed by the preview of the saved scene
//	added: 2026-12-11
//	anti-test of: TestAStudyWhosePathCannotBeGivenIsRefusedBeforeTheyPreview
func TestAStudyWhosePathIsGivenIsPreviewedAfterwards(t *testing.T) {
	// A save that previews before it names the path, or never previews,
	// passes the positive and fails here.
	chat, _, drawer, said := opened(t)
	var setPath string
	paints(t, drawer, &setPath)
	var path bytes.Buffer
	err := chat.saveSceneryDraft(t.Context(), sceneryDraft{Plan: sceneryPlan{Title: "study"}}, []byte("scene"), &path)
	if err != nil || setPath != strings.TrimSpace(path.String()) {
		t.Errorf("got %v, drawn %q, named %q", err, setPath, path.String())
	}
	wants(t, said.String(), "Preview")
}

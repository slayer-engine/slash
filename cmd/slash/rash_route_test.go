package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/bodyratio"
	"github.com/slayer-engine/slash/rash/contract/camerafilm"
	"github.com/slayer-engine/slash/rash/contract/humanpatch"
	"github.com/slayer-engine/slash/rash/model"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// routeHumanScene is a set whose one recipe has human controls and whose
// film has no explicit camera values, so human-patch can cut it and
// camera-film and body-ratio cannot.
const routeHumanScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: study
  setting: space
  light: none
  film: {width: 64, height: 48, rays: 1}
  cameras:
    front:
      location: {at: [0, -4, 1]}
      orientation: {look_at: [0, 0, 1]}
  recipes:
    specimen:
      kind: adult-human-neutral
      human:
        stature: 1.70
        proportions: {hip-breadth: 1.02}
  set:
    things: {}
`

// routeFilmScene is a set that has the five explicit film settings and
// nothing else, so only camera-film can cut it.
const routeFilmScene = "scene:\n  film: {width: 350, height: 450, rays: 1, " +
	"wide: 31, exposure: 1}\n"

// routeDocument reads text as a set document.
func routeDocument(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("route.set.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// routeBodyScene is the loop's human fixture, which body-ratio can cut.
func routeBodyScene(t *testing.T) *setdoc.Document {
	t.Helper()
	raw, err := os.ReadFile(humanFixture)
	if err != nil {
		t.Fatal(err)
	}
	return routeDocument(t, string(raw))
}

// routesFor is edit routes whose settings name one manifest for each
// spec, in order, made with mock tools that start nothing.
func routesFor(t *testing.T, specs ...manifestSpec) (*editRoutes, *toolRig) {
	t.Helper()
	configured(t, specs...)
	settings, _, err := slayerconfig.Read()
	if err != nil {
		t.Fatal(err)
	}
	rig, tools := newTools(t)
	return &editRoutes{settings: settings, tools: tools,
		loaded: map[string]*answerer{}}, rig
}

// filmManifest is a manifest that answers camera-film.
func filmManifest() manifestSpec {
	return manifestSpec{name: "film", contract: camerafilm.Name,
		version: camerafilm.Version}
}

// humanManifest is a manifest that answers human-patch, pinning a file
// when pin is not empty.
func humanManifest(pin string) manifestSpec {
	return manifestSpec{name: "human", contract: humanpatch.Name,
		version: humanpatch.Version, pin: pin}
}

// TestSelectEditContract
//
//	tests: requestContract
//	behaviour: film and body requests route to their family and mixed or vague ones are refused
//	added: 2026-12-09
func TestSelectEditContract(t *testing.T) {
	for _, pair := range []struct{ words, want string }{
		{"Set the frame width to 960 pixels", "camera-film"},
		{"Widen the viewing angle by 10 degrees", "camera-film"},
		{"Make the hip width 4% larger", "body-ratio"},
		{"Change the shoulder breadth and halve exposure", ""},
		{"Lower its exposure", "camera-film"},
		{"Double it", ""},
		{"Make both shots more dramatic", ""},
		{"Bring the ship around", ""},
	} {
		got, err := requestContract(pair.words)
		if pair.want == "" {
			if err == nil {
				t.Errorf("ambiguous request %q routed to %v", pair.words, got)
			}
			continue
		}
		if err != nil || got.Name() != pair.want {
			t.Errorf("%q: %v %v", pair.words, got, err)
		}
	}
}

// TestAnAbsoluteDimensionWithoutAFigureIsRefused
//
//	tests: requestContract
//	behaviour: an absolute human dimension named with no figure is refused with a request for one
//	added: 2026-12-11
//	anti-test of: TestSelectEditContract
func TestAnAbsoluteDimensionWithoutAFigureIsRefused(t *testing.T) {
	// A router that sends every absolute word to human-patch passes the
	// positive, which has none, and fails here.
	got, err := requestContract("Make the nose narrower")
	failWith(t, err, "give an absolute human dimension")
	if got != nil {
		t.Errorf("routed to %v", got)
	}
}

// TestAnAbsoluteDimensionWithAFigureGoesToTheHumanPatch
//
//	tests: requestContract, explicitDimension
//	behaviour: an absolute dimension with a figure routes to the human-patch editor
//	added: 2026-12-11
func TestAnAbsoluteDimensionWithAFigureGoesToTheHumanPatch(t *testing.T) {
	got, err := requestContract("Set the nose width to 34 mm")
	if err != nil || got.Name() != humanpatch.Name {
		t.Errorf("got %v, %v", got, err)
	}
}

// TestAQuestionOrAChangeByAmountIsNotAnExplicitDimension
//
//	tests: explicitDimension
//	behaviour: no figure, a percent, a question or a relative word each make a request not explicit
//	added: 2026-12-11
//	anti-test of: TestAnAbsoluteDimensionWithAFigureGoesToTheHumanPatch
func TestAQuestionOrAChangeByAmountIsNotAnExplicitDimension(t *testing.T) {
	// A check that only looks for a digit passes the positive and fails
	// on every line here.
	for _, words := range []string{
		"make the nose narrower",
		"make the nose 5% wider",
		"what is the nose width, 34 mm?",
		"widen the nose by 4 mm",
	} {
		if explicitDimension(words) {
			t.Errorf("%q was taken as explicit", words)
		}
	}
}

// TestAMixedOrConditionalRequestIsRefusedWithItsReason
//
//	tests: requestContract
//	behaviour: a request for body and film together, or a conditional film one, is refused and says why
//	added: 2026-12-11
func TestAMixedOrConditionalRequestIsRefusedWithItsReason(t *testing.T) {
	_, err := requestContract("Widen the hips and raise the exposure")
	failWith(t, err, "which change comes first")
	_, err = requestContract("If it is dark, raise the exposure")
	failWith(t, err, "give the film adjustment directly")
}

// TestAFilmRequestWithNoConditionIsNotRefused
//
//	tests: requestContract
//	behaviour: a plain film request, with no body word and no condition, routes to camera-film
//	added: 2026-12-11
//	anti-test of: TestAMixedOrConditionalRequestIsRefusedWithItsReason
func TestAFilmRequestWithNoConditionIsNotRefused(t *testing.T) {
	// A router that refuses every film request passes the positive and
	// fails here.
	got, err := requestContract("Raise the exposure")
	if err != nil || got.Name() != camerafilm.Name {
		t.Errorf("got %v, %v", got, err)
	}
}

// TestInstalledModelsRespectConfig
//
//	tests: installedCheckpoints
//	behaviour: packs beside the config are found, and an explicit list replaces discovery
//	added: 2026-12-09
func TestInstalledModelsRespectConfig(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("SLAYER_CONFIG", filepath.Join(directory, "config"))
	models := filepath.Join(directory, "models")
	if err := os.Mkdir(models, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(models, "camera-film.yaml")
	if err := os.WriteFile(path, []byte("manifest"), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := installedCheckpoints(slayerconfig.Settings{})
	if err != nil || len(settings.RashCheckpoints) != 1 || settings.RashCheckpoints[0].Path != path {
		t.Fatalf("discovery: %+v %v", settings, err)
	}
	override := []slayerconfig.CheckpointPath{{Path: "/elsewhere"}}
	settings, err = installedCheckpoints(slayerconfig.Settings{RashCheckpoints: override})
	if err != nil || len(settings.RashCheckpoints) != 1 || settings.RashCheckpoints[0] != override[0] {
		t.Fatalf("override: %+v %v", settings, err)
	}
}

// TestNoPackBesideTheConfigDiscoversNothing
//
//	tests: installedCheckpoints
//	behaviour: a config with no models folder gives no checkpoints and no refusal
//	added: 2026-12-11
//	anti-test of: TestInstalledModelsRespectConfig
func TestNoPackBesideTheConfigDiscoversNothing(t *testing.T) {
	// A discovery that lists every known pack whether or not its file
	// exists passes the positive and fails here.
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "config"))
	settings, err := installedCheckpoints(slayerconfig.Settings{})
	if err != nil || len(settings.RashCheckpoints) != nothing {
		t.Errorf("got %+v, %v", settings, err)
	}
}

// TestAConfigThatCannotBePlacedOrAPackThatCannotBeSeenIsRefused
//
//	tests: installedCheckpoints
//	behaviour: a relative config path, or a models path that is a file, is refused and not skipped
//	added: 2026-12-11
func TestAConfigThatCannotBePlacedOrAPackThatCannotBeSeenIsRefused(t *testing.T) {
	t.Setenv("SLAYER_CONFIG", "relative/config")
	_, err := installedCheckpoints(slayerconfig.Settings{})
	failWith(t, err, "absolute path")
	directory := t.TempDir()
	put(t, directory, "models", "a file where the folder should be")
	t.Setenv("SLAYER_CONFIG", filepath.Join(directory, "config"))
	if _, err := installedCheckpoints(slayerconfig.Settings{}); err == nil {
		t.Error("a models path that is a file was skipped as missing")
	}
}

// TestAnExplicitCheckpointListIsTakenWithoutLookingAtTheConfig
//
//	tests: installedCheckpoints
//	behaviour: an explicit list is returned as given even when the config path would be refused
//	added: 2026-12-11
//	anti-test of: TestAConfigThatCannotBePlacedOrAPackThatCannotBeSeenIsRefused
func TestAnExplicitCheckpointListIsTakenWithoutLookingAtTheConfig(t *testing.T) {
	// A discovery that finds the config path before looking at the list
	// passes the positive and fails here.
	t.Setenv("SLAYER_CONFIG", "relative/config")
	list := []slayerconfig.CheckpointPath{{Path: "/elsewhere"}}
	settings, err := installedCheckpoints(
		slayerconfig.Settings{RashCheckpoints: list})
	if err != nil || len(settings.RashCheckpoints) != 1 {
		t.Errorf("got %+v, %v", settings, err)
	}
}

// TestAReplayAnswersEveryContract
//
//	tests: editRoutes.answer
//	behaviour: with a replay in hand every contract is answered by it, whatever is configured
//	added: 2026-12-11
func TestAReplayAnswersEveryContract(t *testing.T) {
	replay := &answerer{standing: standingReplay}
	routes := &editRoutes{replay: replay}
	for _, agreement := range []string{camerafilm.Name, bodyratio.Name} {
		got, err := routes.answer(routeContract(t, agreement))
		if err != nil || got != replay {
			t.Errorf("%s: got %+v, %v", agreement, got, err)
		}
	}
}

// routeContract is the editor that goes by name.
func routeContract(t *testing.T, name string) contract.Contract {
	t.Helper()
	if name == camerafilm.Name {
		return camerafilm.Editor{}
	}
	return bodyratio.NewEditor()
}

// TestWithoutAReplayTheConfiguredCheckpointAnswers
//
//	tests: editRoutes.answer
//	behaviour: with no replay the checkpoint the settings name answers, as an unqualified command
//	added: 2026-12-11
//	anti-test of: TestAReplayAnswersEveryContract
func TestWithoutAReplayTheConfiguredCheckpointAnswers(t *testing.T) {
	// A router that gives the replay field whatever it holds passes the
	// positive and fails here, where there is none.
	routes, _ := routesFor(t, filmManifest())
	got, err := routes.answer(camerafilm.Editor{})
	if err != nil || got == nil || got.standing != standingUnqualified {
		t.Errorf("got %+v, %v", got, err)
	}
}

// TestACheckpointIsMadeOncePerContract
//
//	tests: editRoutes.answer
//	behaviour: a second ask for the same contract gives the first answerer and reads nothing again
//	added: 2026-12-11
func TestACheckpointIsMadeOncePerContract(t *testing.T) {
	routes, _ := routesFor(t, filmManifest())
	first, err := routes.answer(camerafilm.Editor{})
	if err != nil {
		t.Fatal(err)
	}
	routes.settings.RashCheckpoints = nil
	second, err := routes.answer(camerafilm.Editor{})
	if err != nil || second != first {
		t.Errorf("got %+v, %v, want the first %+v", second, err, first)
	}
}

// TestAContractWithNoCheckpointIsNotRemembered
//
//	tests: editRoutes.answer
//	behaviour: a missing checkpoint is refused and not cached, so a later ask finds one that arrives
//	added: 2026-12-11
//	anti-test of: TestACheckpointIsMadeOncePerContract
func TestAContractWithNoCheckpointIsNotRemembered(t *testing.T) {
	// A router that caches the failure passes the positive and fails
	// here, where the second ask must succeed.
	routes, _ := routesFor(t)
	got, err := routes.answer(camerafilm.Editor{})
	if !errors.Is(err, errNoCheckpoint) || got != nil ||
		len(routes.loaded) != nothing {
		t.Fatalf("got %+v, %v, %d held", got, err, len(routes.loaded))
	}
	arrived, _ := routesFor(t, filmManifest())
	routes.settings = arrived.settings
	got, err = routes.answer(camerafilm.Editor{})
	if err != nil || got == nil {
		t.Errorf("the checkpoint that arrived was not found: %v", err)
	}
}

// TestABodyEditWithNoBodyCheckpointTriesTheHumanPatchOnAFigure
//
//	tests: editRoutes.forTurn
//	behaviour: a body edit with a figure and no body checkpoint moves to human-patch
//	added: 2026-12-11
func TestABodyEditWithNoBodyCheckpointTriesTheHumanPatchOnAFigure(t *testing.T) {
	routes, _ := routesFor(t, humanManifest(""))
	chosen, source, err := routes.forTurn(bodyratio.NewEditor(),
		"set the hips to 0.9")
	if err != nil || source == nil || chosen.Name() != humanpatch.Name {
		t.Errorf("got %v, %+v, %v", chosen, source, err)
	}
}

// TestABodyEditWithoutAFigureKeepsTheBodyContractAndItsRefusal
//
//	tests: editRoutes.forTurn
//	behaviour: a body edit with no figure and no body checkpoint stays body-ratio and is refused
//	added: 2026-12-11
//	anti-test of: TestABodyEditWithNoBodyCheckpointTriesTheHumanPatchOnAFigure
func TestABodyEditWithoutAFigureKeepsTheBodyContractAndItsRefusal(t *testing.T) {
	// A router that always moves a body edit to human-patch passes the
	// positive and fails here.
	routes, _ := routesFor(t, humanManifest(""))
	chosen, source, err := routes.forTurn(bodyratio.NewEditor(),
		"make the hips wider")
	if !errors.Is(err, errNoCheckpoint) || source != nil ||
		chosen.Name() != bodyratio.Name {
		t.Errorf("got %v, %+v, %v", chosen, source, err)
	}
}

// TestAnOpeningWithNoWordsTriesTheOtherContractsForACheckpoint
//
//	tests: editRoutes.initial, initialContract
//	behaviour: an opening with no words and no first-choice checkpoint takes one the set can use
//	added: 2026-12-11
func TestAnOpeningWithNoWordsTriesTheOtherContractsForACheckpoint(t *testing.T) {
	routes, _ := routesFor(t, humanManifest(""))
	chosen, source, err := routes.initial(
		routeDocument(t, routeHumanScene), "")
	if err != nil || source == nil || chosen.Name() != humanpatch.Name {
		t.Errorf("got %v, %+v, %v", chosen, source, err)
	}
}

// TestAnOpeningWithWordsDoesNotTryTheOtherContracts
//
//	tests: editRoutes.initial
//	behaviour: an opening with words keeps the contract they name and its missing-checkpoint refusal
//	added: 2026-12-11
//	anti-test of: TestAnOpeningWithNoWordsTriesTheOtherContractsForACheckpoint
func TestAnOpeningWithWordsDoesNotTryTheOtherContracts(t *testing.T) {
	// A router that always tries the other contracts passes the positive
	// and fails here, where human-patch could answer.
	routes, _ := routesFor(t, humanManifest(""))
	chosen, source, err := routes.initial(
		routeDocument(t, routeHumanScene), "set the exposure to 2")
	if !errors.Is(err, errNoCheckpoint) || source != nil ||
		chosen.Name() != camerafilm.Name {
		t.Errorf("got %v, %+v, %v", chosen, source, err)
	}
}

// TestAnotherContractsCheckpointThatFailsIsRefusedNotSkipped
//
//	tests: editRoutes.initial
//	behaviour: a checkpoint of another contract that is found but will not verify stops the opening
//	added: 2026-12-11
func TestAnotherContractsCheckpointThatFailsIsRefusedNotSkipped(t *testing.T) {
	spec := humanManifest(firstPin)
	routes, rig := routesFor(t, spec)
	rig.opener.EXPECT().Open(firstPin).Return(nil, errors.New("pin gone"))
	chosen, source, err := routes.initial(
		routeDocument(t, routeHumanScene), "")
	if err == nil || errors.Is(err, errNoCheckpoint) || chosen != nil ||
		source != nil {
		t.Errorf("got %v, %+v, %v", chosen, source, err)
	}
}

// TestAnOpeningNoOtherContractCanUseKeepsTheMissingCheckpointRefusal
//
//	tests: editRoutes.initial
//	behaviour: with no other contract that cuts the set or has a checkpoint, the first refusal stands
//	added: 2026-12-11
//	anti-test of: TestAnotherContractsCheckpointThatFailsIsRefusedNotSkipped
func TestAnOpeningNoOtherContractCanUseKeepsTheMissingCheckpointRefusal(t *testing.T) {
	// A router that returns the other contract's error, or nothing, when
	// the others fail to cut passes the positive and fails here.
	for _, pair := range []struct{ scene, want string }{
		{routeFilmScene, camerafilm.Name},
		{routeHumanScene, bodyratio.Name},
	} {
		routes, _ := routesFor(t)
		chosen, source, err := routes.initial(
			routeDocument(t, pair.scene), "")
		if !errors.Is(err, errNoCheckpoint) || source != nil ||
			chosen == nil || chosen.Name() != pair.want {
			t.Errorf("got %v, %+v, %v, want %s", chosen, source, err,
				pair.want)
		}
	}
}

// TestAnOpeningTakesTheContractTheWordsNameBeforeTheShapeOfTheSet
//
//	tests: initialContract
//	behaviour: clear words choose the contract, and with none the set's body ratios choose body-ratio
//	added: 2026-12-11
func TestAnOpeningTakesTheContractTheWordsNameBeforeTheShapeOfTheSet(t *testing.T) {
	body := routeBodyScene(t)
	if got := initialContract(body, "Lower its exposure"); got.Name() != camerafilm.Name {
		t.Errorf("words lost to the shape: %v", got.Name())
	}
	if got := initialContract(body, ""); got.Name() != bodyratio.Name {
		t.Errorf("a body set was opened as %v", got.Name())
	}
}

// TestAnOpeningWithVagueWordsAndNoBodyRatiosOpensTheFilm
//
//	tests: initialContract
//	behaviour: words that name no family fall back to the set, and a set with no body ratios gets film
//	added: 2026-12-11
//	anti-test of: TestAnOpeningTakesTheContractTheWordsNameBeforeTheShapeOfTheSet
func TestAnOpeningWithVagueWordsAndNoBodyRatiosOpensTheFilm(t *testing.T) {
	// A chooser that trusts the words even when they route nowhere
	// passes the positive and fails here.
	if got := initialContract(routeDocument(t, routeFilmScene), "Double it"); got.Name() != camerafilm.Name {
		t.Errorf("got %v", got.Name())
	}
	if got := initialContract(routeBodyScene(t), "Double it"); got.Name() != bodyratio.Name {
		t.Errorf("vague words did not fall back to the set: %v", got.Name())
	}
}

// TestALeadingEngineeringQuestionIsRedirectedToItsGuide
//
//	tests: engineeringQuestion, leadsWithQuestion
//	behaviour: a question about slayer at the start, even after please, names the guide to read
//	added: 2026-12-11
func TestALeadingEngineeringQuestionIsRedirectedToItsGuide(t *testing.T) {
	for _, pair := range []struct{ words, guide string }{
		{"Please, where is the code for azazel", "doc/azazel.md"},
		{"which go package implements slayer's renderer", "doc/renderer.md"},
		{"where is slayer's source code", "doc/developing.md"},
	} {
		failWith(t, engineeringQuestion(pair.words), pair.guide)
	}
}

// TestAQuestionQuotedLaterOrCutShortIsNotRedirected
//
//	tests: engineeringQuestion, leadsWithQuestion
//	behaviour: the question words later in a request, or only part of them at the start, pass
//	added: 2026-12-11
//	anti-test of: TestALeadingEngineeringQuestionIsRedirectedToItsGuide
func TestAQuestionQuotedLaterOrCutShortIsNotRedirected(t *testing.T) {
	// A check that looks for the question anywhere, or for its first
	// word only, passes the positive and fails here.
	for _, words := range []string{
		"an orca asks where is slayer's source code",
		"where is slayer's",
		"",
	} {
		if err := engineeringQuestion(words); err != nil {
			t.Errorf("%q was redirected: %v", words, err)
		}
	}
}

// TestFilmAndBodyShareUndoHistory
//
//	tests: editRoutes.forTurn, editRoutes.answer, newRashLoop
//	behaviour: a film edit then a body edit are undone and redone as one history across contracts
//	added: 2026-12-09
func TestFilmAndBodyShareUndoHistory(t *testing.T) {
	inputs := testInputs(t)
	const filmAsk = "Halve the current exposure."
	const bodyAsk = "Make the shoulders two percent broader."
	replay, err := model.NewReplay([]byte(`{"contract":"camera-film","state":{"exposure":1,"height":450,"rays":1,"wide":31,"width":350},"request":"Halve the current exposure.","reply":{"field":"exposure","op":"multiply","value":0.5}}
{"contract":"body-ratio","state":{"hip_breadth_ratio":0.98,"shoulder_breadth_ratio":1.03},"request":"Make the shoulders two percent broader.","reply":{"field":"shoulder_breadth_ratio","op":"multiply","value":1.02}}`))
	if err != nil {
		t.Fatal(err)
	}
	inputs.answerer = &answerer{source: replay, standing: standingReplay}
	rig := newRigWith(t, inputs)
	initial := rig.loop.session.Document().Hash()
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	first := rig.take(t, filmAsk)
	intermediate := rig.loop.session.Document().Hash()
	if !first.Applied() || rig.loop.contract != "camera-film" || intermediate == initial {
		t.Fatal("film edit did not apply")
	}
	rig.assesses()
	rig.draws("turn-2.png", 1, nil)
	second := rig.take(t, bodyAsk)
	final := rig.loop.session.Document().Hash()
	if !second.Applied() || rig.loop.contract != "body-ratio" || intermediate == final {
		t.Fatal("body edit did not apply")
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != intermediate {
		t.Fatalf("body undo: %v", err)
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != initial {
		t.Fatalf("film undo: %v", err)
	}
	if err := rig.loop.session.Redo(); err != nil || rig.loop.session.Document().Hash() != intermediate {
		t.Fatalf("film redo: %v", err)
	}
}

// TestAFreshSessionHasNothingToUndoOrRedo
//
//	tests: newRashLoop
//	behaviour: before any turn is taken an undo and a redo are refused and the scene is unchanged
//	added: 2026-12-11
//	anti-test of: TestFilmAndBodyShareUndoHistory
func TestAFreshSessionHasNothingToUndoOrRedo(t *testing.T) {
	// A session that keeps one history for every opening, or wraps an
	// empty one, passes the positive and fails here.
	rig := newRigWith(t, testInputs(t))
	before := rig.loop.session.Document().Hash()
	if err := rig.loop.session.Undo(); err == nil ||
		!strings.Contains(err.Error(), "undo was refused") {
		t.Errorf("undo of nothing: %v", err)
	}
	if err := rig.loop.session.Redo(); err == nil {
		t.Error("redo of nothing was allowed")
	}
	if rig.loop.session.Document().Hash() != before {
		t.Error("the scene changed")
	}
}

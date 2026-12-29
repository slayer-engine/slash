package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	setmocks "github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// errUnreadableSet is what the refusing set reader answers with.
var errUnreadableSet = errors.New("the set will not read")

// unreadableSets swaps in a generated reader that refuses every set, and
// puts the real one back when the test ends. A test that uses it does not
// use t.Parallel.
func unreadableSets(t *testing.T) {
	t.Helper()
	reader := setmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errUnreadableSet).AnyTimes()
	previous := setReader
	setReader = reader
	t.Cleanup(func() { setReader = previous })
}

// reductionOf is the reduction placement of the loop's scene, with the
// document it was read from.
func reductionOf(t *testing.T, loop *rashLoop) (*setdoc.Document, placedGadget) {
	t.Helper()
	document := loop.session.Document()
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range gadgetPlacements(document, &scene) {
		if entry.name == "reduction" {
			return document, entry
		}
	}
	t.Fatal("the scene places no reduction")
	return nil, placedGadget{}
}

// TestAPlacedGadgetMatchesItsRecipeItsProfileAndTheGeneralWords
//
//	tests: placedGadget.matches
//	behaviour: the recipe name, the profile name, gadget, assembly and gearbox each match a gearbox
//	added: 2026-12-11
func TestAPlacedGadgetMatchesItsRecipeItsProfileAndTheGeneralWords(t *testing.T) {
	gadget := placedGadget{recipe: "reduction", file: "planetary-stage-study.yaml"}
	for _, target := range []string{"reduction", "planetary stage study", "gadget", "assembly", "gearbox", "planetary gearbox"} {
		if !gadget.matches(target) {
			t.Errorf("%q did not match", target)
		}
	}
}

// TestAPlacedGadgetDoesNotMatchAnotherNameOrAnotherKindOfGearbox
//
//	tests: placedGadget.matches
//	behaviour: an unrelated name, or gearbox for a profile that is not one, does not match
//	added: 2026-12-11
//	anti-test of: TestAPlacedGadgetMatchesItsRecipeItsProfileAndTheGeneralWords
func TestAPlacedGadgetDoesNotMatchAnotherNameOrAnotherKindOfGearbox(t *testing.T) {
	// A match that said yes to every name passes the positive test and fails here.
	gadget := placedGadget{recipe: "reduction", file: "planetary-stage-study.yaml"}
	if gadget.matches("volcano") {
		t.Error("volcano matched")
	}
	turbine := placedGadget{recipe: "spinner", file: "ge-lm2500.yaml"}
	if turbine.matches("gearbox") || turbine.matches("planetary gearbox") {
		t.Error("a turbine matched as a gearbox")
	}
}

// TestAnExplicitRequestThatMatchesNoPlacedGadgetListsThePlacedOnes
//
//	tests: rashLoop.gadgetCommand
//	behaviour: asking for an engine in a scene of gearboxes lists the placements to choose from
//	added: 2026-12-11
func TestAnExplicitRequestThatMatchesNoPlacedGadgetListsThePlacedOnes(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	if !rig.loop.gadgetCommand(t.Context(), "show the engine exploded") {
		t.Fatal("an explicit gadget request fell through")
	}
	wants(t, rig.out.String(), "There is no matching gadget. Choose ", "reduction, separated")
}

// TestASceneWithNoPlacedGadgetSaysSoWhenAskedToListThem
//
//	tests: rashLoop.gadgetCommand
//	behaviour: listing gadgets in a scene that places none says there are none to list
//	added: 2026-12-11
//	anti-test of: TestAnExplicitRequestThatMatchesNoPlacedGadgetListsThePlacedOnes
func TestASceneWithNoPlacedGadgetSaysSoWhenAskedToListThem(t *testing.T) {
	// A command that listed names whatever the scene held passes the
	// positive test and fails here.
	rig, _ := creativeFixture(t)
	if !rig.loop.gadgetCommand(t.Context(), "list gadgets") {
		t.Fatal("the list request fell through")
	}
	wants(t, rig.out.String(), "no placed file-backed gadget assemblies")
}

// TestAHandEditIsSaidBeforeAGadgetAnswer
//
//	tests: rashLoop.gadgetCommand
//	behaviour: a scene file edited by hand is taken up and said before the gadgets are listed
//	added: 2026-12-11
func TestAHandEditIsSaidBeforeAGadgetAnswer(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	path := filepath.Join(rig.folder, edits.SceneFile)
	changed := append(rig.loop.session.Document().Bytes(), []byte("\n# by hand\n")...)
	if err := os.WriteFile(path, changed, fileMode); err != nil {
		t.Fatal(err)
	}
	rig.loop.gadgetCommand(t.Context(), "list gadgets")
	wants(t, rig.out.String(), handEdited, "Gadget assemblies in this set")
}

// TestAnUntouchedSceneSaysNothingAndAVanishedOneRefusesOnlyAnExplicitRequest
//
//	tests: rashLoop.gadgetCommand
//	behaviour: no hand edit is said, and a vanished scene file is an error only for a gadget request
//	added: 2026-12-11
//	anti-test of: TestAHandEditIsSaidBeforeAGadgetAnswer
func TestAnUntouchedSceneSaysNothingAndAVanishedOneRefusesOnlyAnExplicitRequest(t *testing.T) {
	// A command that always claimed a hand edit passes the positive test and
	// fails here.
	rig := gadgetRig(t, planetaryFixture)
	rig.loop.gadgetCommand(t.Context(), "list gadgets")
	if strings.Contains(rig.out.String(), handEdited) {
		t.Fatal("an untouched scene was said to be hand edited")
	}
	rig.out.Reset()
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	if rig.loop.gadgetCommand(t.Context(), "show the volcano exploded") || rig.out.Len() != 0 {
		t.Fatalf("a request about no gadget was answered: %q", rig.out.String())
	}
	if !rig.loop.gadgetCommand(t.Context(), "show the gearbox exploded") || rig.out.Len() == 0 {
		t.Fatalf("an explicit request was not refused: %q", rig.out.String())
	}
}

// TestAnUnreadableSceneIsReportedToAnExplicitGadgetRequest
//
//	tests: rashLoop.gadgetCommand
//	behaviour: when the set will not read, a gadget request is answered with the reader's reason
//	added: 2026-12-11
func TestAnUnreadableSceneIsReportedToAnExplicitGadgetRequest(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	unreadableSets(t)
	if !rig.loop.gadgetCommand(t.Context(), "show the gearbox exploded") {
		t.Fatal("an explicit request fell through")
	}
	wants(t, rig.out.String(), errUnreadableSet.Error())
}

// TestAnUnreadableSceneLeavesAnUnrelatedRequestAlone
//
//	tests: rashLoop.gadgetCommand
//	behaviour: when the set will not read, a request that names no gadget is left to the other routes
//	added: 2026-12-11
//	anti-test of: TestAnUnreadableSceneIsReportedToAnExplicitGadgetRequest
func TestAnUnreadableSceneLeavesAnUnrelatedRequestAlone(t *testing.T) {
	// A command that reported every failure to read passes the positive test
	// and fails here.
	rig := gadgetRig(t, planetaryFixture)
	unreadableSets(t)
	if rig.loop.gadgetCommand(t.Context(), "show the volcano exploded") || rig.out.Len() != 0 {
		t.Fatalf("an unrelated request was answered: %q", rig.out.String())
	}
}

// TestAGadgetChoiceMakesNoProposalWhenTheSceneCannotBeReadAgain
//
//	tests: rashLoop.handleGadget
//	behaviour: part and view requests give back the reader's refusal and propose nothing
//	added: 2026-12-11
func TestAGadgetChoiceMakesNoProposalWhenTheSceneCannotBeReadAgain(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	unreadableSets(t)
	for _, action := range []string{"part", "views", "parts"} {
		err := rig.loop.handleGadget(t.Context(), "line", gadgetWords{action: action, part: "sun"}, document, gadget)
		if !errors.Is(err, errUnreadableSet) {
			t.Errorf("%s gave %v", action, err)
		}
	}
	if rig.loop.pending != nil {
		t.Fatal("a refused view left a proposal")
	}
}

// TestAGadgetChoiceOnAReadableSceneAnswersEachAction
//
//	tests: rashLoop.handleGadget
//	behaviour: parts and views are told to the user without a proposal
//	added: 2026-12-11
//	anti-test of: TestAGadgetChoiceMakesNoProposalWhenTheSceneCannotBeReadAgain
func TestAGadgetChoiceOnAReadableSceneAnswersEachAction(t *testing.T) {
	// A handler that refused every action passes the positive test and fails here.
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	for _, action := range []string{"parts", "views"} {
		if err := rig.loop.handleGadget(t.Context(), "line", gadgetWords{action: action}, document, gadget); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	wants(t, rig.out.String(), "leaf parts", "Authored views")
}

// TestAMultiWordLineWhileAPlacementIsAskedIsLeftToTheShell
//
//	tests: rashLoop.answerGadgetPlacement
//	behaviour: a line of several words that names no listed placement is not taken as the reply
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetPlacementReplyExpiresOnAnotherCommand
func TestAMultiWordLineWhileAPlacementIsAskedIsLeftToTheShell(t *testing.T) {
	// A reader that answered every line while a choice was open passes the
	// one word test and fails here.
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	loop.command(t.Context(), "show the gearbox exploded")
	choice := loop.gadgetChoice
	if choice == nil {
		t.Fatal("no placement was asked")
	}
	if loop.answerGadgetPlacement(t.Context(), "show the moon instead", choice) {
		t.Fatal("a line of several words was taken as the reply")
	}
	if loop.answerGadgetPlacement(t.Context(), "reduction", nil) {
		t.Fatal("a reply was taken when no placement was asked")
	}
}

// TestAListedReplyGetsItsOwnAnswerNotTheStaleSceneNotice
//
//	tests: rashLoop.answerGadgetPlacement
//	behaviour: a listed reply on an unchanged scene gets the gadget's own refusal, or the lost file's
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetPlacementReplyExpiresAfterWorkingSetChange
func TestAListedReplyGetsItsOwnAnswerNotTheStaleSceneNotice(t *testing.T) {
	// A reply that always said the set changed passes the stale scene test
	// and fails here.
	data, err := os.ReadFile(planetaryFixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put(t, dir, "shared.yaml", strings.Replace(string(data), "recipe: separated", "recipe: reduction", 1))
	rig := gadgetRig(t, filepath.Join(dir, "shared.yaml"))
	loop := rig.loop
	loop.command(t.Context(), "show the gearbox exploded")
	loop.command(t.Context(), "reduction")
	wants(t, rig.out.String(), "shares a recipe with other placements")
	if strings.Contains(rig.out.String(), "The working set changed") {
		t.Fatal("an unchanged scene was called changed")
	}
	rig.out.Reset()
	loop.command(t.Context(), "show the gearbox exploded")
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	loop.command(t.Context(), "reduction")
	if rig.out.Len() == 0 || strings.Contains(rig.out.String(), "The working set changed") {
		t.Fatalf("a vanished scene file said %q", rig.out.String())
	}
}

const planetaryFixture = "testdata/planetary-gearbox.yaml"

func gadgetRig(t *testing.T, source string) *loopRig {
	t.Helper()
	noSettings(t)
	inputs, err := readInputs(".", &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	rig.loop.localSketch = func() (rashSession, string, error) {
		t.Fatal("native gadget request opened the local model")
		return rashSession{}, "", nil
	}
	return rig
}

// TestLinesThatAskNothingAboutAGadgetHaveNoAction
//
//	tests: readGadgetWords
//	behaviour: a voxel gearbox, a scene question, an add request and an empty line give no action
//	added: 2026-12-11
//	anti-test of: TestScopedGadgetRequestForms
func TestLinesThatAskNothingAboutAGadgetHaveNoAction(t *testing.T) {
	// A reader that guessed an action for any line passes the positive test
	// and fails here.
	for _, line := range []string{"show the voxel gearbox exploded", "What's in this scene?", "Add two balls", ""} {
		if got := readGadgetWords(line); got != (gadgetWords{}) {
			t.Errorf("%q: got %+v", line, got)
		}
	}
}

// TestScopedGadgetRequestForms
//
//	tests: readGadgetWords
//	behaviour: exploded, cutaway, assembled, parts and list requests each give their action and target
//	added: 2026-12-11
func TestScopedGadgetRequestForms(t *testing.T) {
	for _, trial := range []struct {
		line, action, target string
	}{
		{"show the gearbox exploded", "exploded", "gearbox"},
		{"Please show the main gearbox in an exploded view.", "exploded", "main gearbox"},
		{"show the cutaway view of the planetary reduction", "cutaway", "planetary reduction"},
		{"return to the assembled view", "assembled", ""},
		{"What parts does the gearbox have?", "parts", "gearbox"},
		{"which gadgets are in this scene?", "list", ""},
	} {
		t.Run(trial.line, func(t *testing.T) {
			got := readGadgetWords(trial.line)
			if got.action != trial.action || got.target != trial.target {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// TestADiscardedGadgetProposalLeavesTheSceneAsItWas
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: discarding a proposed view drops it and leaves the scene and its turns untouched
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetViewsKeepSourceAndCanBeUndone
func TestADiscardedGadgetProposalLeavesTheSceneAsItWas(t *testing.T) {
	// A shell whose discard did nothing passes the accept and undo test and
	// fails here.
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	before := loop.session.Document()
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "show reduction exploded")
	if loop.pending == nil {
		t.Fatal("no view was proposed")
	}
	loop.command(t.Context(), "discard")
	if loop.pending != nil || loop.session.Document().Hash() != before.Hash() || len(loop.session.Turns()) != 0 {
		t.Fatal("the discarded view changed the scene")
	}
}

// TestNativeGadgetViewsKeepSourceAndCanBeUndone
//
//	tests: rashLoop.gadgetCommand, rashLoop.proposeGadgetView, rashLoop.gadgetParts
//	behaviour: a proposed view waits for accept, keeps the source file and an undo restores the scene
//	added: 2026-12-11
func TestNativeGadgetViewsKeepSourceAndCanBeUndone(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	before := loop.session.Document()
	loop.command(t.Context(), "list gadgets")
	loop.command(t.Context(), "what parts does reduction have?")
	loop.command(t.Context(), "what views does reduction have?")
	loop.command(t.Context(), "show the gearbox exploded")
	wants(t, rig.out.String(), "reduction, separated", "leaf parts",
		"reduction/", "assembled, cutaway, exploded", "Name one gadget placement.")
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile),
		filepath.Join(rig.folder, "gadget-view-1.png"), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "show reduction exploded")
	wants(t, rig.out.String(), "Checked native exploded view for reduction", "Type accept")
	if loop.session.Document().Hash() != before.Hash() || len(loop.session.Turns()) != 0 {
		t.Fatal("the working set changed before accept")
	}
	loop.command(t.Context(), "accept")
	after := loop.session.Document()
	changed, err := before.Changed(after)
	want := []string{"scene.recipes.reduction.gadget-assembly.component"}
	if err != nil || after.Name() != before.Name() || !slices.Equal(changed, want) {
		t.Fatalf("wrong source or changes %v: %v", changed, err)
	}
	turns := loop.session.Turns()
	if len(turns) != 1 || turns[0].Checkpoint() != gadgetViewProvenance {
		t.Fatalf("missing native provenance: %v", turns)
	}
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile),
		filepath.Join(rig.folder, "gadget-view-2.png"), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "return to the assembled view")
	wants(t, rig.out.String(), "Checked native assembled view for reduction")
	loop.command(t.Context(), "accept")
	if err = loop.session.Undo(); err != nil || loop.session.Document().Hash() != after.Hash() {
		t.Fatalf("undo did not restore exploded scene: %v", err)
	}
	original, err := os.ReadFile(before.Name())
	if err != nil || string(original) != string(before.Bytes()) {
		t.Fatalf("original bytes changed: %v", err)
	}
}

// TestAnUnrelatedSubjectIsNotTakenEvenWhereGadgetsArePlaced
//
//	tests: rashLoop.gadgetCommand
//	behaviour: in a scene of gearboxes, a request about a volcano falls through and prints nothing
//	added: 2026-12-11
//	anti-test of: TestNoNativeEditForMissingOrUnrelatedSubjects
func TestAnUnrelatedSubjectIsNotTakenEvenWhereGadgetsArePlaced(t *testing.T) {
	// A command that took any request in a scene with gadgets passes the
	// positive test and fails here.
	rig := gadgetRig(t, planetaryFixture)
	if rig.loop.gadgetCommand(t.Context(), "show the volcano exploded") || rig.out.Len() != 0 {
		t.Fatalf("an unrelated request was taken: %q", rig.out.String())
	}
}

// TestNoNativeEditForMissingOrUnrelatedSubjects
//
//	tests: rashLoop.gadgetCommand
//	behaviour: with no gadget placed, a volcano request falls through and a gearbox request is refused
//	added: 2026-12-11
func TestNoNativeEditForMissingOrUnrelatedSubjects(t *testing.T) {
	rig, _ := creativeFixture(t)
	loop := rig.loop
	if loop.gadgetCommand(t.Context(), "show the volcano exploded") {
		t.Fatal("a non-gadget art request was intercepted")
	}
	if !loop.gadgetCommand(t.Context(), "show the gearbox exploded") {
		t.Fatal("explicit gearbox request fell through to the model")
	}
	wants(t, rig.out.String(), "no placed file-backed gadget assembly")
	if loop.pending != nil || len(loop.session.Turns()) != 0 || strings.Contains(rig.out.String(), "Azazel") {
		t.Fatal("an unavailable gadget got a proposal or render")
	}
}

// TestAnUnsharedPlacementGetsItsOwnViewProposal
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: a placement with its own recipe is proposed a new view and waits for accept
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetCannotChangeAnotherPlacementThroughASharedRecipe
func TestAnUnsharedPlacementGetsItsOwnViewProposal(t *testing.T) {
	// A shell that refused every view change passes the shared recipe test
	// and fails here.
	rig := gadgetRig(t, planetaryFixture)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "show the cutaway view of separated")
	wants(t, rig.out.String(), "Checked native cutaway view for separated", "Type accept")
	if rig.loop.pending == nil {
		t.Fatal("no view was proposed")
	}
}

// TestNativeGadgetCannotChangeAnotherPlacementThroughASharedRecipe
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: a placement whose recipe is shared with another is refused a view change
//	added: 2026-12-11
func TestNativeGadgetCannotChangeAnotherPlacementThroughASharedRecipe(t *testing.T) {
	original, err := filepath.Abs(planetaryFixture)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "recipe: separated", "recipe: reduction", 1))
	dir := t.TempDir()
	put(t, dir, "shared.yaml", string(data))
	rig := gadgetRig(t, filepath.Join(dir, "shared.yaml"))
	rig.loop.command(t.Context(), "show reduction exploded")
	wants(t, rig.out.String(), "shares a recipe with other placements")
	if rig.loop.pending != nil || len(rig.loop.session.Turns()) != 0 {
		t.Fatal("a shared recipe got a native edit proposal")
	}
}

// TestAPartAskedOfASceneWithNoGadgetIsRefusedWithoutAProposal
//
//	tests: rashLoop.gadgetCommand
//	behaviour: asking for the parts of a gearbox in a scene with none placed is refused
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetListsEveryLeafAndIsolatesAnExactPart
func TestAPartAskedOfASceneWithNoGadgetIsRefusedWithoutAProposal(t *testing.T) {
	// A command that listed parts from nothing passes the leaf test and
	// fails here.
	rig, _ := creativeFixture(t)
	if !rig.loop.gadgetCommand(t.Context(), "what parts does the gearbox have?") {
		t.Fatal("an explicit request fell through")
	}
	wants(t, rig.out.String(), "no placed file-backed gadget assembly")
	if rig.loop.pending != nil {
		t.Fatal("a proposal was made")
	}
}

// TestNativeGadgetListsEveryLeafAndIsolatesAnExactPart
//
//	tests: rashLoop.gadgetCommand, rashLoop.handleGadget, rashLoop.proposeGadgetView
//	behaviour: every leaf is listed and an exact part is isolated, accepted, restored and undone
//	added: 2026-12-11
func TestNativeGadgetListsEveryLeafAndIsolatesAnExactPart(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	before := loop.session.Document()
	const sun = "reduction/sun-input/sun"
	loop.command(t.Context(), "show only the sun gear")
	wants(t, rig.out.String(), "Name one gadget placement")
	loop.command(t.Context(), "what parts does reduction have?")
	wants(t, rig.out.String(), "  "+sun+"\n", "  reduction/output-carrier/planet-3/gear\n")
	loop.command(t.Context(), "show only the gear")
	wants(t, rig.out.String(), "matches multiple leaves")
	loop.command(t.Context(), "show only reduction/sun-input of reduction")
	wants(t, rig.out.String(), "no assembled leaf matches")
	if loop.pending != nil || len(loop.session.Turns()) != 0 {
		t.Fatal("an ambiguous or missing leaf produced a proposal")
	}

	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile),
		filepath.Join(rig.folder, "gadget-view-1.png"), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "show only the sun gear")
	wants(t, rig.out.String(), "Checked native leaf "+sun+" for reduction")
	if loop.pending == nil || loop.session.Document().Hash() != before.Hash() {
		t.Fatal("isolation must wait for accept")
	}
	loop.command(t.Context(), "accept")
	isolated := loop.session.Document()
	if !strings.Contains(string(isolated.Bytes()), "assembled/"+sun) || len(loop.session.Turns()) != 1 {
		t.Fatal("native leaf selector was not accepted")
	}
	loop.command(t.Context(), "show only "+sun+" of reduction")
	wants(t, rig.out.String(), "already uses its assembled/"+sun)

	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile),
		filepath.Join(rig.folder, "gadget-view-2.png"), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "return to the assembled view")
	loop.command(t.Context(), "accept")
	wants(t, rig.out.String(), "Checked native assembled view for reduction")
	if err := loop.session.Undo(); err != nil || loop.session.Document().Hash() != isolated.Hash() {
		t.Fatalf("undo did not restore the isolated leaf: %v", err)
	}
	if err := loop.session.Undo(); err != nil || loop.session.Document().Hash() != before.Hash() {
		t.Fatalf("undo did not restore the original view: %v", err)
	}
}

// TestNativeGadgetPlacementReplyResumesTheOriginalRequest
//
//	tests: rashLoop.answerGadgetPlacement, rashLoop.gadgetCommand
//	behaviour: naming one of the asked placements resumes the first request on it
//	added: 2026-12-11
func TestNativeGadgetPlacementReplyResumesTheOriginalRequest(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	loop.command(t.Context(), "show the gearbox exploded")
	wants(t, rig.out.String(), "Reply with reduction, separated.")
	if loop.pending != nil || loop.gadgetChoice == nil {
		t.Fatal("expected a placement question before preparing a view")
	}
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile),
		filepath.Join(rig.folder, "gadget-view-1.png"), gomock.Any()).Return(errNoRenderQueue)
	loop.command(t.Context(), "reduction")
	wants(t, rig.out.String(), "Checked native exploded view for reduction", "Type accept")
	if loop.pending == nil || loop.gadgetChoice != nil {
		t.Fatal("expected one proposal and a consumed placement question")
	}
	loop.command(t.Context(), "accept")
	selector, err := setdoc.NewPath("scene", "recipes", "reduction", "gadget-assembly", "component")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := loop.session.Document().Text(selector); got != "exploded" {
		t.Fatalf("the explained placement shows %q, want exploded", got)
	}
}

// TestNativeGadgetPlacementReplyExpiresOnAnotherCommand
//
//	tests: rashLoop.answerGadgetPlacement
//	behaviour: another command drops the placement question and an unlisted one word reply is refused
//	added: 2026-12-11
//	anti-test of: TestNativeGadgetPlacementReplyResumesTheOriginalRequest
func TestNativeGadgetPlacementReplyExpiresOnAnotherCommand(t *testing.T) {
	// A shell that kept the question open for ever passes the resume test and
	// fails here.
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	loop.command(t.Context(), "show the gearbox exploded")
	loop.command(t.Context(), "help")
	if loop.gadgetChoice != nil || loop.pending != nil {
		t.Fatal("help carried forward the previous placement question")
	}
	loop.command(t.Context(), "show the gearbox exploded")
	loop.command(t.Context(), "redution")
	wants(t, rig.out.String(), "That placement was not listed.")
	if loop.gadgetChoice != nil || loop.pending != nil {
		t.Fatal("an unknown reply selected a placement or kept the question")
	}
}

// TestNativeGadgetPlacementReplyExpiresAfterWorkingSetChange
//
//	tests: rashLoop.answerGadgetPlacement
//	behaviour: a listed reply after the scene file changed is refused and asks for the request again
//	added: 2026-12-11
func TestNativeGadgetPlacementReplyExpiresAfterWorkingSetChange(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	loop.command(t.Context(), "show the gearbox exploded")
	path := filepath.Join(rig.folder, edits.SceneFile)
	changed := append(loop.session.Document().Bytes(), []byte("\n# manual edit\n")...)
	if err := os.WriteFile(path, changed, fileMode); err != nil {
		t.Fatal(err)
	}
	loop.command(t.Context(), "reduction")
	wants(t, rig.out.String(), "The working set changed. Repeat the gadget request.")
	if loop.gadgetChoice != nil || loop.pending != nil {
		t.Fatal("a stale placement was selected on the changed scene")
	}
}

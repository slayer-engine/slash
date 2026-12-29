package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// voxelArchExample is the documented arch design.
const voxelArchExample = `{"grid":[26,8,28],"opening":[14,15,8],"arch_rgb":[169,117,93],"pillar_rgb":[93,136,127]}`

// voxelRig is a loop over the voxel test scene, with the scene text given.
func voxelRig(t *testing.T, text string) *loopRig {
	t.Helper()
	noSettings(t)
	original, _, _ := voxelTestSource(t)
	if err := os.WriteFile(original, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	inputs, err := readInputs(filepath.Dir(original), &loopOptions{scene: original}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	return newRigWith(t, inputs)
}

// TestRashVoxelReadoutSaysWhenThereAreNoGridsOrTheSetIsRefused
//
//	tests: rashLoop.voxelCommand, rashLoop.describeVoxels, voxelWorld
//	behaviour: no grids, a set the reader refuses and an unparseable number each get a plain answer
//	added: 2026-12-11
//	anti-test of: TestRashVoxelReadoutUsesRealGridAndMapAxes
func TestRashVoxelReadoutSaysWhenThereAreNoGridsOrTheSetIsRefused(t *testing.T) {
	// A broken implementation that lists invented grids passes the
	// readout test, whose set has a grid, and fails here.
	rig := newRig(t)
	if !rig.loop.voxelCommand(t.Context(), "describe the voxel grids") {
		t.Fatal("the readout was not handled")
	}
	wants(t, rig.out.String(), "no voxel grids")
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable set"))
	useSetReader(t, reader)
	rig.loop.describeVoxels(rig.loop.session.Document())
	wants(t, rig.out.String(), "unreadable set")
	rig.loop.voxelCommand(t.Context(), "turn the voxel grid Rock to "+strings.Repeat("9", 400)+" degrees clockwise")
	wants(t, rig.out.String(), "finite numeric")
}

// TestRashVoxelRefusesAMissingQuantityAndReportsAnUnchangedOne
//
//	tests: rashLoop.changeVoxel, rashLoop.voxelCommand
//	behaviour: a grid with no authored turn is refused, and a turn to its current value changes nothing
//	added: 2026-12-11
func TestRashVoxelRefusesAMissingQuantityAndReportsAnUnchangedOne(t *testing.T) {
	bare := voxelRig(t, strings.Replace(voxelSceneTest, "        turn: {value: 0, unit: deg} # keep this\n", "", 1))
	bare.loop.command(t.Context(), "Turn the voxel grid Rock to 45 degrees clockwise")
	wants(t, bare.out.String(), "needs an authored turn quantity")
	same := voxelRig(t, voxelSceneTest)
	same.loop.command(t.Context(), "Turn the voxel grid Rock to 0 degrees clockwise")
	wants(t, same.out.String(), "already at 0° clockwise")
	if len(same.loop.session.Turns()) != 0 || len(bare.loop.session.Turns()) != 0 {
		t.Fatal("a refused or unchanged voxel request started a turn")
	}
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable set")).AnyTimes()
	useSetReader(t, reader)
	same.loop.command(t.Context(), "Turn the voxel grid Rock to 10 degrees clockwise")
	wants(t, same.out.String(), "unreadable set")
}

// TestVoxelSketchGivesUpAfterTheAllowedRepairs
//
//	tests: rashSession.sketchVoxels, readVoxelDesign
//	behaviour: a model that fails, or answers with an undrawable spec every time, ends the sketch with an error
//	added: 2026-12-11
func TestVoxelSketchGivesUpAfterTheAllowedRepairs(t *testing.T) {
	asked := request{words: "A voxel boulder using native carve YAML"}
	failing, failingModel, _, _ := opened(t)
	failingModel.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("", errors.New("down"))
	if err := failing.sketch(t.Context(), asked, &strings.Builder{}); err == nil {
		t.Error("a model error was ignored")
	}
	stubborn, stubbornModel, _, _ := opened(t)
	stubbornModel.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("invalid", nil).AnyTimes()
	if err := stubborn.sketch(t.Context(), asked, &strings.Builder{}); err == nil ||
		!strings.Contains(err.Error(), "could not produce a drawable voxel sculpture") {
		t.Errorf("an undrawable spec was accepted: %v", err)
	}
}

// TestVoxelSketchDrawsAValidSpecOnTheFirstTry
//
//	tests: rashSession.sketchVoxels, readVoxelDesign, rashSession.saveVoxelFiles
//	behaviour: a valid carve spec from the first reply is saved and drawn with one model call
//	added: 2026-12-11
//	anti-test of: TestVoxelSketchGivesUpAfterTheAllowedRepairs
func TestVoxelSketchDrawsAValidSpecOnTheFirstTry(t *testing.T) {
	// A broken implementation that refuses every reply passes the
	// positive test and fails here.
	chat, model, drawer, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(testVoxelBlock, nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := chat.sketch(t.Context(), request{words: "A voxel boulder using native carve YAML"}, &strings.Builder{}); err != nil {
		t.Fatalf("a valid spec was refused: %v", err)
	}
}

// TestRashVoxelAppliesANewValueToAnAuthoredQuantity
//
//	tests: rashLoop.changeVoxel, rashLoop.voxelCommand
//	behaviour: a turn to a new value is applied as one checked turn
//	added: 2026-12-11
//	anti-test of: TestRashVoxelRefusesAMissingQuantityAndReportsAnUnchangedOne
func TestRashVoxelAppliesANewValueToAnAuthoredQuantity(t *testing.T) {
	// A broken implementation that reports every request as unchanged
	// passes the positive test and applies nothing here.
	rig := voxelRig(t, voxelSceneTest)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, edits.SceneFile), filepath.Join(rig.folder, "turn-1.png"), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "Turn the voxel grid Rock to 45 degrees clockwise")
	wants(t, rig.out.String(), "Rock is now at 45° clockwise")
}

// TestVoxelArchContrastNeedsPillarsAndDistinctColors
//
//	tests: voxelArchContrast, wantsVoxelArch
//	behaviour: contrast is asked only for pillars in distinct or contrasting colours
//	added: 2026-12-11
//	anti-test of: TestTypedVoxelArchSelectsOnlyAPositiveArchSubject
func TestVoxelArchContrastNeedsPillarsAndDistinctColors(t *testing.T) {
	// A broken implementation that asks for contrast of every arch
	// passes the selection test and demands it here.
	for _, words := range []string{"an arch", "an arch with pillars of the same colour", "an arch with red pillars", "golden pillars and a gold arch"} {
		if voxelArchContrast(words) {
			t.Errorf("%q asked for contrast", words)
		}
	}
	for _, words := range []string{"an arch with pillars in contrasting colors", "an arch with red pillars and a blue arch"} {
		if !voxelArchContrast(words) {
			t.Errorf("%q did not ask for contrast", words)
		}
	}
}

// TestVoxelArchRefusesOversizedBadColourAndRiseChoices
//
//	tests: readVoxelArch, voxelArchDesign.check, rashSession.sketchVoxelArch, rashSession.finishVoxelArch
//	behaviour: oversized replies, bad channels, a thin crown, model errors and unsavable arches each refuse
//	added: 2026-12-11
func TestVoxelArchRefusesOversizedBadColourAndRiseChoices(t *testing.T) {
	if _, err := readVoxelArch(strings.Repeat(" ", 3000)+"{}", false); err == nil {
		t.Error("an oversized reply was read")
	}
	if _, err := readVoxelArch(strings.Replace(voxelArchExample, "[169,117,93]", "[300,0,0]", 1), false); err == nil {
		t.Error("a colour channel over 255 was read")
	}
	if _, err := readVoxelArch(strings.Replace(voxelArchExample, "[14,15,8]", "[14,15,1]", 1), false); err == nil {
		t.Error("a crown rise of one was read")
	}
	chat, model, _, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), voxelArchInstruction, gomock.Any()).Return("", errors.New("down"))
	if err := chat.sketchVoxelArch(t.Context(), request{words: "an arch"}, os.Stderr); err == nil {
		t.Error("a model error was ignored")
	}
	again, againModel, _, _ := opened(t)
	againModel.EXPECT().Complete(gomock.Any(), voxelArchInstruction, gomock.Any()).Return("{}", nil).AnyTimes()
	if err := again.sketchVoxelArch(t.Context(), request{words: "an arch"}, os.Stderr); err == nil ||
		!strings.Contains(err.Error(), "could not choose valid voxel arch parameters") {
		t.Errorf("refused designs were accepted: %v", err)
	}
	design, err := readVoxelArch(voxelArchExample, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := chat.finishVoxelArch(t.Context(), voxelArchDesign{}, os.Stderr); err == nil {
		t.Error("an empty design was finished")
	}
	file := t.TempDir()
	put(t, file, "plain", "a file")
	chat.renders = filepath.Join(file, "plain", "below")
	if err := chat.finishVoxelArch(t.Context(), design, os.Stderr); err == nil {
		t.Error("an arch was saved below a file")
	}
}

// TestVoxelArchAcceptsTheDocumentedExample
//
//	tests: readVoxelArch, voxelArchDesign.check
//	behaviour: the documented design is read, with or without a contrast request
//	added: 2026-12-11
//	anti-test of: TestVoxelArchRefusesOversizedBadColourAndRiseChoices
func TestVoxelArchAcceptsTheDocumentedExample(t *testing.T) {
	// A broken implementation that refuses every design passes the
	// positive test and fails here.
	for _, contrast := range []bool{false, true} {
		if _, err := readVoxelArch(voxelArchExample, contrast); err != nil {
			t.Fatalf("contrast=%t: %v", contrast, err)
		}
	}
}

// TestVoxelArchVerifierAcceptsItsOwnCompiledGrid
//
//	tests: verifyVoxelArch, compileVoxelArch
//	behaviour: the grid compiled from the documented design passes the independent verifier
//	added: 2026-12-11
//	anti-test of: TestVoxelArchVerifierCatchesEveryCellFault
func TestVoxelArchVerifierAcceptsItsOwnCompiledGrid(t *testing.T) {
	// A broken implementation that fails every grid passes the
	// positive test and fails here.
	design, err := readVoxelArch(voxelArchExample, false)
	if err != nil {
		t.Fatal(err)
	}
	_, file, err := compileVoxelArch(design)
	if err != nil || verifyVoxelArch(design, file.Models[0]) != nil {
		t.Fatalf("the compiled arch was refused: %v", err)
	}
}

// TestVoxelArchVerifierCatchesEveryCellFault
//
//	tests: verifyVoxelArch, compileVoxelArch
//	behaviour: a wrong grid, a stray cell, a crown plug and a missing roof cell each fail the verifier
//	added: 2026-12-11
func TestVoxelArchVerifierCatchesEveryCellFault(t *testing.T) {
	design, err := readVoxelArch(voxelArchExample, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := compileVoxelArch(voxelArchDesign{}); err == nil {
		t.Error("an empty design was compiled")
	}
	_, file, err := compileVoxelArch(design)
	if err != nil {
		t.Fatal(err)
	}
	model := file.Models[0]
	wrong := model
	wrong.Size[0]++
	stray := model
	stray.Voxels = append(slices.Clone(model.Voxels), vox.Voxel{X: 26, Y: 0, Z: 0, Paint: 1})
	plugged := model
	plugged.Voxels = append(slices.Clone(model.Voxels), vox.Voxel{X: 13, Y: 0, Z: 15, Paint: 3})
	roofless := model
	roofless.Voxels = slices.DeleteFunc(slices.Clone(model.Voxels), func(cell vox.Voxel) bool {
		return cell.X == 13 && cell.Y == 0 && cell.Z == 27
	})
	for name, broken := range map[string]vox.Model{"grid": wrong, "stray cell": stray, "crown plug": plugged, "no roof": roofless} {
		if err := verifyVoxelArch(design, broken); err == nil {
			t.Errorf("%s passed the verifier", name)
		}
	}
}

// TestVoxelDecoderRefusesWhatIsNotACarveOrACompactPlan
//
//	tests: readGenericVoxelDesign, readVoxelDesign
//	behaviour: oversized compact JSON, unknown members, bad palettes and an oversized fenced spec refuse
//	added: 2026-12-11
//	anti-test of: TestGenericVoxelDecoderStillAcceptsNativeYAML
func TestVoxelDecoderRefusesWhatIsNotACarveOrACompactPlan(t *testing.T) {
	// A broken implementation that passes any text through as native
	// YAML passes the native test and fails here.
	for name, reply := range map[string]string{
		"oversized compact": `{"solids":[],"padding":"` + strings.Repeat("x", 33<<10) + `"}`,
		"unknown member":    `{"solids":[],"bogus":1}`,
		"empty palette":     `{"palette":[],"solids":[]}`,
		"repeated colour":   `{"palette":[[1,2,3],[1,2,3]],"solids":[{"op":"fill","shape":"box","center":[0,0,0],"size":[2,2,2],"paint":1}]}`,
		"bad op":            strings.Replace(testCompactVoxels, `"op":"cut"`, `"op":"melt"`, 1),
		"short colour":      strings.Replace(testCompactVoxels, `[200,40,30]`, `[200,40]`, 1),
		"oversized native":  "```yaml\n" + strings.Repeat("# padding\n", 4000) + testVoxelBlock + "```",
	} {
		if _, _, err := readGenericVoxelDesign(reply); err == nil {
			t.Errorf("%s: a decoder accepted it", name)
		}
	}
	if got := trimmedVoxelReply(strings.Repeat("é", 9000)); len(got) > 8192 || !strings.HasPrefix(got, "é") {
		t.Errorf("a long reply was trimmed to %d bytes", len(got))
	}
}

// TestVoxelStairsRouteAddsItsHintAndJudgesTreadProfiles
//
//	tests: wantsVoxelStairs, voxelStairsHint, validateVoxelStairs, monotoneVoxelTreads
//	behaviour: a staircase request gets the stairs hint, and only rising profiles of three levels pass
//	added: 2026-12-11
//	anti-test of: TestVoxelStairsRequestScopeKeepsGeneralSculptures
func TestVoxelStairsRouteAddsItsHintAndJudgesTreadProfiles(t *testing.T) {
	// A broken implementation that never selects the stairs route
	// passes the scope test, which keeps sculptures out, and fails here.
	if !wantsVoxelStairs("make a voxel staircase") || voxelStairsHint("make a voxel staircase") == "" || voxelStairsHint("a voxel rock") != "" {
		t.Error("the stairs route was not selected by a staircase request alone")
	}
	for _, profile := range [][]int{{0, 1, 2, 3, 0}, {3, 2, 1}} {
		if !monotoneVoxelTreads(profile) {
			t.Errorf("%v was not a staircase", profile)
		}
	}
	for _, profile := range [][]int{{1, 2, 1}, {2, 2, 2}, {1, 2}, {0, 0}, {1, 3, 2, 4}} {
		if monotoneVoxelTreads(profile) {
			t.Errorf("%v was taken as a staircase", profile)
		}
	}
	if err := validateVoxelStairs("a voxel rock", vox.Model{}); err != nil {
		t.Errorf("a rock was judged as stairs: %v", err)
	}
}

// TestVoxelTreadsRefuseOversizedPlans
//
//	tests: readVoxelTreads
//	behaviour: a plan over 4096 bytes is refused before it is read
//	added: 2026-12-11
func TestVoxelTreadsRefuseOversizedPlans(t *testing.T) {
	if _, _, err := readVoxelTreads(strings.Repeat(" ", 5000)); err == nil {
		t.Fatal("an oversized treads plan was read")
	}
}

// TestVoxelTreadsReadAFencedPlan
//
//	tests: readVoxelTreads
//	behaviour: a plan inside a code fence is read like a bare one
//	added: 2026-12-11
//	anti-test of: TestVoxelTreadsRefuseOversizedPlans
func TestVoxelTreadsReadAFencedPlan(t *testing.T) {
	// A broken implementation that refuses every plan passes the
	// positive test and fails here.
	plan := "```json\n" + `{"width":5,"run":"east","treads":[[3,2,242,50,31],[4,4,236,178,39],[3,6,25,65,199]]}` + "\n```"
	if _, file, err := readVoxelTreads(plan); err != nil || len(file.Models) != 1 {
		t.Fatalf("a fenced plan was refused: %v", err)
	}
}

// TestTurbineChoiceRefusesWhatIsNotOneJSONObject
//
//	tests: readTurbineChoice
//	behaviour: a reply that is not one JSON object with the four fields is refused
//	added: 2026-12-11
//	anti-test of: TestOriginalTurbineKeepsTheArtistsStageCountAndFinish
func TestTurbineChoiceRefusesWhatIsNotOneJSONObject(t *testing.T) {
	// A broken implementation that accepts any reply passes the stage
	// and finish test, whose reply is sound, and fails here.
	for _, reply := range []string{"not json", `{"rotor_blades":[11],"extra":1}`} {
		if _, _, err := readTurbineChoice(reply, "design a new turbine"); err == nil {
			t.Errorf("%q was accepted", reply)
		}
	}
}

// TestLocalWorldDraftRefusesIncompleteOrInconsistentDrafts
//
//	tests: compileWorldDraft, localWorldDraft.sceneEnvelope, rashSession.draftWorld
//	behaviour: a missing name, a camera on its own eye, a unit clash, a bad film and a model error refuse
//	added: 2026-12-11
//	anti-test of: TestLocalWorldDraftKeepsNativeSceneAndFilmOverrides
func TestLocalWorldDraftRefusesIncompleteOrInconsistentDrafts(t *testing.T) {
	// A broken implementation that wraps any draft passes the overrides
	// test, whose draft is sound, and fails here.
	base := `{"name":"study","unit":1,"eye":[1,-6,2],"aim":[0,0,0],"wide":40,"exposure":1,"set":{"things":{}},"world":{},"scene_fields":{"film":{"width":300}},"cannot_express":[]}`
	for name, draft := range map[string]string{
		"no name":      strings.Replace(base, `"name":"study"`, `"name":""`, 1),
		"own eye":      strings.Replace(base, `"aim":[0,0,0]`, `"aim":[1,-6,2]`, 1),
		"unit clash":   strings.Replace(base, `"world":{}`, `"world":{"unit":2}`, 1),
		"film shape":   strings.Replace(base, `{"film":{"width":300}}`, `{"film":3}`, 1),
		"not json":     "not json",
		"extra member": strings.Replace(base, `"unit":1,`, `"unit":1,"bogus":2,`, 1),
	} {
		if _, err := compileWorldDraft(draft); err == nil {
			t.Errorf("%s: a draft was wrapped", name)
		}
	}
	chat, model, _, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), "a study").Return("", errors.New("down"))
	if _, _, err := chat.draftWorld(t.Context(), request{words: "a study"}, ""); err == nil {
		t.Error("a model error was ignored")
	}
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), "a draft").Return("not json", nil)
	if _, _, err := chat.draftWorld(t.Context(), request{words: "a draft"}, ""); err == nil {
		t.Error("a reply that is not a draft was used")
	}
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), "a good draft").Return(base, nil)
	if text, _, err := chat.draftWorld(t.Context(), request{words: "a good draft"}, ""); err != nil || !strings.Contains(text, "study") {
		t.Errorf("a sound draft was refused: %q, %v", text, err)
	}
	if text, err := compileWorldDraft(strings.Replace(base, `{"film":{"width":300}}`, `{"light":"none"}`, 1)); err != nil || !strings.Contains(text, `"light":"none"`) {
		t.Errorf("a native scene field was lost: %q, %v", text, err)
	}
}

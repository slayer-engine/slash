package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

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
		{"show the voxel gearbox exploded", "", ""},
		{"What's in this scene?", "", ""},
		{"Add two balls", "", ""},
	} {
		t.Run(trial.line, func(t *testing.T) {
			got := readGadgetWords(trial.line)
			if got.action != trial.action || got.target != trial.target {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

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

func TestNativeGadgetCannotChangeAnotherPlacementThroughASharedRecipe(t *testing.T) {
	original, err := filepath.Abs(planetaryFixture)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(filepath.Dir(original), "../../../../manufactory/manufacture/propulsion/libraries/planetary-stage-study.yaml")
	data = []byte(strings.ReplaceAll(string(data), "../../manufactory/manufacture/propulsion/libraries/planetary-stage-study.yaml", library))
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

func TestNativeGadgetPlacementReplyExpiresOnAnotherCommand(t *testing.T) {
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

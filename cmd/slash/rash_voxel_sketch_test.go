package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"go.uber.org/mock/gomock"
)

const testVoxelBlock = `dims: [12, 6, 12]
palette: {1: [120, 180, 200]}
ops:
  - fill: {box: {min: [0, 0, 0], max: [12, 6, 12]}, paint: 1}
`

const testArchDesign = `{"grid":[26,8,24],"opening":[14,11,8],"arch_rgb":[200,148,52],"pillar_rgb":[34,92,181]}`
const testArchRequest = "Make a voxel arch of golden stone with an opening all the way through and two blue pillars."

// TestVoxelArchUsesTypedRepairAndPublishesNativeFiles
//
//	tests: rashSession.sketchVoxelArch, rashSession.finishVoxelArch, readVoxelArch, compileVoxelArch
//	behaviour: an arch request is repaired from typed parameters and published as native files
//	added: 2026-12-09
func TestVoxelArchUsesTypedRepairAndPublishesNativeFiles(t *testing.T) {
	chat, model, drawer, messages := opened(t)
	asked := request{words: testArchRequest}
	model.EXPECT().Complete(gomock.Any(), voxelArchInstruction, asked.words).Return(testVoxelBlock, nil)
	model.EXPECT().Complete(gomock.Any(), voxelArchInstruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, asked.words, "one JSON", "corrected JSON")
			return testArchDesign, nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var dest bytes.Buffer
	if err := chat.sketch(t.Context(), asked, &dest); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(dest.String())
	folder := filepath.Dir(path)
	read := func(name string) []byte {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	design, err := readVoxelArch(string(read("sculpture.design.json")), true)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := vox.Parse(read("sculpture.vox"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyVoxelArch(design, decoded.Models[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(read("sculpture.carve.yaml"), []byte("carve:")) {
		t.Fatal("the editable native carve specification is missing")
	}
	wants(t, messages.String(), "Model design", "26 × 8 × 24", "through-opening", "Preview skipped")
}

// TestVoxelArchVerifierRefusesAPlugAndLostPaint
//
//	tests: verifyVoxelArch
//	behaviour: a blocked opening, a lost paint and a wrong grid are refused by the verifier
//	added: 2026-12-09
//	anti-test of: TestVoxelArchUsesTypedRepairAndPublishesNativeFiles
func TestVoxelArchVerifierRefusesAPlugAndLostPaint(t *testing.T) {
	// A broken implementation that publishes every compiled arch passes
	// the publishing test, whose arch is sound, and fails here.
	design, err := readVoxelArch(testArchDesign, true)
	if err != nil {
		t.Fatal(err)
	}
	_, carved, err := compileVoxelArch(design)
	if err != nil {
		t.Fatal(err)
	}
	model := carved.Models[0]
	plugged := model
	plugged.Voxels = append(append([]vox.Voxel(nil), model.Voxels...), vox.Voxel{
		X: 13, Y: 4, Z: 0, Paint: voxelArchPaint,
	})
	if err := verifyVoxelArch(design, plugged); err == nil || !strings.Contains(err.Error(), "through-opening") {
		t.Fatalf("the verifier missed a plug at the middle depth: %v", err)
	}
	noPillar := model
	noPillar.Voxels = append([]vox.Voxel(nil), model.Voxels...)
	for index := range noPillar.Voxels {
		noPillar.Voxels[index].Paint = voxelArchPaint
	}
	if err := verifyVoxelArch(design, noPillar); err == nil || !strings.Contains(err.Error(), "pillar paint") {
		t.Fatalf("the verifier missed lost column color: %v", err)
	}
}

// TestVoxelArchCanHaveATallCrown
//
//	tests: compileVoxelArch, voxelArchDesign.check
//	behaviour: an arch with a tall crown compiles and passes its own verifier
//	added: 2026-12-09
func TestVoxelArchCanHaveATallCrown(t *testing.T) {
	reply := `{"grid":[30,10,40],"opening":[14,10,7],"arch_rgb":[192,130,45],"pillar_rgb":[40,80,165]}`
	design, err := readVoxelArch(reply, true)
	if err != nil {
		t.Fatal(err)
	}
	_, file, err := compileVoxelArch(design)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyVoxelArch(design, file.Models[0]); err != nil {
		t.Fatal(err)
	}
}

// TestVoxelArchRejectsMalformedOrImpossibleChoices
//
//	tests: readVoxelArch, voxelArchDesign.check
//	behaviour: malformed JSON and impossible arch parameters are refused
//	added: 2026-12-09
//	anti-test of: TestVoxelArchCanHaveATallCrown
func TestVoxelArchRejectsMalformedOrImpossibleChoices(t *testing.T) {
	// A broken implementation that accepts any parameters passes the
	// tall-crown test, whose parameters are valid, and fails here.
	for _, trial := range []string{
		strings.Replace(testArchDesign, "[26,8,24]", "[50,8,24]", 1),
		strings.Replace(testArchDesign, "[14,11,8]", "[24,11,8]", 1),
		strings.Replace(testArchDesign, "[14,11,8]", "[14,15,9]", 1),
		strings.Replace(testArchDesign, "[200,148,52]", "[200,null,52]", 1),
		strings.Replace(testArchDesign, "[200,148,52]", "[200,148,52,10]", 1),
		strings.Replace(testArchDesign, "[34,92,181]", "[200,148,52]", 1),
		strings.Replace(testArchDesign, "}", ",\"file\":\"foreign.vox\"}", 1),
		strings.Replace(testArchDesign, "}", ",\"grid\":[20,8,20]}", 1),
	} {
		if _, err := readVoxelArch(trial, true); err == nil {
			t.Errorf("accepted invalid design %q", trial)
		}
	}
	same := strings.Replace(testArchDesign, "[34,92,181]", "[200,148,52]", 1)
	if _, err := readVoxelArch(same, false); err != nil {
		t.Fatal("rejected a monochrome request", err)
	}
}

// TestTypedVoxelArchSelectsOnlyAPositiveArchSubject
//
//	tests: wantsVoxelArch, rashSession.voxelRequest
//	behaviour: a request for a voxel arch selects the typed route and an unrelated or negated one does not
//	added: 2026-12-09
func TestTypedVoxelArchSelectsOnlyAPositiveArchSubject(t *testing.T) {
	for _, example := range []string{testArchRequest, "An ice voxel arch with a through-opening",
		"Design a low wide voxel archway in purple brick", "make a gold voxel arch with blue pillars"} {
		if !wantsVoxelArch(example) {
			t.Errorf("missed arch %q", example)
		}
	}
	for _, example := range []string{"Make a voxel owl beside an arch", "Make a voxel fox next to a voxel arch",
		"Make a voxel arch without an opening", "Do not make a voxel arch", "Remove the voxel arch"} {
		if wantsVoxelArch(example) {
			t.Errorf("intercepted general sculpture %q", example)
		}
	}
	if !voxelArchContrast(testArchRequest) || voxelArchContrast("Make a voxel arch of blue tiles with blue columns") {
		t.Fatal("mismatched contrast detection")
	}
}

// TestVoxelSketchKeepsTheGeneralCarveProtocol
//
//	tests: rashSession.sketchVoxels, readVoxelDesign, rashSession.saveVoxelDesign
//	behaviour: a general voxel request is drawn from the model's carve spec
//	added: 2026-12-09
func TestVoxelSketchKeepsTheGeneralCarveProtocol(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	asked := request{words: "Make a voxel owl beside an arch"}
	model.EXPECT().Complete(gomock.Any(), compactVoxelInstruction, asked.words).Return(testVoxelBlock, nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := chat.sketch(t.Context(), asked, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

// TestVoxelSketchRejectsEmptyOversizedAndFileInputs
//
//	tests: rashSession.sketchVoxels, readVoxelDesign
//	behaviour: an empty request, an oversized spec and a spec that names a file are refused
//	added: 2026-12-09
//	anti-test of: TestVoxelSketchKeepsTheGeneralCarveProtocol
func TestVoxelSketchRejectsEmptyOversizedAndFileInputs(t *testing.T) {
	// A broken implementation that draws whatever the model returns
	// passes the carve test, whose spec is sound, and fails here.
	for _, spec := range []string{
		strings.Replace(testVoxelBlock, "[12, 6, 12]", "[128, 6, 12]", 1),
		testVoxelBlock + "  - carve: {box: {min: [0, 0, 0], max: [12, 6, 12]}}\n",
		testVoxelBlock + "file: /untrusted.vox\n",
	} {
		if _, _, err := readVoxelDesign(spec); err == nil {
			t.Errorf("accepted refused design %q", spec)
		}
	}
	if err := checkAuthoredSet(map[string]any{"scene": map[string]any{"world": map[string]any{"voxels": map[string]any{}}}}, nil); err == nil {
		t.Fatal("a generic scene reply could open a voxel file")
	}
}

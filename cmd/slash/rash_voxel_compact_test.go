package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"go.uber.org/mock/gomock"
)

const testCompactVoxels = `{"palette":[[200,40,30],[28,80,220]],"solids":[
  {"op":"fill","shape":"box","center":[-1,-2,1],"size":[6,6,2],"paint":1},
  {"op":"fill","shape":"ellipsoid","center":[0,-2,2.5],"size":[3,3,3],"paint":2},
  {"op":"cut","shape":"box","center":[-3,-2,1],"size":[2,2,2]}
]}`

// TestCompactVoxelSolidsCompileToNativeCarve
//
//	tests: readGenericVoxelDesign, compactVoxelPlan.native, compactVoxelPlan.canvas, compactSolid.native
//	behaviour: compact solids compile to a native carve spec and a palette grid with the cut removed
//	added: 2026-12-09
func TestCompactVoxelSolidsCompileToNativeCarve(t *testing.T) {
	raw, file, err := readGenericVoxelDesign("```json\n" + testCompactVoxels + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := carve.Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	if b := spec.Ops[0].Fill.Box; b.Min[0] != 0 || b.Max[0] != 6 {
		t.Fatalf("incorrect box extent: %+v", b)
	}
	if e := spec.Ops[1].Fill.Ellipsoid; e.Centre[2] != 2.5 || e.Radii[0] != 1.5 {
		t.Fatalf("incorrect ellipsoid radii: %+v", e)
	}
	encoded, err := file.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := vox.Parse(encoded)
	if err != nil || decoded.Models[0].Size != [3]int{6, 6, 4} {
		t.Fatalf("invalid native voxel bytes: %+v %v", decoded, err)
	}
	if len(decoded.Models[0].Voxels) == 0 || decoded.Palette[2] != [4]uint8{28, 80, 220, 255} {
		t.Fatalf("missing grid content or RGB palette: %d", len(decoded.Models[0].Voxels))
	}
	for _, cell := range decoded.Models[0].Voxels {
		if cell.X < 2 && cell.Y >= 2 && cell.Y < 4 && cell.Z < 2 {
			t.Fatal("a cell in the cut survived")
		}
	}
}

// TestCompactVoxelSolidsRefuseInvalidOrInvisiblePaint
//
//	tests: readGenericVoxelDesign, compactVoxelPlan.native, compactSolid.native
//	behaviour: bad sizes, shapes, colours, paints and unknown members each refuse with their reason
//	added: 2026-12-09
//	anti-test of: TestCompactVoxelSolidsCompileToNativeCarve
func TestCompactVoxelSolidsRefuseInvalidOrInvisiblePaint(t *testing.T) {
	// A broken implementation that compiles whatever solids it is given
	// passes the compile test, whose solids are valid, and fails here.
	cases := []struct{ was, now, want string }{
		{`[6,6,2]`, `[65,6,2]`, `at most 64`},
		{`[6,6,2]`, `[0,6,2]`, `strictly positive`},
		{`[6,6,2]`, `[6,6]`, `three`},
		{`[-1,-2,1]`, `[null,-2,1]`, `three numbers`},
		{`[0,-2,2.5]`, `[63,-2,2.5]`, `within 64 cells per axis`},
		{`"shape":"box"`, `"shape":"tube"`, `box or ellipsoid`},
		{`[28,80,220]`, `[28,80,256]`, `sRGB bytes`},
		{`[28,80,220]`, `[null,80,220]`, `sRGB bytes`},
		{`"paint":2`, `"paint":3`, `palette entry`},
		{`"paint":2`, `"paint":1`, `paint 2 is absent`},
		{`"size":[2,2,2]`, `"size":[2,2,2],"paint":1`, `cut omits paint`},
		{`"shape":"box"`, `"shape":"box","path":"/tmp/test"`, `unknown`},
	}
	for _, each := range cases {
		_, _, err := readGenericVoxelDesign(strings.Replace(testCompactVoxels, each.was, each.now, 1))
		if err == nil || !strings.Contains(err.Error(), each.want) {
			t.Errorf("after replacing %s with %s, got %v, want %q", each.was, each.now, err, each.want)
		}
	}
}

// TestGenericVoxelSketchUsesTheCompactPromptAndRetainsNativeYAML
//
//	tests: rashSession.sketchVoxels, readGenericVoxelDesign, rashSession.saveVoxelFiles
//	behaviour: a general voxel request is sent the compact prompt and saved as native carve YAML
//	added: 2026-12-09
func TestGenericVoxelSketchUsesTheCompactPromptAndRetainsNativeYAML(t *testing.T) {
	chat, model, drawer, messages := opened(t)
	asked := request{words: "A small colorful voxel sculpture"}
	model.EXPECT().Complete(gomock.Any(), compactVoxelInstruction, asked.words).Return(testCompactVoxels, nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var dest bytes.Buffer
	if err := chat.sketch(t.Context(), asked, &dest); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(dest.String())
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "sculpture.carve.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := carve.Read(raw); err != nil {
		t.Fatal(err)
	}
	asset, err := os.ReadFile(filepath.Join(filepath.Dir(path), "sculpture.vox"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vox.Parse(asset); err != nil {
		t.Fatal(err)
	}
	wants(t, messages.String(), "Carved 6 × 6 × 4")
}

// TestGenericVoxelSketchKeepsNativeCarveAndRepairProtocol
//
//	tests: rashSession.sketchVoxels, readGenericVoxelDesign
//	behaviour: a request that asks for native carve YAML keeps that prompt and is repaired once
//	added: 2026-12-09
//	anti-test of: TestGenericVoxelSketchUsesTheCompactPromptAndRetainsNativeYAML
func TestGenericVoxelSketchKeepsNativeCarveAndRepairProtocol(t *testing.T) {
	// A broken implementation that always sends the compact prompt
	// passes the compact test and sends the wrong instruction here.
	chat, model, drawer, _ := opened(t)
	asked := request{words: "A voxel boulder using native carve YAML"}
	model.EXPECT().Complete(gomock.Any(), carveInstruction, asked.words).Return("invalid", nil)
	model.EXPECT().Complete(gomock.Any(), carveInstruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, "corrected complete YAML spec")
			return testVoxelBlock, nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var dest bytes.Buffer
	if err := chat.sketch(t.Context(), asked, &dest); err != nil {
		t.Fatal(err)
	}
}

// TestGenericVoxelDecoderStillAcceptsNativeYAML
//
//	tests: readGenericVoxelDesign
//	behaviour: native carve YAML passes through the generic decoder with its text unchanged
//	added: 2026-12-09
func TestGenericVoxelDecoderStillAcceptsNativeYAML(t *testing.T) {
	text, file, err := readGenericVoxelDesign(testVoxelBlock)
	if err != nil || string(text) != testVoxelBlock || len(file.Models) != 1 {
		t.Fatalf("native carriage changed: %s, %v", text, err)
	}
}

// TestVoxelStaircaseRequestsRepairBeforeADraftIsDrawn
//
//	tests: validateVoxelStairs, voxelStairsHint, rashSession.sketchVoxels
//	behaviour: a draft that is not a continuous staircase is sent back once before anything is drawn
//	added: 2026-12-09
func TestVoxelStaircaseRequestsRepairBeforeADraftIsDrawn(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	asked := request{words: "Make a voxel staircase using native carve YAML"}
	instruction := carveInstruction + voxelStairsHint(asked.words)
	model.EXPECT().Complete(gomock.Any(), instruction, asked.words).Return(testVoxelBlock, nil)
	model.EXPECT().Complete(gomock.Any(), instruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, "continuous staircase", "corrected complete YAML spec")
			return `dims: [6, 4, 6]
palette: {1: [220,80,35]}
ops:
  - fill: {box: {min: [0,0,0], max: [2,4,2]}, paint: 1}
  - fill: {box: {min: [2,0,0], max: [4,4,4]}, paint: 1}
  - fill: {box: {min: [4,0,0], max: [6,4,6]}, paint: 1}
`, nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := chat.sketch(t.Context(), asked, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

// TestVoxelStaircaseBuildsTheLocalModelsTreads
//
//	tests: readVoxelTreads, carveVoxelTreads, rashSession.sketchVoxels
//	behaviour: a staircase request with colored steps is built from the model's treads in one call
//	added: 2026-12-09
//	anti-test of: TestVoxelStaircaseRequestsRepairBeforeADraftIsDrawn
func TestVoxelStaircaseBuildsTheLocalModelsTreads(t *testing.T) {
	// A broken implementation that always asks for a repair passes the
	// repair test and calls the model twice here.
	chat, model, drawer, _ := opened(t)
	asked := request{words: "Make a voxel staircase with three colored steps"}
	model.EXPECT().Complete(gomock.Any(), voxelTreadsInstruction, asked.words).Return(
		`{"width":5,"run":"east","treads":[[3,2,242,50,31],[4,4,236,178,39],[3,6,25,65,199]]}`, nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := chat.sketch(t.Context(), asked, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

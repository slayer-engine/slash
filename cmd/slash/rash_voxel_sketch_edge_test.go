package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"go.uber.org/mock/gomock"
)

// voxelWords is a request for a block in the native carve language.
const voxelWords = "Make a voxel block as native carve yaml"

// tubeSpec is a carve source with one tube through the given number of
// points in a grid of the given size.
func tubeSpec(dims string, points int) string {
	var rows []string
	for index := range points {
		rows = append(rows, fmt.Sprintf("[%d, 5, 5]", index%60))
	}
	return fmt.Sprintf("dims: %s\npalette: {1: [10, 20, 30]}\nops:\n  - fill: {tube: {points: [%s], radius: 2}, paint: 1}\n",
		dims, strings.Join(rows, ", "))
}

// passWrites is a mock writer that expects that many writes and does each
// one on the disk.
func passWrites(t *testing.T, writes int) *MocksketchFileWriter {
	t.Helper()
	writer := NewMocksketchFileWriter(gomock.NewController(t))
	writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(os.WriteFile).Times(writes)
	return writer
}

// TestVoxelSaveRefusesWhatCannotBeEncodedOrWritten
//
//	tests: rashSession.saveVoxelFiles
//	behaviour: an empty grid, a lost folder, a failed write and a refused set each end in an error
//	added: 2026-12-11
func TestVoxelSaveRefusesWhatCannotBeEncodedOrWritten(t *testing.T) {
	spec, file, err := readVoxelDesign(testVoxelBlock)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, _, _ := opened(t)
	if _, err := chat.saveVoxelFiles(spec, vox.File{Models: []vox.Model{{}}}, nil); err == nil {
		t.Error("a grid with no cells was saved")
	}
	plain := t.TempDir()
	put(t, plain, "file", "a file, not a folder")
	chat.renders = filepath.Join(plain, "file")
	if _, err := chat.saveVoxelFiles(spec, file, nil); err == nil {
		t.Error("a sketch was saved below a file")
	}
	for name, write := range map[string]func(string, []byte, os.FileMode) error{
		"disk full": func(string, []byte, os.FileMode) error { return errors.New("disk full") },
		"set refused": func(path string, data []byte, mode os.FileMode) error {
			if filepath.Base(path) == setFileName {
				data = []byte("scene: [")
			}
			return os.WriteFile(path, data, mode)
		},
	} {
		chat, _, _, _ := opened(t)
		writer := NewMocksketchFileWriter(gomock.NewController(t))
		writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(write).MinTimes(1)
		writer.EXPECT().RemoveAll(gomock.Any()).DoAndReturn(os.RemoveAll)
		useSketchFiles(t, writer)
		if _, err := chat.saveVoxelFiles(spec, file, nil); err == nil {
			t.Errorf("%s: the sketch was saved", name)
		}
		if left, _ := filepath.Glob(filepath.Join(chat.renders, stillsName, "*")); len(left) != 0 {
			t.Errorf("%s: left %v behind", name, left)
		}
	}
}

// TestVoxelSaveWritesEveryFileThroughTheWriter
//
//	tests: rashSession.saveVoxelFiles
//	behaviour: the carve source, the cubes, the set and the design are all written and none is removed
//	added: 2026-12-11
//	anti-test of: TestVoxelSaveRefusesWhatCannotBeEncodedOrWritten
func TestVoxelSaveWritesEveryFileThroughTheWriter(t *testing.T) {
	// A broken implementation that refuses every save passes the
	// positive test and fails here.
	spec, file, err := readVoxelDesign(testVoxelBlock)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, _, _ := opened(t)
	useSketchFiles(t, passWrites(t, 4))
	path, err := chat.saveVoxelFiles(spec, file, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sculpture.carve.yaml", "sculpture.vox", setFileName, "sculpture.design.json"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
}

// TestVoxelSketchStopsWhereTheServerOrTheFolderFails
//
//	tests: rashSession.sketchVoxels
//	behaviour: a model server that does not answer and a folder that cannot be made each end the sketch
//	added: 2026-12-11
func TestVoxelSketchStopsWhereTheServerOrTheFolderFails(t *testing.T) {
	down, ready, _, _, _ := readied(t, rashTarget{standalone: true, endpoint: "http://localhost:1"})
	ready.EXPECT().Answers(gomock.Any(), "http://localhost:1").Return(false)
	if err := down.sketchVoxels(t.Context(), request{words: "a voxel owl"}, io.Discard); err == nil {
		t.Error("a server that does not answer was drawn from")
	}
	chat, model, _, _ := opened(t)
	plain := t.TempDir()
	put(t, plain, "file", "a file, not a folder")
	chat.renders = filepath.Join(plain, "file")
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(testVoxelBlock, nil)
	if err := chat.sketchVoxels(t.Context(), request{words: voxelWords}, io.Discard); err == nil {
		t.Error("a sketch was saved below a file")
	}
}

// TestVoxelSketchPrintsTheSetItSaved
//
//	tests: rashSession.sketchVoxels
//	behaviour: a server that answers and a folder that takes the files give a printed set and a preview
//	added: 2026-12-11
//	anti-test of: TestVoxelSketchStopsWhereTheServerOrTheFolderFails
func TestVoxelSketchPrintsTheSetItSaved(t *testing.T) {
	// A broken implementation that fails every sketch passes the
	// positive test and fails here.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(testVoxelBlock, nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var dest bytes.Buffer
	if err := chat.sketchVoxels(t.Context(), request{words: voxelWords}, &dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(strings.TrimSpace(dest.String())); err != nil || !strings.Contains(out.String(), "Carved") {
		t.Fatalf("no saved set: %v, %q", err, out.String())
	}
}

// TestVoxelSketchRefusesATubeTooCostlyToWalk
//
//	tests: readVoxelDesign
//	behaviour: a tube through many points in a large grid is refused for the cost of walking it
//	added: 2026-12-11
func TestVoxelSketchRefusesATubeTooCostlyToWalk(t *testing.T) {
	_, _, err := readVoxelDesign(tubeSpec("[64, 64, 64]", 70))
	if err == nil || !strings.Contains(err.Error(), "tube") {
		t.Fatalf("a costly tube was accepted: %v", err)
	}
}

// TestVoxelSketchAcceptsAShortTube
//
//	tests: readVoxelDesign
//	behaviour: a tube through two points in a small grid is carved into cubes
//	added: 2026-12-11
//	anti-test of: TestVoxelSketchRefusesATubeTooCostlyToWalk
func TestVoxelSketchAcceptsAShortTube(t *testing.T) {
	// A broken implementation that refuses every tube passes the
	// positive test and fails here.
	_, file, err := readVoxelDesign(tubeSpec("[12, 6, 12]", 2))
	if err != nil || len(file.Models[0].Voxels) == 0 {
		t.Fatalf("a short tube was refused: %v", err)
	}
}

// TestCompactVoxelsRefuseACutThatEmptiesTheGrid
//
//	tests: readGenericVoxelDesign
//	behaviour: a fill that a later cut removes whole is refused as an empty carve
//	added: 2026-12-11
func TestCompactVoxelsRefuseACutThatEmptiesTheGrid(t *testing.T) {
	const plan = `{"palette":[[200,80,40]],"solids":[` +
		`{"op":"fill","shape":"box","center":[0,0,0],"size":[2,2,2],"paint":1},` +
		`{"op":"cut","shape":"box","center":[0,0,0],"size":[2,2,2]}]}`
	if _, _, err := readGenericVoxelDesign(plan); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an emptied grid was accepted: %v", err)
	}
}

// TestCompactVoxelsKeepWhatTheCutLeaves
//
//	tests: readGenericVoxelDesign
//	behaviour: a cut of one cell from a filled slab leaves the other cells
//	added: 2026-12-11
//	anti-test of: TestCompactVoxelsRefuseACutThatEmptiesTheGrid
func TestCompactVoxelsKeepWhatTheCutLeaves(t *testing.T) {
	// A broken implementation that refuses every plan with a cut passes
	// the positive test and fails here.
	const plan = `{"palette":[[200,80,40]],"solids":[` +
		`{"op":"fill","shape":"box","center":[0,0,1],"size":[4,4,2],"paint":1},` +
		`{"op":"cut","shape":"box","center":[-1.5,-1.5,0.5],"size":[1,1,1]}]}`
	_, file, err := readGenericVoxelDesign(plan)
	if err != nil || len(file.Models[0].Voxels) == 0 || len(file.Models[0].Voxels) >= 32 {
		t.Fatalf("the slab did not keep its other cells: %v", err)
	}
}

// TestVoxelArchRefusesWhatTheSpecReaderOrTheVerifierRefuses
//
//	tests: compileVoxelArch
//	behaviour: a carve source the reader refuses and a carved grid that is not the arch's both end the compile
//	added: 2026-12-11
func TestVoxelArchRefusesWhatTheSpecReaderOrTheVerifierRefuses(t *testing.T) {
	design, err := readVoxelArch(testArchDesign, true)
	if err != nil {
		t.Fatal(err)
	}
	reader := NewMockvoxelSpecReader(gomock.NewController(t))
	useVoxelSpecs(t, reader)
	reader.EXPECT().Read(gomock.Any()).Return(carve.Spec{}, errors.New("carve refused"))
	if _, _, err := compileVoxelArch(design); err == nil || !strings.Contains(err.Error(), "carve refused") {
		t.Fatalf("a refused source was compiled: %v", err)
	}
	block, err := carve.Read([]byte(testVoxelBlock))
	if err != nil {
		t.Fatal(err)
	}
	reader.EXPECT().Read(gomock.Any()).Return(block, nil)
	if _, _, err := compileVoxelArch(design); err == nil || !strings.Contains(err.Error(), "dimensions") {
		t.Fatalf("a block was taken for an arch: %v", err)
	}
}

// TestVoxelArchCompilesFromTheSpecTheReaderGives
//
//	tests: compileVoxelArch
//	behaviour: the source the compiler wrote, read by Slayer, carves a grid the verifier accepts
//	added: 2026-12-11
//	anti-test of: TestVoxelArchRefusesWhatTheSpecReaderOrTheVerifierRefuses
func TestVoxelArchCompilesFromTheSpecTheReaderGives(t *testing.T) {
	// A broken implementation that refuses every compile passes the
	// positive test and fails here.
	design, err := readVoxelArch(testArchDesign, true)
	if err != nil {
		t.Fatal(err)
	}
	reader := NewMockvoxelSpecReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any()).DoAndReturn(carve.Read)
	useVoxelSpecs(t, reader)
	data, file, err := compileVoxelArch(design)
	if err != nil || len(data) == 0 || file.Models[0].Size != design.Grid {
		t.Fatalf("the arch was not compiled: %v", err)
	}
}

// TestRashVoxelRefusesANumberItCannotPlaceOrABenchThatRefuses
//
//	tests: rashLoop.changeVoxel
//	behaviour: a heading that is not a number and a scene the bench refuses each end without a turn
//	added: 2026-12-11
func TestRashVoxelRefusesANumberItCannotPlaceOrABenchThatRefuses(t *testing.T) {
	rig := voxelRig(t, voxelSceneTest)
	before := rig.loop.contract
	if err := rig.loop.changeVoxel(t.Context(), "Rock", "turn", math.NaN(), "x"); err == nil {
		t.Error("a heading that is not a number was placed")
	}
	rig.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(errors.New("slayer refused"))
	if err := rig.loop.changeVoxel(t.Context(), "Rock", "turn", 45, "x"); err == nil {
		t.Error("a scene the bench refused was applied")
	}
	if len(rig.loop.session.Turns()) != 0 || rig.loop.contract != before {
		t.Fatal("a refused change took a turn")
	}
}

// TestRashVoxelAppliesAFiniteTurnTheBenchAccepts
//
//	tests: rashLoop.changeVoxel
//	behaviour: a finite heading the bench accepts takes one turn and names the voxel contract
//	added: 2026-12-11
//	anti-test of: TestRashVoxelRefusesANumberItCannotPlaceOrABenchThatRefuses
func TestRashVoxelAppliesAFiniteTurnTheBenchAccepts(t *testing.T) {
	// A broken implementation that refuses every change passes the
	// positive test and fails here.
	rig := voxelRig(t, voxelSceneTest)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := rig.loop.changeVoxel(t.Context(), "Rock", "turn", 45, "turn it"); err != nil {
		t.Fatal(err)
	}
	if len(rig.loop.session.Turns()) != 1 || rig.loop.contract != "voxel-turn" {
		t.Fatalf("turns %d, contract %q", len(rig.loop.session.Turns()), rig.loop.contract)
	}
}

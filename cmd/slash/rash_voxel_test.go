package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/job"
	"go.uber.org/mock/gomock"
)

const voxelSceneTest = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: vox study
  setting: space
  light: none
  renderer: cpu
  film: {width: 160, height: 120, rays: 2, wide: 44, exposure: 1}
  cameras:
    front:
      location: {at: [4, -6, 3]}
      orientation: {look_at: [0, 0, 0]}
  world:
    unit: 1
    materials:
      clay: {colour: {srgb_linear: [0.6, 0.3, 0.1]}, source: eye}
    voxels:
      Rock:
        file: assets/rock.vox
        at: [0, 0, 0]
        size: {value: 0.5, unit: m}
        turn: {value: 0, unit: deg} # keep this
        material: clay
        source: eye
`

func voxelTestSource(t *testing.T) (string, string, []byte) {
	t.Helper()
	dir := t.TempDir()
	full := filepath.Join(dir, "rock.yaml")
	asset := filepath.Join(dir, "assets", "rock.vox")
	file := vox.File{Painted: true, Models: []vox.Model{{Size: [3]int{3, 2, 1},
		Voxels: []vox.Voxel{{X: 0, Y: 0, Z: 0, Paint: 1}, {X: 2, Y: 1, Z: 0, Paint: 2}}}}}
	file.Palette[1] = [4]uint8{200, 80, 40, 255}
	file.Palette[2] = [4]uint8{40, 160, 60, 255}
	raw, err := file.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(asset), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(asset, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(voxelSceneTest), 0o600); err != nil {
		t.Fatal(err)
	}
	return full, asset, raw
}

// TestRashVoxelReadoutUsesRealGridAndMapAxes
//
//	tests: rashLoop.voxelCommand, rashLoop.describeVoxels, voxelWorld
//	behaviour: the voxel readout names the real grid with its dimensions on the map axes
//	added: 2026-12-09
func TestRashVoxelReadoutUsesRealGridAndMapAxes(t *testing.T) {
	full, _, _ := voxelTestSource(t)
	doc, err := setdoc.NewDocument(full, []byte(voxelSceneTest))
	if err != nil {
		t.Fatal(err)
	}
	rig := newRig(t)
	rig.loop.describeVoxels(doc)
	wants(t, rig.out.String(), "Rock", "3 east × 2 north × 1 up", "0.5 m per cube", "clay", "assets/rock.vox", "0° clockwise")
}

// TestRashVoxelTurnPreservesSourceAndUndo
//
//	tests: rashLoop.voxelCommand, rashLoop.changeVoxel
//	behaviour: a turn request changes one authored number, keeps the rest of the source, and undoes
//	added: 2026-12-09
func TestRashVoxelTurnPreservesSourceAndUndo(t *testing.T) {
	noSettings(t)
	original, asset, rawVox := voxelTestSource(t)
	options := &loopOptions{scene: original}
	inputs, err := readInputs(filepath.Dir(original), options, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, edits.SceneFile), filepath.Join(rig.folder, "turn-1.png"), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "Please turn the voxel grid Rock to 90 degrees clockwise.")
	wants(t, rig.out.String(), "Rock is now at 90° clockwise", "preserved ok")
	after := strings.Replace(voxelSceneTest, "turn: {value: 0", "turn: {value: 90", 1)
	if got := string(rig.loop.session.Document().Bytes()); got != after {
		t.Fatalf("working candidate differs from the exact turn splice:\n%s", got)
	}
	if err := rig.loop.session.Undo(); err != nil || string(rig.loop.session.Document().Bytes()) != voxelSceneTest {
		t.Fatalf("undo did not restore exact source: %v", err)
	}
	if source, err := os.ReadFile(original); err != nil || string(source) != voxelSceneTest {
		t.Fatalf("authored source changed: %v", err)
	}
	if voxel, err := os.ReadFile(asset); err != nil || string(voxel) != string(rawVox) {
		t.Fatalf("authored voxel sidecar changed: %v", err)
	}
}

// TestRashVoxelRefusesConditionalAndWrongGrid
//
//	tests: rashLoop.voxelCommand, rashLoop.changeVoxel
//	behaviour: a conditional quantity and a grid that is not there are refused with a reason
//	added: 2026-12-09
//	anti-test of: TestRashVoxelTurnPreservesSourceAndUndo
func TestRashVoxelRefusesConditionalAndWrongGrid(t *testing.T) {
	// A broken implementation that edits whatever grid is named passes
	// the turn test and edits a missing or conditional grid here.
	noSettings(t)
	original, _, _ := voxelTestSource(t)
	inputs, err := readInputs(filepath.Dir(original), &loopOptions{scene: original}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	for _, words := range []string{"Turn the voxel grid Rock to 45 degrees if that looks better", "Rotate the voxel grid pebble to 50 degrees", "Turn the voxel grid Rock to 900 degrees"} {
		rig.loop.command(t.Context(), words)
	}
	wants(t, rig.out.String(), "Give one named voxel grid", "no voxel grid named", "between 0 and 360")
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("an invalid voxel command started a turn")
	}
}

// TestRashVoxelRenderInputsIncludeExactAsset
//
//	tests: renderSource.renderInputs
//	behaviour: the queued render inputs include the exact voxel asset the set names
//	added: 2026-12-09
func TestRashVoxelRenderInputsIncludeExactAsset(t *testing.T) {
	full, asset, _ := voxelTestSource(t)
	for _, name := range []string{"direct", "frozen"} {
		t.Run(name, func(t *testing.T) {
			var scene job.Job
			var err error
			if name == "direct" {
				scene, err = job.StillOf(full)
			} else {
				scene, err = job.StillFrom(full, []byte(voxelSceneTest))
			}
			if err != nil {
				t.Fatal(err)
			}
			if scene.Inputs()["voxel:"+filepath.ToSlash(asset)] != asset {
				t.Fatalf("voxel input missing from the render closure: %v", scene.Inputs())
			}
		})
	}
}

// TestVoxelRenderKeyPinsBytesReadByTheDecoder
//
//	tests: renderSource.renderInputs
//	behaviour: the render key pins the bytes the decoder read, so a changed asset changes the key
//	added: 2026-12-09
//	anti-test of: TestRashVoxelRenderInputsIncludeExactAsset
func TestVoxelRenderKeyPinsBytesReadByTheDecoder(t *testing.T) {
	// A broken implementation that lists the asset path without its
	// bytes passes the inputs test and keeps one key here.
	full, asset, _ := voxelTestSource(t)
	read := func() job.Job {
		t.Helper()
		gave, err := job.StillOf(full)
		if err != nil {
			t.Fatal(err)
		}
		return gave
	}
	oldKey := read().LightKey()
	frozen := read()
	other := vox.File{Painted: true, Models: []vox.Model{{Size: [3]int{3, 2, 1},
		Voxels: []vox.Voxel{{X: 1, Y: 0, Z: 0, Paint: 1}}}}}
	other.Palette[1] = [4]uint8{200, 80, 40, 255}
	raw, err := other.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(asset, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if frozen.LightKey() != oldKey || read().LightKey() == oldKey {
		t.Fatal("the render key did not distinguish the old decoded asset from the new one")
	}
}

// TestRashVoxelResizePreservesTheGridAndCanRedo
//
//	tests: rashLoop.voxelCommand, rashLoop.changeVoxel
//	behaviour: a resize changes one number, keeps the grid bytes, and redoes after an undo
//	added: 2026-12-09
func TestRashVoxelResizePreservesTheGridAndCanRedo(t *testing.T) {
	noSettings(t)
	original, asset, rawVox := voxelTestSource(t)
	inputs, err := readInputs(filepath.Dir(original), &loopOptions{scene: original}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, edits.SceneFile), filepath.Join(rig.folder, "turn-1.png"), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "Can you resize the voxel grid Rock to 0.25 metres per cube?")
	wants(t, rig.out.String(), "Rock is now 0.25 m per cube", "preserved ok")
	after := strings.Replace(voxelSceneTest, "size: {value: 0.5", "size: {value: 0.25", 1)
	if got := string(rig.loop.session.Document().Bytes()); got != after {
		t.Fatalf("working set differs from the exact cube size edit:\n%s", got)
	}
	if err := rig.loop.session.Undo(); err != nil || string(rig.loop.session.Document().Bytes()) != voxelSceneTest {
		t.Fatalf("undo did not restore exact source: %v", err)
	}
	if err := rig.loop.session.Redo(); err != nil || string(rig.loop.session.Document().Bytes()) != after {
		t.Fatalf("redo did not restore exact edit: %v", err)
	}
	if voxel, err := os.ReadFile(asset); err != nil || string(voxel) != string(rawVox) {
		t.Fatalf("voxel resize changed the authored binary sidecar: %v", err)
	}
}

// TestRashVoxelResizeRefusesNonphysicalBounds
//
//	tests: rashLoop.voxelCommand
//	behaviour: a cube size or heading outside the physical bounds is refused with a plain message
//	added: 2026-12-09
//	anti-test of: TestRashVoxelResizePreservesTheGridAndCanRedo
func TestRashVoxelResizeRefusesNonphysicalBounds(t *testing.T) {
	// A broken implementation that applies any number passes the
	// resize test, whose size is sound, and applies these here.
	noSettings(t)
	original, _, _ := voxelTestSource(t)
	inputs, err := readInputs(filepath.Dir(original), &loopOptions{scene: original}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	rig.loop.command(t.Context(), "Resize the voxel grid Rock to 0 metres per cube")
	rig.loop.command(t.Context(), "Resize the voxel grid Rock to 0.0000001 metres per cube")
	rig.loop.command(t.Context(), "Resize the voxel grid Rock to 2 metres per cube if it looks good")
	wants(t, rig.out.String(), "at least a micrometre", "Give one named voxel grid")
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("an unsupported resize started a turn")
	}
}

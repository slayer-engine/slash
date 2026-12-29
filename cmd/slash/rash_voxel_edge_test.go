package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
	"github.com/slayer-engine/slash/rash/edits"
	"go.uber.org/mock/gomock"
)

// TestRashVoxelAnswersWhenTheSceneFileCannotBeRead
//
//	tests: rashLoop.voxelCommand, rashLoop.changeVoxel
//	behaviour: a scene file that was removed gives the readout and the turn a plain error and no turn
//	added: 2026-12-11
func TestRashVoxelAnswersWhenTheSceneFileCannotBeRead(t *testing.T) {
	rig := voxelRig(t, voxelSceneTest)
	if err := rig.loop.changeVoxel(t.Context(), "Rock", "", 1, "x"); err == nil || !strings.Contains(err.Error(), "key was empty") {
		t.Fatalf("an empty field name was accepted: %v", err)
	}
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	rig.loop.voxelCommand(t.Context(), "describe the voxel grids")
	wants(t, rig.out.String(), "scene file could not be read")
	rig.out.Reset()
	rig.loop.command(t.Context(), "Turn the voxel grid Rock to 45 degrees clockwise")
	wants(t, rig.out.String(), "scene file could not be read")
	if len(rig.loop.session.Turns()) != 0 {
		t.Fatal("a turn was taken without a scene")
	}
}

// TestRashVoxelTurnSetsAsideAPendingProposal
//
//	tests: rashLoop.changeVoxel
//	behaviour: an applied voxel turn drops the proposal that was waiting and says so
//	added: 2026-12-11
//	anti-test of: TestRashVoxelAnswersWhenTheSceneFileCannotBeRead
func TestRashVoxelTurnSetsAsideAPendingProposal(t *testing.T) {
	// A broken implementation that refuses whenever the scene cannot be
	// read also passes the positive test; one that keeps the proposal
	// fails here.
	rig := voxelRig(t, voxelSceneTest)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "Turn the voxel grid Rock to 45 degrees clockwise")
	wants(t, rig.out.String(), "Set aside the earlier sketch proposal.")
	if rig.loop.pending != nil {
		t.Fatal("the proposal is still pending")
	}
}

// TestVoxelStairLevelsRefuseModelsThatAreNotWholeColumns
//
//	tests: voxelStairLevels
//	behaviour: a bad size, a stray cell or an unpainted cell gives no levels; a repeated cell counts once
//	added: 2026-12-11
func TestVoxelStairLevelsRefuseModelsThatAreNotWholeColumns(t *testing.T) {
	grid := [3]int{2, 1, 3}
	for name, model := range map[string]vox.Model{
		"empty size":  {Size: [3]int{0, 1, 1}},
		"huge size":   {Size: [3]int{2, 300, 1}},
		"outside":     {Size: grid, Voxels: []vox.Voxel{{X: 2, Y: 0, Z: 0, Paint: 1}}},
		"unpainted":   {Size: grid, Voxels: []vox.Voxel{{X: 0, Y: 0, Z: 0, Paint: 0}}},
		"above floor": {Size: grid, Voxels: []vox.Voxel{{X: 0, Y: 0, Z: 3, Paint: 1}}},
	} {
		if levels := voxelStairLevels(model); levels != nil {
			t.Errorf("%s gave levels %v", name, levels)
		}
	}
	once := vox.Model{Size: grid, Voxels: []vox.Voxel{{X: 0, Y: 0, Z: 0, Paint: 1}}}
	twice := vox.Model{Size: grid, Voxels: append(slices.Clone(once.Voxels), once.Voxels...)}
	if !slices.Equal(voxelStairLevels(once), voxelStairLevels(twice)) {
		t.Errorf("a repeated cell changed the levels: %v and %v", voxelStairLevels(once), voxelStairLevels(twice))
	}
}

// TestVoxelStairLevelsReadAWholeColumn
//
//	tests: voxelStairLevels
//	behaviour: a painted column standing on the floor gives its height
//	added: 2026-12-11
//	anti-test of: TestVoxelStairLevelsRefuseModelsThatAreNotWholeColumns
func TestVoxelStairLevelsReadAWholeColumn(t *testing.T) {
	// A broken implementation that returns no levels for any model
	// passes the positive test and fails here.
	column := vox.Model{Size: [3]int{2, 1, 3}, Voxels: []vox.Voxel{{Z: 0, Paint: 1}, {Z: 1, Paint: 1}}}
	if levels := voxelStairLevels(column); len(levels) != 2 || levels[0] != 2 {
		t.Fatalf("levels %v", levels)
	}
}

// TestCompactVoxelsRefuseACenterFarFromTheOrigin
//
//	tests: compactVoxelPlan.canvas
//	behaviour: a solid centred more than 64 cells out is refused by its number
//	added: 2026-12-11
func TestCompactVoxelsRefuseACenterFarFromTheOrigin(t *testing.T) {
	far := `{"palette":[[200,40,30]],"solids":[{"op":"fill","shape":"box","center":[100,0,0],"size":[2,2,2],"paint":1}]}`
	if _, _, err := readGenericVoxelDesign(far); err == nil || !strings.Contains(err.Error(), "within 64 cells") {
		t.Fatalf("a solid 100 cells from the origin: %v", err)
	}
}

// TestCompactVoxelsAcceptACenterNearTheOrigin
//
//	tests: compactVoxelPlan.canvas
//	behaviour: the same solid centred near the origin is carved
//	added: 2026-12-11
//	anti-test of: TestCompactVoxelsRefuseACenterFarFromTheOrigin
func TestCompactVoxelsAcceptACenterNearTheOrigin(t *testing.T) {
	// A broken implementation that refuses every centre passes the
	// positive test and fails here.
	near := `{"palette":[[200,40,30]],"solids":[{"op":"fill","shape":"box","center":[0,0,0],"size":[2,2,2],"paint":1}]}`
	if _, _, err := readGenericVoxelDesign(near); err != nil {
		t.Fatal(err)
	}
}

package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
)

const stairsRequest = "Make a voxel staircase with blue steps."

func staircaseModel(tops []int, width int, alongY bool, base int) vox.Model {
	model := vox.Model{Size: [3]int{len(tops), width, 20}}
	if alongY {
		model.Size[0], model.Size[1] = model.Size[1], model.Size[0]
	}
	for along, high := range tops {
		for cross := range width {
			x, y := along, cross
			if alongY {
				x, y = cross, along
			}
			for z := base; z < base+high; z++ {
				model.Voxels = append(model.Voxels, vox.Voxel{
					X: uint8(x), Y: uint8(y), Z: uint8(z), Paint: uint8(1 + z%2),
				})
			}
		}
	}
	return model
}

// TestVoxelStairsAcceptEitherAxisAndDirection
//
//	tests: validateVoxelStairs, voxelStairLevels, stairRun, monotoneVoxelTreads
//	behaviour: a continuous staircase is accepted whichever axis it climbs and whichever way it faces
//	added: 2026-12-09
func TestVoxelStairsAcceptEitherAxisAndDirection(t *testing.T) {
	for _, trial := range []struct {
		name   string
		tops   []int
		alongY bool
		base   int
	}{
		{"east", []int{2, 2, 4, 4, 6, 6}, false, 0},
		{"west", []int{6, 6, 4, 4, 2, 2}, false, 0},
		{"north", []int{1, 2, 4, 6}, true, 0},
		{"south with vertical padding", []int{7, 7, 5, 3}, true, 2},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if err := validateVoxelStairs(stairsRequest, staircaseModel(trial.tops, 4, trial.alongY, trial.base)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestVoxelStairsRefusePaintOnlyAndBrokenRuns
//
//	tests: validateVoxelStairs, voxelStairLevels, stairRun
//	behaviour: paint-only stairs and runs with a gap or a drop are refused
//	added: 2026-12-09
//	anti-test of: TestVoxelStairsAcceptEitherAxisAndDirection
func TestVoxelStairsRefusePaintOnlyAndBrokenRuns(t *testing.T) {
	// A broken implementation that accepts any grid as stairs passes
	// the acceptance test, whose grids climb, and fails here.
	block := staircaseModel([]int{8, 8, 8, 8, 8, 8}, 4, false, 0)
	for i := range block.Voxels {
		block.Voxels[i].Paint = 6 // blue solid block
	}
	unsupported := staircaseModel([]int{2, 2, 4, 4, 6, 6}, 4, false, 0)
	kept := unsupported.Voxels[:0]
	for _, cell := range unsupported.Voxels {
		if cell.X != 2 || cell.Z != 1 {
			kept = append(kept, cell)
		}
	}
	unsupported.Voxels = kept
	striped := staircaseModel([]int{8, 8, 8, 8, 8, 8}, 4, false, 0)
	narrowTrim := staircaseModel([]int{2, 4, 6}, 2, false, 0)
	narrowTrim.Size[1] = 8
	for _, cell := range staircaseModel([]int{7, 7, 7}, 6, false, 0).Voxels {
		cell.Y += 2
		narrowTrim.Voxels = append(narrowTrim.Voxels, cell)
	}
	for _, trial := range []struct {
		name  string
		model vox.Model
	}{
		{"solid blue block", block},
		{"painted risers inside a solid block", striped},
		{"two levels", staircaseModel([]int{2, 2, 6, 6}, 4, false, 0)},
		{"crest reverses", staircaseModel([]int{2, 4, 6, 6, 4, 2}, 4, false, 0)},
		{"gap between treads", staircaseModel([]int{2, 4, 0, 6, 8}, 4, false, 0)},
		{"holes in tread support", unsupported},
		{"one lane wide", staircaseModel([]int{2, 4, 6, 8}, 1, false, 0)},
		{"narrow trim on a wider block", narrowTrim},
	} {
		t.Run(trial.name, func(t *testing.T) {
			err := validateVoxelStairs(stairsRequest, trial.model)
			if err == nil || !strings.Contains(err.Error(), "east (X) or north (Y)") ||
				!strings.Contains(err.Error(), "three ascending tread heights") {
				t.Fatalf("missing focused repair feedback: %v", err)
			}
		})
	}
}

// TestVoxelStairsRequestScopeKeepsGeneralSculptures
//
//	tests: wantsVoxelStairs, stairColorClause, voxelStairsHint
//	behaviour: only a staircase request selects the stairs route and a general sculpture does not
//	added: 2026-12-09
func TestVoxelStairsRequestScopeKeepsGeneralSculptures(t *testing.T) {
	for _, words := range []string{
		stairsRequest,
		"Please make a blue voxel staircase.",
		"Design a voxel sculpture of three granite steps.",
		"Make a wooden staircase in voxels.",
		"Make a voxel flight of stairs rising to the right.",
		"Make a voxel sculpture of a three-tier staircase. Use distinct red, yellow, and blue for the three tiers.",
		"make a voxel staircase with three steps, the lowest red, the middle yellow, and the highest blue",
	} {
		if voxelStairsHint(words) == "" {
			t.Errorf("missed a staircase brief %q", words)
		}
	}
	for _, words := range []string{
		"Make a voxel dancer practicing dance steps",
		"Make voxel steps for a dance routine",
		"Make a voxel staircase and a tree",
		"Make a blue voxel staircase and a red staircase",
		"Make a voxel owl beside the staircase",
		"Make a voxel staircase with a fox",
		"Make a voxel block without stairs",
		"Do not make a voxel staircase",
		"Make two blue voxel steps",
		"Make a voxel staircase with exactly 2 treads",
		"Make a two-tier voxel staircase",
	} {
		if got := voxelStairsHint(words); got != "" {
			t.Errorf("intercepted general sculpture %q", words)
		}
		if err := validateVoxelStairs(words, vox.Model{}); err != nil {
			t.Errorf("validated a request outside stair scope %q: %v", words, err)
		}
	}
}

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
)

const voxelTreadsTest = `{"width":2,"run":"east","treads":[[2,2,225,40,32],[3,4,240,200,36],[1,6,35,80,200]]}`

// TestVoxelTreadsCompileAllFourAscents
//
//	tests: readVoxelTreads, readVoxelTread, carveVoxelTreads
//	behaviour: treads compile into a carve spec for an ascent in each of the four directions
//	added: 2026-12-09
func TestVoxelTreadsCompileAllFourAscents(t *testing.T) {
	for _, direction := range []string{"east", "west", "north", "south"} {
		t.Run(direction, func(t *testing.T) {
			reply := strings.Replace(voxelTreadsTest, "east", direction, 1)
			native, file, err := readVoxelTreads(reply)
			if err != nil {
				t.Fatal(err)
			}
			spec, err := carve.Read(native)
			if err != nil || len(spec.Ops) != 3 {
				t.Fatalf("native carve spec has %d ops or an error: %v", len(spec.Ops), err)
			}
			data, err := file.Encode()
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := vox.Parse(data)
			if err != nil || len(decoded.Models) != 1 {
				t.Fatalf("native vox is not one model: %v", err)
			}
			alongX := direction == "east" || direction == "west"
			reverse := direction == "west" || direction == "south"
			dims := [3]int{6, 2, 6}
			if !alongX {
				dims[0], dims[1] = dims[1], dims[0]
			}
			model := decoded.Models[0]
			if model.Size != dims || len(model.Voxels) != 44 {
				t.Fatalf("wrong dimensions or occupancy: %v, %d cells", model.Size, len(model.Voxels))
			}
			heights := [6]int{2, 2, 4, 4, 4, 6}
			paints := [6]uint8{1, 1, 2, 2, 2, 3}
			var columns [6][2]int
			for _, cell := range model.Voxels {
				along, across := int(cell.X), int(cell.Y)
				if !alongX {
					along, across = across, along
				}
				if reverse {
					along = len(heights) - 1 - along
				}
				if int(cell.Z) >= heights[along] || cell.Paint != paints[along] {
					t.Fatalf("wrong cell for tread at run cell %d: %+v", along, cell)
				}
				columns[along][across]++
			}
			for along, across := range columns {
				if across != [2]int{heights[along], heights[along]} {
					t.Fatalf("tread is not a contiguous full-width solid at position %d: %v", along, across)
				}
			}
			if decoded.Palette[1] != [4]uint8{225, 40, 32, 255} || decoded.Palette[2] != [4]uint8{240, 200, 36, 255} || decoded.Palette[3] != [4]uint8{35, 80, 200, 255} {
				t.Fatal("native grid lost or reordered a paint")
			}
		})
	}
}

// TestVoxelTreadsPreserveRepeatedColors
//
//	tests: readVoxelTreads, carveVoxelTreads
//	behaviour: a color used by several treads keeps one palette entry
//	added: 2026-12-09
func TestVoxelTreadsPreserveRepeatedColors(t *testing.T) {
	reply := strings.Replace(voxelTreadsTest, "35,80,200", "225,40,32", 1)
	native, file, err := readVoxelTreads("```json\n" + reply + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := carve.Read(native)
	if err != nil || len(spec.Palette) != 2 || *spec.Ops[2].Fill.Paint != 1 || file.Palette[1] != [4]uint8{225, 40, 32, 255} {
		t.Fatalf("paint reuse did not survive native compilation: %s, %v", native, err)
	}
}

// TestVoxelTreadsRejectMalformedPlans
//
//	tests: readVoxelTreads, readVoxelTread
//	behaviour: malformed, oversized and non-rising treads plans are refused
//	added: 2026-12-09
//	anti-test of: TestVoxelTreadsCompileAllFourAscents
func TestVoxelTreadsRejectMalformedPlans(t *testing.T) {
	// A broken implementation that compiles any treads passes the
	// compile test, whose plans are sound, and fails here.
	for _, mutate := range []struct{ from, to string }{
		{`"width":2`, `"width":1`}, {`"width":2`, `"width":65`},
		{`"width":2`, `"width":2.0`}, {`"width":2`, `"width":null`},
		{`"width":2`, `"width":2,"width":3`}, {`"width":2`, `"width":2,"file":"elsewhere"`},
		{`"run":"east"`, `"run":"northeast"`}, {`[1,6,35,80,200]`, `[1,4,35,80,200]`},
		{`[1,6,35,80,200]`, `[1,65,35,80,200]`}, {`[1,6,35,80,200]`, `[0,6,35,80,200]`},
		{`[1,6,35,80,200]`, `[64,6,35,80,200]`}, {`[1,6,35,80,200]`, `[1,6,35,80,256]`},
		{`[1,6,35,80,200]`, `[1,6,35,80,null]`}, {`[1,6,35,80,200]`, `[1,6,35,80]`},
		{`,[1,6,35,80,200]`, ``},
	} {
		reply := strings.Replace(voxelTreadsTest, mutate.from, mutate.to, 1)
		if _, _, err := readVoxelTreads(reply); err == nil {
			t.Fatalf("accepted malformed plan %s", reply)
		}
	}
	if _, _, err := readVoxelTreads(voxelTreadsTest + ` {}`); err == nil {
		t.Fatal("accepted a second JSON object")
	}
}

// TestVoxelTreadsSixteenTierLimit
//
//	tests: readVoxelTreads
//	behaviour: sixteen tiers are accepted and a seventeenth is refused
//	added: 2026-12-09
//	anti-test of: TestVoxelTreadsPreserveRepeatedColors
func TestVoxelTreadsSixteenTierLimit(t *testing.T) {
	// A broken implementation that deduplicates colours by refusing
	// tall stairs passes the colours test and fails at the limit here.
	var rows []string
	for height := 1; height <= 17; height++ {
		rows = append(rows, fmt.Sprintf("[1,%d,20,50,90]", height))
	}
	prefix := `{"width":2,"run":"north","treads":[`
	suffix := `]}`
	_, file, err := readVoxelTreads(prefix + strings.Join(rows[:16], ",") + suffix)
	if err != nil || file.Models[0].Size != [3]int{2, 16, 16} {
		t.Fatalf("sixteen treads at the limit were refused: %v", err)
	}
	if _, _, err := readVoxelTreads(prefix + strings.Join(rows, ",") + suffix); err == nil {
		t.Fatal("accepted seventeen treads")
	}
}

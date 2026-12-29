package main

import (
	"fmt"
	"math"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
	yaml "gopkg.in/yaml.v3"
)

const (
	voxelPillarPaint = 1
	voxelArchPaint   = 2
)

// compileVoxelArch extrudes a stepped half ellipse. The rectangular
// pillars and each crown course are native fills. The narrower inner
// half ellipse is carved all the way through the depth.
func compileVoxelArch(design voxelArchDesign) ([]byte, vox.File, error) {
	if err := design.check(false); err != nil {
		return nil, vox.File{}, err
	}
	width, depth, height := design.Grid[0], design.Grid[1], design.Grid[2]
	open, straight, rise := design.Opening[0], design.Opening[1], design.Opening[2]
	left := (width - open) / 2
	right := left + open
	pillarPaint, archPaint := carve.Whole(voxelPillarPaint), carve.Whole(voxelArchPaint)
	box := func(x0, x1, z0, z1 int) *carve.Shaped {
		return &carve.Shaped{Box: &carve.Box{
			Min: []float64{float64(x0), 0, float64(z0)},
			Max: []float64{float64(x1), float64(depth), float64(z1)},
		}}
	}
	leftPillar, rightPillar := box(0, left, 0, straight), box(right, width, 0, straight)
	leftPillar.Paint, rightPillar.Paint = &pillarPaint, &pillarPaint
	spec := carve.Spec{
		Dims: []carve.Whole{carve.Whole(width), carve.Whole(depth), carve.Whole(height)},
		Palette: map[carve.Whole][]carve.Whole{
			pillarPaint: voxelArchRGB(design.PillarRGB),
			archPaint:   voxelArchRGB(design.ArchRGB),
		},
		Ops:  []carve.Op{{Fill: leftPillar}, {Fill: rightPillar}},
		Keep: "grounded",
	}
	for row := range height - straight {
		x0, x1 := archCourse(0, width, row, height-straight)
		fill := box(x0, x1, straight+row, straight+row+1)
		fill.Paint = &archPaint
		spec.Ops = append(spec.Ops, carve.Op{Fill: fill})
	}
	for row := range rise {
		x0, x1 := archCourse(left, right, row, rise)
		spec.Ops = append(spec.Ops, carve.Op{Carve: box(x0, x1, straight+row, straight+row+1)})
	}
	// The spec is plain numbers and shapes built from a checked design,
	// which always marshal.
	data, _ := yaml.Marshal(spec)
	checked, err := voxelSpecs.Read(data)
	if err != nil {
		return nil, vox.File{}, err
	}
	file := checked.Carve()
	if err := verifyVoxelArch(design, file.Models[0]); err != nil {
		return nil, vox.File{}, err
	}
	return data, file, nil
}

// archCourse is the cell span under a half ellipse at one row's centers.
func archCourse(left, right, row, rise int) (int, int) {
	center := float64(left+right) / 2
	level := (float64(row) + 0.5) / float64(rise)
	reach := float64(right-left) / 2 * math.Sqrt(1-level*level)
	return int(math.Ceil(center - reach - 0.5)), int(math.Floor(center+reach-0.5)) + 1
}

// voxelArchRGB converts authored RGB channels to integer carve values.
func voxelArchRGB(rgb [3]int) []carve.Whole {
	return []carve.Whole{carve.Whole(rgb[0]), carve.Whole(rgb[1]), carve.Whole(rgb[2])}
}

// verifyVoxelArch reads the resulting occupied cells without the compiler's
// arch equation. It checks a complete floor-level passage and a cap over it.
func verifyVoxelArch(design voxelArchDesign, model vox.Model) error {
	width, depth, height := model.Size[0], model.Size[1], model.Size[2]
	if model.Size != design.Grid {
		return fmt.Errorf("the carved arch grid has incorrect dimensions")
	}
	open, straight, rise := design.Opening[0], design.Opening[1], design.Opening[2]
	left := (width - open) / 2
	right := left + open
	center := left + open/2

	cells := make([]uint8, width*depth*height)
	at := func(x, y, z int) int { return x + width*(y+depth*z) }
	for _, cell := range model.Voxels {
		x, y, z := int(cell.X), int(cell.Y), int(cell.Z)
		if x >= width || y >= depth || z >= height {
			return fmt.Errorf("the carved arch has a cell outside the grid")
		}
		cells[at(x, y, z)] = cell.Paint
	}

	for y := range depth {
		for z := range straight {
			if cells[at(left-1, y, z)] != voxelPillarPaint ||
				cells[at(right, y, z)] != voxelPillarPaint {
				return fmt.Errorf("each side of the opening needs continuous pillar paint")
			}
			for x := left; x < right; x++ {
				if cells[at(x, y, z)] != 0 {
					return fmt.Errorf("the through-opening is blocked at cell [%d,%d,%d]", x, y, z)
				}
			}
		}
		for z := straight; z < straight+rise; z++ {
			if cells[at(center, y, z)] != 0 {
				return fmt.Errorf("the through-opening is blocked in the crown at depth %d", y)
			}
		}
		for z := straight + rise; z < height; z++ {
			if cells[at(center, y, z)] != voxelArchPaint {
				return fmt.Errorf("the opening needs a continuous arched roof in its own paint")
			}
		}
	}
	return nil
}

package main

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"strings"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
	yaml "gopkg.in/yaml.v3"
)

const compactVoxelInstruction = `Design one recognizable voxel sculpture matching the subject's distinct parts, proportions, and colors. Return one compact JSON object with palette and solids. Use fills in order to build the figure and cuts for open space. Keep the named parts visible and connect the parts that belong together. Palette is an array of distinct sRGB [red,green,blue] byte triples. Paint numbers start at 1. Each palette paint must appear in the final cubes.
Each solid has op (fill or cut), shape (box or ellipsoid), center, and size. Every vector is [east,north,up]. Size is the FULL width, depth, and height, strictly positive. No corners, radii, or grid dimensions. Positions are local and may be negative. Slayer translates the finished arrangement into a tight canvas. To make one part rest on another, put the bottom of the upper part at the top of the lower part. Keep the whole arrangement no larger than 64 cells along any axis. Fill needs paint. Cut omits paint. Use at most 32 solids. The camera looks from positive east, negative north, and above.
Example for an ornament on a square base:
{"palette":[[55,80,110],[220,155,60]],"solids":[{"op":"fill","shape":"box","center":[0,0,1],"size":[8,8,2],"paint":1},{"op":"fill","shape":"ellipsoid","center":[0,0,4],"size":[6,6,6],"paint":2}]}
Return only the JSON.`

type compactVoxelPlan struct {
	Palette [][]*carve.Whole `json:"palette"`
	Solids  []compactSolid   `json:"solids"`
}

type compactSolid struct {
	Op     string       `json:"op"`
	Shape  string       `json:"shape"`
	Center []*float64   `json:"center"`
	Size   []float64    `json:"size"`
	Paint  *carve.Whole `json:"paint"`
}

// readGenericVoxelDesign keeps native YAML available and compiles compact
// JSON into the same validated native carve spec saved beside the scene.
func readGenericVoxelDesign(reply string) ([]byte, vox.File, error) {
	raw := strings.TrimSpace(reply)
	if strings.HasPrefix(raw, "```") && strings.HasSuffix(raw, "```") {
		_, body, _ := strings.Cut(raw, "\n")
		raw = strings.TrimSpace(strings.TrimSuffix(body, "```"))
	}
	if !strings.HasPrefix(raw, "{") || !strings.Contains(raw, `"solids"`) {
		return readVoxelDesign(reply)
	}
	if len(raw) > 32<<10 {
		return nil, vox.File{}, fmt.Errorf("a compact sketch must fit in 32 KiB")
	}
	var plan compactVoxelPlan
	if err := json.Unmarshal([]byte(raw), &plan, json.RejectUnknownMembers(true)); err != nil {
		return nil, vox.File{}, fmt.Errorf("compact voxel JSON: %w", err)
	}
	compiled, err := plan.native()
	if err != nil {
		return nil, vox.File{}, err
	}
	// The compiled spec is finite numbers and shapes, which always marshal.
	source, _ := yaml.Marshal(compiled)
	source, file, err := readVoxelDesign(string(source))
	if err != nil {
		return nil, vox.File{}, err
	}
	var used [256]bool
	for _, cell := range file.Models[0].Voxels {
		used[cell.Paint] = true
	}
	for index := range plan.Palette {
		if !used[index+1] {
			return nil, vox.File{}, fmt.Errorf("paint %d is absent from the carved cubes; give it a visible fill that a later solid does not overwrite", index+1)
		}
	}
	return source, file, nil
}

// native converts a bounded compact response into the full carve specification.
func (plan compactVoxelPlan) native() (carve.Spec, error) {
	if len(plan.Palette) == 0 || len(plan.Palette) > 32 || len(plan.Solids) == 0 || len(plan.Solids) > 32 {
		return carve.Spec{}, fmt.Errorf("use 1 to 32 palette colors and 1 to 32 solids")
	}
	origin, dims, err := plan.canvas()
	if err != nil {
		return carve.Spec{}, err
	}
	compiled := carve.Spec{Dims: dims[:], Palette: make(map[carve.Whole][]carve.Whole, len(plan.Palette))}
	unique := make(map[[3]carve.Whole]bool, len(plan.Palette))
	for index, rgb := range plan.Palette {
		if len(rgb) != 3 {
			return carve.Spec{}, fmt.Errorf("paint %d needs three sRGB bytes from 0 to 255", index+1)
		}
		var value [3]carve.Whole
		for channel, entry := range rgb {
			if entry == nil || *entry < 0 || *entry > 255 {
				return carve.Spec{}, fmt.Errorf("paint %d needs three sRGB bytes from 0 to 255", index+1)
			}
			value[channel] = *entry
		}
		if unique[value] {
			return carve.Spec{}, fmt.Errorf("paint %d duplicates an earlier palette color; reuse that paint number", index+1)
		}
		unique[value] = true
		compiled.Palette[carve.Whole(index+1)] = value[:]
	}
	for index, solid := range plan.Solids {
		op, err := solid.native(origin, len(plan.Palette))
		if err != nil {
			return carve.Spec{}, fmt.Errorf("solid %d: %w", index+1, err)
		}
		compiled.Ops = append(compiled.Ops, op)
	}
	return compiled, nil
}

// canvas fits the union of the solids to the cell lattice. An integer
// translation preserves their positions relative to each other and to cell centers.
func (plan compactVoxelPlan) canvas() ([3]float64, [3]carve.Whole, error) {
	var origin, high [3]float64
	var dims [3]carve.Whole
	for index, solid := range plan.Solids {
		if len(solid.Center) != 3 || len(solid.Size) != 3 {
			return origin, dims, fmt.Errorf("solid %d: center and size each need three coordinates", index+1)
		}
		for axis, size := range solid.Size {
			if solid.Center[axis] == nil {
				return origin, dims, fmt.Errorf("solid %d: center needs three numbers", index+1)
			}
			center := *solid.Center[axis]
			if size <= 0 || size > 64 {
				return origin, dims, fmt.Errorf("solid %d: every size must be strictly positive and at most 64", index+1)
			}
			if math.Abs(center) > 64 {
				return origin, dims, fmt.Errorf("solid %d: a local center must stay within 64 cells of the origin on each axis", index+1)
			}
			first := math.Floor(center - size/2)
			last := math.Ceil(center + size/2)
			if index == 0 {
				origin[axis], high[axis] = first, last
			} else {
				origin[axis], high[axis] = min(origin[axis], first), max(high[axis], last)
			}
		}
	}
	for axis := range dims {
		if extent := high[axis] - origin[axis]; extent < 1 || extent > 64 {
			return origin, dims, fmt.Errorf("the solids span %g cells along axis %d; fit the whole sculpture within 64 cells per axis", extent, axis+1)
		} else {
			dims[axis] = carve.Whole(extent)
		}
	}
	return origin, dims, nil
}

// native resolves one compact solid to a carve operation in the authored grid.
func (solid compactSolid) native(origin [3]float64, colors int) (carve.Op, error) {
	var center, half, lower, upper [3]float64
	for axis, size := range solid.Size {
		center[axis] = *solid.Center[axis] - origin[axis]
		half[axis] = size / 2
		lower[axis] = center[axis] - half[axis]
		upper[axis] = center[axis] + half[axis]
	}
	shape := &carve.Shaped{}
	switch solid.Shape {
	case "box":
		shape.Box = &carve.Box{Min: lower[:], Max: upper[:]}
	case "ellipsoid":
		shape.Ellipsoid = &carve.Ellipsoid{Centre: center[:], Radii: half[:]}
	default:
		return carve.Op{}, fmt.Errorf("shape must be box or ellipsoid")
	}
	switch solid.Op {
	case "fill":
		if solid.Paint == nil || *solid.Paint < 1 || int(*solid.Paint) > colors {
			return carve.Op{}, fmt.Errorf("fill paint must identify a palette entry")
		}
		shape.Paint = solid.Paint
		return carve.Op{Fill: shape}, nil
	case "cut":
		if solid.Paint != nil {
			return carve.Op{}, fmt.Errorf("a cut omits paint")
		}
		return carve.Op{Carve: shape}, nil
	}
	return carve.Op{}, fmt.Errorf("op must be fill or cut")
}

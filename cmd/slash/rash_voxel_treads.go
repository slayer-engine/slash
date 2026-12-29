package main

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
	yaml "gopkg.in/yaml.v3"
)

const voxelTreadsInstruction = `Choose the sizes and colors of a straight voxel staircase. Return one JSON object with exactly width, run, and treads. Width is the number of cubes across the stairs, from 2 to 64. Run is the direction from the low end toward the high end: east, west, north, or south.
Give 3 to 16 rows in ascending order. Each row is [length, absolute_height, red, green, blue]. Length is the horizontal depth of that tread in cubes, at least 1. The lengths of all treads together must be at most 64. Heights are integers from 1 to 64, each strictly higher than the previous one. Red, green, and blue are integer sRGB bytes from 0 to 255. Preserve the requested tread count, dimensions, direction and colors when specified. If no direction is given, choose north so the low treads face the studio camera. Slayer makes each tread a solid that reaches the ground. Give the numbers, not voxel coordinates.
Example: {"width":6,"run":"north","treads":[[4,2,225,40,32],[4,4,240,200,36],[4,6,35,80,200]]}`

type voxelTread struct {
	length, height int
	rgb            [3]int
}

// readVoxelTreads compiles the model's stair parameters into the same native
// carve language and checked voxel file used by the regular sketch path.
func readVoxelTreads(reply string) ([]byte, vox.File, error) {
	if len(reply) > 4096 {
		return nil, vox.File{}, fmt.Errorf("a voxel treads plan must fit in 4096 bytes")
	}
	text := strings.TrimSpace(reply)
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") {
		_, body, _ := strings.Cut(text, "\n")
		text = strings.TrimSpace(strings.TrimSuffix(body, "```"))
	}
	var plan struct {
		Width  *int     `json:"width"`
		Run    string   `json:"run"`
		Treads [][]*int `json:"treads"`
	}
	if err := json.Unmarshal([]byte(text), &plan, json.RejectUnknownMembers(true)); err != nil {
		return nil, vox.File{}, fmt.Errorf("voxel treads JSON: %w", err)
	}
	if plan.Width == nil || *plan.Width < 2 || *plan.Width > 64 {
		return nil, vox.File{}, fmt.Errorf("width must be an integer from 2 to 64")
	}
	axis, reverse := 0, false
	switch plan.Run {
	case "east":
	case "west":
		reverse = true
	case "north":
		axis = 1
	case "south":
		axis, reverse = 1, true
	default:
		return nil, vox.File{}, fmt.Errorf("run must be east, west, north, or south")
	}
	if len(plan.Treads) < 3 || len(plan.Treads) > 16 {
		return nil, vox.File{}, fmt.Errorf("give 3 to 16 ascending treads")
	}
	var length, height int
	treads := make([]voxelTread, 0, len(plan.Treads))
	for index, row := range plan.Treads {
		tread, err := readVoxelTread(row, height)
		if err != nil {
			return nil, vox.File{}, fmt.Errorf("tread %d: %w", index+1, err)
		}
		length, height = length+tread.length, tread.height
		if length > 64 {
			return nil, vox.File{}, fmt.Errorf("the total run of %d cells exceeds 64", length)
		}
		treads = append(treads, tread)
	}
	spec := carveVoxelTreads(treads, *plan.Width, length, height, axis, reverse)
	// The spec is checked integers and shapes, which always marshal.
	native, _ := yaml.Marshal(spec)
	return readVoxelDesign(string(native))
}

// readVoxelTread validates one tread row and checks its height against the previous tread.
func readVoxelTread(row []*int, priorHeight int) (voxelTread, error) {
	if len(row) != 5 {
		return voxelTread{}, fmt.Errorf("give five integers for length, height, red, green and blue")
	}
	for _, value := range row {
		if value == nil {
			return voxelTread{}, fmt.Errorf("length, height and colors must be integers")
		}
	}
	tread := voxelTread{length: *row[0], height: *row[1], rgb: [3]int{*row[2], *row[3], *row[4]}}
	if tread.length < 1 || tread.length > 64 {
		return voxelTread{}, fmt.Errorf("length must be 1 to 64 cells")
	}
	if tread.height <= priorHeight || tread.height > 64 {
		return voxelTread{}, fmt.Errorf("height must be greater than %d and at most 64", priorHeight)
	}
	for _, channel := range tread.rgb {
		if channel < 0 || channel > 255 {
			return voxelTread{}, fmt.Errorf("each color channel must be from 0 to 255")
		}
	}
	return tread, nil
}

// carveVoxelTreads lays each requested color on a full-width ground-connected
// box. Mirroring the run preserves its model-authored low-to-high order.
func carveVoxelTreads(treads []voxelTread, width, length, height, axis int, reverse bool) carve.Spec {
	across := 1 - axis
	dims := []carve.Whole{0, 0, carve.Whole(height)}
	dims[axis], dims[across] = carve.Whole(length), carve.Whole(width)
	spec := carve.Spec{Dims: dims, Palette: make(map[carve.Whole][]carve.Whole)}
	paintOf := make(map[[3]int]carve.Whole)
	start := 0
	for _, tread := range treads {
		end := start + tread.length
		low, high := []float64{0, 0, 0}, []float64{0, 0, float64(tread.height)}
		low[axis], high[axis] = float64(start), float64(end)
		if reverse {
			low[axis], high[axis] = float64(length-end), float64(length-start)
		}
		high[across] = float64(width)
		paint := paintOf[tread.rgb]
		if paint == 0 {
			paint = carve.Whole(len(paintOf) + 1)
			paintOf[tread.rgb] = paint
			spec.Palette[paint] = []carve.Whole{carve.Whole(tread.rgb[0]), carve.Whole(tread.rgb[1]), carve.Whole(tread.rgb[2])}
		}
		spec.Ops = append(spec.Ops, carve.Op{Fill: &carve.Shaped{Box: &carve.Box{Min: low, Max: high}, Paint: &paint}})
		start = end
	}
	return spec
}

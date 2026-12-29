package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

const voxelExample = `Give one named voxel grid and an absolute heading or cube size. For example, “Turn the voxel grid rock to 45 degrees clockwise” or “Resize the voxel grid rock to 0.25 metres per cube.”`

const voxelEditLead = `(?i)^(?:please,? |can you |could you )?`
const voxelEditTarget = ` (?:the )?voxel(?: grid)? (.+?) to ([0-9]+(?:\.[0-9]+)?) `

var voxelTurnRequest = regexp.MustCompile(voxelEditLead + `(?:turn|rotate)` + voxelEditTarget + `(?:degree|degrees)(?: clockwise)?[.!?]?$`)
var voxelSizeRequest = regexp.MustCompile(voxelEditLead + `(?:resize|set)` + voxelEditTarget + `(?:m|metres?|meters?) per cube[.!?]?$`)
var voxelEditOpening = regexp.MustCompile(voxelEditLead + `(?:turn|rotate|resize|set) (?:the )?voxel\b`)

// voxelCommand handles facts and exact placement edits on real voxel grids.
func (loop *rashLoop) voxelCommand(ctx context.Context, line string) bool {
	line = strings.Join(strings.Fields(line), " ")
	switch strings.TrimRight(strings.ToLower(line), ".?!") {
	case "describe the voxel grids", "describe voxel grids", "describe voxels", "what voxel grids are here", "what are the voxel dimensions", "show me the voxel grids":
		if _, err := loop.session.Refresh(); err != nil {
			fmt.Fprintln(loop.out, err)
		} else {
			loop.describeVoxels(loop.session.Document())
		}
		return true
	}
	if !voxelEditOpening.MatchString(line) {
		return false
	}
	matched := voxelTurnRequest.FindStringSubmatch(line)
	field := "turn"
	if matched == nil {
		matched, field = voxelSizeRequest.FindStringSubmatch(line), "size"
	}
	if matched == nil {
		fmt.Fprintln(loop.out, voxelExample)
		return true
	}
	value, err := strconv.ParseFloat(matched[2], 64)
	if err != nil {
		fmt.Fprintln(loop.out, "Give a finite numeric voxel heading or cube size.")
		return true
	}
	if field == "turn" && value > 360 {
		fmt.Fprintln(loop.out, "Give a voxel heading between 0 and 360 degrees clockwise.")
		return true
	}
	if field == "size" && value < 1e-6 {
		fmt.Fprintln(loop.out, "Give a cube size of at least a micrometre in metres per cube.")
		return true
	}
	if err := loop.changeVoxel(ctx, strings.Trim(matched[1], `"“”`), field, value, line); err != nil {
		fmt.Fprintln(loop.out, safeRashText(err.Error(), true))
	}
	return true
}

// describeVoxels lists authored voxel objects and their scene settings.
func (loop *rashLoop) describeVoxels(document *setdoc.Document) {
	world, err := voxelWorld(document)
	if err != nil {
		fmt.Fprintln(loop.out, safeRashText(err.Error(), true))
		return
	}
	grids := world.Voxels()
	if len(grids) == 0 {
		fmt.Fprintln(loop.out, "The working set has no voxel grids.")
		return
	}
	for _, part := range grids {
		dimensions := part.Dimensions()
		turn, _ := part.Turn()
		fmt.Fprintf(loop.out, "%s  %g east × %g north × %g up, %g m per cube, %g° clockwise\n",
			safeRashText(part.Name(), false), dimensions.X, dimensions.Z, dimensions.Y, part.CellSize(), turn)
		fmt.Fprintf(loop.out, "  Material %s · palette and cubes from %s\n",
			safeRashText(part.Material(), false), safeRashText(part.File(), false))
	}
}

// voxelWorld reads the set world containing the authored voxel objects.
func voxelWorld(document *setdoc.Document) (set.World, error) {
	read, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		return set.World{}, err
	}
	world, _ := read.World()
	return world, nil
}

// changeVoxel checks and applies one requested change to an existing voxel grid.
func (loop *rashLoop) changeVoxel(ctx context.Context, name, field string, value float64, words string) error {
	if _, err := loop.session.Refresh(); err != nil {
		return err
	}
	before := loop.session.Document()
	world, err := voxelWorld(before)
	if err != nil {
		return err
	}
	for _, part := range world.Voxels() {
		if part.Name() != name {
			continue
		}
		path, err := setdoc.NewPath("scene", "world", "voxels", part.Name(), field, "value")
		if err != nil {
			return err
		}
		prior, err := before.Number(path)
		if err != nil {
			return fmt.Errorf("voxel grid %q needs an authored %s quantity before Rash can change it", part.Name(), field)
		}
		note := fmt.Sprintf("at %g° clockwise", value)
		if field == "size" {
			note = fmt.Sprintf("%g m per cube", value)
		}
		if value == prior {
			fmt.Fprintf(loop.out, "%s is already %s. The working set is unchanged.\n", safeRashText(part.Name(), false), note)
			return nil
		}
		after, err := before.WithNumber(path, value)
		if err != nil {
			return err
		}
		line := fmt.Sprintf("%s is now %s", part.Name(), note)
		contract := "voxel-" + field
		turn, err := loop.session.ApplyCheckedChange(before.Hash(), words, contract, line, after, []string{path.String()})
		if err != nil {
			return err
		}
		loop.contract = contract
		if loop.pending != nil {
			loop.pending = nil
			fmt.Fprintln(loop.out, "Set aside the earlier sketch proposal.")
		}
		fmt.Fprintln(loop.out, safeRashText(line, false)+". Type undo to restore the prior value.")
		fmt.Fprintln(loop.out, turn.Report().Line())
		loop.outcome(ctx, turn)
		return nil
	}
	return fmt.Errorf("no voxel grid named %q. Ask “describe voxel grids” for the authored names", name)
}

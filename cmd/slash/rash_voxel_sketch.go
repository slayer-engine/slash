package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
	"github.com/slayer-engine/scrith/scene/voxel/vox"
)

var voxelWord = regexp.MustCompile(`(?i)\bvoxel(?:s|ized)?\b`)

// voxelRequest selects local, from-scratch sculpture authoring. The model
// designs the volume; Slash owns all file names, camera and scene wiring.
func (chat rashSession) voxelRequest(asked request) bool {
	return !chat.target.remote() && chat.target.service != rashMLX && asked.source == nil && asked.given == nil && voxelWord.MatchString(asked.words)
}

const carveInstruction = `Design the requested subject as a single Slayer voxel sculpture. Reply with one YAML carve specification. Do not include paths, scripts, scene settings or prose.
The grid uses integer dims [east, north, up], with each side from 1 to 64. Palette keys are UNQUOTED integers from 1 to 255. Each color is three sRGB bytes. Use up to 32 operations. Each fill or carve has exactly one shape. A fill needs a paint number. Boxes take min and max corners. Ellipsoids take centre and radii. Capsules take from, to and radius. A tube takes points and radius. Coordinates use grid cells, and z=0 is the floor. The camera looks from positive east, negative north, and above. Make the subject legible from this angle. Build the requested silhouette, opening or pattern using the order of the operations. Pick palette colors for the subject. Here is a complete example of a small raised round cap on a plinth:
dims: [20, 16, 16]
palette: {1: [54, 76, 91], 2: [208, 146, 72]}
ops:
  - fill: {box: {min: [2, 2, 0], max: [18, 14, 3]}, paint: 1}
  - fill: {ellipsoid: {centre: [10, 8, 5], radii: [6, 5, 5]}, paint: 2}
`

const voxelStudio = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: Voxel sculpture
  renderer: cpu
  setting: space
  light: none
  film: {width: 480, height: 360, wide: 41, rays: 2, exposure: 1}
  cameras:
    studio:
      location: {at: [1.8, -3.6, 1.45]}
      orientation: {look_at: [0, 0, 0]}
  world:
    materials:
      enamel: {colour: {srgb_linear: [0.65, 0.65, 0.65]}, source: eye}
    voxels:
      sculpture:
        file: sculpture.vox
        at: [0, 0, 0]
        size: {value: %.10g, unit: m}
        turn: {value: 0, unit: deg}
        material: enamel
        source: eye
    suns:
      key: {toward: [-1, -2, 3], colour: {srgb_linear: [1.4, 1.2, 1]}, source: eye}
      fill: {toward: [2, -1, 1], colour: {srgb_linear: [0.36, 0.41, 0.51]}, source: eye}
    sky:
      horizon: {srgb_linear: [0.075, 0.095, 0.12]}
      zenith: {srgb_linear: [0.13, 0.16, 0.21]}
      ground: {srgb_linear: [0.035, 0.04, 0.055]}
      source: eye
`

// sketchVoxels lets the local author repair a refused spec before creating
// the set. All three files are retained to make the result editable.
func (chat rashSession) sketchVoxels(ctx context.Context, asked request, out io.Writer) error {
	if err := chat.ready(ctx); err != nil {
		return err
	}
	if wantsVoxelArch(asked.words) {
		return chat.sketchVoxelArch(ctx, asked, out)
	}
	fmt.Fprintln(chat.out, "Designing a voxel sculpture with the local model…")
	prompt := asked.words
	stairs := wantsVoxelStairs(asked.words)
	instruction, readDesign := compactVoxelInstruction, readGenericVoxelDesign
	repair := "Return a corrected complete JSON solids plan."
	if strings.Contains(strings.ToLower(asked.words), "native carve yaml") {
		instruction, readDesign = carveInstruction+voxelStairsHint(asked.words), readVoxelDesign
		repair = "Return a corrected complete YAML spec."
	} else if stairs {
		instruction, readDesign = voxelTreadsInstruction, readVoxelTreads
		repair = "Return the complete corrected JSON tread design."
	}
	// Every pass returns or ends in the last attempt's refusal, so the
	// loop has no way out but a return.
	for attempt := 1; ; attempt++ {
		reply, err := chat.model.Complete(ctx, instruction, prompt)
		if err != nil {
			return err
		}
		spec, file, err := readDesign(reply)
		if err == nil {
			err = validateVoxelStairs(asked.words, file.Models[0])
		}
		if err == nil {
			path, err := chat.saveVoxelDesign(spec, file)
			if err != nil {
				return err
			}
			model := file.Models[0]
			fmt.Fprintf(chat.out, "Carved %d × %d × %d cells, %d filled. The carve spec and .vox file are beside the set.\n",
				model.Size[0], model.Size[1], model.Size[2], len(model.Voxels))
			if stairs {
				fmt.Fprintln(chat.out, "Slayer found a continuous run of supported treads at three or more heights.")
			}
			fmt.Fprintln(out, path)
			return chat.sketchPreview(ctx, path)
		}
		problem := trimmed(err.Error())
		fmt.Fprintf(chat.out, "Voxel design %d refused. %s\n", attempt, safeRashText(problem, false))
		if attempt == rashAttempts {
			return fmt.Errorf("the local model could not produce a drawable voxel sculpture: %w", err)
		}
		prompt = asked.words + "\nPrevious design:\n" + trimmedVoxelReply(reply) +
			"\nSlayer refused that design: " + trimmed(err.Error()) + "\n" + repair
	}
}

// trimmedVoxelReply keeps enough of a refused bounded plan for local repair.
func trimmedVoxelReply(reply string) string {
	const limit = 8192
	if len(reply) > limit {
		return strings.ToValidUTF8(reply[:limit], "")
	}
	return reply
}

// readVoxelDesign uses the native carve language. Interactive sketches have
// smaller work limits than an offline carve, including the per-cell tube walk.
func readVoxelDesign(reply string) ([]byte, vox.File, error) {
	raw := strings.TrimSpace(reply)
	if strings.HasPrefix(raw, "```") {
		_, body, found := strings.Cut(raw, "\n")
		if found && strings.HasSuffix(body, "```") {
			raw = strings.TrimSpace(strings.TrimSuffix(body, "```"))
		}
	}
	if len(raw) > 32<<10 {
		return nil, vox.File{}, fmt.Errorf("a sketch spec must fit in 32 KiB")
	}
	source := []byte(raw + "\n")
	spec, err := carve.Read(source)
	if err != nil {
		return nil, vox.File{}, err
	}
	if slices.Max(spec.Dims) > 64 || len(spec.Ops) > 32 {
		return nil, vox.File{}, fmt.Errorf("use at most 64 cells per side and 32 operations for an interactive sketch")
	}
	work := 0
	for _, op := range spec.Ops {
		shape := op.Fill
		if shape == nil {
			shape = op.Carve
		}
		work++
		if shape.Tube != nil {
			work += len(shape.Tube.Points) - 1
		}
	}
	if work*int(spec.Dims[0]*spec.Dims[1]*spec.Dims[2]) > 16_000_000 {
		return nil, vox.File{}, fmt.Errorf("simplify the tube or reduce the voxel dimensions for an interactive sketch")
	}
	file := spec.Carve()
	if len(file.Models[0].Voxels) == 0 {
		return nil, vox.File{}, fmt.Errorf("the carve leaves every cell empty")
	}
	return source, file, nil
}

// saveVoxelDesign publishes a set path only after the normal render reader
// resolves its actual .vox file. A partial attempt stays private and is removed.
func (chat rashSession) saveVoxelDesign(spec []byte, file vox.File) (string, error) {
	return chat.saveVoxelFiles(spec, file, nil)
}

// saveVoxelFiles writes the voxel geometry, carve source and design together.
func (chat rashSession) saveVoxelFiles(spec []byte, file vox.File, design []byte) (string, error) {
	data, err := file.Encode()
	if err != nil {
		return "", err
	}
	folder, err := newSessionFolder(chat.renders, "", chat.now)
	if err != nil {
		return "", err
	}
	size := file.Models[0].Size
	scene := fmt.Sprintf(voxelStudio, 1.8/float64(slices.Max(size[:])))
	files := map[string][]byte{"sculpture.carve.yaml": spec, "sculpture.vox": data, setFileName: []byte(scene)}
	if design != nil {
		files["sculpture.design.json"] = design
	}
	for name, content := range files {
		if err := sketchFiles.WriteFile(filepath.Join(folder, name), content, fileMode); err != nil {
			_ = sketchFiles.RemoveAll(folder)
			return "", err
		}
	}
	path := filepath.Join(folder, setFileName)
	if _, err := readRenderSource(path); err != nil {
		_ = sketchFiles.RemoveAll(folder)
		return "", err
	}
	return path, nil
}

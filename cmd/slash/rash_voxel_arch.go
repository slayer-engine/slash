package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
)

const voxelArchColors = "black|white|gray|grey|ivory|red|orange|yellow|gold|golden|green|blue|cyan|turquoise|teal|indigo|purple|violet|pink|brown|coral|silver"

var voxelArchSubject = regexp.MustCompile(`(?i)^\s*(?:(?:please[, ]+)?(?:(?:can|could|would) you )?(?:make|design|build|create|carve|render|sculpt|draw|show)(?: me)?\s+)?` +
	`(?:(?:a|an|the)\s+)?(?:(?:tall|wide|low|short|narrow|shallow|deep|broad|slender|squat|small|large|ice|stone|rounded|round|pointed|simple|elliptical|` + voxelArchColors + `)\s+)*` +
	`(?:voxel(?:ized)?\s+arch(?:way)?|arch(?:way)?\s+(?:made (?:of|from)|in)\s+voxels?)\b`)
var blockedArchOpening = regexp.MustCompile(`(?i)\b(?:no|without(?: a| an| any)?|closed)\s+(?:(?:through|visible)[ -])?(?:opening|aperture|hole)s?\b`)
var archColorWord = regexp.MustCompile(`(?i)\b(?:` + voxelArchColors + `)\b`)

// wantsVoxelArch recognizes a supported arch layout request in the voxel authoring mode.
func wantsVoxelArch(words string) bool {
	return voxelArchSubject.MatchString(words) && !blockedArchOpening.MatchString(words)
}

// voxelArchContrast checks for requested material contrast between supports and arch.
func voxelArchContrast(words string) bool {
	if !dispatch.Mentions(words, "pillar", "pillars", "column", "columns") ||
		dispatch.Mentions(words, "same color", "same colour", "monochrome") {
		return false
	}
	if dispatch.Mentions(words, "contrasting", "different colors", "different colours") {
		return true
	}
	colors := map[string]bool{}
	aliases := map[string]string{"golden": "gold", "grey": "gray", "violet": "purple"}
	for _, word := range archColorWord.FindAllString(strings.ToLower(words), -1) {
		if name := aliases[word]; name != "" {
			word = name
		}
		colors[word] = true
	}
	return len(colors) > 1
}

const voxelArchInstruction = `Choose a compact voxel arch design from the request. Return one JSON object with exactly four keys and no other text.
grid is [outer_width, north_south_depth, outer_height]. Width and height are integers 16 to 48. Depth is 3 to 16.
opening is [clear_width, straight_height, crown_rise]. Clear width leaves two pillars of at least three cells each. Make it at least 6 and at least half the depth plus 3. Straight height is at least 4. Crown rise is 2 to 12. For a solid roof, straight_height + crown_rise must be at most outer_height minus 2. Choose width, height and curvature to fit the request.
arch_rgb is [red,green,blue] for the arched crown. pillar_rgb is [red,green,blue] for both pillars. Channels are integer sRGB bytes 0 to 255. Match each requested material or color. Use distinct RGB triples for contrasting materials or colors. Slayer builds the geometry, so give only the four triples.
The JSON has this shape: {"grid":[26,8,28],"opening":[14,15,8],"arch_rgb":[169,117,93],"pillar_rgb":[93,136,127]}.`

// voxelArchDesign is the whole model-authored contract. Indices follow the
// prompt and represent dimensions in cells and colors in integer sRGB.
type voxelArchDesign struct {
	Grid      [3]int `json:"grid"`
	Opening   [3]int `json:"opening"`
	ArchRGB   [3]int `json:"arch_rgb"`
	PillarRGB [3]int `json:"pillar_rgb"`
}

// readVoxelArch decodes and checks an authored voxel arch plan.
func readVoxelArch(reply string, contrast bool) (voxelArchDesign, error) {
	var design voxelArchDesign
	const limit = 2048
	if len(reply) > limit {
		return design, fmt.Errorf("return one JSON design within %d bytes", limit)
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(reply)))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return design, fmt.Errorf("return one JSON object with grid, opening, arch_rgb and pillar_rgb")
	}
	fields, err := authorFields(decoder)
	if err != nil || len(fields) != 4 {
		return design, fmt.Errorf("return one JSON object containing only grid, opening, arch_rgb and pillar_rgb once each")
	}
	for _, field := range []struct {
		name string
		ints *[3]int
	}{
		{"grid", &design.Grid}, {"opening", &design.Opening},
		{"arch_rgb", &design.ArchRGB}, {"pillar_rgb", &design.PillarRGB},
	} {
		var values []*int
		if json.Unmarshal(fields[field.name], &values) != nil || len(values) != 3 {
			return design, fmt.Errorf("%s must contain exactly three integers", field.name)
		}
		for index, value := range values {
			if value == nil {
				return design, fmt.Errorf("%s must contain exactly three integers", field.name)
			}
			field.ints[index] = *value
		}
	}
	return design, design.check(contrast)
}

// check checks the grid, arch dimensions and requested contrast constraints.
func (design voxelArchDesign) check(contrast bool) error {
	width, depth, height := design.Grid[0], design.Grid[1], design.Grid[2]
	opening, straight, rise := design.Opening[0], design.Opening[1], design.Opening[2]
	switch {
	case width < 16 || width > 48 || height < 16 || height > 48 || depth < 3 || depth > 16:
		return fmt.Errorf("grid width and height must be 16 to 48 and depth 3 to 16")
	case opening < max(6, depth/2+3) || opening > width-6:
		return fmt.Errorf("the opening must clear the depth and leave both pillars at least three cells wide")
	case straight < 4 || straight > height || rise < 2 || rise > 12:
		return fmt.Errorf("use a straight opening height of at least 4 and a crown rise of 2 to 12")
	case height-straight-rise < 2:
		return fmt.Errorf("the roof needs two cells: with grid height %d and crown rise %d, set the straight height to %d or less; you gave %d", height, rise, height-rise-2, straight)
	case contrast && design.ArchRGB == design.PillarRGB:
		return fmt.Errorf("the request calls for distinct arch and pillar colors")
	}
	for _, rgb := range [][3]int{design.ArchRGB, design.PillarRGB} {
		for _, channel := range rgb {
			if channel < 0 || channel > 255 {
				return fmt.Errorf("each color channel must be an integer from 0 to 255")
			}
		}
	}
	return nil
}

// sketchVoxelArch requests a bounded voxel arch study and checks the result.
func (chat rashSession) sketchVoxelArch(ctx context.Context, asked request, out io.Writer) error {
	fmt.Fprintln(chat.out, "Choosing voxel arch dimensions and colors with the local model…")
	prompt := asked.words
	contrast := voxelArchContrast(asked.words)
	// The last attempt returns whatever it finds, so the loop never ends.
	for attempt := 1; ; attempt++ {
		answer, err := chat.model.Complete(ctx, voxelArchInstruction, prompt)
		if err != nil {
			return err
		}
		design, err := readVoxelArch(answer, contrast)
		if err == nil {
			return chat.finishVoxelArch(ctx, design, out)
		}
		fmt.Fprintf(chat.out, "Voxel arch design %d refused. %s\n", attempt, safeRashText(err.Error(), false))
		if attempt == rashAttempts {
			return fmt.Errorf("the local model could not choose valid voxel arch parameters: %w", err)
		}
		prompt = asked.words + "\nPrevious design:\n" + trimmedVoxelReply(answer) +
			"\nSlayer refused that design. " + err.Error() + "\nReturn a corrected JSON object."
	}
}

// finishVoxelArch constructs and saves the checked arch geometry and scene.
func (chat rashSession) finishVoxelArch(ctx context.Context, design voxelArchDesign, out io.Writer) error {
	spec, file, err := compileVoxelArch(design)
	if err != nil {
		return err
	}
	// The design is integers and arrays of them, which always marshal.
	parameters, _ := json.MarshalIndent(design, "", "  ")
	path, err := chat.saveVoxelFiles(spec, file, append(parameters, '\n'))
	if err != nil {
		return err
	}
	fmt.Fprintf(chat.out, "Model design  %d × %d × %d cells, opening %d wide, straight height %d, crown rise %d. Arch RGB %v. Pillar RGB %v.\n",
		design.Grid[0], design.Grid[1], design.Grid[2],
		design.Opening[0], design.Opening[1], design.Opening[2], design.ArchRGB, design.PillarRGB)
	fmt.Fprintln(chat.out, "Slayer carved the native grid and verified the through-opening, two supports, roof and both paints.")
	fmt.Fprintln(out, path)
	return chat.sketchPreview(ctx, path)
}

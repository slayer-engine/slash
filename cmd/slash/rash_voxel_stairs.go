package main

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/slayer-engine/scrith/scene/voxel/vox"
)

var voxelStairSubject = regexp.MustCompile(`\b(?:staircase|stairway|stairs|steps)\b`)
var shortVoxelStair = regexp.MustCompile(`\b(?:1|2|one|two)(?: (?:blue|red|green|black|white|stone|wooden|small|wide|voxel|voxelized)){0,3} (?:step|steps|stairs|tread|treads|tier|tiers)\b`)

var voxelStairPaints = strings.Fields(
	"blue red green black white orange yellow purple violet golden gold brown pink cyan teal navy grey gray ivory silver")

var voxelStairPositions = strings.Fields("lowest middle highest bottom top lower upper first second third")

// A sole stair brief can name ordinary stair geometry and finishes. Other
// nouns and compound instructions stay with the general sculpture route.
var voxelStairWords = strings.Fields(
	"please can could would you make build create design carve draw render sculpt show a an the me i want " +
		"voxel voxels voxelized voxelised sculpture sculpted sketch model of in from using made " +
		"staircase stairway stair stairs step steps tread treads riser risers flight set tier tiers tiered " +
		"use for distinct different color colors colored colour colours coloured paint paints shades native yaml " +
		"dark light bright stone granite slate marble brick wooden wood steel " +
		"painted plain solid small large tall short low high long wide narrow steep gentle crisp clear " +
		"shallow straight simple chunky broad even horizontal ascending descending rising falling " +
		"to toward towards facing going up down east west north south left right with at least exactly that " +
		"one two three four five six seven eight nine ten eleven twelve")

// wantsVoxelStairs identifies staircase geometry requests in the brief.
func wantsVoxelStairs(words string) bool {
	tokens := strings.FieldsFunc(strings.ToLower(words), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	normalized := strings.Join(tokens, " ")
	if !voxelStairSubject.MatchString(normalized) || shortVoxelStair.MatchString(normalized) {
		return false
	}
	voxel := false
	for index, token := range tokens {
		switch token {
		case "voxel", "voxels", "voxelized", "voxelised":
			voxel = true
		case "and":
			// Permit paint lists without accepting a second subject.
			if index == 0 ||
				!slices.Contains(voxelStairPaints, tokens[index-1]) ||
				!stairColorClause(tokens[index+1:]) {
				return false
			}
			continue
		}
		if !slices.Contains(voxelStairWords, token) && !slices.Contains(voxelStairPaints, token) &&
			!slices.Contains(voxelStairPositions, token) {
			if _, err := strconv.Atoi(token); err != nil {
				return false
			}
		}
	}
	return voxel
}

// stairColorClause recognizes a clause about painting existing stair parts.
func stairColorClause(tokens []string) bool {
	if len(tokens) > 0 && tokens[0] == "the" {
		tokens = tokens[1:]
	}
	if len(tokens) > 0 && slices.Contains(voxelStairPositions, tokens[0]) {
		tokens = tokens[1:]
	}
	return len(tokens) > 0 && slices.Contains(voxelStairPaints, tokens[0])
}

const voxelStairsAdvice = "Build the run along east (X) or north (Y) with at least three ascending tread heights such as 2, 4, and 6. " +
	"Use neighboring solid boxes from a common base with the same sideways width at each height. Keep the tread tops horizontal and the upper tiers within that width."

// voxelStairsHint returns staircase structure guidance when the brief requests it.
func voxelStairsHint(words string) string {
	if !wantsVoxelStairs(words) {
		return ""
	}
	return "\n" + voxelStairsAdvice
}

// validateVoxelStairs checks occupied geometry. Color changes inside a box
// do not affect the tread profile.
func validateVoxelStairs(words string, model vox.Model) error {
	if !wantsVoxelStairs(words) {
		return nil
	}
	if levels := voxelStairLevels(model); levels != nil &&
		(stairRun(levels, model.Size[0], model.Size[1], false) ||
			stairRun(levels, model.Size[1], model.Size[0], true)) {
		return nil
	}
	return errors.New("the voxel grid does not show a continuous staircase. " + strings.TrimSuffix(voxelStairsAdvice, "."))
}

type voxelStairStack struct {
	voxels            [4]uint64
	lowest, top, size int
}

// voxelStairLevels returns positive heights for columns solid from the
// common floor, zero for empty columns, and -1 for unsupported columns.
func voxelStairLevels(model vox.Model) []int {
	for _, side := range model.Size {
		if side <= 0 || side > 256 {
			return nil
		}
	}
	width, depth, floor := model.Size[0], model.Size[1], model.Size[2]
	stacks := make([]voxelStairStack, width*depth)
	for _, cell := range model.Voxels {
		x, y, z := int(cell.X), int(cell.Y), int(cell.Z)
		if x >= width || y >= depth || z >= model.Size[2] || cell.Paint == 0 {
			return nil
		}
		stack := &stacks[x+width*y]
		word, bit := z/64, uint64(1)<<(z%64)
		if stack.voxels[word]&bit != 0 {
			continue
		}
		stack.voxels[word] |= bit
		if stack.size == 0 || z < stack.lowest {
			stack.lowest = z
		}
		stack.top = max(stack.top, z)
		stack.size++
		floor = min(floor, z)
	}
	levels := make([]int, len(stacks))
	for index, stack := range stacks {
		if stack.size == 0 {
			continue
		}
		levels[index] = -1
		if stack.lowest == floor && stack.size == stack.top-floor+1 {
			levels[index] = stack.size
		}
	}
	return levels
}

// stairRun finds one profile that repeats across an appreciable part of
// the occupied cross-section. Swapping the axes tests north instead of east.
func stairRun(levels []int, length, width int, alongY bool) bool {
	var previous []int
	occupied, adjacent, widest := 0, 0, 0
	for cross := range width {
		profile := make([]int, length)
		for along := range length {
			index := along + length*cross
			if alongY {
				index = cross + width*along
			}
			profile[along] = levels[index]
		}
		if !slices.ContainsFunc(profile, func(height int) bool { return height != 0 }) {
			adjacent, previous = 0, nil
			continue
		}
		occupied++
		if !monotoneVoxelTreads(profile) {
			adjacent, previous = 0, nil
			continue
		}
		if !slices.Equal(profile, previous) {
			adjacent = 0
		}
		adjacent++
		widest = max(widest, adjacent)
		previous = profile
	}
	return widest >= max(2, (occupied+2)/3)
}

// monotoneVoxelTreads checks that occupied step heights form a continuous monotone profile.
func monotoneVoxelTreads(profile []int) bool {
	for len(profile) > 0 && profile[0] == 0 {
		profile = profile[1:]
	}
	for len(profile) > 0 && profile[len(profile)-1] == 0 {
		profile = profile[:len(profile)-1]
	}
	if len(profile) < 3 || profile[0] <= 0 {
		return false
	}
	levels, direction := 1, 0
	for index, height := range profile[1:] {
		change := cmp.Compare(height, profile[index])
		if height <= 0 || (change != 0 && direction != 0 && change != direction) {
			return false
		}
		if change != 0 {
			levels++
			direction = change
		}
	}
	return levels >= 3
}

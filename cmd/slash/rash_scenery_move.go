package main

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/slayer-engine/slash/rash/setdoc"
)

const sceneryMoveCheckpoint = "native-scenery-translation"

var scenicMoveOpening = regexp.MustCompile(
	`^(?:(?:please|(?:can|could|would) you) )*move (?:the )?`,
)
var scenicMoveMeasure = regexp.MustCompile(
	`^(?:by )?(` + machineNumber + `) *(?:m|metres?|meters?) (?:to the )?(east|west|north|south)$`,
)

type sceneryMove struct {
	name, direction string
	distance        float64
}

// proposeSceneryMove checks one named group against its authored plan, then
// uses the same assessed pending revision and preview as a native view edit.
func (loop *rashLoop) proposeSceneryMove(ctx context.Context, asked request) (bool, error) {
	words := strings.TrimRight(asked.words, " .!?")
	line := strings.Join(strings.Fields(words), " ")
	line = strings.ToLower(line)
	opening := scenicMoveOpening.FindString(line)
	if opening == "" {
		return false, nil
	}
	started := time.Now()
	authored, names, err := readSceneryOrigin(asked.source.Name())
	if authored == nil || err != nil {
		return err != nil, err
	}
	target, tail, _ := strings.Cut(strings.TrimPrefix(line, opening), " ")
	name, err := resolveSceneryMoveName(target, names)
	if err != nil {
		return true, err
	}
	if name == "" {
		if target == "camera" || target == "light" || target == "view" {
			return false, nil
		}
		return true, fmt.Errorf("choose one exact scenery element name from %s", strings.Join(names, ", "))
	}
	move, err := readSceneryMove(name, tail)
	if err != nil {
		return true, err
	}
	candidate, parts, err := translateSceneryGroup(authored, asked.source, move)
	if err != nil {
		return true, err
	}
	pending, err := loop.session.PrepareRevision(asked.source.Hash(), asked.words, sceneryMoveCheckpoint,
		candidate.Bytes(), time.Since(started))
	if err != nil {
		return true, err
	}
	loop.pending = pending
	unit := "metres"
	if move.distance == 1 {
		unit = "metre"
	}
	loop.rashMessage(roleStatus, fmt.Sprintf("Proposed moving %s %g %s %s as one group of %d native parts.",
		move.name, move.distance, unit, move.direction, parts))
	loop.drawProposedView(ctx, candidate, "scenery-move")
	fmt.Fprintln(loop.out, "Type accept to use this move or discard to drop the proposal.")
	return true, nil
}

// resolveSceneryMoveName selects an exact or unambiguous group name for movement.
func resolveSceneryMoveName(target string, names []string) (string, error) {
	if slices.Contains(names, target) {
		return target, nil
	}
	var matches []string
	for _, name := range names {
		if slices.Contains(strings.Split(name, "-"), target) {
			matches = append(matches, name)
		}
	}
	switch len(matches) {
	case 0:
		return "", nil
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%q refers to several scenery elements. Choose %s", target, strings.Join(matches, " or "))
	}
}

// readSceneryMove parses a named group movement and its distance and direction.
func readSceneryMove(name, tail string) (sceneryMove, error) {
	match := scenicMoveMeasure.FindStringSubmatch(tail)
	if match != nil {
		distance, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			count, whole := parseMachineCount(match[1])
			if whole {
				distance = float64(count)
			}
		}
		if distance > 0 && !math.IsInf(distance, 0) {
			return sceneryMove{name: name, direction: match[2], distance: distance}, nil
		}
	}
	return sceneryMove{}, fmt.Errorf("give one positive metric distance and a compass direction. Try “move %s 2 metres west”", name)
}

// axisAndOffset converts a movement to its coordinate axis and signed offset.
func (move sceneryMove) axisAndOffset() (int, float64) {
	axis, distance := 0, move.distance
	if move.direction == "north" || move.direction == "south" {
		axis = 1
	}
	if move.direction == "west" || move.direction == "south" {
		distance = -distance
	}
	return axis, distance
}

// translateSceneryGroup translates the checked group while preserving other parts of the document.
func translateSceneryGroup(authored, current *setdoc.Document, move sceneryMove) (*setdoc.Document, int, error) {
	paths, err := sceneryGroupPaths(authored, move.name)
	if err != nil {
		return nil, 0, err
	}
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("the original scenery has no verified parts for %q", move.name)
	}
	if err := checkSceneryGroup(authored, current, move.name, paths); err != nil {
		return nil, 0, err
	}
	axis, offset := move.axisAndOffset()
	changes, err := sceneryCoordinateChanges(authored, current, paths, axis, offset)
	if err != nil {
		return nil, 0, err
	}
	candidate, err := current.WithSequenceNumbers(changes)
	if err != nil {
		return nil, 0, err
	}
	// checkSceneryGroup read current and WithSequenceNumbers wrote only
	// numbers, so both read and Changed cannot fail; were it to, the empty
	// answer is refused just below as unexpected scenery.
	changed, _ := current.Changed(candidate)
	for index, path := range paths {
		if len(changed) != len(paths) || changed[index] != path.String() {
			return nil, 0, fmt.Errorf("the proposed move changed unexpected scenery")
		}
	}
	return candidate, len(paths), nil
}

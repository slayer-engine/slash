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

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

var cameraSlideWords = regexp.MustCompile(`(?i)^(?:move|slide|shift) (?:the )?camera (?:by )?(` + machineNumber + `) *(?:m|metres?|meters?) (?:to the )?(left|right)$`)

// cameraSlideCommand recognizes an explicit camera translation request.
func (loop *rashLoop) cameraSlideCommand(ctx context.Context, words string) bool {
	line := cameraInstruction(words)
	line = detailPoliteness.ReplaceAllString(line, "")
	parts := cameraSlideWords.FindStringSubmatch(line)
	if parts == nil {
		return false
	}
	distance, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		if count, ok := parseMachineCount(parts[1]); ok {
			distance = float64(count)
		}
	}
	direction := strings.ToLower(parts[2])
	if err := loop.proposeCameraSlide(ctx, words, distance, direction); err != nil {
		loop.rashMessage(roleError, err.Error())
	}
	return true
}

// proposeCameraSlide constructs and checks a camera translation in the requested direction.
func (loop *rashLoop) proposeCameraSlide(ctx context.Context, words string, distance float64, direction string) error {
	if !(distance > 0 && distance <= 10000) {
		return fmt.Errorf("give one positive camera slide distance up to 10000 metres")
	}
	if loop.pending != nil {
		return fmt.Errorf("type accept or discard on the current proposal before moving the camera")
	}
	start := time.Now()
	if _, err := loop.session.Refresh(); err != nil {
		return err
	}
	source := loop.session.Document()
	candidate, name, err := slideCamera(source, distance, direction)
	if err != nil {
		return err
	}
	pending, err := loop.session.PrepareRevision(source.Hash(), words, "camera-lateral-slide", candidate.Bytes(), time.Since(start))
	if err != nil {
		return err
	}
	loop.pending = pending
	loop.rashMessage(roleStatus, fmt.Sprintf("Proposed sliding %s %g m %s. Height, aim direction and lens stay fixed.", name, distance, direction))
	loop.drawProposedView(ctx, candidate, "camera-slide")
	fmt.Fprintln(loop.out, "Type accept to keep this camera position or discard to drop the proposal.")
	return nil
}

// Slide in the horizontal plane of the current view. Move its target by
// the same offset so a later framing request can adjust aim independently.
func slideCamera(source *setdoc.Document, distance float64, direction string) (*setdoc.Document, string, error) {
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		return nil, "", err
	}
	names := scene.Cameras()
	if len(names) == 0 {
		return nil, "", fmt.Errorf("the set needs an authored camera to slide")
	}
	name := names[0]
	before := nativeRasterAt(scene, name)
	if before == nil {
		return nil, "", fmt.Errorf("%s needs a static rectilinear camera in a metre scene for a checked slide", name)
	}
	at, _ := setdoc.NewPath("scene", "cameras", name, "location", "at")
	focus, _ := setdoc.NewPath("scene", "cameras", name, "orientation", "look_at")
	eye := before.eye
	forward := eye.Forward()
	right := forward.Cross(maths.YAxis)
	if right.Len() < 1e-8 {
		return nil, "", fmt.Errorf("the camera's vertical aim gives no horizontal left or right")
	}
	if direction == "left" {
		distance = -distance
	}
	delta := right.Unit().Scale(distance)
	var edits []setdoc.SequenceNumberChange
	for _, path := range []*setdoc.Path{at, focus} {
		point, err := source.SequenceNumbers(path)
		if err != nil || len(point) != 3 {
			return nil, "", fmt.Errorf("%s needs an authored static eye and target to slide", name)
		}
		edits = append(edits, setdoc.SequenceNumberChange{Path: path, Index: 0, Value: point[0] + delta.X},
			setdoc.SequenceNumberChange{Path: path, Index: 1, Value: point[1] - delta.Z})
	}
	candidate, err := source.WithSequenceNumbers(edits)
	if err != nil {
		return nil, "", err
	}
	changes, err := source.Changed(candidate)
	if err != nil || !slices.Equal(changes, []string{at.String(), focus.String()}) {
		return nil, "", fmt.Errorf("the slide could not stay within the active camera's eye and target")
	}
	checked, err := set.Read(candidate.Name(), candidate.Bytes())
	if err != nil {
		return nil, "", err
	}
	after := nativeRasterAt(checked, name)
	if after == nil || after.eye.Origin.Sub(eye.Origin.Add(delta)).Len() > 1e-8 ||
		after.eye.Forward().Sub(forward).Len() > 1e-8 ||
		math.Abs(after.horizontal-before.horizontal) > 1e-8 {
		return nil, "", fmt.Errorf("the checked camera did not preserve height, direction and optics")
	}
	return candidate, name, nil
}

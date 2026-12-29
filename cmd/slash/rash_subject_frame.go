package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/session/placement"
	"github.com/slayer-engine/slayer/set"
)

const subjectFrameCheckpoint = "full-subject-framing"
const subjectFramePadding = 0.025

var (
	fullFrameWords   = regexp.MustCompile(`(?i)^(keep|fit|frame|show|get|put) (?:all of )?(?:the )?(?:(whole|entire|full) )?(.+?) (?:fully )?(?:in|inside|within) (?:the )?(?:frame|shot|view|picture)\b(.*)$`)
	fullFrameShort   = regexp.MustCompile(`(?i)^frame (?:all of )?(?:the )?(?:whole|entire|full) (.+)$`)
	frameReflection  = regexp.MustCompile(`(?i) (?:and|with) (?:all of )?(?:(?:its|the) )?reflection$`)
	frameConstraints = regexp.MustCompile(`(?i)^(?:\s*[,;]?\s*(?:and |while |but )?(?:without changing|keeping|keep|preserving|preserve|do not change|don't change|same) (?:the |its |current )?(?:(?:current |camera )?(?:lens|focal length|field of view|fov|aim|target|look direction|eye|position|height|name)))+$`)
	frameWiden       = regexp.MustCompile(`(?i)[ ,]*(?:(?:and|or) )?(?:you may |allow me to )?widen (?:the )?lens if needed$`)
)

type subjectFrameRequest struct {
	name, constraint                       string
	reflection, fixedAim, fixedLens, widen bool
}

// parseSubjectFrame recognizes a subject framing operation and its requested target.
func parseSubjectFrame(words string) (subjectFrameRequest, bool) {
	line := cameraInstruction(words)
	line = detailPoliteness.ReplaceAllString(line, "")
	subject, tail := "", ""
	if parts := fullFrameWords.FindStringSubmatch(line); parts != nil {
		subject, tail = parts[3], strings.TrimSpace(parts[4])
		// Leave ordinary reframing with no full-subject requirement to the
		// authored-camera selector.
		if parts[2] == "" && !frameReflection.MatchString(subject) &&
			!strings.EqualFold(parts[1], "fit") && !strings.Contains(strings.ToLower(line), "fully") &&
			!strings.Contains(strings.ToLower(line), "all of ") {
			return subjectFrameRequest{}, false
		}
	} else if parts := fullFrameShort.FindStringSubmatch(line); parts != nil {
		subject = parts[1]
	} else {
		return subjectFrameRequest{}, false
	}
	widen := frameWiden.MatchString(tail)
	tail = strings.TrimSpace(frameWiden.ReplaceAllString(tail, ""))
	lower := detailLabel(tail)
	return subjectFrameRequest{
		name:       strings.TrimSpace(frameReflection.ReplaceAllString(subject, "")),
		constraint: tail, reflection: frameReflection.MatchString(subject), widen: widen,
		fixedAim: strings.Contains(lower, "aim") || strings.Contains(lower, "target") || strings.Contains(lower, "look direction"),
		fixedLens: strings.Contains(lower, "lens") || strings.Contains(lower, "focal length") ||
			strings.Contains(lower, "field of view") || strings.Contains(lower, "fov"),
	}, true
}

type subjectFrameMargins struct {
	Edges  *[4]float64 `json:"left_right_top_bottom_fractions,omitempty"`
	Behind int         `json:"corners_behind_camera"`
}

// clearance reports the smallest frame margin when all points are in front of the eye.
func (m subjectFrameMargins) clearance() float64 {
	if m.Edges == nil || m.Behind != 0 {
		return math.Inf(-1)
	}
	return min(m.Edges[0], m.Edges[1], m.Edges[2], m.Edges[3])
}

type measuredSubjectFrame struct {
	Subject    subjectFrameMargins  `json:"subject"`
	Reflection *subjectFrameMargins `json:"mean_water_reflection,omitempty"`
}

type subjectFrameReceipt struct {
	Subject, Camera string
	Before, After   measuredSubjectFrame
	BeforeWide      float64  `json:"before_horizontal_degrees"`
	AfterWide       float64  `json:"after_horizontal_degrees"`
	Water           *float64 `json:"mean_water_up_metres,omitempty"`
	Changed         []string `json:"changed_paths"`
	Measurement     string   `json:"measurement"`
}

// subjectFrameCommand dispatches a recognized subject framing request.
func (loop *rashLoop) subjectFrameCommand(ctx context.Context, words string) bool {
	ask, handled := parseSubjectFrame(words)
	if !handled {
		return false
	}
	if err := loop.proposeSubjectFrame(ctx, words, ask); err != nil {
		loop.rashMessage(roleError, err.Error())
	}
	return true
}

// proposeSubjectFrame checks the framing change and records it through the edit session.
func (loop *rashLoop) proposeSubjectFrame(ctx context.Context, words string, ask subjectFrameRequest) error {
	if ask.constraint != "" && !frameConstraints.MatchString(ask.constraint) {
		return fmt.Errorf("name any fixed camera aim or lens explicitly, or ask to fit one subject in the active view")
	}
	if loop.pending != nil {
		return fmt.Errorf("type accept or discard on the current proposal before fitting the frame")
	}
	started := time.Now()
	if _, err := loop.session.Refresh(); err != nil {
		return err
	}
	source := loop.session.Document()
	candidate, receipt, err := fitSubjectFrame(source, ask)
	if err != nil {
		return err
	}
	if candidate == source {
		loop.rashMessage(roleStatus, fmt.Sprintf("%s already fits the %s camera. %s",
			receipt.Subject, receipt.Camera, subjectFrameReadout(receipt.After)))
		return nil
	}
	pending, err := loop.session.PrepareRevision(source.Hash(), words, subjectFrameCheckpoint, candidate.Bytes(), time.Since(started))
	if err != nil {
		return err
	}
	record := filepath.Join(loop.folder, fmt.Sprintf("full-frame-%d.json", loop.shows+1))
	// Marshal cannot fail here. A non-finite extent is refused before the
	// receipt, a non-finite margin is set aside as behind the eye, and the
	// set reader refuses a scene that writes a non-finite number.
	raw, _ := json.MarshalIndent(receipt, "", "  ")
	if err := os.WriteFile(record, append(raw, '\n'), fileMode); err != nil {
		return err
	}
	loop.pending = pending
	change := "Aim adjusted"
	if receipt.BeforeWide != receipt.AfterWide {
		change = fmt.Sprintf("Lens widened %.1f° → %.1f°", receipt.BeforeWide, receipt.AfterWide)
		if len(receipt.Changed) == 2 {
			change = "Aim adjusted and " + strings.ToLower(change)
		}
	}
	loop.rashMessage(roleStatus, fmt.Sprintf("Checked full framing for %s in %s. %s. Camera position kept.", receipt.Subject, receipt.Camera, change))
	loop.rashMessage(roleMarker, "Before  "+subjectFrameReadout(receipt.Before))
	loop.rashMessage(roleMarker, "After   "+subjectFrameReadout(receipt.After))
	if ask.reflection {
		loop.rashMessage(roleMarker, "The reflection margins use mean water. Check the preview for waves and anything in front of it.")
	}
	fmt.Fprintln(loop.out, "Framing receipt", record)
	loop.drawProposedView(ctx, candidate, "full-frame")
	fmt.Fprintln(loop.out, "Type accept to keep this framing or discard to drop the proposal.")
	return nil
}

// subjectFrameReadout formats measured screen margins for the subject and its reflection.
func subjectFrameReadout(frame measuredSubjectFrame) string {
	text := func(m subjectFrameMargins) string {
		if m.Behind != 0 {
			return fmt.Sprintf("%d corners behind camera", m.Behind)
		}
		return fmt.Sprintf("%.1f%% minimum edge margin", 100*m.clearance())
	}
	line := "Subject " + text(frame.Subject)
	if frame.Reflection != nil {
		line += ". Mean-water reflection " + text(*frame.Reflection)
	}
	return line
}

// matchingFrameThing resolves one authored placement for framing by name.
func matchingFrameThing(scene set.Set, name string) (set.Thing, error) {
	all := scene.Things()
	target := detailLabel(name)
	var matches []set.Thing
	for _, thing := range all {
		if detailLabel(thing.Name()) == target {
			return thing, nil
		}
		if frameNameMatches(target, thing.Name()) || frameNameMatches(target, thing.Recipe()) ||
			frameNameMatches(target, thing.Kind()) {
			matches = append(matches, thing)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return set.Thing{}, fmt.Errorf("no authored native subject matches %q. Give its exact placement name", name)
	default:
		names := make([]string, 0, min(8, len(matches)))
		for _, thing := range matches[:cap(names)] {
			names = append(names, thing.Name())
		}
		return set.Thing{}, fmt.Errorf("%q matches several subjects. Choose %s", name, strings.Join(names, ", "))
	}
}

// frameNameMatches checks a normalized label against the requested subject name.
func frameNameMatches(target, label string) bool {
	label = detailLabel(label)
	if target == "" || label == "" {
		return false
	}
	if strings.Contains(" "+label+" ", " "+target+" ") {
		return true
	}
	// A compound noun can carry the requested last word, as in floatplane.
	return len(target) >= 5 && !strings.Contains(target, " ") && strings.HasSuffix(label, target)
}

// placedFrameCorners computes the checked world-space bounds of the authored subject.
func placedFrameCorners(scene set.Set, source *setdoc.Document, thing set.Thing) ([]maths.Vec, error) {
	_, static := thing.Position()
	spin, _ := setdoc.NewPath("scene", "set", "things", thing.Name(), "part-spin")
	if !static || thing.Body() != "" || source.Has(spin) {
		return nil, fmt.Errorf("%s needs an explicit static metre position for measured framing", thing.Name())
	}
	var kind manufacture.Kind
	var err error
	if recipe, ok := scene.Recipe(thing.Recipe()); ok {
		// Authored vehicle recipes reach manufacture.ReadVehicleProfile in
		// set.Read and Construction retains that exact checked profile.
		var row *manufacture.Kind
		row, err = recipe.Construction()
		if err == nil {
			kind = *row
		}
	} else {
		kind, err = manufacture.KindNamed(thing.Kind())
	}
	if err != nil || manufacture.Deforms(kind) {
		return nil, fmt.Errorf("%s has no verified static native bounds for framing", thing.Name())
	}
	box, err := kindExtents.Extent(kind, scene.Seed(), int(thing.Seed()))
	if err != nil || !finiteFrameBox(box) {
		return nil, fmt.Errorf("%s has no finite native extent for framing", thing.Name())
	}
	if _, facing := thing.Heading(); !facing {
		// Named objects may acquire a seeded yaw at draw time. Enclose every
		// possible yaw unless the source gives its exact heading.
		r := math.Hypot(max(math.Abs(box.Min.X), math.Abs(box.Max.X)),
			max(math.Abs(box.Min.Z), math.Abs(box.Max.Z)))
		box.Min.X, box.Min.Z, box.Max.X, box.Max.Z = -r, -r, r, r
	}
	pose := placement.SpaceAt(thing)
	points := make([]maths.Vec, 0, 8)
	for _, x := range []float64{box.Min.X, box.Max.X} {
		for _, y := range []float64{box.Min.Y, box.Max.Y} {
			for _, z := range []float64{box.Min.Z, box.Max.Z} {
				points = append(points, pose.Out(maths.V(x, y, z)))
			}
		}
	}
	return points, nil
}

// finiteFrameBox checks that the framing bounds have finite coordinates in order.
func finiteFrameBox(box maths.Box) bool {
	for _, n := range []float64{box.Min.X, box.Min.Y, box.Min.Z, box.Max.X, box.Max.Y, box.Max.Z} {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return false
		}
	}
	return box.Min.X <= box.Max.X && box.Min.Y <= box.Max.Y && box.Min.Z <= box.Max.Z
}

// reflectionFrameCorners reflects subject corners across the applicable water surface.
func reflectionFrameCorners(scene set.Set, eye maths.Vec, points []maths.Vec) ([]maths.Vec, *float64, error) {
	world, _ := scene.World()
	ocean, ok := world.OceanSurface()
	if !ok {
		return nil, nil, fmt.Errorf("the scene has no authored ocean mean to measure a reflection against")
	}
	middle := ocean.Middle()
	mean := middle.Y
	if eye.Y <= mean || !slices.ContainsFunc(points, func(p maths.Vec) bool { return p.Y > mean }) {
		return nil, nil, fmt.Errorf("reflection framing needs the eye and some of the subject above the authored water mean")
	}
	mirrored := make([]maths.Vec, 0, len(points))
	for _, p := range points {
		p.Y = 2*mean - max(mean, p.Y)
		if !ocean.Unbounded() {
			t := (eye.Y - mean) / (eye.Y - p.Y)
			hit := eye.Add(p.Sub(eye).Scale(t))
			half := ocean.Extent() / 2
			if math.Abs(hit.X-middle.X) > half || math.Abs(hit.Z-middle.Z) > half {
				return nil, nil, fmt.Errorf("the subject's mean-water reflection extends beyond the authored water sheet")
			}
		}
		mirrored = append(mirrored, p)
	}
	return mirrored, &mean, nil
}

// projectFrameMargins projects corners and measures their clearance against all image edges.
func projectFrameMargins(raster nativeRaster, points []maths.Vec) subjectFrameMargins {
	margin := [4]float64{1, 1, 1, 1}
	front, behind := 0, 0
	for _, p := range points {
		local := raster.eye.In(p)
		if !(local.Z < 0) {
			behind++
			continue
		}
		x := .5 + .5*(local.X/-local.Z)/raster.horizontal
		y := .5 - .5*(local.Y/-local.Z)/raster.vertical
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			behind++
			continue
		}
		front++
		margin = [4]float64{min(margin[0], x), min(margin[1], 1-x), min(margin[2], y), min(margin[3], 1-y)}
	}
	result := subjectFrameMargins{Behind: behind}
	if front != 0 {
		result.Edges = &margin
	}
	return result
}

// measureSubjectFrame measures the main subject and optional reflected support in one camera.
func measureSubjectFrame(raster nativeRaster, points, reflection []maths.Vec) measuredSubjectFrame {
	measurement := measuredSubjectFrame{Subject: projectFrameMargins(raster, points)}
	if len(reflection) != 0 {
		margins := projectFrameMargins(raster, reflection)
		measurement.Reflection = &margins
	}
	return measurement
}

// subjectFrameWide converts the projection’s horizontal half-angle to degrees.
func subjectFrameWide(raster nativeRaster) float64 {
	return 2 * math.Atan(raster.horizontal) / maths.Degree
}

// fitSubjectFrame finds and validates a camera edit that fits the subject as requested.
func fitSubjectFrame(source *setdoc.Document, ask subjectFrameRequest) (*setdoc.Document, subjectFrameReceipt, error) {
	var receipt subjectFrameReceipt
	scene, err := setReader.Read(source.Name(), source.Bytes())
	if err != nil {
		return nil, receipt, err
	}
	if _, terrain := scene.Ground(); terrain {
		return nil, receipt, fmt.Errorf("measured framing needs a shared metre frame for the camera and placements. This terrain scene needs a staged projection")
	}
	names := scene.Cameras()
	if len(names) == 0 {
		return nil, receipt, fmt.Errorf("the set needs an authored camera for measured framing")
	}
	name := names[0]
	original := nativeRasterAt(scene, name)
	if original == nil {
		return nil, receipt, fmt.Errorf("%s needs a static rectilinear camera and metre scene for measured framing", name)
	}
	thing, err := matchingFrameThing(scene, ask.name)
	if err != nil {
		return nil, receipt, err
	}
	points, err := placedFrameCorners(scene, source, thing)
	if err != nil {
		return nil, receipt, err
	}
	var reflected []maths.Vec
	if ask.reflection {
		reflected, receipt.Water, err = reflectionFrameCorners(scene, original.eye.Origin, points)
		if err != nil {
			return nil, receipt, err
		}
	}
	receipt.Subject, receipt.Camera = thing.Name(), name
	receipt.Before = measureSubjectFrame(*original, points, reflected)
	receipt.BeforeWide = subjectFrameWide(*original)
	receipt.Measurement = "Conservative native placement extent. Mean-water mirror measures projected bounds before waves, occlusion or light."
	all := append(slices.Clone(points), reflected...)
	if projectFrameMargins(*original, all).clearance() >= 0 {
		receipt.After, receipt.AfterWide = receipt.Before, receipt.BeforeWide
		return source, receipt, nil
	}

	aim, _ := setdoc.NewPath("scene", "cameras", name, "orientation", "look_at")
	upPath, _ := setdoc.NewPath("scene", "cameras", name, "orientation", "up")
	width, _ := setdoc.NewPath("scene", "cameras", name, "wide")
	focus, err := source.SequenceNumbers(aim)
	if err != nil || len(focus) != 3 {
		return nil, receipt, fmt.Errorf("%s needs a written look_at position for a checked framing edit", name)
	}
	up := maths.YAxis
	customUp := source.Has(upPath)
	if customUp {
		vec, err := source.SequenceNumbers(upPath)
		if err != nil || len(vec) != 3 {
			return nil, receipt, fmt.Errorf("%s needs a written camera up vector", name)
		}
		up = maths.V(vec[0], vec[2], -vec[1])
	}
	current := original.eye.Forward()
	chosen := frameAim{view: *original, direction: current, margin: projectFrameMargins(*original, all).clearance()}
	if !ask.fixedAim {
		chosen = chooseSubjectAim(chosen, all, up, customUp)
	}
	candidate := source
	var allowed []string
	if chosen.direction != current {
		distance := maths.V(focus[0], focus[2], -focus[1]).Sub(original.eye.Origin).Len()
		at := original.eye.Origin.Add(chosen.direction.Scale(distance))
		candidate, err = candidate.WithSequenceNumbers([]setdoc.SequenceNumberChange{
			{Path: aim, Index: 0, Value: at.X}, {Path: aim, Index: 1, Value: -at.Z}, {Path: aim, Index: 2, Value: at.Y},
		})
		if err != nil {
			return nil, receipt, err
		}
		allowed = append(allowed, aim.String())
	}
	if chosen.margin < 0 {
		if math.IsInf(chosen.margin, -1) {
			return nil, receipt, fmt.Errorf("the subject envelope crosses the eye or camera plane. Choose a camera farther back")
		}
		wider := 2 * math.Atan(chosen.view.horizontal*(1-2*chosen.margin)/(1-2*subjectFramePadding)) / maths.Degree
		shot, _ := scene.Shot(name, framingWhere)
		if _, optics := shot.Optics(); ask.fixedLens || optics || !ask.widen {
			return nil, receipt, fmt.Errorf("the preserved lens cannot fit the full envelope here. A %.1f° horizontal view at this eye could fit. Choose a camera farther back or say widen the lens if needed for a conventional pinhole", wider)
		}
		if wider > 120 {
			return nil, receipt, fmt.Errorf("the full envelope would need %.1f° at this eye. Choose a camera farther back", wider)
		}
		candidate, err = candidate.WithNumber(width, wider)
		if err != nil {
			return nil, receipt, err
		}
		allowed = append(allowed, width.String())
	}
	actualChanges, err := source.Changed(candidate)
	if err != nil || !slices.Equal(actualChanges, allowed) {
		return nil, receipt, fmt.Errorf("the proposed framing changes more than the active camera aim or field width")
	}
	checked, err := setReader.Read(candidate.Name(), candidate.Bytes())
	if err != nil {
		return nil, receipt, err
	}
	next := nativeRasterAt(checked, name)
	if next == nil || next.eye.Origin != original.eye.Origin || projectFrameMargins(*next, all).clearance() < 0 {
		return nil, receipt, fmt.Errorf("the checked camera does not fit the full authored extent at the original eye")
	}
	receipt.After = measureSubjectFrame(*next, points, reflected)
	receipt.AfterWide, receipt.Changed = subjectFrameWide(*next), actualChanges
	return candidate, receipt, nil
}

// framingWhere is the place of a named thing for a camera that follows one.
// Measured framing takes only a static camera, so it knows no thing's place.
func framingWhere(string) (maths.Vec, bool) { return maths.Vec{}, false }

type frameAim struct {
	view      nativeRaster
	direction maths.Vec
	margin    float64
}

// frameAimAt derives the aim needed to fit the points from the chosen direction.
func frameAimAt(original nativeRaster, points []maths.Vec, direction, up maths.Vec, customUp bool) frameAim {
	if direction.Len() == 0 || math.Abs(direction.Dot(up)) > 1-1e-6 {
		return frameAim{margin: math.Inf(-1)}
	}
	if customUp {
		back := direction.Neg()
		right := up.Cross(back).Unit()
		original.eye.Orientation = maths.Orientation{X: right, Y: back.Cross(right), Z: back}
	} else {
		original.eye.Orientation = maths.LookAtUp(maths.Vec{}, direction, up)
	}
	return frameAim{original, direction, projectFrameMargins(original, points).clearance()}
}

// Aim toward the projected envelope's middle, then interpolate from the
// original aim to keep the smallest sampled move with a clear edge.
func chooseSubjectAim(original frameAim, points []maths.Vec, up maths.Vec, customUp bool) frameAim {
	var direction maths.Vec
	for _, point := range points {
		direction = direction.Add(point.Sub(original.view.eye.Origin).Unit())
	}
	best := original
	for _, start := range []maths.Vec{original.direction, direction.Unit()} {
		aim := start
		for range 12 {
			trial := frameAimAt(original.view, points, aim, up, customUp)
			if trial.margin > best.margin {
				best = trial
			}
			if math.IsInf(trial.margin, -1) {
				break
			}
			edges := projectFrameMargins(trial.view, points).Edges
			x, y := (edges[0]-edges[1])*trial.view.horizontal, (edges[3]-edges[2])*trial.view.vertical
			aim = trial.view.eye.Orientation.Out(maths.V(x, y, -1)).Unit()
		}
	}
	if best.margin < 0 {
		return best
	}
	pad := min(subjectFramePadding, best.margin*.95)
	low, high := 0.0, 1.0
	centre := best.direction
	for range 22 {
		part := (low + high) / 2
		aim := original.direction.Scale(1 - part).Add(centre.Scale(part)).Unit()
		trial := frameAimAt(original.view, points, aim, up, customUp)
		if trial.margin >= pad {
			best, high = trial, part
		} else {
			low = part
		}
	}
	return best
}

package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

const frameScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: frame study
  setting: space
  light: none
  seed: 24
  recipes:
    cutter:
      vehicle: {file: cutter.vehicle.yaml}
  set:
    things:
      survey-cutter:
        recipe: cutter
        seed: 26
        scale: 1.2
        heading: {value: 30, unit: deg}
        position: {east: {value: 9, unit: m}, north: {value: 0, unit: m}, up: {value: 0, unit: m}}
  film: {width: 480, height: 270, rays: 2, wide: 63, exposure: 1}
  cameras:
    dock: {location: {at: [0, -20, 2]}, orientation: {look_at: [0, 18, 2]}}
  world:
    unit: 1
    materials:
      water:
        colour: {srgb_linear: [0.015, 0.048, 0.073]}
        clear: {through: 1, index: 1.333, gloss: 1, rank: 0}
        source: eye
    ocean:
      material: water
      middle: [0, 0, 0]
      unbounded: true
      sea:
        wind: {value: 0.2, unit: m/s}
        fetch: {value: 550, unit: m}
        depth: {value: 32, unit: m}
        toward: {value: 0.74, unit: rad}
      seed: 74
      time: {value: 0, unit: s}
      source: "Authored fixture for a static printed wave sheet."
`

const frameVehicle = `version: 1
name: cutter
paint: [0.81, 0.86, 0.89]
trim: [0.92, 0.275, 0.085]
parts:
  - {name: hull, shape: box, at: [0, 0.9, 0], size: [9, 2, 3]}
`

func frameFixture(t *testing.T) (string, *setdoc.Document) {
	t.Helper()
	home := t.TempDir()
	scene := filepath.Join(home, "framing.yaml")
	put(t, home, "framing.yaml", frameScene)
	put(t, home, "cutter.vehicle.yaml", frameVehicle)
	source, err := setdoc.NewDocument(scene, []byte(frameScene))
	if err != nil {
		t.Fatal(err)
	}
	return scene, source
}

// TestSubjectFrameArtistCommandChecksVehicleAndReflectionAndUndo
//
//	tests: rashLoop.subjectFrameCommand, rashLoop.proposeSubjectFrame
//	behaviour: a framing request is checked against the vehicle and its reflection and can be undone
//	added: 2026-12-09
func TestSubjectFrameArtistCommandChecksVehicleAndReflectionAndUndo(t *testing.T) {
	name, original := frameFixture(t)
	noSettings(t)
	inputs, err := readInputs(filepath.Dir(name), &loopOptions{scene: name}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, name); err != nil {
		t.Fatal(err)
	}
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "keep the whole cutter and its reflection in frame")
	wants(t, rig.out.String(), "Checked full framing", "Aim adjusted", "Mean-water reflection", "Type accept")
	if rig.loop.pending == nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatal("the checked edit did not wait for artist acceptance")
	}
	rig.loop.command(t.Context(), "accept")
	active := rig.loop.session.Document()
	changes, err := original.Changed(active)
	if err != nil || !slices.Equal(changes, []string{"scene.cameras.dock.orientation.look_at"}) {
		t.Fatalf("framing changed other source paths: %v, %v", changes, err)
	}
	if _, err := set.Read(name, active.Bytes()); err != nil {
		t.Fatalf("the accepted edit could not read its untouched relative profile: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(rig.folder, "full-frame-1.json"))
	if err != nil || !strings.Contains(string(raw), "mean_water_reflection") {
		t.Fatalf("missing framing receipt: %s, %v", raw, err)
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatalf("undo did not restore the original bytes: %v", err)
	}
}

// TestSubjectFrameKeepsFixedLensUnlessWideningIsRequested
//
//	tests: fitSubjectFrame, parseSubjectFrame
//	behaviour: a fixed lens is refused when it cannot fit and widened only when the ask allows it
//	added: 2026-12-09
func TestSubjectFrameKeepsFixedLensUnlessWideningIsRequested(t *testing.T) {
	_, original := frameFixture(t)
	wide, err := setdoc.NewPath("scene", "film", "wide")
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := original.WithNumber(wide, 15)
	if err != nil {
		t.Fatal(err)
	}
	ask, handled := parseSubjectFrame("keep the whole cutter and its reflection in frame keeping the current lens")
	if !handled || !ask.fixedLens {
		t.Fatalf("did not read lens constraint: %+v", ask)
	}
	if _, _, err := fitSubjectFrame(narrow, ask); err == nil || !strings.Contains(err.Error(), "preserved lens") {
		t.Fatalf("fixed lens was accepted without enough room: %v", err)
	}
	ask, _ = parseSubjectFrame("keep the whole cutter and its reflection in frame and widen the lens if needed")
	fitted, receipt, err := fitSubjectFrame(narrow, ask)
	if err != nil || fitted == narrow || receipt.AfterWide <= receipt.BeforeWide ||
		receipt.After.Subject.clearance() < 0 || receipt.After.Reflection.clearance() < 0 {
		t.Fatalf("authorized widening did not fit: %+v, %v", receipt, err)
	}
	if !slices.Contains(receipt.Changed, "scene.cameras.dock.wide") {
		t.Fatalf("widening did not set camera-only field width: %v", receipt.Changed)
	}
	ask, _ = parseSubjectFrame("keep the whole cutter and its reflection in frame")
	same, _, err := fitSubjectFrame(fitted, ask)
	if err != nil || same != fitted {
		t.Fatalf("already fitting view should be a no-op: %v", err)
	}
}

// TestCameraSlideKeepsHeightHeadingAndMatchedProjection
//
//	tests: slideCamera
//	behaviour: sliding left moves the eye the distance on the flat and keeps its direction and lens
//	added: 2026-12-09
func TestCameraSlideKeepsHeightHeadingAndMatchedProjection(t *testing.T) {
	_, original := frameFixture(t)
	shifted, name, err := slideCamera(original, 5, "left")
	if err != nil || name != "dock" {
		t.Fatalf("could not slide camera: %s, %v", name, err)
	}
	beforeSet, err := set.Read(original.Name(), original.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	afterSet, err := set.Read(shifted.Name(), shifted.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	before, after := nativeRasterAt(beforeSet, name), nativeRasterAt(afterSet, name)
	if before == nil || after == nil {
		t.Fatal("missing verified camera")
	}
	if delta := after.eye.Origin.Sub(before.eye.Origin); math.Abs(delta.X+5) > 1e-8 || delta.Y != 0 || delta.Z != 0 {
		t.Fatalf("wrong flat camera offset: %v", delta)
	}
	if before.eye.Forward().Sub(after.eye.Forward()).Len() > 1e-8 || before.horizontal != after.horizontal {
		t.Fatal("slide changed the original projected direction or lens")
	}
}

// TestSubjectFrameUsesTheAuthoredYawAndScaleOfProfileCorners
//
//	tests: placedFrameCorners
//	behaviour: a thing's eight profile corners follow its authored heading and scale
//	added: 2026-12-09
func TestSubjectFrameUsesTheAuthoredYawAndScaleOfProfileCorners(t *testing.T) {
	name, original := frameFixture(t)
	scene, err := set.Read(name, original.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, original, scene.Things()[0])
	if err != nil || len(points) != 8 {
		t.Fatalf("want all eight native profile corners: %v, %v", points, err)
	}
	left, right, near, far := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, point := range points {
		left, right = min(left, point.X), max(right, point.X)
		near, far = min(near, point.Z), max(far, point.Z)
	}
	wantWidth := 1.2 * (9*math.Cos(math.Pi/6) + 3*math.Sin(math.Pi/6))
	wantDepth := 1.2 * (9*math.Sin(math.Pi/6) + 3*math.Cos(math.Pi/6))
	if math.Abs(right-left-wantWidth) > 1e-8 || math.Abs(far-near-wantDepth) > 1e-8 || math.Abs((left+right)/2-9) > 1e-8 {
		t.Fatalf("authored 30° heading and scale 1.2 lost: X=[%g,%g] Z=[%g,%g]", left, right, near, far)
	}
}

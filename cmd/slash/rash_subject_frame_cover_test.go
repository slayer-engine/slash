package main

import (
	"errors"
	"math"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	setmocks "github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// The metres of the slides the camera tests ask for.
const slideMetres = 5 // chosen: the distance the existing slide test uses

// mockedReader puts a generated mock set reader in place of the real one,
// and puts the real one back when the test ends. A test that holds it does
// not run in parallel.
func mockedReader(t *testing.T) *setmocks.MockReader {
	t.Helper()
	reader := setmocks.NewMockReader(gomock.NewController(t))
	previous := setReader
	setReader = reader
	t.Cleanup(func() { setReader = previous })
	return reader
}

// TestCameraSlideStopsWhenTheReaderRefusesTheSource
//
//	tests: slideCamera
//	behaviour: a source the set reader refuses gives that error and no candidate
//	added: 2026-12-11
func TestCameraSlideStopsWhenTheReaderRefusesTheSource(t *testing.T) {
	refused := errors.New("the reader refuses the source")
	_, original := frameFixture(t)
	mockedReader(t).EXPECT().Read(original.Name(), original.Bytes()).
		Return(set.Set{}, refused)
	got, name, err := slideCamera(original, slideMetres, "left")
	if !errors.Is(err, refused) || got != nil || name != "" {
		t.Errorf("%v, %q, %v", got, name, err)
	}
}

// TestCameraSlideStopsWhenTheReaderRefusesTheCandidate
//
//	tests: slideCamera
//	behaviour: a candidate the set reader refuses gives that error and no candidate
//	added: 2026-12-11
//	anti-test of: TestCameraSlideStopsWhenTheReaderRefusesTheSource
func TestCameraSlideStopsWhenTheReaderRefusesTheCandidate(t *testing.T) {
	// A slide that checks only the source passes the positive and
	// returns the candidate here.
	refused := errors.New("the reader refuses the candidate")
	_, original := frameFixture(t)
	reader := mockedReader(t)
	gomock.InOrder(
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
			func(file string, source []byte) (set.Set, error) {
				return set.DefaultReader().Read(file, source)
			}),
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, refused))
	got, _, err := slideCamera(original, slideMetres, "left")
	if !errors.Is(err, refused) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestFramingStopsWhenTheReaderRefusesTheSource
//
//	tests: fitSubjectFrame
//	behaviour: a source the set reader refuses gives that error and no framing
//	added: 2026-12-11
func TestFramingStopsWhenTheReaderRefusesTheSource(t *testing.T) {
	refused := errors.New("the reader refuses the source")
	_, original := frameFixture(t)
	mockedReader(t).EXPECT().Read(original.Name(), original.Bytes()).
		Return(set.Set{}, refused)
	ask, _ := parseSubjectFrame("keep the whole cutter and its reflection in frame")
	got, _, err := fitSubjectFrame(original, ask)
	if !errors.Is(err, refused) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestFramingStopsWhenTheReaderRefusesTheCandidate
//
//	tests: fitSubjectFrame
//	behaviour: a framed candidate the set reader refuses gives that error and no framing
//	added: 2026-12-11
//	anti-test of: TestFramingStopsWhenTheReaderRefusesTheSource
func TestFramingStopsWhenTheReaderRefusesTheCandidate(t *testing.T) {
	// A fit that checks only the source passes the positive and returns
	// the candidate here.
	refused := errors.New("the reader refuses the candidate")
	_, original := frameFixture(t)
	wide, err := setdoc.NewPath("scene", "film", "wide")
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := original.WithNumber(wide, 15)
	if err != nil {
		t.Fatal(err)
	}
	reader := mockedReader(t)
	gomock.InOrder(
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
			func(file string, source []byte) (set.Set, error) {
				return set.DefaultReader().Read(file, source)
			}),
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, refused))
	ask, _ := parseSubjectFrame("keep the whole cutter and its reflection in frame and widen the lens if needed")
	got, _, err := fitSubjectFrame(narrow, ask)
	if !errors.Is(err, refused) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestCameraSlideRightMovesTheEyeTheOtherWayFromLeft
//
//	tests: slideCamera
//	behaviour: sliding right moves the eye by the distance the opposite way to sliding left
//	added: 2026-12-11
//	anti-test of: TestCameraSlideKeepsHeightHeadingAndMatchedProjection
func TestCameraSlideRightMovesTheEyeTheOtherWayFromLeft(t *testing.T) {
	// A slide that ignores its direction passes the positive, which
	// slides left, and moves the eye the same way here.
	_, original := frameFixture(t)
	shifted, _, err := slideCamera(original, slideMetres, "right")
	if err != nil {
		t.Fatal(err)
	}
	before, err := set.DefaultReader().Read(original.Name(), original.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	after, err := set.DefaultReader().Read(shifted.Name(), shifted.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	was, now := nativeRasterAt(before, "dock"), nativeRasterAt(after, "dock")
	if delta := now.eye.Origin.X - was.eye.Origin.X; math.Abs(delta-slideMetres) > 1e-8 {
		t.Errorf("moved %g, want %d", delta, slideMetres)
	}
}

// TestSubjectFrameAtScaleOneUsesTheUnscaledProfile
//
//	tests: placedFrameCorners
//	behaviour: a thing at scale one has the profile's own width and depth at its heading
//	added: 2026-12-11
//	anti-test of: TestSubjectFrameUsesTheAuthoredYawAndScaleOfProfileCorners
func TestSubjectFrameAtScaleOneUsesTheUnscaledProfile(t *testing.T) {
	// A corner finder that ignores the authored scale passes the
	// positive's heading and fails the scale of 1.2 there; here the scale
	// is one and a finder that always scales by 1.2 fails.
	name, original := frameFixture(t)
	scale, err := setdoc.NewPath("scene", "set", "things", "survey-cutter", "scale")
	if err != nil {
		t.Fatal(err)
	}
	unscaled, err := original.WithNumber(scale, 1)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.DefaultReader().Read(name, unscaled.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, unscaled, scene.Things()[0])
	if err != nil || len(points) != 8 {
		t.Fatalf("%v, %v", points, err)
	}
	left, right := math.Inf(1), math.Inf(-1)
	for _, point := range points {
		left, right = min(left, point.X), max(right, point.X)
	}
	want := 9*math.Cos(math.Pi/6) + 3*math.Sin(math.Pi/6)
	if math.Abs(right-left-want) > 1e-8 {
		t.Errorf("width %g, want %g", right-left, want)
	}
}

// TestAFixedLensIsKeptWhenTheSubjectAlreadyFits
//
//	tests: fitSubjectFrame
//	behaviour: with a wide enough lens a fixed-lens framing is accepted with no refusal
//	added: 2026-12-11
//	anti-test of: TestSubjectFrameKeepsFixedLensUnlessWideningIsRequested
func TestAFixedLensIsKeptWhenTheSubjectAlreadyFits(t *testing.T) {
	// A fit that refuses every fixed lens passes the positive, which
	// expects a refusal for a narrow one, and fails this.
	const wideEnough = 100 // chosen: degrees, far wider than the subject needs
	_, original := frameFixture(t)
	wide, err := setdoc.NewPath("scene", "film", "wide")
	if err != nil {
		t.Fatal(err)
	}
	roomy, err := original.WithNumber(wide, wideEnough)
	if err != nil {
		t.Fatal(err)
	}
	ask, _ := parseSubjectFrame("keep the whole cutter and its reflection in frame keeping the current lens")
	got, _, err := fitSubjectFrame(roomy, ask)
	if err != nil || got == nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestSubjectFrameCommandIgnoresWordsThatAreNotAFraming
//
//	tests: rashLoop.subjectFrameCommand
//	behaviour: words that are not a framing request are not taken and nothing is said
//	added: 2026-12-11
//	anti-test of: TestSubjectFrameArtistCommandChecksVehicleAndReflectionAndUndo
func TestSubjectFrameCommandIgnoresWordsThatAreNotAFraming(t *testing.T) {
	// A command that takes every line passes the positive and takes this.
	rig := newRig(t)
	if rig.loop.subjectFrameCommand(t.Context(), "make the light warmer") ||
		rig.out.Len() != 0 {
		t.Errorf("taken, and said %q", rig.out)
	}
}

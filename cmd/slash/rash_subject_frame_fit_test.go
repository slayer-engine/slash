package main

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	checkmocks "github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	benchmocks "github.com/slayer-engine/slayer/door/bench/mocks"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// The measures the framing tests ask for.
const (
	smallSheet     = "{value: 8, unit: m}"    // chosen: less than the cutter's width
	wideSheet      = "{value: 4000, unit: m}" // chosen: far more than the cutter's reach
	frameCloseness = 1e-6                     // chosen: how near two margins must be to be equal
)

// The extra things the framing tests add beside the survey cutter: one with
// no heading, and one that only its short name finds.
const frameExtraThings = `      rescue-cutter:
        recipe: cutter
        seed: 27
        position: {east: {value: -9, unit: m}, north: {value: 0, unit: m}, up: {value: 0, unit: m}}
      tender-cutter:
        recipe: cutter
        seed: 28
        heading: {value: 0, unit: deg}
        position: {east: {value: 40, unit: m}, north: {value: 0, unit: m}, up: {value: 0, unit: m}}
`

// terrainScene is a scene on a terrain, which measured framing refuses.
const terrainScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: terrain study
  light: ambient
  location: {lat: 62.111, lon: -7.4271}
  date: "2026-07-10"
  timeofday: 1300
  utc-offset: {value: 1, unit: h}
  terrain: {from: fixture, file: fixture.tif, west: 1001, north: 8999, across: 150, down: 100, step: 2}
  film: {width: 64, height: 48, rays: 1}
  cameras:
    view:
      location: {at: [1050, 8950, 30]}
      orientation: {look_at: [1060, 8960, 0]}
`

// surveyPosition is the position line of the survey cutter in the scene.
const surveyPosition = "        position: {east: {value: 9, unit: m}, " +
	"north: {value: 0, unit: m}, up: {value: 0, unit: m}}\n"

// kindMatching is the name of the first manufactured kind the test accepts,
// or stops the test.
func kindMatching(t *testing.T, accepts func(manufacture.Kind) bool) string {
	t.Helper()
	for _, name := range manufacture.KindNames() {
		if row, err := manufacture.KindNamed(name); err == nil && accepts(row) {
			return name
		}
	}
	t.Fatal("no manufactured kind is of the sort the test needs")
	return ""
}

// withDrifter is the framing scene with a thing of the named kind beside
// the survey cutter.
func withDrifter(t *testing.T, kind string) string {
	t.Helper()
	return framed(t, surveyPosition, surveyPosition+"      drifter:\n"+
		"        kind: "+kind+"\n        seed: 3\n"+
		"        position: {east: {value: 0, unit: m}, north: "+
		"{value: 0, unit: m}, up: {value: 0, unit: m}}\n")
}

// framed is the framing scene with old replaced by replacement, which must
// be there.
func framed(t *testing.T, old, replacement string) string {
	t.Helper()
	text := strings.Replace(frameScene, old, replacement, 1)
	if text == frameScene {
		t.Fatalf("the framing scene has no %q", old)
	}
	return text
}

// framedDocument is a document of text, over the framing vehicle file.
func framedDocument(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	home := t.TempDir()
	put(t, home, "cutter.vehicle.yaml", frameVehicle)
	put(t, home, "framing.yaml", text)
	source, err := setdoc.NewDocument(filepath.Join(home, "framing.yaml"),
		[]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

// framedScene is the set read from text, over the framing vehicle file.
func framedScene(t *testing.T, text string) set.Set {
	t.Helper()
	source := framedDocument(t, text)
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

// framedRig is a loop over text, in its own folder with the framing vehicle.
func framedRig(t *testing.T, text string) *loopRig {
	t.Helper()
	noSettings(t)
	source := framedDocument(t, text)
	inputs, err := readInputs(filepath.Dir(source.Name()),
		&loopOptions{scene: source.Name()}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, source.Name()); err != nil {
		t.Fatal(err)
	}
	return rig
}

// proposalDrawn expects the one assess and the one preview a proposal makes.
func (rig *loopRig) proposalDrawn() {
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).Return(errNoRenderQueue)
}

// frameAsk is the request the words make, or stops the test.
func frameAsk(t *testing.T, words string) subjectFrameRequest {
	t.Helper()
	ask, handled := parseSubjectFrame(words)
	if !handled {
		t.Fatalf("%q is not a framing request", words)
	}
	return ask
}

// frameRaster is the measured camera of the framing fixture.
func frameRaster(t *testing.T) nativeRaster {
	t.Helper()
	raster := nativeRasterAt(framedScene(t, frameScene), "dock")
	if raster == nil {
		t.Fatal("the framing fixture has no measured camera")
	}
	return *raster
}

// lookAtOf is the written look_at of the dock camera of a document.
func lookAtOf(t *testing.T, document *setdoc.Document) []float64 {
	t.Helper()
	path, err := setdoc.NewPath("scene", "cameras", "dock", "orientation",
		"look_at")
	if err != nil {
		t.Fatal(err)
	}
	numbers, err := document.SequenceNumbers(path)
	if err != nil {
		t.Fatal(err)
	}
	return numbers
}

// framingUp is the written up vector of a camera, as the reader would see it
// if it let a camera that is not body-local say one.
var framingUp = regexp.MustCompile(`,\s*up:\s*\[[^\]]*\]`)

// readerThatSeesNoUp puts a generated mock set reader in place of the real
// one, which reads each text with any written camera up vector taken out,
// as the real reader does for a body-local camera only. A document that
// says one reaches the framing's own handling of it this way.
func readerThatSeesNoUp(t *testing.T) {
	t.Helper()
	mockedReader(t).EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
		func(file string, source []byte) (set.Set, error) {
			return set.DefaultReader().Read(file,
				framingUp.ReplaceAll(source, nil))
		}).AnyTimes()
}

// TestOrdinaryReframingIsLeftToTheCameraSelector
//
//	tests: parseSubjectFrame
//	behaviour: keeping a subject in frame with no word of fullness is not a full framing
//	added: 2026-12-11
func TestOrdinaryReframingIsLeftToTheCameraSelector(t *testing.T) {
	if _, handled := parseSubjectFrame("keep the cutter in frame"); handled {
		t.Error("an ordinary reframing was taken as a full framing")
	}
}

// TestFittingASubjectInTheFrameIsAFullFraming
//
//	tests: parseSubjectFrame
//	behaviour: fit is enough to make a framing request a full one
//	added: 2026-12-11
//	anti-test of: TestOrdinaryReframingIsLeftToTheCameraSelector
func TestFittingASubjectInTheFrameIsAFullFraming(t *testing.T) {
	// A parser that takes no request without the word whole passes the
	// positive and takes none here.
	ask, handled := parseSubjectFrame("fit the cutter in the frame")
	if !handled || ask.name != "cutter" {
		t.Errorf("%+v, %v", ask, handled)
	}
}

// TestFramingTheWholeSubjectNamesItsSubject
//
//	tests: parseSubjectFrame
//	behaviour: frame the whole cutter is a full framing of the cutter
//	added: 2026-12-11
func TestFramingTheWholeSubjectNamesItsSubject(t *testing.T) {
	ask, handled := parseSubjectFrame("frame the whole cutter")
	if !handled || ask.name != "cutter" {
		t.Errorf("%+v, %v", ask, handled)
	}
}

// TestFramingASubjectWithNoWordOfFullnessIsNotTaken
//
//	tests: parseSubjectFrame
//	behaviour: frame the cutter, with no whole and no frame to fit it in, is not taken
//	added: 2026-12-11
//	anti-test of: TestFramingTheWholeSubjectNamesItsSubject
func TestFramingASubjectWithNoWordOfFullnessIsNotTaken(t *testing.T) {
	// A parser that takes every line beginning with frame passes the
	// positive and takes this.
	if _, handled := parseSubjectFrame("frame the cutter"); handled {
		t.Error("a request with no word of fullness was taken")
	}
}

// TestAMarginWithNoEdgeInFrontHasNoClearance
//
//	tests: subjectFrameMargins.clearance
//	behaviour: no edges, or a corner behind the camera, leaves no clearance at all
//	added: 2026-12-11
func TestAMarginWithNoEdgeInFrontHasNoClearance(t *testing.T) {
	edges := [4]float64{.2, .3, .1, .4}
	for name, margins := range map[string]subjectFrameMargins{
		"no edges":      {},
		"corner behind": {Edges: &edges, Behind: 1},
	} {
		if got := margins.clearance(); !math.IsInf(got, -1) {
			t.Errorf("%s: clearance %g", name, got)
		}
	}
}

// TestAMarginInFrontHasItsSmallestEdgeAsClearance
//
//	tests: subjectFrameMargins.clearance
//	behaviour: with every corner in front the clearance is the smallest of the four edges
//	added: 2026-12-11
//	anti-test of: TestAMarginWithNoEdgeInFrontHasNoClearance
func TestAMarginInFrontHasItsSmallestEdgeAsClearance(t *testing.T) {
	// A clearance that is always minus infinity passes the positive and
	// fails this.
	edges := [4]float64{.2, .3, .1, .4}
	if got := (subjectFrameMargins{Edges: &edges}).clearance(); got != .1 {
		t.Errorf("clearance %g", got)
	}
}

// TestAReadoutNamesCornersBehindTheCamera
//
//	tests: subjectFrameReadout
//	behaviour: a subject with corners behind the camera is read out by how many
//	added: 2026-12-11
func TestAReadoutNamesCornersBehindTheCamera(t *testing.T) {
	got := subjectFrameReadout(measuredSubjectFrame{
		Subject: subjectFrameMargins{Behind: 3}})
	if !strings.Contains(got, "3 corners behind camera") {
		t.Errorf("readout %q", got)
	}
}

// TestAReadoutGivesTheMinimumEdgeMargin
//
//	tests: subjectFrameReadout
//	behaviour: a subject in front is read out by its smallest edge margin in percent
//	added: 2026-12-11
//	anti-test of: TestAReadoutNamesCornersBehindTheCamera
func TestAReadoutGivesTheMinimumEdgeMargin(t *testing.T) {
	// A readout that always counts corners behind passes the positive and
	// says so here.
	edges := [4]float64{.2, .3, .1, .4}
	got := subjectFrameReadout(measuredSubjectFrame{
		Subject: subjectFrameMargins{Edges: &edges}})
	if !strings.Contains(got, "10.0% minimum edge margin") ||
		strings.Contains(got, "behind") {
		t.Errorf("readout %q", got)
	}
}

// TestASubjectIsFoundByItsExactNameBeforeAnyLooseMatch
//
//	tests: matchingFrameThing
//	behaviour: the exact placement name gives its thing though other things share the recipe
//	added: 2026-12-11
func TestASubjectIsFoundByItsExactNameBeforeAnyLooseMatch(t *testing.T) {
	scene := framedScene(t, framed(t, surveyPosition,
		surveyPosition+frameExtraThings))
	thing, err := matchingFrameThing(scene, "rescue-cutter")
	if err != nil || thing.Name() != "rescue-cutter" {
		t.Errorf("%q, %v", thing.Name(), err)
	}
}

// TestASubjectNobodyMatchesIsRefused
//
//	tests: matchingFrameThing
//	behaviour: a name that matches no placement is refused and asks for the exact name
//	added: 2026-12-11
//	anti-test of: TestASubjectIsFoundByItsExactNameBeforeAnyLooseMatch
func TestASubjectNobodyMatchesIsRefused(t *testing.T) {
	// A finder that returns the first thing whatever it is asked passes
	// the positive and finds one here.
	scene := framedScene(t, frameScene)
	thing, err := matchingFrameThing(scene, "pelican")
	if err == nil || thing.Name() != "" ||
		!strings.Contains(err.Error(), "Give its exact placement name") {
		t.Errorf("%q, %v", thing.Name(), err)
	}
}

// TestAShortNameThatSeveralThingsShareIsRefused
//
//	tests: matchingFrameThing
//	behaviour: a name that fits several placements is refused and lists their names
//	added: 2026-12-11
func TestAShortNameThatSeveralThingsShareIsRefused(t *testing.T) {
	scene := framedScene(t, framed(t, surveyPosition,
		surveyPosition+frameExtraThings))
	_, err := matchingFrameThing(scene, "cutter")
	if err == nil || !strings.Contains(err.Error(), "matches several subjects") ||
		!strings.Contains(err.Error(), "rescue-cutter") {
		t.Errorf("%v", err)
	}
}

// TestAShortNameThatOneThingOwnsIsFound
//
//	tests: matchingFrameThing
//	behaviour: a word only one placement's name holds gives that placement
//	added: 2026-12-11
//	anti-test of: TestAShortNameThatSeveralThingsShareIsRefused
func TestAShortNameThatOneThingOwnsIsFound(t *testing.T) {
	// A finder that refuses every loose name passes the positive and
	// refuses here.
	scene := framedScene(t, framed(t, surveyPosition,
		surveyPosition+frameExtraThings))
	thing, err := matchingFrameThing(scene, "tender")
	if err != nil || thing.Name() != "tender-cutter" {
		t.Errorf("%q, %v", thing.Name(), err)
	}
}

// TestAnEmptyNameMatchesNothing
//
//	tests: frameNameMatches
//	behaviour: an empty target or an empty label matches nothing
//	added: 2026-12-11
func TestAnEmptyNameMatchesNothing(t *testing.T) {
	if frameNameMatches("", "cutter") || frameNameMatches("cutter", "") {
		t.Error("an empty name matched")
	}
}

// TestAWholeWordMatchesAMultiWordLabel
//
//	tests: frameNameMatches
//	behaviour: a target that is a whole word of the label matches it
//	added: 2026-12-11
//	anti-test of: TestAnEmptyNameMatchesNothing
func TestAWholeWordMatchesAMultiWordLabel(t *testing.T) {
	// A matcher that refuses every name passes the positive and fails
	// this.
	if !frameNameMatches("cutter", "survey cutter") {
		t.Error("a whole word did not match")
	}
}

// TestACompoundNounCarriesItsLastWord
//
//	tests: frameNameMatches
//	behaviour: a long single word matches a compound that ends in it
//	added: 2026-12-11
func TestACompoundNounCarriesItsLastWord(t *testing.T) {
	if !frameNameMatches("plane", "floatplane") {
		t.Error("the compound did not match its last word")
	}
}

// TestAShortWordDoesNotMatchTheEndOfAnotherWord
//
//	tests: frameNameMatches
//	behaviour: a word of fewer than five letters does not match the end of a longer word
//	added: 2026-12-11
//	anti-test of: TestACompoundNounCarriesItsLastWord
func TestAShortWordDoesNotMatchTheEndOfAnotherWord(t *testing.T) {
	// A matcher that takes any word ending passes the positive and
	// matches here.
	if frameNameMatches("jet", "floatjet") {
		t.Error("a short word matched the end of a word")
	}
}

// TestAThingWithAPartThatSpinsHasNoMeasuredFraming
//
//	tests: placedFrameCorners
//	behaviour: a placement whose source spins a part is refused for want of static bounds
//	added: 2026-12-11
func TestAThingWithAPartThatSpinsHasNoMeasuredFraming(t *testing.T) {
	scene := framedScene(t, frameScene)
	spinning := framedDocument(t, framed(t, "        scale: 1.2\n",
		"        scale: 1.2\n        part-spin: {rpm: 1}\n"))
	points, err := placedFrameCorners(scene, spinning, scene.Things()[0])
	if err == nil || points != nil ||
		!strings.Contains(err.Error(), "explicit static metre position") {
		t.Errorf("%v, %v", points, err)
	}
}

// TestAThingThatDoesNotSpinHasItsEightCorners
//
//	tests: placedFrameCorners
//	behaviour: a placement with a static metre position gives eight corners
//	added: 2026-12-11
//	anti-test of: TestAThingWithAPartThatSpinsHasNoMeasuredFraming
func TestAThingThatDoesNotSpinHasItsEightCorners(t *testing.T) {
	// A finder that refuses every placement passes the positive and
	// refuses here.
	source := framedDocument(t, frameScene)
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, source, scene.Things()[0])
	if err != nil || len(points) != 8 {
		t.Errorf("%v, %v", points, err)
	}
}

// TestAKindThatDeformsHasNoMeasuredFraming
//
//	tests: placedFrameCorners
//	behaviour: a kind whose skin moves with time is refused for want of static bounds
//	added: 2026-12-11
func TestAKindThatDeformsHasNoMeasuredFraming(t *testing.T) {
	source := framedDocument(t, withDrifter(t, kindMatching(t,
		func(row manufacture.Kind) bool { return manufacture.Deforms(row) })))
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	thing, err := matchingFrameThing(scene, "drifter")
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, source, thing)
	if err == nil || points != nil ||
		!strings.Contains(err.Error(), "no verified static native bounds") {
		t.Errorf("%v, %v", points, err)
	}
}

// TestAKindThatDoesNotDeformHasItsCorners
//
//	tests: placedFrameCorners
//	behaviour: a boulder, whose skin is still, has its eight corners
//	added: 2026-12-11
//	anti-test of: TestAKindThatDeformsHasNoMeasuredFraming
func TestAKindThatDoesNotDeformHasItsCorners(t *testing.T) {
	// A finder that refuses every named kind passes the positive and
	// refuses here.
	source := framedDocument(t, withDrifter(t, "boulder"))
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	thing, err := matchingFrameThing(scene, "drifter")
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, source, thing)
	if err != nil || len(points) != 8 {
		t.Errorf("%v, %v", points, err)
	}
}

// mockedExtents puts a generated mock kind measurer in place of the
// manufactory's, and puts the real one back when the test ends. A test that
// holds it does not run in parallel.
func mockedExtents(t *testing.T) *MockframeExtents {
	t.Helper()
	extents := NewMockframeExtents(gomock.NewController(t))
	previous := kindExtents
	kindExtents = extents
	t.Cleanup(func() { kindExtents = previous })
	return extents
}

// TestAKindThatCannotBeMeasuredHasNoMeasuredFraming
//
//	tests: placedFrameCorners
//	behaviour: a kind the manufactory cannot measure, or measures non-finite, is refused
//	added: 2026-12-11
func TestAKindThatCannotBeMeasuredHasNoMeasuredFraming(t *testing.T) {
	source := framedDocument(t, frameScene)
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	extents := mockedExtents(t)
	extents.EXPECT().Extent(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(maths.Box{}, errors.New("the kind has no extent"))
	extents.EXPECT().Extent(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(maths.Box{Min: maths.V(math.NaN(), 0, 0)}, nil)
	for range 2 {
		points, err := placedFrameCorners(scene, source, scene.Things()[0])
		if err == nil || points != nil ||
			!strings.Contains(err.Error(), "no finite native extent") {
			t.Errorf("%v, %v", points, err)
		}
	}
}

// TestAKindWithAFiniteExtentHasItsCorners
//
//	tests: placedFrameCorners
//	behaviour: a kind the manufactory measures to a finite box has its eight corners
//	added: 2026-12-11
//	anti-test of: TestAKindThatCannotBeMeasuredHasNoMeasuredFraming
func TestAKindWithAFiniteExtentHasItsCorners(t *testing.T) {
	// A finder that refuses every kind passes the positive and refuses
	// here.
	source := framedDocument(t, frameScene)
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	mockedExtents(t).EXPECT().Extent(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(maths.Box{Min: maths.V(-1, -1, -1), Max: maths.V(1, 1, 1)}, nil)
	points, err := placedFrameCorners(scene, source, scene.Things()[0])
	if err != nil || len(points) != 8 {
		t.Errorf("%v, %v", points, err)
	}
}

// TestAThingWithNoHeadingIsEnclosedInEveryYaw
//
//	tests: placedFrameCorners
//	behaviour: with no heading the corners are as wide as they are deep, about the thing
//	added: 2026-12-11
func TestAThingWithNoHeadingIsEnclosedInEveryYaw(t *testing.T) {
	source := framedDocument(t, framed(t, surveyPosition,
		surveyPosition+frameExtraThings))
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	thing, err := matchingFrameThing(scene, "rescue-cutter")
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, source, thing)
	if err != nil {
		t.Fatal(err)
	}
	left, right, near, far := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, point := range points {
		left, right = min(left, point.X), max(right, point.X)
		near, far = min(near, point.Z), max(far, point.Z)
	}
	if math.Abs((right-left)-(far-near)) > frameCloseness ||
		math.Abs((left+right)/2+9) > frameCloseness {
		t.Errorf("X [%g, %g], Z [%g, %g]", left, right, near, far)
	}
}

// TestAThingWithAHeadingIsLongerThanItIsDeep
//
//	tests: placedFrameCorners
//	behaviour: with a heading the corners keep the profile's own width and depth
//	added: 2026-12-11
//	anti-test of: TestAThingWithNoHeadingIsEnclosedInEveryYaw
func TestAThingWithAHeadingIsLongerThanItIsDeep(t *testing.T) {
	// A finder that encloses every yaw whatever the heading passes the
	// positive and gives a square here.
	source := framedDocument(t, frameScene)
	scene, err := set.Read(source.Name(), source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	points, err := placedFrameCorners(scene, source, scene.Things()[0])
	if err != nil {
		t.Fatal(err)
	}
	left, right, near, far := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, point := range points {
		left, right = min(left, point.X), max(right, point.X)
		near, far = min(near, point.Z), max(far, point.Z)
	}
	if math.Abs((right-left)-(far-near)) < frameCloseness {
		t.Errorf("X [%g, %g], Z [%g, %g]", left, right, near, far)
	}
}

// TestABoxWithNoFiniteOrderedCornersIsNotFinite
//
//	tests: finiteFrameBox
//	behaviour: a box with a NaN, an infinity or a minimum above its maximum is not finite
//	added: 2026-12-11
func TestABoxWithNoFiniteOrderedCornersIsNotFinite(t *testing.T) {
	for name, box := range map[string]maths.Box{
		"nan":      {Min: maths.V(math.NaN(), 0, 0), Max: maths.V(1, 1, 1)},
		"infinity": {Min: maths.V(0, 0, 0), Max: maths.V(math.Inf(1), 1, 1)},
		"reversed": {Min: maths.V(2, 0, 0), Max: maths.V(1, 1, 1)},
	} {
		if finiteFrameBox(box) {
			t.Errorf("%s: a box that is not finite and ordered passed", name)
		}
	}
}

// TestABoxOfOrderedFiniteCornersIsFinite
//
//	tests: finiteFrameBox
//	behaviour: a box of finite corners in order is finite
//	added: 2026-12-11
//	anti-test of: TestABoxWithNoFiniteOrderedCornersIsNotFinite
func TestABoxOfOrderedFiniteCornersIsFinite(t *testing.T) {
	// A check that refuses every box passes the positive and fails this.
	box := maths.Box{Min: maths.V(0, 0, 0), Max: maths.V(1, 1, 1)}
	if !finiteFrameBox(box) {
		t.Error("a finite ordered box was refused")
	}
}

// TestPointsBehindTheEyeOrBeyondTheFloatAreCountedBehind
//
//	tests: projectFrameMargins
//	behaviour: a point behind the eye, or one whose projection overflows, has no edge margin
//	added: 2026-12-11
func TestPointsBehindTheEyeOrBeyondTheFloatAreCountedBehind(t *testing.T) {
	raster := frameRaster(t)
	for name, point := range map[string]maths.Vec{
		"behind":   raster.eye.Out(maths.V(0, 0, 5)),
		"nan":      maths.V(math.NaN(), 0, 0),
		"overflow": raster.eye.Out(maths.V(1e308, 0, -1e-10)),
	} {
		got := projectFrameMargins(raster, []maths.Vec{point})
		if got.Behind != 1 || got.Edges != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestAPointAheadHasEdgeMargins
//
//	tests: projectFrameMargins
//	behaviour: a point straight ahead is in front and has margins on all four edges
//	added: 2026-12-11
//	anti-test of: TestPointsBehindTheEyeOrBeyondTheFloatAreCountedBehind
func TestAPointAheadHasEdgeMargins(t *testing.T) {
	// A projection that counts every point behind passes the positive and
	// has no edges here.
	raster := frameRaster(t)
	got := projectFrameMargins(raster,
		[]maths.Vec{raster.eye.Out(maths.V(0, 0, -10))})
	if got.Behind != 0 || got.Edges == nil {
		t.Errorf("%+v", got)
	}
}

// TestADirectionThatCannotBeAimedGivesNoMargin
//
//	tests: frameAimAt
//	behaviour: a zero direction, or one along the up vector, has minus infinity margin
//	added: 2026-12-11
func TestADirectionThatCannotBeAimedGivesNoMargin(t *testing.T) {
	raster := frameRaster(t)
	points := []maths.Vec{raster.eye.Out(maths.V(0, 0, -10))}
	for name, direction := range map[string]maths.Vec{
		"zero": {}, "along up": maths.YAxis,
	} {
		got := frameAimAt(raster, points, direction, maths.YAxis, false)
		if !math.IsInf(got.margin, -1) {
			t.Errorf("%s: margin %g", name, got.margin)
		}
	}
}

// TestADirectionAheadGivesAMargin
//
//	tests: frameAimAt
//	behaviour: the direction the camera faces gives a finite margin for a point ahead
//	added: 2026-12-11
//	anti-test of: TestADirectionThatCannotBeAimedGivesNoMargin
func TestADirectionAheadGivesAMargin(t *testing.T) {
	// An aim that gives no margin for any direction passes the positive
	// and fails this.
	raster := frameRaster(t)
	points := []maths.Vec{raster.eye.Out(maths.V(0, 0, -10))}
	got := frameAimAt(raster, points, raster.eye.Forward(), maths.YAxis, false)
	if math.IsInf(got.margin, 0) || got.margin <= 0 {
		t.Errorf("margin %g", got.margin)
	}
}

// TestAWrittenUpThatIsTheWorldUpAimsTheSameAsNone
//
//	tests: frameAimAt
//	behaviour: a written up vector equal to the world up gives the margin of no up vector
//	added: 2026-12-11
func TestAWrittenUpThatIsTheWorldUpAimsTheSameAsNone(t *testing.T) {
	raster := frameRaster(t)
	points := []maths.Vec{raster.eye.Out(maths.V(3, 0, -10))}
	forward := raster.eye.Forward()
	plain := frameAimAt(raster, points, forward, maths.YAxis, false)
	written := frameAimAt(raster, points, forward, maths.YAxis, true)
	if math.Abs(plain.margin-written.margin) > frameCloseness {
		t.Errorf("margins %g and %g", plain.margin, written.margin)
	}
}

// TestAWrittenUpThatIsRolledTurnsTheView
//
//	tests: frameAimAt
//	behaviour: a written up vector rolled about the aim gives a different margin
//	added: 2026-12-11
//	anti-test of: TestAWrittenUpThatIsTheWorldUpAimsTheSameAsNone
func TestAWrittenUpThatIsRolledTurnsTheView(t *testing.T) {
	// An aim that ignores a written up vector passes the positive and
	// gives the same margin here.
	raster := frameRaster(t)
	points := []maths.Vec{raster.eye.Out(maths.V(3, 0, -10))}
	forward := raster.eye.Forward()
	plain := frameAimAt(raster, points, forward, maths.YAxis, false)
	rolled := frameAimAt(raster, points, forward, maths.V(1, 1, 0).Unit(), true)
	if math.Abs(plain.margin-rolled.margin) < frameCloseness {
		t.Errorf("margins %g and %g", plain.margin, rolled.margin)
	}
}

// TestAnEnvelopeAroundTheEyeCannotBeAimedAt
//
//	tests: chooseSubjectAim
//	behaviour: points all about the eye have no aim that clears them, and the search stops
//	added: 2026-12-11
func TestAnEnvelopeAroundTheEyeCannotBeAimedAt(t *testing.T) {
	raster := frameRaster(t)
	var around []maths.Vec
	for _, x := range []float64{-1, 2} {
		for _, y := range []float64{-1, 2} {
			for _, z := range []float64{-1, 2} {
				around = append(around, raster.eye.Origin.Add(maths.V(x, y, z)))
			}
		}
	}
	start := frameAim{view: raster, direction: raster.eye.Forward(),
		margin: math.Inf(-1)}
	got := chooseSubjectAim(start, around, maths.YAxis, false)
	if !math.IsInf(got.margin, -1) {
		t.Errorf("margin %g", got.margin)
	}
}

// TestAnEnvelopeAheadIsAimedAtWithAClearEdge
//
//	tests: chooseSubjectAim
//	behaviour: points ahead and to one side are aimed at with a margin that is not negative
//	added: 2026-12-11
//	anti-test of: TestAnEnvelopeAroundTheEyeCannotBeAimedAt
func TestAnEnvelopeAheadIsAimedAtWithAClearEdge(t *testing.T) {
	// A search that gives up on every envelope passes the positive and
	// ends with minus infinity here.
	raster := frameRaster(t)
	var ahead []maths.Vec
	for _, x := range []float64{3, 5} {
		for _, y := range []float64{-1, 1} {
			ahead = append(ahead, raster.eye.Out(maths.V(x, y, -20)))
		}
	}
	margin := projectFrameMargins(raster, ahead).clearance()
	start := frameAim{view: raster, direction: raster.eye.Forward(),
		margin: margin}
	got := chooseSubjectAim(start, ahead, maths.YAxis, false)
	if math.IsInf(got.margin, 0) || got.margin < 0 {
		t.Errorf("margin %g", got.margin)
	}
}

// TestTheFramingKnowsNoThingByName
//
//	tests: framingWhere
//	behaviour: a named thing has no place for a static camera
//	added: 2026-12-11
func TestTheFramingKnowsNoThingByName(t *testing.T) {
	if place, found := framingWhere("survey-cutter"); found ||
		place != (maths.Vec{}) {
		t.Errorf("%v, %v", place, found)
	}
}

// TestAStaticCameraIsMeasuredWithNoThingNamed
//
//	tests: fitSubjectFrame
//	behaviour: a static camera at a wide lens is framed without any thing's place
//	added: 2026-12-11
//	anti-test of: TestTheFramingKnowsNoThingByName
func TestAStaticCameraIsMeasuredWithNoThingNamed(t *testing.T) {
	// A framing that needs the place of a thing to measure the camera
	// passes the positive and refuses here.
	roomy := framedDocument(t, framed(t, "wide: 63", "wide: 100"))
	got, _, err := fitSubjectFrame(roomy,
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || got == nil {
		t.Errorf("%v, %v", got, err)
	}
}

// refusedFramings are the scenes and requests a framing refuses, and what
// the refusal says.
func refusedFramings(t *testing.T) []struct {
	name, text, words, want string
} {
	t.Helper()
	const whole = "keep the whole cutter in frame"
	const reflected = "keep the whole cutter and its reflection in frame"
	const widening = whole + " and widen the lens if needed"
	return []struct{ name, text, words, want string }{
		{"terrain", terrainScene, whole, "shared metre frame"},
		{"no camera", framed(t, "  cameras:\n    dock: {location: "+
			"{at: [0, -20, 2]}, orientation: {look_at: [0, 18, 2]}}\n",
			"  cameras: {}\n"), whole, "needs an authored camera"},
		{"a world not in metres", framed(t, "    unit: 1\n", "    unit: 2\n"),
			whole, "static rectilinear camera"},
		{"an unknown subject", frameScene, "keep the whole pelican in frame",
			"no authored native subject"},
		{"no ocean", frameScene[:strings.Index(frameScene, "    ocean:\n")],
			reflected, "no authored ocean mean"},
		{"an eye under the water mean", framed(t,
			"      middle: [0, 0, 0]\n", "      middle: [0, 0, 5]\n"),
			reflected, "above the authored water mean"},
		{"a reflection off the water sheet", framed(t,
			"      unbounded: true\n", "      extent: "+smallSheet+
				"\n      samples: 9\n"),
			reflected, "beyond the authored water sheet"},
		{"an eye inside the subject", framed(t, "scale: 1.2",
			"scale: 40"), whole, "crosses the eye or camera plane"},
		{"a subject needing too wide a lens", framed(t, "scale: 1.2",
			"scale: 5.5"), widening, "would need"},
		{"a subject of a kind that deforms", withDrifter(t, kindMatching(t,
			func(row manufacture.Kind) bool { return manufacture.Deforms(row) })),
			"keep the whole drifter in frame", "no verified static native bounds"},
	}
}

// TestFramingRefusesWhatItCannotMeasure
//
//	tests: fitSubjectFrame
//	behaviour: scenes and requests the measurement cannot take are each refused with their reason
//	added: 2026-12-11
func TestFramingRefusesWhatItCannotMeasure(t *testing.T) {
	for _, each := range refusedFramings(t) {
		t.Run(each.name, func(t *testing.T) {
			got, _, err := fitSubjectFrame(framedDocument(t, each.text),
				frameAsk(t, each.words))
			if err == nil || got != nil || !strings.Contains(err.Error(),
				each.want) {
				t.Errorf("%v, %v, want a refusal saying %q", got, err, each.want)
			}
		})
	}
}

// TestAWideWaterSheetIsMeasuredAndFramed
//
//	tests: fitSubjectFrame
//	behaviour: with its reflection inside a finite water sheet the cutter is framed
//	added: 2026-12-11
//	anti-test of: TestFramingRefusesWhatItCannotMeasure
func TestAWideWaterSheetIsMeasuredAndFramed(t *testing.T) {
	// A fit that refuses every scene passes the refusal table and fails
	// this.
	sheet := framedDocument(t, framed(t, "      unbounded: true\n",
		"      extent: "+wideSheet+"\n      samples: 9\n"))
	got, receipt, err := fitSubjectFrame(sheet, frameAsk(t,
		"keep the whole cutter and its reflection in frame"))
	if err != nil || got == nil || receipt.Water == nil ||
		receipt.After.Reflection == nil {
		t.Errorf("%v, %+v, %v", got, receipt, err)
	}
}

// TestACameraWithAWrittenUpVectorIsFramed
//
//	tests: fitSubjectFrame
//	behaviour: a camera that writes the world up is framed by moving only its look_at
//	added: 2026-12-11
func TestACameraWithAWrittenUpVectorIsFramed(t *testing.T) {
	written := framedDocument(t, framed(t, "orientation: {look_at: [0, 18, 2]}",
		"orientation: {look_at: [0, 18, 2], up: [0, 0, 1]}"))
	readerThatSeesNoUp(t)
	got, receipt, err := fitSubjectFrame(written,
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || got == nil || len(receipt.Changed) != 1 {
		t.Errorf("%v, %+v, %v", got, receipt, err)
	}
}

// TestACameraRolledByItsUpVectorIsFramedDifferently
//
//	tests: fitSubjectFrame
//	behaviour: a camera rolled by its up vector is aimed somewhere else than an upright one
//	added: 2026-12-11
//	anti-test of: TestACameraWithAWrittenUpVectorIsFramed
func TestACameraRolledByItsUpVectorIsFramedDifferently(t *testing.T) {
	// A fit that ignores the written up vector passes the positive and
	// aims the rolled camera where it aims the upright one.
	ask := frameAsk(t, "keep the whole cutter in frame")
	upright, _, err := fitSubjectFrame(framedDocument(t, frameScene), ask)
	if err != nil {
		t.Fatal(err)
	}
	tilted := framedDocument(t, framed(t, "orientation: {look_at: [0, 18, 2]}",
		"orientation: {look_at: [0, 18, 2], up: [0.7071067811865476, 0, "+
			"0.7071067811865476]}"))
	readerThatSeesNoUp(t)
	rolled, _, err := fitSubjectFrame(tilted, ask)
	if err != nil {
		t.Fatal(err)
	}
	was, now := lookAtOf(t, upright), lookAtOf(t, rolled)
	if math.Abs(was[0]-now[0])+math.Abs(was[1]-now[1])+
		math.Abs(was[2]-now[2]) < frameCloseness {
		t.Errorf("both aim at %v", was)
	}
}

// TestAFrameThatAlreadyFitsSaysSoAndProposesNothing
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a cutter that already fits is said to fit and no proposal is made
//	added: 2026-12-11
func TestAFrameThatAlreadyFitsSaysSoAndProposesNothing(t *testing.T) {
	rig := framedRig(t, framed(t, "wide: 63", "wide: 100"))
	rig.loop.command(t.Context(), "keep the whole cutter in frame")
	wants(t, rig.out.String(), "already fits the dock camera")
	if rig.loop.pending != nil {
		t.Error("a proposal is pending for a view that fits")
	}
}

// TestAFixedAimWidensOnlyTheLens
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: with the aim kept and a narrow lens the proposal widens the lens alone
//	added: 2026-12-11
//	anti-test of: TestAFrameThatAlreadyFitsSaysSoAndProposesNothing
func TestAFixedAimWidensOnlyTheLens(t *testing.T) {
	// A loop that says every view fits passes the positive and proposes
	// nothing here.
	rig := framedRig(t, framed(t, "wide: 63", "wide: 15"))
	rig.proposalDrawn()
	rig.loop.command(t.Context(), "keep the whole cutter in frame keeping "+
		"the current aim and widen the lens if needed")
	wants(t, rig.out.String(), "Lens widened")
	if strings.Contains(rig.out.String(), "Aim adjusted and") ||
		rig.loop.pending == nil {
		t.Errorf("pending %v: %s", rig.loop.pending, rig.out)
	}
}

// TestAFreeAimMovesTheAimAndWidensTheLens
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: with a narrow lens and a free aim the proposal moves the aim and widens the lens
//	added: 2026-12-11
func TestAFreeAimMovesTheAimAndWidensTheLens(t *testing.T) {
	rig := framedRig(t, framed(t, "wide: 63", "wide: 15"))
	rig.proposalDrawn()
	rig.loop.command(t.Context(),
		"keep the whole cutter in frame and widen the lens if needed")
	wants(t, rig.out.String(), "Aim adjusted and lens widened")
}

// TestAnAimMovedAloneIsNotCalledAWidening
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a proposal that only moves the aim says the aim was adjusted and no lens was widened
//	added: 2026-12-11
//	anti-test of: TestAFreeAimMovesTheAimAndWidensTheLens
func TestAnAimMovedAloneIsNotCalledAWidening(t *testing.T) {
	// A loop that always says the lens was widened passes the positive and
	// says so here.
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	rig.loop.command(t.Context(), "keep the whole cutter in frame")
	wants(t, rig.out.String(), "Aim adjusted")
	if strings.Contains(rig.out.String(), "widened") {
		t.Errorf("said the lens was widened: %s", rig.out)
	}
}

// TestAFramingWithAnUnnamedConstraintIsRefused
//
//	tests: rashLoop.subjectFrameCommand, rashLoop.proposeSubjectFrame
//	behaviour: a constraint that names no camera aim or lens is refused and the refusal is said
//	added: 2026-12-11
func TestAFramingWithAnUnnamedConstraintIsRefused(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(),
		"keep the whole cutter in frame while ignoring physics")
	wants(t, rig.out.String(), "name any fixed camera aim or lens")
}

// TestAFramingWithANamedConstraintIsNotRefused
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a constraint that names the lens is taken and the framing goes on
//	added: 2026-12-11
//	anti-test of: TestAFramingWithAnUnnamedConstraintIsRefused
func TestAFramingWithANamedConstraintIsNotRefused(t *testing.T) {
	// A loop that refuses every constraint passes the positive and
	// refuses here.
	rig := framedRig(t, framed(t, "wide: 63", "wide: 100"))
	rig.loop.command(t.Context(),
		"keep the whole cutter in frame keeping the current lens")
	wants(t, rig.out.String(), "already fits")
	if strings.Contains(rig.out.String(), "name any fixed") {
		t.Errorf("refused a named constraint: %s", rig.out)
	}
}

// TestAProposalWaitsWhileAnotherIsPending
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: with a proposal pending a framing is refused until it is accepted or discarded
//	added: 2026-12-11
func TestAProposalWaitsWhileAnotherIsPending(t *testing.T) {
	rig := framedRig(t, frameScene)
	rig.loop.pending = &edits.Revision{}
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err == nil || !strings.Contains(err.Error(), "accept or discard") {
		t.Errorf("%v", err)
	}
}

// TestAProposalIsMadeWhenNothingIsPending
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: with nothing pending a framing that needs a change becomes the pending proposal
//	added: 2026-12-11
//	anti-test of: TestAProposalWaitsWhileAnotherIsPending
func TestAProposalIsMadeWhenNothingIsPending(t *testing.T) {
	// A loop that refuses every framing as pending passes the positive and
	// refuses here.
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || rig.loop.pending == nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestAMissingSceneFileStopsTheFraming
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a session whose scene file is gone cannot be refreshed and the framing stops
//	added: 2026-12-11
func TestAMissingSceneFileStopsTheFraming(t *testing.T) {
	rig := framedRig(t, frameScene)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("%v", err)
	}
}

// TestAHandEditedSceneIsWhatTheFramingMeasures
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a scene file edited by hand is read again and the framing is measured on it
//	added: 2026-12-11
//	anti-test of: TestAMissingSceneFileStopsTheFraming
func TestAHandEditedSceneIsWhatTheFramingMeasures(t *testing.T) {
	// A framing that stops on every refresh passes the positive and stops
	// here; one that measures the first text says no view fits.
	rig := framedRig(t, frameScene)
	roomy := []byte(framed(t, "wide: 63", "wide: 100"))
	if err := os.WriteFile(filepath.Join(rig.folder, edits.SceneFile), roomy,
		0o600); err != nil {
		t.Fatal(err)
	}
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
	wants(t, rig.out.String(), "already fits")
}

// TestAReceiptThatCannotBeWrittenStopsTheProposal
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a receipt that cannot be written is an error and no proposal is left pending
//	added: 2026-12-11
func TestAReceiptThatCannotBeWrittenStopsTheProposal(t *testing.T) {
	rig := framedRig(t, frameScene)
	rig.loop.folder = filepath.Join(t.TempDir(), "missing")
	rig.assesses()
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err == nil || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestAReceiptIsWrittenBesideTheSession
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a proposal writes its framing receipt in the loop's folder
//	added: 2026-12-11
//	anti-test of: TestAReceiptThatCannotBeWrittenStopsTheProposal
func TestAReceiptIsWrittenBesideTheSession(t *testing.T) {
	// A proposal that skips the receipt passes the positive, which looks
	// only at the error, and leaves no file here.
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(rig.folder,
		"full-frame-1.json")); err != nil {
		t.Errorf("no receipt: %v", err)
	}
}

// readerThatSees puts a generated mock set reader in place of the real one,
// which reads each text with the pairs of old and new text exchanged first.
// A document that says what the real reader would refuse reaches the
// framing's own handling of it this way.
func readerThatSees(t *testing.T, exchanges ...string) {
	t.Helper()
	exchange := strings.NewReplacer(exchanges...)
	mockedReader(t).EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
		func(file string, source []byte) (set.Set, error) {
			return set.DefaultReader().Read(file,
				[]byte(exchange.Replace(string(source))))
		}).AnyTimes()
}

// The camera lines the uneditable cameras change.
const (
	dockLookAt   = "look_at: [0, 18, 2]"
	dockWithTwin = "look_at: &aim [0, 18, 2]}}\n    twin: {location: " +
		"{at: [0, -20, 2]}, orientation: {look_at: *aim}}\n"
	twinLine = "    twin: {location: {at: [0, -20, 2]}, " +
		"orientation: {look_at: *aim}}\n"
)

// uneditableCameras are documents whose camera the framing cannot edit
// as written, the text the reader is to see in their place, and what the
// framing says.
func uneditableCameras(t *testing.T) []struct {
	name, text, words, want string
	exchanges               []string
} {
	t.Helper()
	const whole = "keep the whole cutter in frame"
	narrow := strings.Replace(framed(t, "wide: 63", "wide: 15"),
		"dock: {location", "dock: {wide: auto, location", 1)
	return []struct {
		name, text, words, want string
		exchanges               []string
	}{
		{"a look_at of two numbers", framed(t, dockLookAt,
			"look_at: [0, 18]"), whole, "needs a written look_at",
			[]string{"look_at: [0, 18]", dockLookAt}},
		{"an up vector of two numbers", framed(t, dockLookAt,
			dockLookAt+", up: [0, 1]"), whole, "needs a written camera up",
			[]string{", up: [0, 1]", ""}},
		{"a focus too far to be a number", framed(t, dockLookAt,
			"look_at: [1e308, 1e308, 0]"), whole, "finite number",
			[]string{"look_at: [1e308, 1e308, 0]", dockLookAt}},
		{"a field width that is not a number", narrow,
			whole + " and widen the lens if needed", "not a number",
			[]string{"wide: auto, ", ""}},
		{"a look_at another camera shares", framed(t, dockLookAt+"}}\n",
			dockWithTwin), whole, "changes more than the active camera",
			[]string{"look_at: &aim [0, 18, 2]", dockLookAt, twinLine, ""}},
	}
}

// TestFramingRefusesACameraItCannotEditAsWritten
//
//	tests: fitSubjectFrame
//	behaviour: a camera whose written aim, up vector, width or aliases cannot be edited is refused
//	added: 2026-12-11
func TestFramingRefusesACameraItCannotEditAsWritten(t *testing.T) {
	for _, each := range uneditableCameras(t) {
		t.Run(each.name, func(t *testing.T) {
			source := framedDocument(t, each.text)
			readerThatSees(t, each.exchanges...)
			got, _, err := fitSubjectFrame(source, frameAsk(t, each.words))
			if err == nil || got != nil || !strings.Contains(err.Error(),
				each.want) {
				t.Errorf("%v, %v, want a refusal saying %q", got, err, each.want)
			}
		})
	}
}

// TestACameraWithAWrittenLookAtIsEdited
//
//	tests: fitSubjectFrame
//	behaviour: a camera with a look_at of three numbers is aimed by editing them
//	added: 2026-12-11
//	anti-test of: TestFramingRefusesACameraItCannotEditAsWritten
func TestACameraWithAWrittenLookAtIsEdited(t *testing.T) {
	// A fit that refuses every camera passes the refusal table and fails
	// this.
	source := framedDocument(t, frameScene)
	readerThatSees(t, dockLookAt, dockLookAt)
	got, receipt, err := fitSubjectFrame(source,
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || got == nil || len(receipt.Changed) != 1 {
		t.Errorf("%v, %+v, %v", got, receipt, err)
	}
}

// TestACandidateThatReadsBackUnfittedIsRefused
//
//	tests: fitSubjectFrame
//	behaviour: an edit the reader reads back as still not fitting is refused at the original eye
//	added: 2026-12-11
func TestACandidateThatReadsBackUnfittedIsRefused(t *testing.T) {
	source := framedDocument(t, frameScene)
	mockedReader(t).EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
		func(file string, _ []byte) (set.Set, error) {
			return set.DefaultReader().Read(file, []byte(frameScene))
		}).Times(2)
	got, _, err := fitSubjectFrame(source,
		frameAsk(t, "keep the whole cutter in frame"))
	if err == nil || got != nil || !strings.Contains(err.Error(),
		"does not fit the full authored extent") {
		t.Errorf("%v, %v", got, err)
	}
}

// TestACandidateThatReadsBackFittedIsKept
//
//	tests: fitSubjectFrame
//	behaviour: an edit the reader reads back as fitting is kept
//	added: 2026-12-11
//	anti-test of: TestACandidateThatReadsBackUnfittedIsRefused
func TestACandidateThatReadsBackFittedIsKept(t *testing.T) {
	// A fit that refuses every candidate passes the positive and fails
	// this.
	source := framedDocument(t, frameScene)
	got, _, err := fitSubjectFrame(source,
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || got == nil {
		t.Errorf("%v, %v", got, err)
	}
}

// framedRigJudged is a loop over text whose checker reads through the
// reader it is given, with every assess of the bench passing.
func framedRigJudged(t *testing.T, text string,
	judge *checkmocks.MockReader) *loopRig {
	t.Helper()
	noSettings(t)
	source := framedDocument(t, text)
	inputs, err := readInputs(filepath.Dir(source.Name()),
		&loopOptions{scene: source.Name()}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	folder := t.TempDir()
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	workbench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	loop, err := newRashLoop(t.Context(), workbench, judge, inputs, folder,
		loopScreen{out: &out})
	if err != nil {
		t.Fatal(err)
	}
	if err := rememberSource(folder, source.Name()); err != nil {
		t.Fatal(err)
	}
	return &loopRig{loop: loop, bench: workbench, out: &out, folder: folder}
}

// TestAProposalTheCheckerRefusesIsAnErrorAndNotPending
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a framed set the checker will not read is an error and nothing is pending
//	added: 2026-12-11
func TestAProposalTheCheckerRefusesIsAnErrorAndNotPending(t *testing.T) {
	judge := checkmocks.NewMockReader(gomock.NewController(t))
	judge.EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ string, source []byte) error {
			if string(source) != frameScene {
				return errors.New("the checker will not read the proposal")
			}
			return nil
		}).AnyTimes()
	rig := framedRigJudged(t, frameScene, judge)
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err == nil || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestAProposalTheCheckerAcceptsIsPending
//
//	tests: rashLoop.proposeSubjectFrame
//	behaviour: a framed set the checker reads becomes the pending proposal
//	added: 2026-12-11
//	anti-test of: TestAProposalTheCheckerRefusesIsAnErrorAndNotPending
func TestAProposalTheCheckerAcceptsIsPending(t *testing.T) {
	// A loop that refuses every proposal passes the positive and refuses
	// here.
	judge := checkmocks.NewMockReader(gomock.NewController(t))
	judge.EXPECT().Read(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	rig := framedRigJudged(t, frameScene, judge)
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).Return(errNoRenderQueue)
	err := rig.loop.proposeSubjectFrame(t.Context(), "words",
		frameAsk(t, "keep the whole cutter in frame"))
	if err != nil || rig.loop.pending == nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestASubjectTheSceneLacksIsSaidAndNothingIsPending
//
//	tests: rashLoop.subjectFrameCommand, rashLoop.proposeSubjectFrame
//	behaviour: a framing the measurement refuses is said in the loop and nothing is pending
//	added: 2026-12-11
func TestASubjectTheSceneLacksIsSaidAndNothingIsPending(t *testing.T) {
	rig := framedRig(t, frameScene)
	rig.loop.command(t.Context(), "keep the whole pelican in frame")
	wants(t, rig.out.String(), "no authored native subject")
	if rig.loop.pending != nil {
		t.Error("a refused framing is pending")
	}
}

// TestASubjectTheSceneHasIsNotSaidToBeMissing
//
//	tests: rashLoop.subjectFrameCommand, rashLoop.proposeSubjectFrame
//	behaviour: a subject the scene has is framed and not reported as missing
//	added: 2026-12-11
//	anti-test of: TestASubjectTheSceneLacksIsSaidAndNothingIsPending
func TestASubjectTheSceneHasIsNotSaidToBeMissing(t *testing.T) {
	// A loop that reports every subject missing passes the positive and
	// says so here.
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	rig.loop.command(t.Context(), "keep the whole cutter in frame")
	if strings.Contains(rig.out.String(), "no authored native subject") ||
		rig.loop.pending == nil {
		t.Errorf("pending %v: %s", rig.loop.pending, rig.out)
	}
}

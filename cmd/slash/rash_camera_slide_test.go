package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

const (
	// The farthest slide the loop takes, in metres.
	farthestSlide = 10000 // chosen: the limit proposeCameraSlide states
	// A slide just past the limit.
	pastTheLimit = farthestSlide + 1 // chosen: the first refused whole metre
	// The metres of the slide most tests ask for.
	someSlide = 5 // chosen: the distance the loop's other slide tests use
	// How closely a moved coordinate must match what was asked.
	slideTolerance = 1e-8 // chosen: the slide's own tolerance
)

// straightUp aims the framing fixture's camera so nearly straight up that
// the slide finds no horizontal side, yet the camera still measures.
const straightUp = "look_at: [0.000000001, -20, 22]"

// slidSet reads the document with the real reader, the way a mocked
// reader gives it back, so a test can hand slideCamera another document
// than the one the reader saw.
func slidSet(t *testing.T, document *setdoc.Document) set.Set {
	t.Helper()
	scene, err := set.DefaultReader().Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

// readerSeeing makes the set reader answer every read with the set of
// the document, whatever text it is asked for.
func readerSeeing(t *testing.T, document *setdoc.Document) {
	t.Helper()
	scene := slidSet(t, document)
	mockedReader(t).EXPECT().Read(gomock.Any(), gomock.Any()).
		Return(scene, nil).AnyTimes()
}

// slidDocument is the framing fixture with its first matching text
// replaced.
func slidDocument(t *testing.T, old, replacement string) *setdoc.Document {
	t.Helper()
	return framedDocument(t, framed(t, old, replacement))
}

// TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
//
//	tests: slideCamera
//	behaviour: a slide to the right changes only the eye and target, east by the distance
//	added: 2026-12-11
func TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset(t *testing.T) {
	original := framedDocument(t, frameScene)
	shifted, name, err := slideCamera(original, someSlide, "right")
	if err != nil || name != "dock" {
		t.Fatalf("%v, %q, %v", shifted, name, err)
	}
	changes, err := original.Changed(shifted)
	want := []string{"scene.cameras.dock.location.at", "scene.cameras.dock.orientation.look_at"}
	if err != nil || !slices.Equal(changes, want) {
		t.Fatalf("changed %v, %v", changes, err)
	}
	for _, path := range []string{"location", "orientation"} {
		key := map[string]string{"location": "at", "orientation": "look_at"}[path]
		place, _ := setdoc.NewPath("scene", "cameras", "dock", path, key)
		was, _ := original.SequenceNumbers(place)
		now, _ := shifted.SequenceNumbers(place)
		if math.Abs(now[0]-was[0]-someSlide) > slideTolerance || now[1] != was[1] || now[2] != was[2] {
			t.Errorf("%s went from %v to %v", key, was, now)
		}
	}
}

// TestSlideCameraNeedsACameraToSlide
//
//	tests: slideCamera
//	behaviour: a set the reader gives with no camera is refused, saying it needs one
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraNeedsACameraToSlide(t *testing.T) {
	// A slide that took the first of no cameras would panic or slide
	// nothing; one that always slides passes the positive and not this.
	mockedReader(t).EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, nil)
	got, name, err := slideCamera(framedDocument(t, frameScene), someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "authored camera") || got != nil || name != "" {
		t.Errorf("%v, %q, %v", got, name, err)
	}
}

// TestSlideCameraNeedsAMeasurableCamera
//
//	tests: slideCamera
//	behaviour: a camera in a scene that is not in metres is refused as not statically checkable
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraNeedsAMeasurableCamera(t *testing.T) {
	// A slide that did not measure the camera would move it by guesswork
	// and pass the positive.
	original := slidDocument(t, "unit: 1\n", "unit: 1000\n")
	got, _, err := slideCamera(original, someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "static rectilinear camera") || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestSlideCameraRefusesALookStraightUpOrDown
//
//	tests: slideCamera
//	behaviour: a camera aimed straight up has no left or right and the slide is refused
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraRefusesALookStraightUpOrDown(t *testing.T) {
	// A slide that took any cross product as the side passes the positive
	// and moves the camera along a zero vector here.
	original := slidDocument(t, "look_at: [0, 18, 2]", straightUp)
	got, _, err := slideCamera(original, someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "vertical aim") || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestSlideCameraNeedsAnEyeAndTargetWrittenAsThreeNumbers
//
//	tests: slideCamera
//	behaviour: an eye or a target that is not three written numbers is refused as not authored
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraNeedsAnEyeAndTargetWrittenAsThreeNumbers(t *testing.T) {
	// A slide that edited whatever numbers it found passes the positive
	// and moves a two number target here.
	for _, replacement := range []string{"look_at: [0, 18]", "look_at: dock", "look_at: [0, 18, up]"} {
		original := slidDocument(t, "look_at: [0, 18, 2]", replacement)
		readerSeeing(t, framedDocument(t, frameScene))
		got, _, err := slideCamera(original, someSlide, "left")
		if err == nil || !strings.Contains(err.Error(), "authored static eye and target") || got != nil {
			t.Errorf("%q gave %v, %v", replacement, got, err)
		}
	}
}

// TestSlideCameraRefusesAnEditTheDocumentCannotTake
//
//	tests: slideCamera
//	behaviour: a slide that would write a number too large to be finite gives the document's error
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraRefusesAnEditTheDocumentCannotTake(t *testing.T) {
	// A slide that wrote whatever sum it got passes the positive and
	// writes infinity here.
	original := slidDocument(t, "at: [0, -20, 2]", "at: [1.7e308, -20, 2]")
	readerSeeing(t, framedDocument(t, frameScene))
	got, _, err := slideCamera(original, math.MaxFloat64, "right")
	if err == nil || !strings.Contains(err.Error(), "finite") || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestSlideCameraOfNothingChangesNothingAndIsRefused
//
//	tests: slideCamera
//	behaviour: a slide of no distance changes no value and is refused as outside eye and target
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraOfNothingChangesNothingAndIsRefused(t *testing.T) {
	// A slide that returned its candidate whatever changed passes the
	// positive and returns a copy of the source here.
	got, _, err := slideCamera(framedDocument(t, frameScene), 0, "right")
	if err == nil || !strings.Contains(err.Error(), "stay within") || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestSlideCameraChecksTheCandidateKeptTheView
//
//	tests: slideCamera
//	behaviour: a candidate the reader shows unmoved is refused as not keeping height, aim and lens
//	added: 2026-12-11
//	anti-test of: TestSlideCameraMovesEyeAndTargetByTheSameFlatOffset
func TestSlideCameraChecksTheCandidateKeptTheView(t *testing.T) {
	// A slide that trusted its own edits passes the positive and returns
	// a candidate the reader says did not move.
	original := framedDocument(t, frameScene)
	readerSeeing(t, original)
	got, _, err := slideCamera(original, someSlide, "right")
	if err == nil || !strings.Contains(err.Error(), "did not preserve") || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: a slide of the farthest distance becomes the pending proposal, said and drawn
//	added: 2026-12-11
func TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance(t *testing.T) {
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	err := rig.loop.proposeCameraSlide(t.Context(), "slide it", farthestSlide, "right")
	if err != nil || rig.loop.pending == nil {
		t.Fatalf("%v, pending %v", err, rig.loop.pending)
	}
	wants(t, rig.out.String(), "Proposed sliding dock 10000 m right", "Type accept to keep this camera position")
}

// TestProposeCameraSlideRefusesADistanceOutOfRange
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: no distance, a negative one, one past the limit or not a number is refused
//	added: 2026-12-11
//	anti-test of: TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
func TestProposeCameraSlideRefusesADistanceOutOfRange(t *testing.T) {
	// A proposal that took any distance passes the positive, which asks
	// the farthest one, and takes these.
	rig := framedRig(t, frameScene)
	for _, distance := range []float64{0, -someSlide, pastTheLimit, math.NaN(), math.Inf(1)} {
		err := rig.loop.proposeCameraSlide(t.Context(), "slide it", distance, "left")
		if err == nil || !strings.Contains(err.Error(), "positive camera slide distance") || rig.loop.pending != nil {
			t.Errorf("%g gave %v, pending %v", distance, err, rig.loop.pending)
		}
	}
}

// TestProposeCameraSlideWaitsWhileAnotherProposalIsPending
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: with a proposal pending the slide is refused until it is accepted or discarded
//	added: 2026-12-11
//	anti-test of: TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
func TestProposeCameraSlideWaitsWhileAnotherProposalIsPending(t *testing.T) {
	// A proposal that replaced the pending one passes the positive and
	// replaces it here.
	rig := framedRig(t, frameScene)
	held := &edits.Revision{}
	rig.loop.pending = held
	err := rig.loop.proposeCameraSlide(t.Context(), "slide it", someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "accept or discard") || rig.loop.pending != held {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestProposeCameraSlideStopsWhenTheSceneFileIsGone
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: a session whose scene file is gone cannot be refreshed and the slide stops
//	added: 2026-12-11
//	anti-test of: TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
func TestProposeCameraSlideStopsWhenTheSceneFileIsGone(t *testing.T) {
	// A proposal that slid the document it held before refreshing passes
	// the positive and proposes here.
	rig := framedRig(t, frameScene)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	err := rig.loop.proposeCameraSlide(t.Context(), "slide it", someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "could not be read") || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestProposeCameraSlideGivesBackAnUncheckableSlide
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: a camera that cannot be slid gives that refusal and leaves nothing pending
//	added: 2026-12-11
//	anti-test of: TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
func TestProposeCameraSlideGivesBackAnUncheckableSlide(t *testing.T) {
	// A proposal that made a revision of whatever slideCamera gave passes
	// the positive and fails on a nil candidate here.
	rig := framedRig(t, framed(t, "look_at: [0, 18, 2]", straightUp))
	err := rig.loop.proposeCameraSlide(t.Context(), "slide it", someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), "vertical aim") || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestProposeCameraSlideGivesBackASlideSlayerRefuses
//
//	tests: rashLoop.proposeCameraSlide
//	behaviour: a slide the revision check refuses gives that refusal and leaves nothing pending
//	added: 2026-12-11
//	anti-test of: TestProposeCameraSlideHoldsTheFarthestSlideForAcceptance
func TestProposeCameraSlideGivesBackASlideSlayerRefuses(t *testing.T) {
	// A proposal that held every checked slide passes the positive and
	// holds one the judge refused here.
	refusal := errors.New("not drawable")
	rig := framedRig(t, frameScene)
	rig.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(refusal)
	err := rig.loop.proposeCameraSlide(t.Context(), "slide it", someSlide, "left")
	if err == nil || !strings.Contains(err.Error(), refusal.Error()) || rig.loop.pending != nil {
		t.Errorf("%v, pending %v", err, rig.loop.pending)
	}
}

// TestCameraSlideCommandProposesTheSlideItIsAsked
//
//	tests: rashLoop.cameraSlideCommand
//	behaviour: a polite slide request with a number is taken and proposed in the direction asked
//	added: 2026-12-11
func TestCameraSlideCommandProposesTheSlideItIsAsked(t *testing.T) {
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	taken := rig.loop.cameraSlideCommand(t.Context(), "Could you slide the camera 5 metres to the left.")
	if !taken || rig.loop.pending == nil {
		t.Fatalf("taken %v, pending %v", taken, rig.loop.pending)
	}
	wants(t, rig.out.String(), "Proposed sliding dock 5 m left")
}

// TestCameraSlideCommandLeavesOtherWordsAlone
//
//	tests: rashLoop.cameraSlideCommand
//	behaviour: words that name no distance, unit or side are not taken and propose nothing
//	added: 2026-12-11
//	anti-test of: TestCameraSlideCommandProposesTheSlideItIsAsked
func TestCameraSlideCommandLeavesOtherWordsAlone(t *testing.T) {
	// A command that took every camera request passes the positive and
	// takes these.
	rig := framedRig(t, frameScene)
	for _, words := range []string{
		"move the camera back", "slide the camera 5 metres up", "slide the lamp 5 metres left",
		"slide the camera left",
	} {
		if rig.loop.cameraSlideCommand(t.Context(), words) || rig.loop.pending != nil || rig.out.Len() != 0 {
			t.Errorf("%q was taken: %s", words, rig.out)
		}
	}
}

// TestCameraSlideCommandReadsADistanceWrittenInWords
//
//	tests: rashLoop.cameraSlideCommand
//	behaviour: a distance spelled out in words is read as its number
//	added: 2026-12-11
//	anti-test of: TestCameraSlideCommandProposesTheSlideItIsAsked
func TestCameraSlideCommandReadsADistanceWrittenInWords(t *testing.T) {
	// A command that read digits only passes the positive and asks for no
	// distance here.
	rig := framedRig(t, frameScene)
	rig.proposalDrawn()
	taken := rig.loop.cameraSlideCommand(t.Context(), "shift the camera two metres right")
	if !taken || rig.loop.pending == nil {
		t.Fatalf("taken %v, pending %v", taken, rig.loop.pending)
	}
	wants(t, rig.out.String(), "Proposed sliding dock 2 m right")
}

// TestCameraSlideCommandSaysWhyASlideIsRefused
//
//	tests: rashLoop.cameraSlideCommand
//	behaviour: a request that is taken and refused says the refusal and proposes nothing
//	added: 2026-12-11
//	anti-test of: TestCameraSlideCommandProposesTheSlideItIsAsked
func TestCameraSlideCommandSaysWhyASlideIsRefused(t *testing.T) {
	// A command that dropped the error passes the positive and says
	// nothing here.
	rig := framedRig(t, frameScene)
	taken := rig.loop.cameraSlideCommand(t.Context(), "move the camera 20000 metres right")
	if !taken || rig.loop.pending != nil {
		t.Fatalf("taken %v, pending %v", taken, rig.loop.pending)
	}
	wants(t, rig.out.String(), "up to 10000 metres")
}

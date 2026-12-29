package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// cameraModelTarget is a local model server the camera tests never reach.
func cameraModelTarget() rashTarget {
	return rashTarget{endpoint: "http://127.0.0.1:9", standalone: true}
}

// TestAuthoredCameraProposesWhenTheJudgeAgrees
//
//	tests: rashLoop.handleAuthoredCamera
//	behaviour: a named camera that Slayer accepts becomes a waiting proposal and is announced
//	added: 2026-12-11
func TestAuthoredCameraProposesWhenTheJudgeAgrees(t *testing.T) {
	rig := authoredCameraRig(t)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "camera dock-height")
	if rig.loop.pending == nil {
		t.Fatal("an accepted camera selection left no proposal")
	}
	wants(t, rig.out.String(), "Proposed authored camera dock-height")
}

// TestAuthoredCameraRefusesWhatTheSceneOrTheJudgeCannotTake
//
//	tests: rashLoop.handleAuthoredCamera, rashLoop.authoredCameraCommand
//	behaviour: no cameras, an order that changes values, no local model and a refusing judge each stop
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraProposesWhenTheJudgeAgrees
func TestAuthoredCameraRefusesWhatTheSceneOrTheJudgeCannotTake(t *testing.T) {
	// A broken implementation that proposes every camera it is asked
	// for, whatever the scene or the judge says, passes the positive test
	// and fails here.
	bare := authoredCameraRigEdited(t, func(source string) string {
		return strings.Replace(source, "  cameras:\n", "  unused:\n", 1)
	})
	bare.loop.command(t.Context(), "cameras")
	wants(t, bare.out.String(), "no authored cameras")

	// A value tagged a whole number that is not one cannot be read, so
	// the scene cannot be proved to keep its values when the order changes.
	unequal := authoredCameraRigEdited(t, func(source string) string {
		return strings.Replace(source, "name: private scene name", "name: private scene name\n  note: !!int abc", 1)
	})
	unequal.loop.command(t.Context(), "camera dock-height")
	wants(t, unequal.out.String(), "changed scene values")

	unmodelled := authoredCameraRig(t)
	if !unmodelled.loop.authoredCameraCommand(t.Context(), "Bring the camera down to dock height.") {
		t.Error("a framing request was not taken as a camera request")
	}
	wants(t, unmodelled.out.String(), "needs the local model")

	judged := authoredCameraRig(t)
	judged.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(errors.New("not drawable")).AnyTimes()
	judged.loop.command(t.Context(), "camera dock-height")
	if judged.loop.pending != nil || strings.Contains(judged.out.String(), "Proposed authored camera") {
		t.Errorf("a camera the judge refused was proposed:\n%s", judged.out.String())
	}
	for name, rig := range map[string]*loopRig{"bare": bare, "unequal": unequal, "unmodelled": unmodelled} {
		if rig.loop.pending != nil {
			t.Errorf("%s: a refused request left a proposal", name)
		}
	}
}

// TestAuthoredCameraCatalogGivesFixedCamerasTheirEyes
//
//	tests: authoredCameraCatalog
//	behaviour: every camera that stands at a place is listed with its eye and aim in east, north, up
//	added: 2026-12-11
func TestAuthoredCameraCatalogGivesFixedCamerasTheirEyes(t *testing.T) {
	rig := authoredCameraRig(t)
	options, err := authoredCameraCatalog(rig.loop.session.Document(), []string{"front", "dock-height"})
	if err != nil || len(options) != 2 || options[1].Name != "dock-height" ||
		options[1].Eye != [3]float64{.25, -4, -.5} {
		t.Fatalf("catalog %+v: %v", options, err)
	}
}

// TestAuthoredCameraCatalogSkipsCamerasStoodOffThings
//
//	tests: authoredCameraCatalog
//	behaviour: a camera that stands off a thing has no fixed eye and is left out of the catalog
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraCatalogGivesFixedCamerasTheirEyes
func TestAuthoredCameraCatalogSkipsCamerasStoodOffThings(t *testing.T) {
	// A broken implementation that lists every named camera, with an
	// empty eye for those it cannot place, passes the positive test and
	// fails here.
	raw := strings.Replace(string(sets.ClayBall()), "  world:\n", `    off-thing:
      location: {loc_relative: {object: stone, standoff_x: 0, standoff_y: -4, standoff_z: 1}}
      orientation: {point_to: stone, alpha: 0}
  world:
`, 1)
	raw = strings.Replace(raw, "  set:\n    things: {}\n", "  set:\n    things:\n      stone: {kind: pebble, seed: 1, east: 2, north: 2}\n", 1)
	source, err := setdoc.NewDocument("off.yaml", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	options, err := authoredCameraCatalog(source, []string{"front", "off-thing"})
	if err != nil || len(options) != 1 || options[0].Name != "front" {
		t.Fatalf("catalog %+v: %v", options, err)
	}
}

// TestAuthoredCameraSuggestionAsksWhenTheModelServerAnswers
//
//	tests: rashLoop.suggestAuthoredCamera
//	behaviour: a model server that answers is asked, and the camera it names is chosen
//	added: 2026-12-11
func TestAuthoredCameraSuggestionAsksWhenTheModelServerAnswers(t *testing.T) {
	rig := authoredCameraRig(t)
	target := cameraModelTarget()
	chat, ready, model, _, _ := readied(t, target)
	rig.loop.localCamera = func() (rashSession, string, error) { return chat, "m", nil }
	ready.EXPECT().Answers(gomock.Any(), target.endpoint).Return(true)
	model.EXPECT().Complete(gomock.Any(), authoredCameraInstruction, gomock.Any()).Return(`{"camera":"dock-height"}`, nil)
	source := rig.loop.session.Document()
	name, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, []string{"front", "dock-height"}, "lower")
	if err != nil || name != "dock-height" {
		t.Fatalf("chose %q: %v", name, err)
	}
}

// TestAuthoredCameraSuggestionStopsWhenTheModelServerIsDown
//
//	tests: rashLoop.suggestAuthoredCamera
//	behaviour: a model server that does not answer is a refusal, and the model is never asked
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraSuggestionAsksWhenTheModelServerAnswers
func TestAuthoredCameraSuggestionStopsWhenTheModelServerIsDown(t *testing.T) {
	// A broken implementation that asks the model without waiting for
	// its server passes the positive test and fails here, on the
	// model mock's unexpected call.
	rig := authoredCameraRig(t)
	target := cameraModelTarget()
	chat, ready, _, _, _ := readied(t, target)
	rig.loop.localCamera = func() (rashSession, string, error) { return chat, "m", nil }
	ready.EXPECT().Answers(gomock.Any(), target.endpoint).Return(false)
	source := rig.loop.session.Document()
	if name, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, []string{"front", "dock-height"}, "lower"); err == nil {
		t.Fatalf("a server that is down chose %q", name)
	}
}

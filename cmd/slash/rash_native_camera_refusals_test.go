package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/set/mocks"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// longCameraSource is the clay ball set with several cameras whose names
// are so long that their catalog cannot fit one local comparison.
func longCameraSource(t *testing.T) *setdoc.Document {
	t.Helper()
	var cameras strings.Builder
	// A plain YAML key may be at most 1024 characters long.
	for index := range 20 {
		fmt.Fprintf(&cameras, "    %s:\n      location: {at: [0, -%d, 0]}\n      orientation: {look_at: [0, 0, 0]}\n",
			strings.Repeat(string(rune('a'+index)), 1000), index+3)
	}
	raw := strings.Replace(string(sets.ClayBall()), "  cameras:\n", "  cameras:\n"+cameras.String(), 1)
	document, err := setdoc.NewDocument("long.yaml", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestAuthoredCameraRefusesUnknownNamesAndKeepsTheCurrentOne
//
//	tests: rashLoop.authoredCameraCommand, rashLoop.handleAuthoredCamera
//	behaviour: an unknown camera is refused by name, the current one is reported, film talk is not captured
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraListsCompletesAndAcceptsOnlyTheOrder
func TestAuthoredCameraRefusesUnknownNamesAndKeepsTheCurrentOne(t *testing.T) {
	// A broken implementation that proposes any named camera passes the
	// positive test, which names a real one, and fails here.
	rig := authoredCameraRig(t)
	if !rig.loop.authoredCameraCommand(t.Context(), "camera nowhere") {
		t.Fatal("an unknown camera name was not handled")
	}
	wants(t, rig.out.String(), "no authored camera")
	rig.loop.command(t.Context(), "camera front")
	wants(t, rig.out.String(), "The current camera is front")
	if rig.loop.pending != nil {
		t.Fatal("a refused or current camera made a proposal")
	}
	if rig.loop.authoredCameraCommand(t.Context(), "Camera exposure 0.9") {
		t.Fatal("a film control was taken as a camera name")
	}
}

// TestAuthoredCameraSelectorRefusesWhatItCannotOpen
//
//	tests: openAuthoredCameraSelector
//	behaviour: a bad native companion file and the reserved layout model refuse to open a selector
//	added: 2026-12-11
func TestAuthoredCameraSelectorRefusesWhatItCannotOpen(t *testing.T) {
	run := newNativeRun(t, "", "bogus 1\n")
	if _, _, err := openAuthoredCameraSelector(run.root, slayerconfig.Settings{}, run.notices); err == nil {
		t.Error("a bad companion file opened a selector")
	}
	reserved := newNativeRun(t, "", "rash-layout-model qwen3:0.6b\nrash-layout-endpoint http://127.0.0.1:1\n")
	if _, _, err := openAuthoredCameraSelector(reserved.root, slayerconfig.Settings{}, reserved.out); err == nil {
		t.Error("the reserved model opened a selector")
	}
}

// TestAuthoredCameraSelectorOpensASessionForTheLocalModel
//
//	tests: openAuthoredCameraSelector
//	behaviour: a configured local layout model gives a session and the model's name
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraSelectorRefusesWhatItCannotOpen
func TestAuthoredCameraSelectorOpensASessionForTheLocalModel(t *testing.T) {
	// A broken implementation that refuses every selector passes the
	// positive test and fails here.
	run := newNativeRun(t, "", nativeLocalModels)
	chat, name, err := openAuthoredCameraSelector(run.root, slayerconfig.Settings{}, run.out)
	if err != nil || name != "layout-fixture" || chat.model == nil {
		t.Fatalf("session %+v, name %q, error %v", chat, name, err)
	}
}

// TestAuthoredCameraSuggestionRefusesWhatItCannotCompare
//
//	tests: rashLoop.suggestAuthoredCamera, authoredCameraCatalog
//	behaviour: too many cameras, a huge catalog, a refused read, no local model and model errors refuse
//	added: 2026-12-11
func TestAuthoredCameraSuggestionRefusesWhatItCannotCompare(t *testing.T) {
	rig := authoredCameraRig(t)
	source := rig.loop.session.Document()
	names, err := cameraNames(source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	many := make([]string, authoredCameraMaxOptions+1)
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, many, "lower"); err == nil {
		t.Error("too many cameras were compared")
	}
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, names, strings.Repeat("x", authoredCameraMaxRequest+1)); err == nil {
		t.Error("an over-long request was compared")
	}
	huge := longCameraSource(t)
	hugeNames, err := cameraNames(huge.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), huge, hugeNames, "lower"); err == nil ||
		!strings.Contains(err.Error(), "too large") {
		t.Errorf("a huge catalog was compared: %v", err)
	}
	rig.loop.localCamera = nil
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, names, "lower"); err == nil ||
		!strings.Contains(err.Error(), "needs the local model") {
		t.Errorf("no local model was accepted: %v", err)
	}
	rig.loop.localCamera = func() (rashSession, string, error) { return rashSession{}, "", errors.New("no session") }
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, names, "lower"); err == nil {
		t.Error("a failed session was used")
	}
	chat, model, _, _ := opened(t)
	rig.loop.localCamera = func() (rashSession, string, error) { return chat, "m", nil }
	model.EXPECT().Complete(gomock.Any(), authoredCameraInstruction, gomock.Any()).Return("", errors.New("model down"))
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, names, "lower"); err == nil {
		t.Error("a failed model call was accepted")
	}
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable"))
	useSetReader(t, reader)
	if _, _, err := rig.loop.suggestAuthoredCamera(t.Context(), source, names, "lower"); err == nil {
		t.Error("a scene the reader refused was compared")
	}
}

// TestAuthoredCameraSuggestionAnswersOrFindsNothingToCompare
//
//	tests: rashLoop.suggestAuthoredCamera, authoredCameraCatalog
//	behaviour: a camera that is not in the scene leaves nothing to compare, and a real one is chosen
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraSuggestionRefusesWhatItCannotCompare
func TestAuthoredCameraSuggestionAnswersOrFindsNothingToCompare(t *testing.T) {
	// A broken implementation that refuses every comparison passes the
	// positive test and fails here.
	rig := authoredCameraRig(t)
	source := rig.loop.session.Document()
	name, _, err := rig.loop.suggestAuthoredCamera(context.Background(), source, []string{"nowhere"}, "lower")
	if name != "" || err != nil {
		t.Fatalf("a missing camera gave %q, %v", name, err)
	}
	chat, model, _, _ := opened(t)
	rig.loop.localCamera = func() (rashSession, string, error) { return chat, "m", nil }
	model.EXPECT().Complete(gomock.Any(), authoredCameraInstruction, gomock.Any()).Return(`{"camera":"dock-height"}`, nil)
	name, label, err := rig.loop.suggestAuthoredCamera(t.Context(), source, []string{"front", "dock-height"}, "lower")
	if err != nil || name != "dock-height" || label != "m" {
		t.Fatalf("chose %q (%q), %v", name, label, err)
	}
}

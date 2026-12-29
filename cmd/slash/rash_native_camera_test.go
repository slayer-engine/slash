package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// TestAuthoredCameraListsCompletesAndAcceptsOnlyTheOrder
//
//	tests: rashLoop.authoredCameraCommand, rashLoop.handleAuthoredCamera, preferAuthoredCamera
//	behaviour: cameras are listed and completed, and an accepted selection changes only their order
//	added: 2026-12-09
func TestAuthoredCameraListsCompletesAndAcceptsOnlyTheOrder(t *testing.T) {
	rig := authoredCameraRig(t)
	original := rig.loop.session.Document()
	rig.loop.command(t.Context(), "cameras")
	wants(t, rig.out.String(), "Authored cameras", "front (current)", "dock-height")
	words := (&rashCompleter{loop: rig.loop}).words("camera d")
	if !slices.Contains(words, "camera dock-height") {
		t.Fatalf("authored camera was missing from completion: %v", words)
	}
	rig.loop.refineHelp()
	wants(t, rig.out.String(), "camera dock-height", "Add 7 degrees to the field of view")
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), "camera dock-height")
	if rig.loop.pending == nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatal("camera selection did not wait for acceptance")
	}
	rig.loop.command(t.Context(), "accept")
	current := rig.loop.session.Document()
	if changed, err := original.Changed(current); err != nil || len(changed) != 0 {
		t.Fatalf("camera selection changed scene values: %v, %v", changed, err)
	}
	if names, err := cameraNames(current.Bytes()); err != nil || !slices.Equal(names, []string{"dock-height", "front"}) {
		t.Fatalf("camera order after accept was %v: %v", names, err)
	}
	turns := rig.loop.session.Turns()
	if len(turns) != 1 || turns[0].Report().Verdicts()[4].Name() != check.Preserved ||
		turns[0].Report().Verdicts()[4].Standing() != check.Passed {
		t.Fatalf("camera selection was not checked as a preserving edit: %v", turns)
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatalf("undo did not restore the exact original: %v", err)
	}
}

// TestAuthoredCameraUsesOnlyNativeCoordinatesAndCanDecline
//
//	tests: rashLoop.suggestAuthoredCamera, authoredCameraCatalog, readAuthoredCameraChoice
//	behaviour: a framing request sends the model only native camera coordinates and may be declined
//	added: 2026-12-09
func TestAuthoredCameraUsesOnlyNativeCoordinatesAndCanDecline(t *testing.T) {
	rig := authoredCameraRig(t)
	chat, model, _, _ := opened(t)
	rig.loop.localCamera = func() (rashSession, string, error) { return chat, "qwen3.5:4b", nil }
	const framing = "Bring the camera down to dock height and keep the reflection."
	model.EXPECT().Complete(gomock.Any(), authoredCameraInstruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			var info struct {
				Request string                 `json:"request"`
				Current string                 `json:"current"`
				Cameras []authoredCameraOption `json:"cameras"`
			}
			if err := json.Unmarshal([]byte(prompt), &info); err != nil {
				t.Fatal(err)
			}
			if info.Request != framing || info.Current != "front" || len(info.Cameras) != 2 ||
				info.Cameras[1].Name != "dock-height" || info.Cameras[1].Eye != [3]float64{0.25, -4, -.5} {
				t.Fatalf("selector did not receive the true authored camera coordinates: %+v", info)
			}
			if strings.Contains(prompt, "private-sidecar") || strings.Contains(prompt, "private scene name") ||
				strings.Contains(prompt, rig.folder) || strings.Contains(prompt, "vehicle:") {
				t.Fatalf("selector saw data outside its camera catalog: %s", prompt)
			}
			return `{"camera":"dock-height"}`, nil
		})
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	rig.loop.command(t.Context(), framing)
	wants(t, rig.out.String(), "Proposed authored camera dock-height", "Type accept")
	rig.loop.command(t.Context(), "accept")
	if turns := rig.loop.session.Turns(); len(turns) != 1 || turns[0].Checkpoint() != "qwen3.5:4b" {
		t.Fatalf("verified model was missing from the turn: %v", turns)
	}
	model.EXPECT().Complete(gomock.Any(), authoredCameraInstruction, gomock.Any()).Return(`{"camera":null}`, nil)
	rig.loop.command(t.Context(), "Move the camera under the lake.")
	wants(t, rig.out.String(), "No authored camera matched that framing")
	if rig.loop.pending != nil || len(rig.loop.session.Turns()) != 1 {
		t.Fatal("a camera decline changed the scene")
	}
}

// TestAuthoredFramingLeavesFilmAndShapeRequestsToTheirContracts
//
//	tests: wantsAuthoredFraming, mentionsFilmControl, readAuthoredCameraChoice
//	behaviour: film, lens and shape requests are not taken as camera framing and bad replies are refused
//	added: 2026-12-09
//	anti-test of: TestAuthoredCameraUsesOnlyNativeCoordinatesAndCanDecline
func TestAuthoredFramingLeavesFilmAndShapeRequestsToTheirContracts(t *testing.T) {
	// A broken implementation that sends every request mentioning a
	// camera to the model passes the framing test and fails here.
	for _, line := range []string{
		"Bring the camera down to dock height and keep the reflection.",
		"Get a lower angle on the airplane",
		"Can you move the camera farther back but leave the exposure unchanged?",
	} {
		if !wantsAuthoredFraming(line) {
			t.Errorf("missed camera framing intent %q", line)
		}
	}
	for _, line := range []string{
		"Adjust the camera field of view to 70 degrees.",
		"Change the viewing angle to 50 degrees.",
		"Show an angle grinder", "Move a desk to eye level", "Add two spheres",
		"Make a lake scene with a floatplane and a low camera",
		"Take a shot at a still life",
		"Camera exposure 0.9",
	} {
		if wantsAuthoredFraming(line) {
			t.Errorf("intercepted non-framing intent %q", line)
		}
	}
	options := []authoredCameraOption{{Name: "dock-height"}}
	for _, reply := range []string{"{}", `{"camera":"invented"}`, `{"camera":"dock-height","yaw":10}`, `{"camera":null,"camera":"dock-height"}`} {
		if _, err := readAuthoredCameraChoice(reply, options); err == nil {
			t.Errorf("accepted off-contract camera reply %s", reply)
		}
	}
}

// authoredCameraRig is a loop over a scene with two authored cameras.
func authoredCameraRig(t *testing.T) *loopRig {
	t.Helper()
	return authoredCameraRigEdited(t, func(source string) string { return source })
}

// authoredCameraRigEdited is authoredCameraRig over a scene text that
// the edit has changed before the loop reads it.
func authoredCameraRigEdited(t *testing.T, edit func(string) string) *loopRig {
	t.Helper()
	noSettings(t)
	dir := t.TempDir()
	source := strings.Replace(string(sets.ClayBall()), "name: clay ball", "name: private scene name", 1)
	source = strings.Replace(source, "  set:\n    things: {}\n", `  recipes:
    survey-aircraft: {vehicle: {file: private-sidecar.vehicle.yaml}}
  set:
    things:
      survey-aircraft: {recipe: survey-aircraft, seed: 1, east: 2, north: 2}
`, 1)
	source = strings.Replace(source, "  world:\n", `    dock-height:
      location: {at: [0.25, -4, -0.5]}
      orientation: {look_at: [0, 0, 0]}
  world:
`, 1)
	put(t, dir, "working.yaml", edit(source))
	put(t, dir, "private-sidecar.vehicle.yaml", `version: 1
name: private-sidecar
paint: [0.4, 0.4, 0.4]
trim: [0.3, 0.3, 0.3]
parts:
  - {name: body, shape: box, size: [0.2, 0.2, 0.2]}
`)
	inputs, err := readInputs(dir, &loopOptions{scene: "working.yaml"}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	return newRigWith(t, inputs)
}

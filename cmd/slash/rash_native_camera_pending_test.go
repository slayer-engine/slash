package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// TestAuthoredCameraSelectionWaitsForTheProposalInHand
//
//	tests: rashLoop.handleAuthoredCamera
//	behaviour: a camera is not selected while a proposal waits, nor when the scene file cannot be read
//	added: 2026-12-11
func TestAuthoredCameraSelectionWaitsForTheProposalInHand(t *testing.T) {
	rig := authoredCameraRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "camera dock-height")
	wants(t, rig.out.String(), "type accept or discard on the current proposal")
	if rig.loop.pending == nil {
		t.Fatal("the proposal in hand was dropped")
	}
	rig.out.Reset()
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	rig.loop.command(t.Context(), "camera dock-height")
	wants(t, rig.out.String(), "scene file could not be read")
}

// TestAuthoredCameraListingIgnoresTheProposalInHand
//
//	tests: rashLoop.handleAuthoredCamera
//	behaviour: the camera list is still given while a proposal waits
//	added: 2026-12-11
//	anti-test of: TestAuthoredCameraSelectionWaitsForTheProposalInHand
func TestAuthoredCameraListingIgnoresTheProposalInHand(t *testing.T) {
	// A broken implementation that refuses every camera command while
	// a proposal waits passes the positive test and fails here.
	rig := authoredCameraRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "cameras")
	wants(t, rig.out.String(), "dock-height")
}

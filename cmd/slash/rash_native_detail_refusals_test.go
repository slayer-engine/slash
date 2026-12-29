package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// detailRig is a loop over the detail fixture scene.
// With coarse set, every subject is first drawn at the coarsest detail.
func detailRig(t *testing.T, coarse bool) *loopRig {
	t.Helper()
	source, _, _ := nativeDetailFixture(t)
	if coarse {
		raw := strings.ReplaceAll(detailFixture, "complexity: quick", "complexity: hull")
		if err := os.WriteFile(source, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	noSettings(t)
	inputs, err := readInputs(filepath.Dir(source), &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	return newRigWith(t, inputs)
}

// TestNativeDetailRefusesWhileProposalWaitsOrTheSceneCannotBeRead
//
//	tests: rashLoop.proposeNativeDetail, rashLoop.nativeDetailCommand
//	behaviour: a waiting proposal, a missing scene file and a refused set read each stop a detail request
//	added: 2026-12-11
func TestNativeDetailRefusesWhileProposalWaitsOrTheSceneCannotBeRead(t *testing.T) {
	rig := detailRig(t, false)
	rig.loop.pending = &edits.Revision{}
	rig.loop.command(t.Context(), "give cabin-spruce more detail")
	wants(t, rig.out.String(), "type accept or discard on the current proposal")
	rig.loop.pending = nil
	reader := mocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable set"))
	useSetReader(t, reader)
	rig.loop.command(t.Context(), "give cabin-spruce more detail")
	wants(t, rig.out.String(), "unreadable set")
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	rig.loop.command(t.Context(), "give cabin-spruce more detail")
	wants(t, rig.out.String(), "scene file could not be read")
	if rig.loop.pending != nil || len(rig.loop.session.Turns()) != 0 {
		t.Fatal("a refused detail request left a proposal or a turn")
	}
}

// TestNativeDetailSaysWhenTheRequestChangesNothing
//
//	tests: rashLoop.proposeNativeDetail
//	behaviour: asking for the coarsest detail or the detail already in use changes nothing and says so
//	added: 2026-12-11
//	anti-test of: TestNativeDetailRefusesWhileProposalWaitsOrTheSceneCannotBeRead
func TestNativeDetailSaysWhenTheRequestChangesNothing(t *testing.T) {
	// A broken implementation that proposes an empty change, or
	// refuses every request, passes the positive test and fails here.
	rig := detailRig(t, true)
	rig.loop.command(t.Context(), "give spruce-east less detail")
	wants(t, rig.out.String(), "already use their coarsest native detail")
	rig.loop.command(t.Context(), "use hull detail for spruce-east")
	wants(t, rig.out.String(), "already have the requested detail")
	if rig.loop.pending != nil || len(rig.loop.session.Turns()) != 0 {
		t.Fatal("a request that changes nothing left a proposal or a turn")
	}
}

package main

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// clayEnvironment writes the shipped clay ball, which imports nothing,
// and gives its evidence card.
func clayEnvironment(t *testing.T) nativeEvidence {
	t.Helper()
	folder := t.TempDir()
	put(t, folder, "clay.yaml", string(sets.ClayBall()))
	return nativeEvidence{ID: "clay", Kind: nativeSet, Source: filepath.Join(folder, "clay.yaml")}
}

// cancelsAfterTheCopy is a context that is live while the environment is
// copied, which asks it once for the scene itself, and cancelled after.
func cancelsAfterTheCopy(t *testing.T) context.Context {
	t.Helper()
	ctx := NewMockContext(gomock.NewController(t))
	gomock.InOrder(
		ctx.EXPECT().Err().Return(nil),
		ctx.EXPECT().Err().Return(context.Canceled).AnyTimes(),
	)
	return ctx
}

// TestNativeCompositionStopsBeforeAPlacementWhenCancelled
//
//	tests: executeNativePlan
//	behaviour: a request cancelled after the environment is copied adds no placement
//	added: 2026-12-11
func TestNativeCompositionStopsBeforeAPlacementWhenCancelled(t *testing.T) {
	evidence := []nativeEvidence{clayEnvironment(t), {ID: "animal", Kind: "constructor", Name: "orca"}}
	ctx := cancelsAfterTheCopy(t)
	plan := nativePlan{Environment: "clay", Placements: []nativePlacement{{Name: "orca", Asset: "animal"}}}
	if _, err := executeNativePlan(ctx, plan, evidence, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("a request cancelled after the copy placed an orca: %v", err)
	}
}

// TestNativeCompositionPlacesWhenTheRequestIsLiveOverAnEnvironmentWithNoImports
//
//	tests: executeNativePlan
//	behaviour: the same plan over the same environment under a live request places the orca
//	added: 2026-12-11
//	anti-test of: TestNativeCompositionStopsBeforeAPlacementWhenCancelled
func TestNativeCompositionPlacesWhenTheRequestIsLiveOverAnEnvironmentWithNoImports(t *testing.T) {
	// A broken implementation that stops every composition as cancelled
	// passes the positive test and fails here.
	evidence := []nativeEvidence{clayEnvironment(t), {ID: "animal", Kind: "constructor", Name: "orca"}}
	plan := nativePlan{Environment: "clay", Placements: []nativePlacement{{Name: "orca", Asset: "animal"}}}
	raw, err := executeNativePlan(t.Context(), plan, evidence, t.TempDir())
	if err != nil || !strings.Contains(string(raw), "orca") {
		t.Fatalf("a live request did not place the orca: %v", err)
	}
}

// TestNativePointChoiceRefusesAPointWithNoFiniteCoordinates
//
//	tests: nativePointChoice.apply
//	behaviour: a checked point that is not a finite place is refused before the layout check sees it
//	added: 2026-12-11
func TestNativePointChoiceRefusesAPointWithNoFiniteCoordinates(t *testing.T) {
	for _, point := range [][3]float64{{math.NaN(), 0, 0}, {0, math.Inf(1), 0}, {0, 0, math.Inf(-1)}} {
		choice := &nativePointChoice{cause: errors.New("outside"), prompt: nativePointPrompt{
			Subject: nativeLayoutChoice{Name: "orca"}, Points: []nativePointOption{{ID: "p1", ENU: point}}}}
		sent := false
		err := choice.apply(`{"point":"p1","heading":10}`, func(string) error { sent = true; return nil })
		if err == nil || sent || errors.Is(err, errNativeWire) {
			t.Errorf("point %v: sent %t, error %v", point, sent, err)
		}
	}
}

// TestNativePointChoicePassesAFinitePointOn
//
//	tests: nativePointChoice.apply
//	behaviour: a finite checked point and its heading are written as a layout and given to the check
//	added: 2026-12-11
//	anti-test of: TestNativePointChoiceRefusesAPointWithNoFiniteCoordinates
func TestNativePointChoicePassesAFinitePointOn(t *testing.T) {
	// A broken implementation that refuses every point passes the
	// positive test and fails here.
	choice := &nativePointChoice{cause: errors.New("outside"), prompt: nativePointPrompt{
		Subject: nativeLayoutChoice{Name: "orca"}, Points: []nativePointOption{{ID: "p1", ENU: [3]float64{1, 2, 3}}}}}
	wired := ""
	if err := choice.apply(`{"point":"p1","heading":10}`, func(text string) error { wired = text; return nil }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(wired, `"orca":{"east":1,"north":2,"up":3,"heading":10}`) {
		t.Fatalf("the layout was %s", wired)
	}
}

// TestNativeKeepRefusesACollisionWhoseAssetIsNotTheStagedKind
//
//	tests: nativeKeepFor
//	behaviour: a placement that shares a staged name but asks for another kind of asset is not kept
//	added: 2026-12-11
func TestNativeKeepRefusesACollisionWhoseAssetIsNotTheStagedKind(t *testing.T) {
	collision, _ := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`)
	collision.selection.Placements[0].Asset = "constructor/skiff"
	if _, ok := nativeKeepFor("show one sampan", collision); ok {
		t.Error("a skiff was taken for the staged sampan")
	}
}

// TestNativeKeepProposesTheStagedSubjectWhoseAssetIsItsKind
//
//	tests: nativeKeepFor
//	behaviour: a placement that shares a staged name and asks for that kind of asset is offered for keeping
//	added: 2026-12-11
//	anti-test of: TestNativeKeepRefusesACollisionWhoseAssetIsNotTheStagedKind
func TestNativeKeepProposesTheStagedSubjectWhoseAssetIsItsKind(t *testing.T) {
	// A broken implementation that never keeps anything passes the
	// positive test and fails here.
	collision, _ := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`)
	repair, ok := nativeKeepFor("show one sampan", collision)
	if !ok || len(repair.prompt.Candidates) != 1 {
		t.Fatalf("the staged sampan was not offered: %+v, %t", repair, ok)
	}
}

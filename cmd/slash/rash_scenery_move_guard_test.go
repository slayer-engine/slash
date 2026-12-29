package main

import (
	"strings"
	"testing"
)

// scenerySharedText is a set whose walk box and other box share one middle
// by an anchor and an alias, so an edit to the walk box moves the other too.
const scenerySharedText = "scene:\n  world:\n    boxes:\n      walk:\n        middle: &shared [1, 0, 0]\n      other:\n        middle: *shared\n"

// sceneryApartText is the same two boxes with a middle of their own each.
const sceneryApartText = "scene:\n  world:\n    boxes:\n      walk:\n        middle: [1, 0, 0]\n      other:\n        middle: [1, 0, 0]\n"

// TestSceneryMoveRefusesAnEditThatReachesScenerySharedByAnAlias
//
//	tests: translateSceneryGroup
//	behaviour: a group whose middle is shared by alias with another box is refused as an unexpected change
//	added: 2026-12-11
func TestSceneryMoveRefusesAnEditThatReachesScenerySharedByAnAlias(t *testing.T) {
	shared := sceneryDocument(t, scenerySharedText)
	move := sceneryMove{name: "walk", direction: "east", distance: 2}
	got, parts, err := translateSceneryGroup(shared, shared, move)
	if err == nil || !strings.Contains(err.Error(), "changed unexpected scenery") || got != nil || parts != 0 {
		t.Fatalf("a shared middle was moved: %v, %d, %v", got, parts, err)
	}
}

// TestSceneryMoveEditsOnlyTheGroupWhenNothingIsShared
//
//	tests: translateSceneryGroup
//	behaviour: the same two boxes with a middle each move one and leave the other where it was
//	added: 2026-12-11
//	anti-test of: TestSceneryMoveRefusesAnEditThatReachesScenerySharedByAnAlias
func TestSceneryMoveEditsOnlyTheGroupWhenNothingIsShared(t *testing.T) {
	// A broken implementation that refuses every move passes the positive
	// test and fails here.
	apart := sceneryDocument(t, sceneryApartText)
	move := sceneryMove{name: "walk", direction: "east", distance: 2}
	got, parts, err := translateSceneryGroup(apart, apart, move)
	if err != nil || parts != 1 {
		t.Fatalf("parts %d, %v", parts, err)
	}
	changed, err := apart.Changed(got)
	if err != nil || len(changed) != 1 || changed[0] != "scene.world.boxes.walk.middle" {
		t.Fatalf("changed %v, %v", changed, err)
	}
}

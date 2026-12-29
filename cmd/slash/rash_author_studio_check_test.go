package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
)

const studioCheckBrief = "a tabletop still life of one blue ball"

// clayBallJSON is the clay ball set as JSON, after change has altered its
// world.
func clayBallJSON(t *testing.T, change func(world map[string]any)) []byte {
	t.Helper()
	fields := clayBall(t)
	change(fields["scene"].(map[string]any)["world"].(map[string]any))
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestStudioChecksLeaveOtherBriefsAndOtherUnitsToTheNormalCheck
//
//	tests: checkStudioComposition
//	behaviour: no tabletop words, a stacked brief or a world not in metres is let through unchecked
//	added: 2026-12-11
func TestStudioChecksLeaveOtherBriefsAndOtherUnitsToTheNormalCheck(t *testing.T) {
	raw := clayBallJSON(t, func(map[string]any) {})
	for _, words := range []string{"a clay ball under soft light", studioCheckBrief + ", stacked"} {
		if err := checkStudioComposition(raw, request{words: words}); err != nil {
			t.Errorf("%q: %v", words, err)
		}
	}
	kilometres := clayBallJSON(t, func(world map[string]any) { world["unit"] = 1000 })
	if err := checkStudioComposition(kilometres, request{words: studioCheckBrief}); err != nil {
		t.Fatalf("a world not in metres was checked: %v", err)
	}
}

// TestATabletopBriefNeedsAReadableSetWithATableAndSubjects
//
//	tests: checkStudioComposition
//	behaviour: an unreadable set, or a world with no flat table box, is refused for a tabletop brief
//	added: 2026-12-11
//	anti-test of: TestStudioChecksLeaveOtherBriefsAndOtherUnitsToTheNormalCheck
func TestATabletopBriefNeedsAReadableSetWithATableAndSubjects(t *testing.T) {
	// A check that let every set through passes the positive test and fails here.
	ask := request{words: studioCheckBrief}
	if err := checkStudioComposition([]byte("scene: ["), ask); err == nil {
		t.Error("an unreadable set was accepted")
	}
	raw := clayBallJSON(t, func(map[string]any) {})
	err := checkStudioComposition(raw, ask)
	if err == nil || !strings.Contains(err.Error(), "flat supporting box") {
		t.Fatalf("a world with no table was accepted: %v", err)
	}
}

// TestARowOfThingsOnOneLineIsStraightWhateverTheirOrder
//
//	tests: studioRowIsStraight
//	behaviour: three centres on one line, even sharing an east value, are a straight row
//	added: 2026-12-11
func TestARowOfThingsOnOneLineIsStraightWhateverTheirOrder(t *testing.T) {
	line := []studioSolid{
		{name: "a", centre: maths.V(0, 0, 0)},
		{name: "b", centre: maths.V(0, 0, 1)},
		{name: "c", centre: maths.V(0, 0, 2)},
	}
	if !studioRowIsStraight(line) {
		t.Fatal("a row on one line was called bent")
	}
}

// TestARowWithItsMiddleOffTheLineIsNotStraight
//
//	tests: studioRowIsStraight
//	behaviour: a middle centre well off the line between the ends makes the row bent
//	added: 2026-12-11
//	anti-test of: TestARowOfThingsOnOneLineIsStraightWhateverTheirOrder
func TestARowWithItsMiddleOffTheLineIsNotStraight(t *testing.T) {
	// A test that called every row straight passes the positive test and fails here.
	bent := []studioSolid{
		{name: "a", centre: maths.V(0, 0, 0)},
		{name: "b", centre: maths.V(1, 0, 1)},
		{name: "c", centre: maths.V(2, 0, 0)},
	}
	if studioRowIsStraight(bent) {
		t.Fatal("a bent row was called straight")
	}
}

// studioLayoutTable is a flat table and one small solid resting on it.
func studioLayoutTable() (studioSolid, []studioSolid) {
	table := studioSolid{name: "table", centre: maths.V(0, 0, 0), size: maths.V(1, .02, 1)}
	small := studioSolid{name: "ball", centre: maths.V(0, .06, 0), size: maths.V(.1, .1, .1)}
	return table, []studioSolid{small}
}

// TestASolidOnTheTableWithNoViewHasNoProblems
//
//	tests: studioLayoutProblems
//	behaviour: a solid resting on the table, judged with no camera view, gives no corrections
//	added: 2026-12-11
func TestASolidOnTheTableWithNoViewHasNoProblems(t *testing.T) {
	table, solids := studioLayoutTable()
	if problems := studioLayoutProblems(studioCheckBrief, table, solids, nil, nil); len(problems) != 0 {
		t.Fatalf("got %v", problems)
	}
}

// TestASmallGroupSeenFromTheStagedCameraIsToldToFrameCloser
//
//	tests: studioLayoutProblems
//	behaviour: a small group that fills little of the staged frame is asked to be framed more closely
//	added: 2026-12-11
//	anti-test of: TestASolidOnTheTableWithNoViewHasNoProblems
func TestASmallGroupSeenFromTheStagedCameraIsToldToFrameCloser(t *testing.T) {
	// A checker that never looked at the camera passes the positive test and fails here.
	scene, err := setReader.Read("studio.yaml", clayBallJSON(t, func(map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	view := nativeRasterAt(scene, "")
	if view == nil {
		t.Fatal("the clay ball has no camera to measure")
	}
	table, solids := studioLayoutTable()
	solids[0].size, solids[0].centre = maths.V(.001, .001, .001), maths.V(0, .0005+.01, 0)
	problems := studioLayoutProblems(studioCheckBrief, table, solids, nil, view)
	if !strings.Contains(strings.Join(problems, "\n"), "Frame the subjects more closely") {
		t.Fatalf("got %v", problems)
	}
}

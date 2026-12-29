package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// TestSceneryMoveProposesTranslatesAndUndoesNamedParts
//
//	tests: rashLoop.proposeSceneryMove, translateSceneryGroup, sceneryCoordinateChanges
//	behaviour: a named group moves as a pending checked proposal that accepts and undoes exactly
//	added: 2026-12-09
func TestSceneryMoveProposesTranslatesAndUndoesNamedParts(t *testing.T) {
	source := sceneryMoveFixture(t, false)
	noSettings(t)
	inputs, err := readInputs(filepath.Dir(source), &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, source); err != nil {
		t.Fatal(err)
	}
	rig.loop.localSketch = func() (rashSession, string, error) {
		t.Fatal("a named scenery move reached the model")
		return rashSession{}, "", nil
	}
	original := rig.loop.session.Document()
	rig.loop.command(t.Context(), "move the walk left")
	wants(t, rig.out.String(), "one positive metric distance and a compass direction")
	rig.loop.command(t.Context(), "move both trees 2 metres west")
	wants(t, rig.out.String(), "one exact scenery element name")
	for index, request := range []string{"move the walk 2 metres west", "please move walk by one metre north"} {
		rig.assesses()
		rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder, candidateFile), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
		before := rig.loop.session.Document()
		rig.loop.command(t.Context(), request)
		if rig.loop.pending == nil || rig.loop.session.Document().Hash() != before.Hash() || len(rig.loop.session.Turns()) != index {
			t.Fatal("the scenery move did not wait as a proposal")
		}
		rig.loop.command(t.Context(), "accept")
	}
	wants(t, rig.out.String(), "Proposed moving walk 2 metres west", "Proposed moving walk 1 metre north", "Applied sketch as turn 2")
	active := rig.loop.session.Document()
	assertSceneryShift(t, original, active, "walk", [3]float64{-2, 1, 0})
	if err := rig.loop.session.Undo(); err != nil {
		t.Fatal(err)
	}
	assertSceneryShift(t, original, rig.loop.session.Document(), "walk", [3]float64{-2, 0, 0})
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != original.Hash() {
		t.Fatalf("undo did not restore the exact original: %v", err)
	}
}

// TestSceneryMoveMatchesOnlyUniqueWholeTokensAndPrefersExactIDs
//
//	tests: resolveSceneryMoveName
//	behaviour: an exact id wins, a unique whole word matches, and a partial or shared word does not
//	added: 2026-12-09
func TestSceneryMoveMatchesOnlyUniqueWholeTokensAndPrefersExactIDs(t *testing.T) {
	for _, example := range []struct {
		target, want string
		names        []string
		ambiguous    bool
	}{
		{"arbor", "arbor-garden", []string{"arbor-garden", "storage-tank"}, false},
		{"arbor", "arbor", []string{"arbor-garden", "arbor"}, false},
		{"arbor", "", []string{"arbor-garden", "lattice-arbor"}, true},
		{"arb", "", []string{"arbor-garden"}, false},
	} {
		name, err := resolveSceneryMoveName(example.target, example.names)
		if name != example.want || (err != nil) != example.ambiguous {
			t.Fatalf("resolving %q in %v returned %q, %v", example.target, example.names, name, err)
		}
	}
}

// TestSceneryMoveRefusesStalePlanAndSplitGroup
//
//	tests: translateSceneryGroup, readSceneryOrigin
//	behaviour: a group that no longer moves as one, and a set that differs from its plan's hash, refuse
//	added: 2026-12-09
//	anti-test of: TestSceneryMoveProposesTranslatesAndUndoesNamedParts
func TestSceneryMoveRefusesStalePlanAndSplitGroup(t *testing.T) {
	// A broken implementation that moves whatever is named passes the
	// proposal test and moves a split group here.
	source := sceneryMoveFixture(t, true)
	original, _, err := readSceneryOrigin(source)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := sceneryGroupPaths(original, "walk")
	if err != nil || len(paths) < 2 {
		t.Fatal("fixture group is missing", err)
	}
	middle, err := original.SequenceNumbers(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	split, err := original.WithSequenceNumbers([]setdoc.SequenceNumberChange{
		{Path: paths[0], Index: 0, Value: middle[0] + .5},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = translateSceneryGroup(original, split, sceneryMove{"walk", "west", 2})
	if err == nil || !strings.Contains(err.Error(), "no longer form the same scenery group") {
		t.Fatalf("split scenery group was moved: %v", err)
	}
	if err := os.WriteFile(source, append(original.Bytes(), []byte("# different set bytes\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readSceneryOrigin(source); err == nil || !strings.Contains(err.Error(), "original set hash") {
		t.Fatalf("stale sidecar was used: %v", err)
	}
}

func sceneryMoveFixture(t *testing.T, modern bool) string {
	t.Helper()
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := buildSceneryStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "original.yaml")
	if err := os.WriteFile(source, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	draft := sceneryDraft{Plan: plan}
	if modern {
		original, err := setdoc.NewDocument(source, raw)
		if err != nil {
			t.Fatal(err)
		}
		draft.SceneHash = original.Hash()
	}
	data, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, sceneryPlanFile, string(data))
	return source
}

func assertSceneryShift(t *testing.T, original, shifted *setdoc.Document, name string, shift [3]float64) {
	t.Helper()
	paths, err := sceneryGroupPaths(original, name)
	if err != nil || len(paths) < 10 {
		t.Fatalf("missing native parts: %v", err)
	}
	changed, err := original.Changed(shifted)
	if err != nil || len(changed) != len(paths) {
		t.Fatalf("unrelated changes %v: %v", changed, err)
	}
	var reverse []setdoc.SequenceNumberChange
	for i, path := range paths {
		if changed[i] != path.String() {
			t.Fatalf("out-of-group change %s", changed[i])
		}
		start, startErr := original.SequenceNumbers(path)
		end, endErr := shifted.SequenceNumbers(path)
		if startErr != nil || endErr != nil || len(start) != 3 || len(end) != 3 {
			t.Fatalf("missing part centre at %s", path)
		}
		for axis := range shift {
			if math.Abs(end[axis]-start[axis]-shift[axis]) > 1e-8 {
				t.Fatalf("wrong shift for %s: %v to %v", path, start, end)
			}
			if shift[axis] != 0 {
				reverse = append(reverse, setdoc.SequenceNumberChange{Path: path, Index: axis, Value: start[axis]})
			}
		}
	}
	restored, err := shifted.WithSequenceNumbers(reverse)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored.Bytes(), original.Bytes()) {
		t.Fatal("a byte outside the requested numeric changes was rewritten")
	}
}

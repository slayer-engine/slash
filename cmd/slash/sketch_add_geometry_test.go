package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// TestCountedGeometryNeedsOneLiteralAddition
//
//	tests: countedGeometry
//	behaviour: only one literal request to add balls or boxes counts as a counted addition
//	added: 2026-12-09
func TestCountedGeometryNeedsOneLiteralAddition(t *testing.T) {
	snapshot, err := readSketchSource(validSketchSource(t), localSketchBytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		words, branch string
		count         int
	}{
		{"add two balls", "spheres", 2},
		{"Can you add two balls?", "spheres", 2},
		{"Could you please add a box to the scene?", "boxes", 1},
		{"Please add 3 more boxes to this scene.", "boxes", 3},
		{"Add a sphere", "spheres", 1},
		{"Add two spheres and change the light", "", 0},
		{"Replace this with two balls", "", 0},
		{"Add some balls", "", 0},
		{"Add two spheres of sunlight", "", 0},
	} {
		t.Run(trial.words, func(t *testing.T) {
			got := countedGeometry(request{words: trial.words, source: snapshot})
			if got.branch != trial.branch || got.count != trial.count {
				t.Fatalf("got %+v", got)
			}
		})
	}
	if got := countedGeometry(request{words: "add two balls"}); got.count != 0 {
		t.Fatalf("unbased addition routed to the counted edit: %+v", got)
	}
}

// TestCountedGeometryRetriesOcclusionAndPreservesSource
//
//	tests: applyCountedGeometry, geometryAddition.checkPlacement
//	behaviour: an occluding reply is retried with the reason, and the accepted one keeps the source
//	added: 2026-12-09
func TestCountedGeometryRetriesOcclusionAndPreservesSource(t *testing.T) {
	snapshot, err := readSketchSource(validSketchSource(t), localSketchBytes)
	if err != nil {
		t.Fatal(err)
	}
	asked := request{words: "add two balls", source: snapshot}
	chat, model, _, _ := opened(t)
	covered := addShapeReply("spheres", map[string]any{
		"covered": testSphere(0, 2, 0.35), "right": testSphere(1.38, 0, 0.15),
	})
	separate := addShapeReply("spheres", map[string]any{
		"left": testSphere(-1.38, 0, 0.15), "right": testSphere(1.38, 0, 0.15),
	})
	gomock.InOrder(
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, instruction, prompt string) (string, error) {
				wants(t, instruction, "exactly 2 NEW", "set.scene.world.spheres")
				wants(t, prompt, string(snapshot.Bytes()), "Propose just the requested new geometry", asked.words)
				return answerJSON(t, covered, []string{}), nil
			}),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
				wants(t, prompt, "leave a visible gap", "clay ball")
				return answerJSON(t, separate, []string{}), nil
			}),
	)
	text, _, err := chat.ask(t.Context(), asked)
	if err != nil {
		t.Fatal(err)
	}
	checkCountedResult(t, string(snapshot.Bytes()), text, "spheres", "left", "right")
}

// TestCountedGeometryRejectsWrongCountAndNonAdditiveReplies
//
//	tests: applyCountedGeometry
//	behaviour: a wrong count, a rename, an overlap or a replacement of the scene is refused
//	added: 2026-12-09
//	anti-test of: TestCountedGeometryRetriesOcclusionAndPreservesSource
func TestCountedGeometryRejectsWrongCountAndNonAdditiveReplies(t *testing.T) {
	snapshot, err := readSketchSource(validSketchSource(t), localSketchBytes)
	if err != nil {
		t.Fatal(err)
	}
	asked := request{words: "add two balls", source: snapshot}
	for _, trial := range []struct {
		label, problem string
		set            map[string]any
	}{
		{"replacement", "return only new entries", clayBall(t)},
		{"missing", "reply supplied 1", addShapeReply("spheres", map[string]any{
			"left": testSphere(-1.38, 0, 0.15),
		})},
		{"rename", "unavailable", addShapeReply("spheres", map[string]any{
			"clay ball": testSphere(-1.8, 0, 0.35), "right": testSphere(1.8, 0, 0.35),
		})},
		{"physical overlap", "leave a physical gap", addShapeReply("spheres", map[string]any{
			"left": testSphere(-0.5, 0, 0.35), "right": testSphere(1.8, 0, 0.35),
		})},
		{"outside frame", "whole sphere", addShapeReply("spheres", map[string]any{
			"left": testSphere(-1.38, 0, 0.15), "right": testSphere(8, 0, 0.35),
		})},
	} {
		t.Run(trial.label, func(t *testing.T) {
			if _, err := applyCountedGeometry(asked, trial.set); err == nil || !strings.Contains(err.Error(), trial.problem) {
				t.Fatalf("wanted %q, got %v", trial.problem, err)
			}
		})
	}
}

// TestSketchFromAppendsTwoBoxesWithoutReplacingTheSource
//
//	tests: workflow.sketch, applyCountedGeometry
//	behaviour: sketch --from appends two boxes to a new candidate and leaves the source file alone
//	added: 2026-12-09
func TestSketchFromAppendsTwoBoxesWithoutReplacingTheSource(t *testing.T) {
	root := smallCheckout(t)
	in, err := os.ReadFile(validSketchSource(t))
	if err != nil {
		t.Fatal(err)
	}
	original := "# source stays byte-for-byte\n" + string(in)
	put(t, root, "original.yaml", original)
	additions := addShapeReply("boxes", map[string]any{
		"left": testBox(-1.8), "right": testBox(1.8),
	})
	prompts := mockedFollowup(t, root, answerJSON(t, additions, []string{}))
	t.Chdir(root)
	out, errs, failed := runSketchProvider(t, root, false, []string{"sketch", "--from", "original.yaml", "Add two boxes"})
	if failed {
		t.Fatalf("sketch failed: %s", errs)
	}
	select {
	case prompt := <-prompts:
		wants(t, prompt, original, "Propose just the requested new geometry")
	default:
		t.Fatal("no local author prompt captured")
	}
	wants(t, errs, "Azazel job 12", "scene.world.boxes.left", "scene.world.boxes.right")
	after, err := os.ReadFile(strings.TrimSpace(out))
	if err != nil {
		t.Fatal(err)
	}
	checkCountedResult(t, original, string(after), "boxes", "left", "right")
	if raw, err := os.ReadFile(filepath.Join(root, "original.yaml")); err != nil || string(raw) != original {
		t.Fatalf("source was changed: %v", err)
	}
}

func checkCountedResult(t *testing.T, original, result, branch string, names ...string) {
	t.Helper()
	before, beforeOK := asStanza(original)
	after, afterOK := asStanza(result)
	if !beforeOK || !afterOK {
		t.Fatal("expected two scene mappings")
	}
	beforeWorld := geometryMap(geometryMap(before, "scene"), "world")
	afterWorld := geometryMap(geometryMap(after, "scene"), "world")
	shapes := geometryMap(afterWorld, branch)
	for _, name := range names {
		if _, found := shapes[name]; !found {
			t.Fatalf("missing new shape %q", name)
		}
		delete(shapes, name)
	}
	if _, originallyPresent := beforeWorld[branch]; !originallyPresent && len(shapes) == 0 {
		delete(afterWorld, branch)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("fields outside the two new shapes changed")
	}
}

func addShapeReply(branch string, shapes map[string]any) map[string]any {
	return map[string]any{"scene": map[string]any{"world": map[string]any{branch: shapes}}}
}

func testSphere(east, north, radius float64) map[string]any {
	return map[string]any{"material": "clay", "middle": []any{east, north, 0.0}, "radius": radius, "source": "eye"}
}

func testBox(east float64) map[string]any {
	return map[string]any{"material": "clay", "middle": []any{east, 0.0, 0.0}, "size": []any{0.5, 0.5, 0.5}, "source": "eye"}
}

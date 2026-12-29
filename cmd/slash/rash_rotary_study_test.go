package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
)

// TestRotaryStudyBuildsExactlyTheRequestedNativeModules
//
//	tests: buildRotaryStudy, checkRotaryStudy
//	behaviour: each supported rotor count builds and frames, and no other count builds
//	added: 2026-12-09
func TestRotaryStudyBuildsExactlyTheRequestedNativeModules(t *testing.T) {
	for _, count := range []int{1, 5, 16, 29, manufacture.MaxRotaryStudyRotors} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			raw, scene, err := buildRotaryStudy(count)
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := checkRotaryStudy(raw, count)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := checkRotaryStudy(raw, count+1); err == nil {
				t.Fatal("native geometry passed with the wrong count")
			}
			checkRotaryFraming(t, raw, scene, bounds)
		})
	}
	for _, count := range []int{-1, 0, manufacture.MaxRotaryStudyRotors + 1, math.MaxInt} {
		raw, scene, err := buildRotaryStudy(count)
		if err == nil || raw != nil || scene != nil {
			t.Fatalf("expected rejection before producing an assembly for %d rotors", count)
		}
	}
}

func checkRotaryFraming(t *testing.T, mechanism, scene []byte, bounds maths.Box) {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, generatedMechanismFile), mechanism, 0o600); err != nil {
		t.Fatal(err)
	}
	pictured, err := set.Read(filepath.Join(folder, "engine.set.yaml"), scene)
	if err != nil {
		t.Fatal(err)
	}
	shot, err := pictured.Shot("studio", nil)
	if err != nil {
		t.Fatal(err)
	}
	limitX := math.Tan(20 * maths.Degree)
	limitY := limitX * 480 / 680
	for n := range 8 {
		corner := bounds.Min
		if n&1 != 0 {
			corner.X = bounds.Max.X
		}
		if n&2 != 0 {
			corner.Y = bounds.Max.Y
		}
		if n&4 != 0 {
			corner.Z = bounds.Max.Z
		}
		point := shot.Eye().In(corner)
		const margin = .92
		if point.Z >= 0 || math.Abs(point.X/point.Z) > margin*limitX || math.Abs(point.Y/point.Z) > margin*limitY {
			t.Fatalf("conservative assembly corner %v projects outside the studio margin: %v", corner, point)
		}
	}
}

// TestRotaryStudyStagesSixteenConnectedAndMovingRotors
//
//	tests: buildRotaryStudy, checkRotaryStudy, saveGeneratedEngine
//	behaviour: sixteen rotors sit in one axial stack and move, and a missing part fails the check
//	added: 2026-12-09
func TestRotaryStudyStagesSixteenConnectedAndMovingRotors(t *testing.T) {
	const count = 16
	raw, scene, err := buildRotaryStudy(count)
	if err != nil {
		t.Fatal(err)
	}
	scenePath, err := saveGeneratedEngine(t.TempDir(), raw, scene, []byte("{}"), []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := readRenderSource(scenePath)
	if err != nil || len(checked.paths) != 2 {
		t.Fatalf("expected self-contained studio and mechanism, got %v: %v", checked.paths, err)
	}
	kind, err := manufacture.ReadGadgetAssembly(generatedMechanismFile, raw, "assembled")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := manufacture.GadgetAssemblyProvider(kind)
	if err != nil {
		t.Fatal(err)
	}
	start, err := provider.PoseAt(0)
	if err != nil {
		t.Fatal(err)
	}
	next, err := provider.PoseAt(time.Second / 4)
	if err != nil {
		t.Fatal(err)
	}
	var centers []maths.Vec
	var moved int
	for index, part := range start.Parts {
		if strings.HasSuffix(part.MeshID, "/housing") {
			centers = append(centers, part.Pose.Origin)
		}
		if strings.HasSuffix(part.MeshID, "/rotor") &&
			part.MeshID == next.Parts[index].MeshID &&
			next.Parts[index].Pose.Origin.Sub(part.Pose.Origin).Len() > .001 {
			moved++
		}
	}
	if len(centers) != count || moved != count {
		t.Fatalf("saw %d housing stations and %d moving rotors, expected %d of each", len(centers), moved, count)
	}
	for i, center := range centers {
		if math.Hypot(center.X, center.Y) > 1e-9 ||
			i > 0 && math.Abs(center.Z-centers[i-1].Z-.126) > 1e-9 {
			t.Fatalf("housing %d at %v is outside the single axial stack", i+1, center)
		}
	}
	for _, missing := range []string{"shared-shaft", "front-end-support", "eccentric-journal"} {
		tampered := strings.Replace(string(raw), "id: "+missing, "id: other-"+missing, 1)
		if _, err := checkRotaryStudy([]byte(tampered), count); err == nil {
			t.Fatalf("count alone passed after removing native connection part %s", missing)
		}
	}
}

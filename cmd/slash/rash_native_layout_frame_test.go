package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestNativeLayoutPositionsRelativeToKeptSubject
//
//	tests: layoutNativeGroups, nativeFrameForLayout, nativeLayoutFrame.relativeEvidence, nativeLayoutFrame.absolutePlacements
//	behaviour: layout is asked in offsets from a kept subject and materialized once in world coordinates
//	added: 2026-12-09
func TestNativeLayoutPositionsRelativeToKeptSubject(t *testing.T) {
	water := 0.0
	kept := nativeInstance{Name: "sampan", Kind: "sampan", Position: &[3]float64{-1500, 10, 2}}
	scene := nativeEvidence{
		ID: "water", Kind: nativeSet, Instances: []nativeInstance{kept}, Waterline: &water,
		CameraViews: []nativeCameraView{{Name: "quay", Eye: []float64{-1512, 12, 5}, Target: []float64{-1500, 10, 3}}},
		Landmarks:   []nativeLandmark{{Name: "mooring", East: -1498, North: 12, Up: 1}},
	}
	subject := nativeEvidence{ID: "constructor/orca", Kind: nativeConstructor, Name: "orca"}
	selected := nativePlan{Environment: scene.ID, Camera: "quay", Kept: []nativeInstance{kept},
		Placements: []nativePlacement{{Asset: subject.ID, Name: "orca", Options: map[string]string{"pose": "spy-hop"}}}}
	plan, jobs, err := layoutNativeGroups(openWaterDayBrief, selected,
		[]nativeEvidence{scene, subject}, func(prompt any, names []string, check func(string) error) (nativeLayoutJob, error) {
			if len(names) != 1 || names[0] != "orca" {
				t.Fatalf("kept subject entered the layout group: %v", names)
			}
			wire, err := json.Marshal(prompt)
			if err != nil {
				t.Fatal(err)
			}
			for _, fact := range []string{
				`"local_frame":"Metre offsets in east, north, up from existing sampan at [0,0,0]"`,
				`"fixed_existing":["sampan"]`, `"position_enu_m":[0,0,0]`,
				`"eye":[-12,2,3]`, `"target":[0,0,1]`, `"mean_water_up":-2`,
				`"east":2,"north":2,"up":-1`, `"pose":"spy-hop"`,
			} {
				if !strings.Contains(string(wire), fact) {
					t.Errorf("missing %s from %s", fact, wire)
				}
			}
			if strings.Contains(string(wire), "-1500") {
				t.Errorf("absolute origin leaked into relative model prompt: %s", wire)
			}
			wrong := `{"placements":{"orca":{"east":2,"north":-4,"up":-2,"heading":45},"sampan":{"east":0,"north":0,"up":0,"heading":1}}}`
			if err := check(wrong); !errors.Is(err, errNativeWire) {
				t.Fatalf("layout was allowed to move the sampan: %v", err)
			}
			answer := `{"placements":{"orca":{"east":2,"north":-4,"up":-2,"heading":45}}}`
			return nativeLayoutJob{Reply: answer}, check(answer)
		})
	if err != nil {
		t.Fatal(err)
	}
	got := plan.Placements[0]
	if got.East != -1498 || got.North != 6 || got.Up != 0 || got.Heading != 45 ||
		got.Options["pose"] != "spy-hop" || len(jobs) != 1 || jobs[0].Frame == nil ||
		jobs[0].Frame.WorldOrigin != *kept.Position {
		t.Fatalf("layout was not materialized once in absolute ENU: %+v, jobs %+v", plan, jobs)
	}
	if scene.CameraViews[0].Eye[0] != -1512 || scene.Landmarks[0].East != -1498 ||
		(*plan.Kept[0].Position)[0] != -1500 {
		t.Fatal("artist's original environment coordinates changed")
	}
}

// TestNativeLayoutMeanWaterlineComesFromAuthoredOcean
//
//	tests: authoredNativeWaterline
//	behaviour: the mean water height is read from the authored ocean and never invented without one
//	added: 2026-12-09
func TestNativeLayoutMeanWaterlineComesFromAuthoredOcean(t *testing.T) {
	raw, err := os.ReadFile("testdata/harbor-seal-sea.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var meta nativeSceneMetadata
	if err := yaml.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if water := authoredNativeWaterline(meta); water == nil || *water != 0 {
		t.Fatalf("couldn't read the authored mean sea height: %v", water)
	}
	delete(meta.Scene.World, "ocean")
	if water := authoredNativeWaterline(meta); water != nil {
		t.Fatalf("invented a waterline without an ocean: %v", *water)
	}
}

// TestNativeLayoutSplitsOneRejectedGroup
//
//	tests: layoutNativeGroups
//	behaviour: one rejected group is retried as two smaller jobs, and other failures end the layout
//	added: 2026-12-09
func TestNativeLayoutSplitsOneRejectedGroup(t *testing.T) {
	evidence := []nativeEvidence{{ID: "shore", Kind: nativeSet}, {ID: "boat", Kind: nativeConstructor}}
	plan := nativePlan{Environment: "shore"}
	for _, name := range []string{"one", "two", "three", "four", "five"} {
		plan.Placements = append(plan.Placements, nativePlacement{Name: name, Asset: "boat"})
	}
	var priorCount int
	got, jobs, err := layoutNativeGroups("Five boats along the shore", plan, evidence,
		func(prompt any, names []string, check func(string) error) (nativeLayoutJob, error) {
			raw, err := json.Marshal(prompt)
			if err != nil {
				t.Fatal(err)
			}
			var request struct{ Prior []nativeLayoutAnchor }
			if err := json.Unmarshal(raw, &request); err != nil || len(request.Prior) != priorCount {
				t.Fatalf("bad placement anchors: %s", raw)
			}
			reply := "{}"
			if len(names) < 4 {
				priorCount += len(names)
				wire, err := json.Marshal(nativeLayoutExample(names))
				if err != nil {
					t.Fatal(err)
				}
				reply = string(wire)
			}
			return nativeLayoutJob{Names: names, Reply: reply}, check(reply)
		})
	if err != nil || len(got.Placements) != 5 || len(jobs) != 4 || !jobs[0].Split {
		t.Fatalf("split layout: %+v, %+v, %v", got, jobs, err)
	}
	for i, placement := range got.Placements {
		if placement.Name != plan.Placements[i].Name {
			t.Fatalf("placement %d lost its identity: %s", i, placement.Name)
		}
	}
	for _, failure := range []error{errNativeWire, errors.New("server offline")} {
		got, jobs, err = layoutNativeGroups("Five boats", plan, evidence,
			func(_ any, _ []string, _ func(string) error) (nativeLayoutJob, error) {
				return nativeLayoutJob{}, failure
			})
		wantCalls := 1
		if errors.Is(failure, errNativeWire) {
			wantCalls = 2
		}
		if !errors.Is(err, failure) || len(jobs) != wantCalls || len(got.Placements) != 0 {
			t.Fatalf("failure %v produced %+v, %d calls, %v", failure, got, len(jobs), err)
		}
	}
}

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"gopkg.in/yaml.v3"
)

// framingScene is one log in front of one authored camera, in a world
// whose unit is the placeholder UNIT.
const framingScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: framing cases
  setting: space
  light: none
  seed: 1
  film: {width: 600, height: 300, wide: 90}
  world: {unit: UNIT}
  cameras:
    north: {location: {at: [0, 0, 1]}, orientation: {look_at: [0, 10, 1]}}
  set:
    things:
      center: {kind: log, seed: 3, position: {east: {value: 0, unit: m}, north: {value: 20, unit: m}, up: {value: 1, unit: m}}}
`

// framingFor reads the framing scene with the given world unit.
func framingFor(t *testing.T, unit string) set.Set {
	t.Helper()
	scene, err := set.DefaultReader().Read("framing.yaml", []byte(strings.Replace(framingScene, "UNIT", unit, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

// TestNativeFrameGivesNoProjectionWithoutAMetricNamedCamera
//
//	tests: nativeRasterAt, nativeFramePositions
//	behaviour: a world that is not in metres and a camera the scene lacks give no projection
//	added: 2026-12-11
//	anti-test of: TestNativeFrameChecksPlacementOriginsWithTheSelectedCamera
func TestNativeFrameGivesNoProjectionWithoutAMetricNamedCamera(t *testing.T) {
	// A broken implementation that projects through any camera and unit
	// passes the framing test and fails here.
	plan := nativePlan{Placements: []nativePlacement{{Name: "center"}}}
	if got := nativeFramePositions(framingFor(t, "2"), plan); got != nil {
		t.Errorf("a world unit of 2 was projected: %+v", got)
	}
	if got := nativeRasterAt(framingFor(t, "1"), "nowhere"); got != nil {
		t.Errorf("an absent camera was projected: %+v", got)
	}
	if got := nativeFramePositions(framingFor(t, "1"), nativePlan{}); len(got) != 0 {
		t.Errorf("a subject outside the plan was projected: %+v", got)
	}
	if got := nativeFramePositions(framingFor(t, "1"), plan); len(got) != 1 || got[0].Location != "inside frame" {
		t.Errorf("the default camera gave %+v", got)
	}
}

// keepCollision is the collision of one placement with a staged sampan.
func keepCollision(t *testing.T, draft string) (*nativeSelectionCollision, nativeEvidence) {
	t.Helper()
	env := nativeEvidence{ID: "water/day", Kind: nativeSet, Instances: []nativeInstance{{Name: "sampan", Kind: "sampan"}}}
	evidence := []nativeEvidence{env, {ID: "constructor/sampan", Kind: nativeConstructor}}
	_, _, err := readNativeSelection(draft, evidence)
	var collision *nativeSelectionCollision
	if !errors.As(err, &collision) {
		t.Fatalf("no collision for %s: %v", draft, err)
	}
	return collision, env
}

// TestNativeKeepRefusesCollisionsItCannotRepairSafely
//
//	tests: nativeKeepFor, nativeExplicitlyOne, nativeSingleCount, checkNativeKeptInstances
//	behaviour: options, repeats, a kept list, a seed word and a bad count each stop a keep repair
//	added: 2026-12-11
func TestNativeKeepRefusesCollisionsItCannotRepairSafely(t *testing.T) {
	const brief = "show one sampan"
	withOptions, _ := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan","options":{"pose":"x"}}],"unresolved":[]}`)
	if _, ok := nativeKeepFor(brief, withOptions); ok {
		t.Error("a placement with options was kept")
	}
	twice, _ := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"},{"asset":"constructor/sampan","name":"other"}],"unresolved":[]}`)
	if _, ok := nativeKeepFor(brief, twice); ok {
		t.Error("a second placement of the same asset was ignored")
	}
	decided, _ := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`)
	decided.selection.Keep = []string{"sampan"}
	if _, ok := nativeKeepFor(brief, decided); ok {
		t.Error("a selection that already kept something was repaired again")
	}
	if nativeExplicitlyOne("show one sampan with seed 7", "sampan") || nativeExplicitlyOne(brief, "") {
		t.Error("a seed word or an empty kind counted as one")
	}
	for _, leading := range [][]string{{"another"}, {"two"}, {"one", "of", "the"}, {}} {
		if nativeSingleCount(leading) {
			t.Errorf("%v counted as a single item", leading)
		}
	}
	scalar := scalarNode("not a scene")
	if err := checkNativeKeptInstances([]nativeInstance{{Name: "sampan", Kind: "sampan"}}, &scalar); err == nil {
		t.Error("a scalar was read as a scene")
	}
}

// TestNativeKeepAcceptsAClearSingleExistingSubject
//
//	tests: nativeKeepFor, nativeExplicitlyOne, nativeSingleCount, checkNativeKeptInstances
//	behaviour: one named sampan in a brief that counts one is kept, and the kept scene is rechecked
//	added: 2026-12-11
//	anti-test of: TestNativeKeepRefusesCollisionsItCannotRepairSafely
func TestNativeKeepAcceptsAClearSingleExistingSubject(t *testing.T) {
	// A broken implementation that never keeps anything passes the
	// positive test and fails here.
	collision, env := keepCollision(t, `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`)
	repair, ok := nativeKeepFor("show one sampan", collision)
	if !ok || !slices.Equal(repair.names, []string{"sampan"}) {
		t.Fatalf("repair %+v, %t", repair, ok)
	}
	if !nativeSingleCount([]string{"one"}) || nativeSingleCount([]string{"between"}) {
		t.Error("counting words were misread")
	}
	var tree yaml.Node
	if err := yaml.Unmarshal([]byte("scene: {set: {things: {sampan: {kind: sampan}}}}"), &tree); err != nil {
		t.Fatal(err)
	}
	if err := checkNativeKeptInstances(env.Instances, tree.Content[0]); err != nil {
		t.Fatalf("a matching scene was refused: %v", err)
	}
	if err := checkNativeKeptInstances(nil, nil); err != nil {
		t.Fatalf("nothing kept was refused: %v", err)
	}
}

// TestNativeLayoutFrameIsAbsentWithoutAnAnchor
//
//	tests: nativeFrameForLayout, nativeLayoutFrame.label, nativeLayoutFrame.absolutePlacements, nativeLayoutFrame.relativeView
//	behaviour: no kept subject and no camera target give no frame, and a frame refuses out-of-bounds offsets
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutPositionsRelativeToKeptSubject
func TestNativeLayoutFrameIsAbsentWithoutAnAnchor(t *testing.T) {
	// A broken implementation that always anchors on something passes
	// the kept-subject test and fails here.
	if frame := nativeFrameForLayout(nativePlan{}, nil); frame != nil || frame.label() != "" {
		t.Errorf("a plan with no anchor had a frame: %+v", frame)
	}
	cameras := []nativeCameraView{{Name: "other", Target: []float64{1, 2, 3}}, {Name: "quay", Target: []float64{1, 2, 3}}}
	frame := nativeFrameForLayout(nativePlan{Camera: "quay"}, cameras)
	if frame == nil || frame.WorldOrigin != [3]float64{1, 2, 3} || !strings.Contains(frame.label(), "aim of quay") {
		t.Fatalf("camera frame %+v", frame)
	}
	far := nativeFrameForLayout(nativePlan{Camera: "quay"}, []nativeCameraView{{Name: "quay", Target: []float64{9e9, 0, 0}}})
	if far != nil {
		t.Errorf("an unbounded aim point was used: %+v", far)
	}
	if _, err := (&nativeLayoutFrame{WorldOrigin: [3]float64{1e6, 0, 0}}).absolutePlacements([]nativePlacement{{Name: "p", East: 5}}); !errors.Is(err, errNativeWire) {
		t.Errorf("an offset out of bounds was accepted: %v", err)
	}
	if got := frame.relativeView([]float64{1, 2}); len(got) != 2 {
		t.Errorf("a short triple was changed: %v", got)
	}
}

// TestNativeLayoutWaterlineIsRefusedWithoutAMetricOcean
//
//	tests: authoredNativeWaterline
//	behaviour: a world that is not in metres, an unreadable middle and a short middle give no waterline
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutMeanWaterlineComesFromAuthoredOcean
func TestNativeLayoutWaterlineIsRefusedWithoutAMetricOcean(t *testing.T) {
	// A broken implementation that invents a waterline from any ocean
	// passes the authored-ocean test and fails here.
	for name, text := range map[string]string{
		"not metres":    "scene: {world: {unit: 2, ocean: {middle: [0, 0, 1]}}}",
		"unreadable":    "scene: {world: {unit: 1, ocean: {middle: bad}}}",
		"two numbers":   "scene: {world: {unit: 1, ocean: {middle: [0, 0]}}}",
		"no unit given": "scene: {world: {ocean: {middle: [0, 0, 1]}}}",
	} {
		var meta nativeSceneMetadata
		if err := yaml.Unmarshal([]byte(text), &meta); err != nil {
			t.Fatal(err)
		}
		if got := authoredNativeWaterline(meta); got != nil {
			t.Errorf("%s: invented a waterline %v", name, *got)
		}
	}
	var meta nativeSceneMetadata
	if err := yaml.Unmarshal([]byte("scene: {world: {unit: 1, ocean: {middle: [0, 0, 2.5]}}}"), &meta); err != nil {
		t.Fatal(err)
	}
	if got := authoredNativeWaterline(meta); got == nil || *got != 2.5 {
		t.Errorf("a metric ocean gave %v", got)
	}
}

// TestNativeLayoutKeepsAnAnsweredGroupWhole
//
//	tests: layoutNativeGroups
//	behaviour: a group the model answers correctly is placed in one job, in order, without a split
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutSplitsOneRejectedGroup
func TestNativeLayoutKeepsAnAnsweredGroupWhole(t *testing.T) {
	// A broken implementation that always splits groups passes the
	// split test and makes extra jobs here.
	evidence := []nativeEvidence{{ID: "shore", Kind: nativeSet}, {ID: "boat", Kind: nativeConstructor}}
	plan := nativePlan{Environment: "shore", Placements: []nativePlacement{{Name: "one", Asset: "boat"}, {Name: "two", Asset: "boat"}}}
	got, jobs, err := layoutNativeGroups("Two boats", plan, evidence,
		func(_ any, names []string, check func(string) error) (nativeLayoutJob, error) {
			return nativeLayoutJob{Names: names}, check(`{"placements":{"one":{"east":1,"north":0,"up":0,"heading":0},"two":{"east":2,"north":0,"up":0,"heading":0}}}`)
		})
	if err != nil || len(jobs) != 1 || jobs[0].Split || len(got.Placements) != 2 || got.Placements[1].East != 2 {
		t.Fatalf("placements %+v, jobs %+v, error %v", got.Placements, jobs, err)
	}
}

// TestNativePointChoiceRefusesWhatIsNotACheckedChoice
//
//	tests: nativePointChoiceFor, nativePointChoice.apply, nativePointChoice.Error, nativePointChoice.Unwrap
//	behaviour: no valid point gives the original refusal, and a bad reply, heading or point is refused
//	added: 2026-12-11
//	anti-test of: TestNativePointChoiceUsesOnlyTheCheckedCandidatesAndRevalidates
func TestNativePointChoiceRefusesWhatIsNotACheckedChoice(t *testing.T) {
	// A broken implementation that accepts any reply passes the repair
	// test, whose reply is valid, and fails here.
	cause := errors.New("origin outside the shot")
	subject := nativeLayoutChoice{Name: "orca", Asset: "constructor/orca"}
	if got := nativePointChoiceFor(cause, "brief", subject, nativeCoverageGuide{}, nil, nil); got != cause {
		t.Errorf("no points gave %v", got)
	}
	choice := &nativePointChoice{cause: cause, prompt: nativePointPrompt{Subject: subject,
		Points: []nativePointOption{{ID: "p1", ENU: [3]float64{1, 2, 3}}}}}
	accept := func(string) error { t.Error("an invalid choice advanced"); return nil }
	for _, reply := range []string{"not json", `{"point":"p1"}`, `{"point":"p1","heading":400}`, `{"point":"p9","heading":10}`} {
		if err := choice.apply(reply, accept); !errors.Is(err, errNativeWire) {
			t.Errorf("%s: %v", reply, err)
		}
	}
	if choice.Error() != cause.Error() || !errors.Is(choice, cause) {
		t.Error("the original refusal was lost")
	}
	checked := ""
	if err := choice.apply(`{"point":"p1","heading":10}`, func(wired string) error { checked = wired; return nil }); err != nil ||
		!strings.Contains(checked, `"orca"`) {
		t.Errorf("a checked choice was not passed on: %q, %v", checked, err)
	}
}

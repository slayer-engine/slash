package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/set"
	setmocks "github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// oneBoatReply is a layout answer for one boat at the given place.
const oneBoatReply = `{"placements":{"one":{"east":%v,"north":%v,"up":%v,"heading":10}}}`

// layoutOffered is the evidence a layout of boats on a shore is offered.
func layoutOffered() []nativeEvidence {
	return []nativeEvidence{{ID: "shore", Kind: nativeSet}, {ID: "boat", Kind: nativeConstructor}}
}

// oneBoat is a plan with one boat on the shore.
func oneBoat() nativePlan {
	return nativePlan{Environment: "shore", Placements: []nativePlacement{{Name: "one", Asset: "boat"}}}
}

// answerWith is a model that gives the reply to the check it is asked with.
func answerWith(reply string) func(any, []string, func(string) error) (nativeLayoutJob, error) {
	return func(_ any, names []string, check func(string) error) (nativeLayoutJob, error) {
		return nativeLayoutJob{Names: names, Reply: reply}, check(reply)
	}
}

// TestNativeLayoutRefusesWhatItWasNotOfferedOrCannotFrame
//
//	tests: layoutNativeGroups
//	behaviour: a missing environment, a missing asset and an offset past the metre bounds each end the layout
//	added: 2026-12-11
func TestNativeLayoutRefusesWhatItWasNotOfferedOrCannotFrame(t *testing.T) {
	never := func(any, []string, func(string) error) (nativeLayoutJob, error) {
		t.Error("the model was asked about evidence it was not offered")
		return nativeLayoutJob{}, nil
	}
	for name, offered := range map[string][]nativeEvidence{
		"no environment": {{ID: "boat", Kind: nativeConstructor}},
		"no asset":       {{ID: "shore", Kind: nativeSet}},
	} {
		if _, jobs, err := layoutNativeGroups("boats", oneBoat(), offered, never); err == nil || len(jobs) != 0 {
			t.Errorf("%s: laid out anyway: %v", name, err)
		}
	}
	far := oneBoat()
	far.Kept = []nativeInstance{{Name: "quay", Position: &[3]float64{900000, 0, 0}}}
	_, _, err := layoutNativeGroups("boats", far, layoutOffered(), answerWith(fmt.Sprintf(oneBoatReply, 150000, 0, 0)))
	if !errors.Is(err, errNativeWire) {
		t.Fatalf("an offset past the bounds was placed: %v", err)
	}
}

// TestNativeLayoutPlacesFromTheKeptSubject
//
//	tests: layoutNativeGroups
//	behaviour: an offset inside the bounds is added to the kept subject's position
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutRefusesWhatItWasNotOfferedOrCannotFrame
func TestNativeLayoutPlacesFromTheKeptSubject(t *testing.T) {
	// A broken implementation that refuses every layout passes the
	// positive test and fails here.
	plan := oneBoat()
	plan.Kept = []nativeInstance{{Name: "quay", Position: &[3]float64{10, 20, 0}}}
	got, _, err := layoutNativeGroups("boats", plan, layoutOffered(), answerWith(fmt.Sprintf(oneBoatReply, 1, 2, 3)))
	if err != nil || len(got.Placements) != 1 || got.Placements[0].East != 11 ||
		got.Placements[0].North != 22 || got.Placements[0].Up != 3 {
		t.Fatalf("placements %+v, %v", got.Placements, err)
	}
}

// coveredBoat is a coverage of a camera looking along north, with its
// suggested points, and the first of them.
func coveredBoat(t *testing.T) (*nativeLayoutCoverage, [3]float64) {
	t.Helper()
	coverage := &nativeLayoutCoverage{raster: &nativeRaster{eye: maths.Local(), horizontal: 1, vertical: .5}, separation: .2}
	points := nativeCoveragePoints(coverage, nativeCameraView{Target: []float64{0, 1, 0}}, nil)
	if len(points) == 0 {
		t.Fatal("the camera suggests no points")
	}
	coverage.suggestions = points
	return coverage, points[0]
}

// TestNativeLayoutOffersCheckedPointsWhenAnOriginIsOutsideTheShot
//
//	tests: layoutNativeGroups
//	behaviour: one boat placed outside the shot is refused with the checked points it could take instead
//	added: 2026-12-11
func TestNativeLayoutOffersCheckedPointsWhenAnOriginIsOutsideTheShot(t *testing.T) {
	plan := oneBoat()
	plan.coverage, _ = coveredBoat(t)
	_, _, err := layoutNativeGroups("boats", plan, layoutOffered(), answerWith(fmt.Sprintf(oneBoatReply, 1000, 1, 0)))
	var choice *nativePointChoice
	if !errors.As(err, &choice) || len(choice.prompt.Points) == 0 {
		t.Fatalf("no checked points were offered: %v", err)
	}
}

// TestNativeLayoutAcceptsAnOriginInsideTheShot
//
//	tests: layoutNativeGroups
//	behaviour: one boat placed at a suggested point is accepted where it was put
//	added: 2026-12-11
//	anti-test of: TestNativeLayoutOffersCheckedPointsWhenAnOriginIsOutsideTheShot
func TestNativeLayoutAcceptsAnOriginInsideTheShot(t *testing.T) {
	// A broken implementation that refuses every origin passes the
	// positive test and fails here.
	plan := oneBoat()
	var point [3]float64
	plan.coverage, point = coveredBoat(t)
	got, _, err := layoutNativeGroups("boats", plan, layoutOffered(),
		answerWith(fmt.Sprintf(oneBoatReply, point[0], point[1], point[2])))
	if err != nil || len(got.Placements) != 1 || got.Placements[0].East != point[0] {
		t.Fatalf("placements %+v, %v", got.Placements, err)
	}
}

// pointRepair asks for a reply whose check offers a point choice, and gives
// the second question the model answer given.
func pointRepair(t *testing.T, second error) (rejected []nativeRejectedReply, used bool, err error) {
	t.Helper()
	calls := 0
	call := func(context.Context, rashTarget, string, any) (string, error) {
		calls++
		if calls == 1 {
			return "first", nil
		}
		return `{"point":"p1","heading":10}`, second
	}
	check := func(reply string) error {
		if reply != "first" {
			return nil
		}
		return &nativePointChoice{cause: fmt.Errorf("%w: outside", errNativeWire),
			prompt: nativePointPrompt{Points: []nativePointOption{{ID: "p1"}}}}
	}
	_, rejected, err = checkedNativeReply(t.Context(), rashTarget{outputTokens: 100}, nativeLayoutInstructions,
		struct{}{}, &used, &nativeReplyCapability{}, nil, call, check)
	return rejected, used, err
}

// keepRepair asks for a selection that collides with a staged sampan, and
// gives the second question the model answer given.
func keepRepair(t *testing.T, second error) (rejected []nativeRejectedReply, used bool, err error) {
	t.Helper()
	env := nativeEvidence{ID: "water/day", Kind: nativeSet, Instances: []nativeInstance{{Name: "sampan", Kind: "sampan"}}}
	evidence := []nativeEvidence{env, {ID: "constructor/sampan", Kind: nativeConstructor}}
	draft := `{"environment":"water/day","placements":[{"asset":"constructor/sampan","name":"sampan"}],"unresolved":[]}`
	calls := 0
	call := func(context.Context, rashTarget, string, any) (string, error) {
		calls++
		if calls == 1 {
			return draft, nil
		}
		return `{"keep":["sampan"]}`, second
	}
	check := func(reply string) error {
		_, _, err := readNativeSelection(reply, evidence)
		return err
	}
	_, rejected, err = checkedNativeReply(t.Context(), rashTarget{outputTokens: 100}, nativePlanInstructions,
		nativePlanningPrompt{Brief: "show one sampan"}, &used, &nativeReplyCapability{}, nil, call, check)
	return rejected, used, err
}

// TestNativeReplyRecordsARepairQuestionTheModelCannotAnswer
//
//	tests: checkedNativeReply
//	behaviour: a point choice or a keep question the model fails on is returned with both replies recorded
//	added: 2026-12-11
func TestNativeReplyRecordsARepairQuestionTheModelCannotAnswer(t *testing.T) {
	offline := errors.New("model offline")
	for name, repair := range map[string]func(*testing.T, error) ([]nativeRejectedReply, bool, error){
		"point choice": pointRepair, "keep": keepRepair,
	} {
		rejected, used, err := repair(t, offline)
		if !errors.Is(err, offline) || !used || len(rejected) != 2 {
			t.Errorf("%s: rejected %d, repair used %t, error %v", name, len(rejected), used, err)
		}
	}
}

// TestNativeReplyAcceptsAnAnsweredRepairQuestion
//
//	tests: checkedNativeReply
//	behaviour: a point choice or a keep question the model answers is accepted with only the first reply recorded
//	added: 2026-12-11
//	anti-test of: TestNativeReplyRecordsARepairQuestionTheModelCannotAnswer
func TestNativeReplyAcceptsAnAnsweredRepairQuestion(t *testing.T) {
	// A broken implementation that returns the repair's failure however
	// it went passes the positive test and fails here.
	for name, repair := range map[string]func(*testing.T, error) ([]nativeRejectedReply, bool, error){
		"point choice": pointRepair, "keep": keepRepair,
	} {
		rejected, used, err := repair(t, nil)
		if err != nil || !used || len(rejected) != 1 {
			t.Errorf("%s: rejected %d, repair used %t, error %v", name, len(rejected), used, err)
		}
	}
}

// harborShortlist offers the harbor with one staged aircraft, and a pebble.
func harborShortlist(t *testing.T) nativeShortlist {
	t.Helper()
	harbor, _ := nativeHarbor(t)
	harbor.Kind = nativeSet
	harbor.Instances = []nativeInstance{{Name: "transport", Kind: "aircraft"}}
	return nativeShortlist{Evidence: []nativeEvidence{harbor, {ID: "constructor/pebble", Kind: nativeConstructor, Name: "pebble"}}}
}

// plannerSettings is a planner that is never contacted, with the renders given.
func plannerSettings(renders string) slayerconfig.Settings {
	return slayerconfig.Settings{RashPlannerEndpoint: "http://127.0.0.1:1", RashPlannerModel: "planner-fixture", Renders: renders}
}

// TestNativePreparationStopsAtACameraCheckOrALayoutModelThatRefuses
//
//	tests: shell.prepareNativeSketch
//	behaviour: a set Slayer cannot read for the camera check and a reserved layout model each end the plan
//	added: 2026-12-11
func TestNativePreparationStopsAtACameraCheckOrALayoutModelThatRefuses(t *testing.T) {
	run := newNativeRun(t, "", "")
	reader := setmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, errors.New("unreadable set"))
	useSetReader(t, reader)
	list := harborShortlist(t)
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(`{"environment":"harbor","camera":"","placements":[],"unresolved":[]}`, nil)
	err := run.inside.prepareNativeSketch(t.Context(), run.here, plannerSettings(run.renders), "always",
		"Keep both boats visible in the frame", list)
	if err == nil || !strings.Contains(err.Error(), "unreadable set") {
		t.Errorf("an unreadable set passed the camera check: %v", err)
	}
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(`{"environment":"harbor","camera":"","placements":[{"asset":"constructor/pebble","name":"pebble","seed":1}],"unresolved":[]}`, nil)
	reserved := plannerSettings(run.renders)
	reserved.RashLayoutModel = "qwen3:0.6b"
	err = run.inside.prepareNativeSketch(t.Context(), run.here, reserved, "always", nativeBrief, list)
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("a reserved layout model was used: %v", err)
	}
}

// TestNativePreparationSaysWhatItKeepsAndCannotFrame
//
//	tests: shell.prepareNativeSketch
//	behaviour: a kept subject with no authored position is named, with a framing note, before the save
//	added: 2026-12-11
//	anti-test of: TestNativePreparationStopsAtACameraCheckOrALayoutModelThatRefuses
func TestNativePreparationSaysWhatItKeepsAndCannotFrame(t *testing.T) {
	// A broken implementation that stops at the camera check passes the
	// positive test and fails here.
	run := newNativeRun(t, "", "")
	blocked := t.TempDir()
	put(t, blocked, "file", "a file, not a folder")
	renders := filepath.Join(blocked, "file", "renders")
	t.Setenv("SLAYER_RENDERS", renders)
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(`{"environment":"harbor","camera":"","keep":["transport"],"placements":[],"unresolved":[]}`, nil)
	err := run.inside.prepareNativeSketch(t.Context(), run.here, plannerSettings(renders), "always",
		"Keep both boats visible in the frame", harborShortlist(t))
	if err == nil {
		t.Error("a sketch was saved below a file")
	}
	for _, want := range []string{"Framing note:", "Keeping existing transport"} {
		if !strings.Contains(run.notices.String(), want) {
			t.Errorf("no %q in %q", want, run.notices.String())
		}
	}
}

// TestNativeSaveRefusesAWriteThatFailsAndTakesTheFolderAway
//
//	tests: saveNativeSketch
//	behaviour: a scene or receipt that cannot be written, and a scene never written, leave no folder
//	added: 2026-12-11
func TestNativeSaveRefusesAWriteThatFailsAndTakesTheFolderAway(t *testing.T) {
	for name, expect := range map[string]func(*MocksketchFileWriter){
		"scene refused": func(writer *MocksketchFileWriter) {
			writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("disk full"))
		},
		"scene never written": func(writer *MocksketchFileWriter) {
			writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		},
		"receipt refused": func(writer *MocksketchFileWriter) {
			gomock.InOrder(
				writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(os.WriteFile),
				writer.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("quota")),
			)
		},
	} {
		writer := NewMocksketchFileWriter(gomock.NewController(t))
		expect(writer)
		writer.EXPECT().RemoveAll(gomock.Any()).DoAndReturn(os.RemoveAll)
		useSketchFiles(t, writer)
		draw := rashSession{out: io.Discard, drawer: mocks.NewMockDrawer(gomock.NewController(t))}
		receipt, collection := savedSketch(t)
		renders := t.TempDir()
		if err := saveNativeSketch(t.Context(), draw, renders, io.Discard, receipt, "", collection); err == nil {
			t.Errorf("%s: the sketch was saved", name)
		}
		if left, _ := filepath.Glob(filepath.Join(renders, stillsName, "*")); len(left) != 0 {
			t.Errorf("%s: left %v behind", name, left)
		}
	}
}

// TestNativeSaveWritesTheSceneAndTheReceiptThroughTheWriter
//
//	tests: saveNativeSketch
//	behaviour: the scene and the receipt are both written, nothing is removed, and the set is printed
//	added: 2026-12-11
//	anti-test of: TestNativeSaveRefusesAWriteThatFailsAndTakesTheFolderAway
func TestNativeSaveWritesTheSceneAndTheReceiptThroughTheWriter(t *testing.T) {
	// A broken implementation that refuses every save passes the
	// positive test and fails here.
	useSketchFiles(t, passWrites(t, 2))
	drawer := mocks.NewMockDrawer(gomock.NewController(t))
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	receipt, collection := savedSketch(t)
	var out bytes.Buffer
	if err := saveNativeSketch(t.Context(), rashSession{out: io.Discard, drawer: drawer}, t.TempDir(), &out, receipt, "", collection); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(strings.TrimSpace(out.String())), nativeReceiptFile)); err != nil {
		t.Fatalf("no receipt: %v", err)
	}
}

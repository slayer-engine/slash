package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// landscapePlanWith is a valid plan whose subjects are the given JSON array.
func landscapePlanWith(subjects string) string {
	return `{"title":"t","ground":[0.1,0.1,0.1],"sky":{"horizon":[0.1,0.1,0.1],"zenith":[0.1,0.1,0.1]},` +
		`"sun":{"bearing":0,"elevation":10,"rgb":[1,1,1]},"clouds":[],` +
		`"camera":{"bearing":0,"height":"low","wide":60},"subjects":` + subjects + `,"cannot_express":[]}`
}

// TestAPlanOutOfRangeOrOfNoStaticExtentIsRefusedByName
//
//	tests: readLandscapePlan, landscapeFootprints, placeLandscapeSubjects
//	behaviour: each out of range field, an unknown subject and an absurd scale are refused with their own words
//	added: 2026-12-11
//	anti-test of: TestLandscapeCompilesAFramedNativeSet
func TestAPlanOutOfRangeOrOfNoStaticExtentIsRefusedByName(t *testing.T) {
	// A reader that accepted any plan of the right shape passes the compile
	// test and fails here.
	offered := []string{"boulder", "log"}
	const subject = `[{"name":"a","kind":"boulder","seed":1,"at":[0,0],"scale":1,"heading":0}]`
	for _, trial := range []struct{ reply, message string }{
		{strings.Repeat(" ", 13<<10) + landscapeSamplePlan, "under 12 KiB"},
		{strings.Replace(landscapeSamplePlan, `"title"`, `"extra":1,"title"`, 1), "single JSON object"},
		{strings.Replace(landscapeSamplePlan, `"evening objects on pale earth"`, `""`, 1), "short title"},
		{strings.Replace(landscapeSamplePlan, `"elevation":7`, `"elevation":99`, 1), "sun needs"},
		{strings.Replace(landscapeSamplePlan, `"coverage":0.62`, `"coverage":0.99`, 1), "each cloud needs"},
		{strings.Replace(landscapeSamplePlan, `"height":"low"`, `"height":"sky"`, 1), "camera needs"},
		{landscapePlanWith(`[]`), "one to sixteen"},
		{landscapePlanWith(strings.Replace(subject, `"seed":1`, `"seed":0`, 1)), "invalid subject"},
	} {
		if _, err := readLandscapePlan(trial.reply, offered, false); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("%.50q: got %v, want %q", trial.reply, err, trial.message)
		}
	}
	noClouds := strings.Replace(landscapeSamplePlan, `"clouds":[{"elevation":6,"rgb":[0.85,0.48,0.64],"coverage":0.62}],`, `"clouds":[],`, 1)
	if _, err := readLandscapePlan(noClouds, offered, true); err == nil || !strings.Contains(err.Error(), "cloud bands") {
		t.Errorf("a missing requested cloud band gave %v", err)
	}
	plan, err := readLandscapePlan(landscapeSamplePlan, offered, true)
	if err != nil {
		t.Fatal(err)
	}
	unknown := slices.Clone(plan.Subjects[:1])
	unknown[0].Kind = "nonesuch"
	if _, err := placeLandscapeSubjects(unknown); err == nil || !strings.Contains(err.Error(), "no static native placement extent") {
		t.Errorf("an unknown kind gave %v", err)
	}
	huge := slices.Clone(plan.Subjects[:1])
	huge[0].Scale = 1e9
	if _, err := placeLandscapeSubjects(huge); err == nil || !strings.Contains(err.Error(), "unsupported static landscape scale") {
		t.Errorf("an absurd scale gave %v", err)
	}
}

const landscapeSamplePlan = `{
"title":"evening objects on pale earth",
"ground":[0.88,0.86,0.78],
"sky":{"horizon":[0.57,0.45,0.52],"zenith":[0.12,0.23,0.53]},
"sun":{"bearing":-92,"elevation":7,"rgb":[1,0.58,0.36]},
"clouds":[{"elevation":6,"rgb":[0.85,0.48,0.64],"coverage":0.62}],
"camera":{"bearing":0,"height":"low","wide":62},
"subjects":[
  {"name":"first-rock","kind":"boulder","seed":241,"at":[-2.7,0],"scale":1.2,"heading":52},
  {"name":"second-rock","kind":"boulder","seed":103,"at":[0,0.7],"scale":1,"heading":142},
  {"name":"wood","kind":"log","seed":78,"at":[3.2,-0.5],"scale":1,"heading":90}
],
"cannot_express":[]}`

// TestLandscapeCompilesAFramedNativeSet
//
//	tests: readLandscapePlan, buildLandscape
//	behaviour: a checked plan compiles to a native set with its sun, clouds and boxes, framed in the camera
//	added: 2026-12-11
func TestLandscapeCompilesAFramedNativeSet(t *testing.T) {
	plan, err := readLandscapePlan(landscapeSamplePlan, []string{"boulder", "log"}, true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := buildLandscape(plan)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.Read("landscape.yaml", raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := setdoc.NewDocument("landscape.yaml", raw)
	if err != nil {
		t.Fatal(err)
	}
	world, ok := scene.World()
	if !ok || len(world.Boxes()) != 1 || len(world.CloudDecks()) != 1 || len(world.Suns()) != 1 {
		t.Fatalf("missing native scene features: %s", raw)
	}
	camera := nativeRasterAt(scene, "")
	if camera == nil {
		t.Fatal("generated camera cannot be measured")
	}
	counts := map[string]int{}
	for _, thing := range scene.Things() {
		counts[thing.Kind()]++
		points, err := placedFrameCorners(scene, doc, thing)
		if err != nil {
			t.Fatal(err)
		}
		if shot := projectFrameMargins(*camera, points); shot.clearance() <= .04 {
			t.Fatalf("%s has inadequate frame clearance: %+v", thing.Name(), shot)
		}
	}
	if counts["log"] != 1 || counts["boulder"] != 2 {
		t.Fatalf("native selections changed: %#v", counts)
	}
}

// TestSpacedSubjectsGetALayoutAndHigherCamerasStandHigher
//
//	tests: placeLandscapeSubjects, fitLandscape
//	behaviour: spaced subjects are placed, and an eye or high camera stands higher than a low one
//	added: 2026-12-11
//	anti-test of: TestLandscapeRefusesUnlistedShapesAndAnOverlappedLayout
func TestSpacedSubjectsGetALayoutAndHigherCamerasStandHigher(t *testing.T) {
	// A layout that refused every plan passes the refusal test and fails here.
	plan, err := readLandscapePlan(landscapeSamplePlan, []string{"boulder", "log"}, true)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := placeLandscapeSubjects(plan.Subjects)
	if err != nil || len(layout.things) != len(plan.Subjects) {
		t.Fatalf("laid out %d of %d: %v", len(layout.things), len(plan.Subjects), err)
	}
	height := func(name string) float64 {
		camera := plan.Camera
		camera.Height = name
		return fitLandscape(layout, camera).eye[2]
	}
	if low, eye, high := height("low"), height("eye"), height("high"); !(low < eye && eye < high) {
		t.Fatalf("eye heights low %v, eye %v, high %v", low, eye, high)
	}
}

// TestLandscapeRefusesUnlistedShapesAndAnOverlappedLayout
//
//	tests: readLandscapePlan, placeLandscapeSubjects
//	behaviour: an unoffered kind is refused and two subjects at one place are told to move apart
//	added: 2026-12-11
func TestLandscapeRefusesUnlistedShapesAndAnOverlappedLayout(t *testing.T) {
	if _, err := readLandscapePlan(landscapeSamplePlan, []string{"boulder"}, true); err == nil {
		t.Fatal("an unoffered kind was accepted")
	}
	plan, err := readLandscapePlan(landscapeSamplePlan, []string{"boulder", "log"}, true)
	if err != nil {
		t.Fatal(err)
	}
	plan.Subjects[1].At = plan.Subjects[0].At
	if _, err := buildLandscape(plan); err == nil || !strings.Contains(err.Error(), "farther") {
		t.Fatalf("expected an actionable layout error, got %v", err)
	}
}

// TestALandscapePlanFromTheModelIsCompiledSavedAndPreviewed
//
//	tests: rashSession.sketchLandscape, rashSession.saveLandscape
//	behaviour: a valid plan is compiled, saved beside its receipt, its path printed and a preview asked
//	added: 2026-12-11
func TestALandscapePlanFromTheModelIsCompiledSavedAndPreviewed(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	var stdout bytes.Buffer
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, instruction, prompt string) (string, error) {
			wants(t, instruction, "boulder")
			wants(t, prompt, "Exact offered native subject kinds: boulder, log", "visible cloud band")
			return landscapeSamplePlan, nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	asked := request{words: "evening boulders under a pink cloud bank"}
	if err := chat.sketchLandscape(t.Context(), asked, []string{"boulder", "log"}, &stdout); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(stdout.String())
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "landscape-plan.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
}

// TestARefusedLandscapePlanIsRetriedThreeTimesAndAModelFailureEndsIt
//
//	tests: rashSession.sketchLandscape
//	behaviour: unusable plans, a failed model, a down server and each failed save are given back
//	added: 2026-12-11
//	anti-test of: TestALandscapePlanFromTheModelIsCompiledSavedAndPreviewed
func TestARefusedLandscapePlanIsRetriedThreeTimesAndAModelFailureEndsIt(t *testing.T) {
	// A session that kept the first plan whatever it held passes the saving
	// test and fails here.
	chat, model, _, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("not a plan", nil).Times(3)
	err := chat.sketchLandscape(t.Context(), request{words: "boulders"}, []string{"boulder"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "landscape plan refused") {
		t.Fatalf("got %v", err)
	}
	wants(t, out.String(), "Landscape attempt 1:", "Landscape attempt 3:")
	failing, failingModel, _, _ := opened(t)
	failingModel.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return("", errors.New("model down"))
	if err := failing.sketchLandscape(t.Context(), request{words: "boulders"}, []string{"boulder"}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "model down") {
		t.Fatalf("got %v", err)
	}
	for _, trial := range []struct {
		name  string
		spoil func(t *testing.T, chat *rashSession) io.Writer
		want  func(err error) bool
	}{
		{"server down", func(t *testing.T, chat *rashSession) io.Writer {
			down := mocks.NewMockReadier(gomock.NewController(t))
			down.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
			chat.readier = down
			return &bytes.Buffer{}
		}, func(err error) bool { return err != nil && strings.Contains(err.Error(), "does not answer") }},
		{"scene folder", func(t *testing.T, chat *rashSession) io.Writer {
			onFiles(t).EXPECT().MkdirAll(gomock.Any(), gomock.Any()).Return(errReceiptDiskRefused)
			return &bytes.Buffer{}
		}, func(err error) bool { return errors.Is(err, errReceiptDiskRefused) }},
		{"plan receipt encoding", func(t *testing.T, chat *rashSession) io.Writer {
			refusingDisk(t, "MarshalIndent", 1)
			return &bytes.Buffer{}
		}, func(err error) bool { return errors.Is(err, errReceiptDiskRefused) }},
		{"plan receipt write", func(t *testing.T, chat *rashSession) io.Writer {
			refusingDisk(t, "WriteFile", 1)
			return &bytes.Buffer{}
		}, func(err error) bool { return errors.Is(err, errReceiptDiskRefused) }},
		{"closed output", func(t *testing.T, chat *rashSession) io.Writer {
			closed := NewMockWriter(gomock.NewController(t))
			closed.EXPECT().Write(gomock.Any()).Return(0, errReceiptDiskRefused).AnyTimes()
			return closed
		}, func(err error) bool { return errors.Is(err, errReceiptDiskRefused) }},
	} {
		t.Run(trial.name, func(t *testing.T) {
			chat, model, _, _ := opened(t)
			model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(landscapeSamplePlan, nil).AnyTimes()
			out := trial.spoil(t, &chat)
			err := chat.sketchLandscape(t.Context(), request{words: "boulders"}, []string{"boulder", "log"}, out)
			if !trial.want(err) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// TestAWordedBriefThatNamesNoNativeSubjectIsOfferedNoLandscape
//
//	tests: rashSession.landscapeOffer
//	behaviour: a clay ball brief gets no landscape offer
//	added: 2026-12-11
//	anti-test of: TestLandscapeOfferKeepsOtherSceneRoutesAvailable
func TestAWordedBriefThatNamesNoNativeSubjectIsOfferedNoLandscape(t *testing.T) {
	// An offer that listed kinds for every brief passes the offer test and
	// fails here.
	chat, _, _, _ := opened(t)
	chat.authorSchema = realAuthorGrounding(t)
	if got := chat.landscapeOffer(request{words: "A clay ball under soft light."}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// TestLandscapeOfferKeepsOtherSceneRoutesAvailable
//
//	tests: rashSession.landscapeOffer
//	behaviour: an elm and boulders at twilight are offered, and a spotlight or voice-over withdraws the offer
//	added: 2026-12-11
func TestLandscapeOfferKeepsOtherSceneRoutesAvailable(t *testing.T) {
	chat, _, _, _ := opened(t)
	chat.authorSchema = realAuthorGrounding(t)
	brief := request{words: "An American elm and three boulders at twilight, with a directional sun and cloud bank."}
	if got := chat.landscapeOffer(brief); !slices.Contains(got, "american-elm") || !slices.Contains(got, "boulder") {
		t.Fatalf("unexpected native offer: %v", got)
	}
	brief.words += " Include a voice-over and a spotlight."
	if got := chat.landscapeOffer(brief); len(got) != 0 {
		t.Fatalf("landscape route obscured another authoring feature: %v", got)
	}
}

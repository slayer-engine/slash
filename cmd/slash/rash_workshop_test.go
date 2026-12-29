package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slash/rash/setdoc"
	"mvdan.cc/sh/v3/interp"
)

const testWorkshopDrum = `{"title":"Twin flywheel winding drum","parts":[{"name":"axle","kind":"shaft","at":[0,0,0],"size":[30,30,380],"finish":"steel"},{"name":"spool","kind":"drum","at":[0,0,0],"size":[170,170,145],"bore":32,"finish":"copper"},{"name":"balance-wheel","kind":"flywheel","at":[0,0,-125],"size":[210,210,22],"bore":32,"finish":"steel","repeat":{"count":2,"step":[0,0,250]}},{"name":"plinth","kind":"base","at":[0,-127,0],"size":[190,24,355],"finish":"paint"},{"name":"pedestal","kind":"base","at":[0,-65,-165],"size":[50,102,24],"finish":"casting","repeat":{"count":2,"step":[0,0,330]}},{"name":"shaft-seat","kind":"bearing","at":[0,0,-165],"size":[60,60,24],"bore":31,"finish":"casting","repeat":{"count":2,"step":[0,0,330]}}]}`

// TestAWorkshopBriefIsRecognizedWhenItInventsAMechanism
//
//	tests: wantsWorkshopStudy
//	behaviour: inventing a winding drum with two flywheels is a workshop brief
//	added: 2026-12-11
func TestAWorkshopBriefIsRecognizedWhenItInventsAMechanism(t *testing.T) {
	if !wantsWorkshopStudy("invent a winding drum with two flywheels") {
		t.Fatal("a mechanism brief was not recognized")
	}
}

// TestBriefsOfOtherKindsAreNotWorkshopBriefs
//
//	tests: wantsWorkshopStudy
//	behaviour: a rocket winch, a winch on an island, a bare winch and a clay ball are left alone
//	added: 2026-12-11
//	anti-test of: TestAWorkshopBriefIsRecognizedWhenItInventsAMechanism
func TestBriefsOfOtherKindsAreNotWorkshopBriefs(t *testing.T) {
	// A recognizer that took every brief with a mechanism word passes the
	// positive test and fails here.
	for _, words := range []string{"invent a rocket winch", "invent a winch on an island with a boat", "a winch", "invent a clay ball"} {
		if wantsWorkshopStudy(words) {
			t.Errorf("took %q", words)
		}
	}
}

// TestAWorkshopBriefIsDraftedSavedAndPreviewedThroughSketch
//
//	tests: shell.sketchWorkshop, workshopPlan.check
//	behaviour: the model's plan for a winding drum is built, saved with its receipts and its parts named
//	added: 2026-12-11
func TestAWorkshopBriefIsDraftedSavedAndPreviewedThroughSketch(t *testing.T) {
	const words = "invent a winding drum with two flywheels"
	root := smallCheckout(t)
	prompts := fixtureSketchFollowup(t, root, testWorkshopDrum)
	t.Chdir(root)
	out, errs, failed := runSketchProvider(t, root, true, []string{"sketch", words})
	if failed {
		t.Fatalf("the workshop sketch failed: %s", errs)
	}
	wants(t, errs, "Twin flywheel winding drum", "axle, spool")
	if prompt := <-prompts; prompt != words {
		t.Fatalf("the model was asked %q", prompt)
	}
	path := strings.TrimSpace(out)
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "workshop-plan.json")); err != nil {
		t.Fatal(err)
	}
}

// TestAWorkshopBriefWithASourceSceneOrOtherWordsIsNotTaken
//
//	tests: shell.sketchWorkshop
//	behaviour: a brief carrying a source scene, or one that is not a mechanism, is left to other routes
//	added: 2026-12-11
//	anti-test of: TestAWorkshopBriefIsDraftedSavedAndPreviewedThroughSketch
func TestAWorkshopBriefWithASourceSceneOrOtherWordsIsNotTaken(t *testing.T) {
	// A route that took every brief passes the drafting test and fails here.
	source, err := setdoc.NewDocument("source.yaml", []byte("scene: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, asked := range []request{
		{words: "invent a winding drum with two flywheels", source: source},
		{words: "a clay ball under soft light"},
	} {
		if found, err := (&shell{}).sketchWorkshop(t.Context(), interp.HandlerContext{}, rashLocal, asked); found || err != nil {
			t.Errorf("%q: took the brief: %v, %v", asked.words, found, err)
		}
	}
}

// TestWorkshopBuildsAPortableNativeDrumAndTwoFlywheels
//
//	tests: buildWorkshopStudy, workshopPlan.place, readWorkshopPlan
//	behaviour: a drum with two flywheels builds a portable assembly with its native leaves and spokes
//	added: 2026-12-11
func TestWorkshopBuildsAPortableNativeDrumAndTwoFlywheels(t *testing.T) {
	plan, err := readWorkshopPlan(testWorkshopDrum)
	if err != nil {
		t.Fatal(err)
	}
	mechanism, scene, err := buildWorkshopStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	wants(t, string(scene), "Twin flywheel winding drum", "static workshop study")
	path, err := saveGeneratedEngine(t.TempDir(), mechanism, scene, []byte(testWorkshopDrum), []byte("{}\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := readRenderSource(path)
	if err != nil || len(checked.paths) != 2 || !slices.Contains(checked.paths, filepath.Join(filepath.Dir(path), generatedMechanismFile)) {
		t.Fatalf("native studio should require just its portable mechanism: %q, %v", checked.paths, err)
	}
	kind, err := manufacture.ReadGadgetAssembly(generatedMechanismFile, mechanism, "assembled")
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := manufacture.GadgetAssemblyInventoryOf(kind)
	if err != nil || inventory.MovingParts != 0 {
		t.Fatalf("the visual assembly acquired driven geometry: %+v, %v", inventory, err)
	}
	provider, err := manufacture.GadgetAssemblyProvider(kind)
	if err != nil {
		t.Fatal(err)
	}
	pose, err := provider.PoseAt(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]maths.Subspace{}
	spokes := 0
	for _, leaf := range pose.Parts {
		paths[leaf.MeshID] = leaf.Pose
		if strings.Contains(leaf.MeshID, "/spoke-") {
			spokes++
		}
	}
	for _, name := range []string{"axle/shaft", "spool/barrel", "spool/front-flange", "spool/rear-flange", "balance-wheel-01/hub", "balance-wheel-02/hub", "shaft-seat-01/inner-race"} {
		if _, present := paths[name]; !present {
			t.Fatalf("missing actual native leaf %s", name)
		}
	}
	if spokes != 12 || paths["balance-wheel-01/hub"].Origin != maths.V(0, 0, -.125) || paths["balance-wheel-02/hub"].Origin != maths.V(0, 0, .125) {
		t.Fatalf("repeated flywheels did not retain their native positions and twelve spokes: %d", spokes)
	}
}

// TestARoundRepeatNeedsItsCentreInThePartsPlaneAwayFromThePart
//
//	tests: workshopPart.checkRepeat
//	behaviour: a centre on the part, or at another height, is refused
//	added: 2026-12-11
//	anti-test of: TestWorkshopRadialRepeatRotatesPositionsAndOrientations
func TestARoundRepeatNeedsItsCentreInThePartsPlaneAwayFromThePart(t *testing.T) {
	// A check that took any centre passes the radial test and fails here.
	const plan = `{"title":"Four journal display","parts":[{"name":"journal","kind":"crank","at":[50,60,20],"size":[35,35,10],"finish":"brass","repeat":{"count":4,"around":%s}}]}`
	for _, around := range []string{"[50,60,20]", "[50,0,25]"} {
		if _, err := readWorkshopPlan(fmt.Sprintf(plan, around)); err == nil || !strings.Contains(err.Error(), "round repeat needs a centre") {
			t.Errorf("around %s gave %v", around, err)
		}
	}
}

// TestWorkshopRadialRepeatRotatesPositionsAndOrientations
//
//	tests: workshopPlan.place, workshopPart.checkRepeat
//	behaviour: four journals around a centre keep their layout, axes and distance from it
//	added: 2026-12-11
func TestWorkshopRadialRepeatRotatesPositionsAndOrientations(t *testing.T) {
	plan, err := readWorkshopPlan(`{"title":"Four journal display","parts":[{"name":"journal","kind":"crank","at":[50,60,20],"size":[35,35,10],"finish":"brass","rotate":[0,90,0],"repeat":{"count":4,"around":[50,0,20]}},{"name":"plate","kind":"base","at":[0,-100,0],"size":[220,20,80],"finish":"dark"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	mechanism, _, err := buildWorkshopStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	kind, err := manufacture.ReadGadgetAssembly(generatedMechanismFile, mechanism, "assembled")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := manufacture.GadgetAssemblyProvider(kind)
	if err != nil {
		t.Fatal(err)
	}
	fit, err := provider.MountsAndBounds(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"journal-01", "journal-02", "journal-03", "journal-04"} {
		axis := [...]maths.Vec{maths.XAxis, maths.YAxis, maths.XAxis.Scale(-1), maths.YAxis.Scale(-1)}[i]
		layout := [...]maths.Vec{maths.V(.05, .06, .02), maths.V(-.01, 0, .02), maths.V(.05, -.06, .02), maths.V(.11, 0, .02)}[i]
		got := fit.Mounts[name]
		if axis.Sub(got.Orientation.Z).Len() > 1e-9 || layout.Sub(got.Origin).Len() > 1e-9 || math.Abs(got.Origin.Sub(maths.V(.05, 0, .02)).Len()-.06) > 1e-9 {
			t.Errorf("wrong radial mount %s: %+v", name, got)
		}
	}
}

// TestCopiesInRangeAndPartsInDifferentPosesAreBuilt
//
//	tests: buildWorkshopStudy, workshopPlan.place
//	behaviour: a copy inside the range and two parts in different poses build
//	added: 2026-12-11
//	anti-test of: TestACopyPastTheRangeTwoPartsInOnePoseAndAnEmptyPlanAreRefusedWhenBuilt
func TestCopiesInRangeAndPartsInDifferentPosesAreBuilt(t *testing.T) {
	// A builder that refused every placement passes the refusal test and
	// fails here.
	for _, text := range []string{
		`{"title":"t","parts":[{"name":"a","kind":"base","at":[0,0,1000],"size":[50,50,50],"finish":"paint","repeat":{"count":2,"step":[0,0,200]}}]}`,
		`{"title":"t","parts":[{"name":"a","kind":"base","at":[0,0,0],"size":[50,50,50],"finish":"paint"},{"name":"b","kind":"base","at":[0,100,0],"size":[50,50,50],"finish":"paint"}]}`,
	} {
		plan, err := readWorkshopPlan(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := buildWorkshopStudy(plan); err != nil {
			t.Errorf("%.50q: %v", text, err)
		}
	}
}

// TestACopyPastTheRangeTwoPartsInOnePoseAndAnEmptyPlanAreRefusedWhenBuilt
//
//	tests: buildWorkshopStudy, workshopPlan.place
//	behaviour: a copy beyond the range, identical poses and an empty plan are each refused with their words
//	added: 2026-12-11
func TestACopyPastTheRangeTwoPartsInOnePoseAndAnEmptyPlanAreRefusedWhenBuilt(t *testing.T) {
	const far = `{"title":"t","parts":[{"name":"a","kind":"base","at":[0,0,2400],"size":[50,50,50],"finish":"paint","repeat":{"count":2,"step":[0,0,200]}}]}`
	const twins = `{"title":"t","parts":[{"name":"a","kind":"base","at":[0,0,0],"size":[50,50,50],"finish":"paint"},{"name":"b","kind":"base","at":[0,0,0],"size":[50,50,50],"finish":"paint"}]}`
	for _, trial := range []struct{ plan, message string }{
		{far, "beyond the ±2500 mm placement range"},
		{twins, "occupy the same pose and size"},
	} {
		plan, err := readWorkshopPlan(trial.plan)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := buildWorkshopStudy(plan); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("got %v, want %q", err, trial.message)
		}
	}
	if _, _, err := buildWorkshopStudy(workshopPlan{}); err == nil {
		t.Error("an empty plan was built")
	}
}

// TestWorkshopPlansOfTheWrongShapeKindFinishOrSizeAreRefusedByName
//
//	tests: readWorkshopPlan, workshopPlan.check, workshopPart.check
//	behaviour: each bad title, count, kind, finish, size and teeth choice is refused with its own words
//	added: 2026-12-11
//	anti-test of: TestWorkshopAllTenNativeKindsCompile
func TestWorkshopPlansOfTheWrongShapeKindFinishOrSizeAreRefusedByName(t *testing.T) {
	// A reader that took any kind, finish or size passes the ten kinds test
	// and fails here.
	var crowd []string
	for index := range 6 {
		crowd = append(crowd, fmt.Sprintf(`{"name":"p%d","kind":"base","at":[0,0,%d],"size":[50,50,50],"finish":"paint","repeat":{"count":12,"step":[0,0,60]}}`, index, 500*index-1000))
	}
	for _, trial := range []struct{ plan, message string }{
		{strings.Repeat(" ", 8200) + testWorkshopDrum, "under 8 KiB"},
		{strings.Replace(testWorkshopDrum, `"Twin flywheel winding drum"`, `""`, 1), "title of 1 to 90"},
		{`{"title":"t","parts":[]}`, "1 to 24 named parts"},
		{`{"title":"t","parts":[` + strings.Join(crowd, ",") + `]}`, "at most 64 placements"},
		{strings.Replace(testWorkshopDrum, `"kind":"shaft"`, `"kind":"sprocket"`, 1), "unknown workshop kind"},
		{strings.Replace(testWorkshopDrum, `"finish":"steel"`, `"finish":"gold"`, 1), "unknown workshop finish"},
		{strings.Replace(testWorkshopDrum, `"size":[30,30,380]`, `"size":[30,30,3]`, 1), "each size must be from 4 to 1800"},
		{strings.Replace(testWorkshopDrum, `"name":"axle"`, `"name":"axle","teeth":20`, 1), "only a gear"},
	} {
		if _, err := readWorkshopPlan(trial.plan); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("%.60q gave %v, want %q", trial.plan, err, trial.message)
		}
	}
}

// TestWorkshopRejectsMalformedOrOversizedLayouts
//
//	tests: readWorkshopPlan, buildWorkshopStudy
//	behaviour: a missing centre, a foreign field, an uneven round size and a zero step are refused
//	added: 2026-12-11
//	anti-test of: TestWorkshopBuildsAPortableNativeDrumAndTwoFlywheels
func TestWorkshopRejectsMalformedOrOversizedLayouts(t *testing.T) {
	// A builder that accepted any plan of the right shape passes the build
	// test and fails here.
	for _, bad := range []string{
		strings.Replace(testWorkshopDrum, `"at":[0,0,0],`, "", 1),
		strings.Replace(testWorkshopDrum, `"name":"axle"`, `"name":"axle","file":"source.yaml"`, 1),
		strings.Replace(testWorkshopDrum, `"size":[30,30,380]`, `"size":[30,31,380]`, 1),
		strings.Replace(testWorkshopDrum, `"bore":32`, `"bore":200`, 1),
		strings.Replace(testWorkshopDrum, `"count":2,"step":[0,0,250]`, `"count":2,"step":[0,0,0]`, 1),
		strings.Replace(testWorkshopDrum, `"count":2,"step":[0,0,250]`, `"count":2,"step":[0,0,250],"around":[0,0,0]`, 1),
		strings.Replace(testWorkshopDrum, `"name":"axle"`, `"name":"spool"`, 1),
	} {
		if _, err := readWorkshopPlan(bad); err == nil {
			t.Errorf("accepted malformed plan %s", bad)
		}
	}
	for _, bad := range []string{
		strings.Replace(testWorkshopDrum, `"step":[0,0,250]`, `"step":[0,0,4000]`, 1),
		strings.Replace(testWorkshopDrum, `"name":"plinth"`, `"name":"balance-wheel-01"`, 1),
	} {
		plan, err := readWorkshopPlan(bad)
		if err == nil {
			_, _, err = buildWorkshopStudy(plan)
		}
		if err == nil {
			t.Error("accepted invalid expanded plan")
		}
	}
}

// TestWorkshopAllTenNativeKindsCompile
//
//	tests: buildWorkshopStudy
//	behaviour: each of the ten native kinds builds from one part
//	added: 2026-12-11
func TestWorkshopAllTenNativeKindsCompile(t *testing.T) {
	for _, kind := range []string{"base", "gear", "shaft", "flywheel", "crank", "bearing", "collar", "pulley", "wheel", "drum"} {
		t.Run(kind, func(t *testing.T) {
			plan := workshopPlan{Title: kind, Parts: []workshopPart{{Name: "piece", Kind: kind, Finish: "copper", At: &[3]float64{}, Size: [3]float64{100, 100, 30}}}}
			if kind == "gear" {
				plan.Parts[0].Teeth = 72
			}
			if _, _, err := buildWorkshopStudy(plan); err != nil {
				t.Fatal(err)
			}
		})
	}
}

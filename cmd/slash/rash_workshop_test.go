package main

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
)

const testWorkshopDrum = `{"title":"Twin flywheel winding drum","parts":[{"name":"axle","kind":"shaft","at":[0,0,0],"size":[30,30,380],"finish":"steel"},{"name":"spool","kind":"drum","at":[0,0,0],"size":[170,170,145],"bore":32,"finish":"copper"},{"name":"balance-wheel","kind":"flywheel","at":[0,0,-125],"size":[210,210,22],"bore":32,"finish":"steel","repeat":{"count":2,"step":[0,0,250]}},{"name":"plinth","kind":"base","at":[0,-127,0],"size":[190,24,355],"finish":"paint"},{"name":"pedestal","kind":"base","at":[0,-65,-165],"size":[50,102,24],"finish":"casting","repeat":{"count":2,"step":[0,0,330]}},{"name":"shaft-seat","kind":"bearing","at":[0,0,-165],"size":[60,60,24],"bore":31,"finish":"casting","repeat":{"count":2,"step":[0,0,330]}}]}`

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

func TestWorkshopRejectsMalformedOrOversizedLayouts(t *testing.T) {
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

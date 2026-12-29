package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

const testSceneryCoast = `{"title":"Harbour courtyard","ground":"water","light":"daylight","elements":[{"name":"islet","kind":"landform","at":[0,0,0],"size":[32,22,1.1],"color":"grass"},{"name":"workshop","kind":"gabled-hall","at":[-2,3,1.1],"size":[11,6,5],"color":"brick","turn":12},{"name":"walk","kind":"arbor","at":[-4,-4,1.1],"size":[6,3,3],"color":"wood"},{"name":"vessel","kind":"tank","at":[7,2,1.1],"size":[3.5,3.5,3.4],"color":"steel"},{"name":"jetty","kind":"pier","at":[0,-12,0],"size":[2.2,9,1.15],"color":"wood"},{"name":"poplar","kind":"tree","at":[1,-4,1.1],"size":[2,2,3.6],"color":"forest","repeat":3,"step":[2.8,0]}]}`

// TestSceneryCompilesNativeCoastAndOpenArbor
//
//	tests: readSceneryPlan, buildSceneryStudy, sceneryShape.arbor
//	behaviour: a coast plan becomes native boxes and spheres with an open arbor and one overview camera
//	added: 2026-12-09
func TestSceneryCompilesNativeCoastAndOpenArbor(t *testing.T) {
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := buildSceneryStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := set.ReadWithProfileAssets("scene.set.yaml", raw, denyAuthorAsset)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(checked.Cameras(), ","); got != "overview" {
		t.Errorf("cameras = %s", got)
	}
	world, ok := checked.World()
	if !ok {
		t.Fatal("no native world")
	}
	byName := map[string]set.Box{}
	for _, box := range world.Boxes() {
		byName[box.Name()] = box
	}
	for _, name := range []string{"scenery-ground", "islet__top-10", "workshop__wall", "workshop__roof-12", "workshop__door", "vessel__rim-10", "jetty__deck", "poplar__1__trunk", "poplar__2__trunk", "poplar__3__trunk"} {
		if byName[name].Name() == "" {
			t.Errorf("native scene lacks %s", name)
		}
	}
	posts, slats := 0, 0
	for name, box := range byName {
		if strings.HasPrefix(name, "walk__post-") {
			posts++
			if box.Size().X >= .5 || box.Size().Z >= .5 || box.Size().Y <= 2.1 {
				t.Errorf("post blocks occupancy or is too low: %s %v", name, box.Size())
			}
		}
		if strings.HasPrefix(name, "walk__slat-") {
			slats++
		}
		if strings.HasPrefix(name, "walk__") && !strings.HasPrefix(name, "walk__post-") && box.Middle().Y < 3.7 {
			t.Errorf("raised lattice intrudes below the walking clearance: %s", name)
		}
	}
	if posts != 4 || slats < 8 || len(world.Spheres()) != 12 {
		t.Fatalf("got %d arbor posts, %d slats, %d leafy lobes", posts, slats, len(world.Spheres()))
	}
}

// TestSceneryRejectsMalformedPlansAndOpaqueOverlap
//
//	tests: readSceneryPlan, buildSceneryStudy, sceneryOverlap
//	behaviour: malformed plans and two buildings that intersect are refused with an overlap reason
//	added: 2026-12-09
//	anti-test of: TestSceneryCompilesNativeCoastAndOpenArbor
func TestSceneryRejectsMalformedPlansAndOpaqueOverlap(t *testing.T) {
	// A broken implementation that composes whatever it reads passes
	// the coast test, whose plan is sound, and fails here.
	for _, bad := range []string{
		strings.Replace(testSceneryCoast, `"ground":"water"`, `"ground":"water","ground":"snow"`, 1),
		strings.Replace(testSceneryCoast, `"at":[0,0,0],`, "", 1),
		strings.Replace(testSceneryCoast, `[32,22,1.1]`, `[32,22]`, 1),
		strings.Replace(testSceneryCoast, `[32,22,1.1]`, `[32,22,0]`, 1),
		strings.Replace(testSceneryCoast, `"name":"walk"`, `"name":"islet"`, 1),
		strings.Replace(testSceneryCoast, `"name":"walk"`, `"name":"walk","file":"scene.yaml"`, 1),
		strings.Replace(testSceneryCoast, `"kind":"arbor"`, `"kind":"unknown"`, 1),
		strings.Replace(testSceneryCoast, `"repeat":3`, `"repeat":9`, 1),
	} {
		if _, err := readSceneryPlan(bad); err == nil {
			t.Error("accepted a malformed plan", bad)
		}
	}
	plan, err := readSceneryPlan(strings.Replace(testSceneryCoast, `"at":[7,2,1.1]`, `"at":[-1,2,1.1]`, 1))
	if err != nil {
		t.Fatal(err)
	}
	_, err = buildSceneryStudy(plan)
	if err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("the opaque buildings should intersect: %v", err)
	}
}

// TestSceneryComposesAnUnrelatedSnowyObservatory
//
//	tests: readSceneryPlan, buildSceneryStudy, sceneryShape.dome, sceneryShape.silhouette
//	behaviour: a snowy dome, path, rock and hut compose at every turn of the hut
//	added: 2026-12-09
func TestSceneryComposesAnUnrelatedSnowyObservatory(t *testing.T) {
	plan, err := readSceneryPlan(`{"title":"Snowbound observatory","ground":"snow","light":"dusk","elements":[{"name":"scope","kind":"dome","at":[0,3,0],"size":[8,8,6],"color":"ivory"},{"name":"approach","kind":"path","at":[0,-4,0],"size":[2,6,0.08],"color":"stone"},{"name":"boulder","kind":"rock","at":[-6,-1,0],"size":[3,2,1],"color":"slate"},{"name":"hut","kind":"box","at":[7,0,0],"size":[3,3,2.4],"color":"red"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, turn := range []float64{0, 45, 90} {
		plan.Elements[3].Turn = turn
		raw, err := buildSceneryStudy(plan)
		if err != nil {
			t.Fatal(err)
		}
		wants(t, string(raw), "Snowbound observatory", "scope__cap", "hut", "approach")
		if turn > 0 {
			wants(t, string(raw), fmt.Sprintf("value: %g", turn))
		}
	}
}

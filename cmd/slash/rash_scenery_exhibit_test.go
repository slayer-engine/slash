package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

const visualExhibitBrief = "I want a broad retro-futurist rocket museum prop"

const visualExhibitPlan = `{"title":"Flight of Glass","ground":"stone","light":"daylight","elements":[{"name":"plinth","kind":"box","at":[2,-3,0],"size":[6,6,0.4],"color":"slate"},{"name":"ornament","kind":"capsule","at":[2,-3,0.4],"size":[4,4,8],"color":"ivory","accent":"copper","turn":25}]}`

// TestSceneryBuildsClosedExhibitProfiles
//
//	tests: checkSceneryBrief, buildSceneryStudy, asksForSceneryExhibit
//	behaviour: capsule and spire exhibits compile to closed native courses with their accent and plinth
//	added: 2026-12-09
func TestSceneryBuildsClosedExhibitProfiles(t *testing.T) {
	for _, profile := range []string{"capsule", "spire"} {
		t.Run(profile, func(t *testing.T) {
			plan, err := readSceneryPlan(strings.Replace(visualExhibitPlan, "capsule", profile, 1))
			if err != nil {
				t.Fatal(err)
			}
			if err := checkSceneryBrief(visualExhibitBrief, plan); err != nil {
				t.Fatal(err)
			}
			raw, err := buildSceneryStudy(plan)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := set.ReadWithProfileAssets("exterior.yaml", raw, denyAuthorAsset)
			if err != nil {
				t.Fatal(err)
			}
			world, ok := checked.World()
			if !ok || len(world.Boxes()) < 100 {
				t.Fatal("the exterior courses did not compile to native scene geometry")
			}
			wants(t, string(raw), "ornament__course-01-10", "ornament__course-24-10", "material: copper", "plinth:")
		})
	}
}

// TestSceneryChecksSingleExhibitSupport
//
//	tests: checkSceneryBrief, checkSceneryExhibit, asksForSceneryExhibit
//	behaviour: a wrong form, a floating or displaced body, a bad accent or a repeat refuses an exhibit
//	added: 2026-12-09
//	anti-test of: TestSceneryBuildsClosedExhibitProfiles
func TestSceneryChecksSingleExhibitSupport(t *testing.T) {
	// A broken implementation that accepts any exhibit plan passes the
	// build test, whose plans are sound, and fails here.
	for _, edit := range [][2]string{
		{"capsule", "gabled-hall"},
		{`[2,-3,0.4]`, `[2,-3,0.8]`},
		{`[2,-3,0.4]`, `[12,-3,0.4]`},
		{`"accent":"copper"`, `"accent":"glass"`},
		{`"turn":25`, `"turn":25,"repeat":2,"step":[8,0]`},
	} {
		t.Run(edit[1], func(t *testing.T) {
			plan, err := readSceneryPlan(strings.Replace(visualExhibitPlan, edit[0], edit[1], 1))
			if err == nil {
				err = checkSceneryBrief(visualExhibitBrief, plan)
			}
			if err == nil {
				t.Fatal("accepted an unqualified single exhibit")
			}
		})
	}
	if !wantsSceneryStudy("make a fictional spacecraft") ||
		!asksForSceneryExhibit(visualExhibitBrief) ||
		asksForSceneryExhibit("stage a spacecraft and three halls on an island") ||
		startsSceneryStudy("make my existing spaceship more copper") {
		t.Fatal("the exhibit route confused a new subject with a scene or revision")
	}
}

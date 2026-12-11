package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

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

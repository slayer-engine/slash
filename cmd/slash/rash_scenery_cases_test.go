package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// sceneryHut is the smallest valid plan: one red box on stone.
const sceneryHut = `{"title":"T","ground":"stone","light":"daylight","elements":[{"name":"hut","kind":"box","at":[0,0,0],"size":[2,2,2],"color":"red"}]}`

// TestSceneryLimitsStopEmptyOversizedAndOverfullPlans
//
//	tests: buildSceneryStudy, sceneryPlan.place
//	behaviour: an empty plan, more than 64 placements and more than 1600 parts are each refused
//	added: 2026-12-11
//	anti-test of: TestSceneryComposesAnUnrelatedSnowyObservatory
func TestSceneryLimitsStopEmptyOversizedAndOverfullPlans(t *testing.T) {
	// A broken implementation that composes any plan passes the
	// observatory test, whose plan is modest, and fails here.
	if _, err := buildSceneryStudy(sceneryPlan{}); err == nil {
		t.Error("an empty plan was composed")
	}
	var paths, capsules sceneryPlan
	for _, plan := range []*sceneryPlan{&paths, &capsules} {
		*plan = sceneryPlan{Title: "T", Ground: "stone", Light: "daylight"}
	}
	for row := range 9 {
		paths.Elements = append(paths.Elements, sceneryElement{Name: fmt.Sprintf("p%d", row), Kind: "path",
			At: [3]float64{0, float64(row) * 4, 0}, Size: [3]float64{1, 1, .08}, Color: "stone", Repeat: 8, Step: [2]float64{3, 0}})
	}
	if _, err := buildSceneryStudy(paths); err == nil || !strings.Contains(err.Error(), "at most 64") {
		t.Errorf("72 placements were composed: %v", err)
	}
	for row := range 8 {
		capsules.Elements = append(capsules.Elements, sceneryElement{Name: fmt.Sprintf("c%d", row), Kind: "capsule",
			At: [3]float64{0, float64(row) * 6, 0}, Size: [3]float64{2, 2, 4}, Color: "ivory", Repeat: 8, Step: [2]float64{6, 0}})
	}
	if _, err := buildSceneryStudy(capsules); err == nil || !strings.Contains(err.Error(), "1600") {
		t.Errorf("an oversized plan was composed: %v", err)
	}
}

// TestSceneryPlanChecksEachDocumentedLimit
//
//	tests: readSceneryPlan, sceneryPlan.check, sceneryElement.check
//	behaviour: a missing title, a wrong ground, light or colour, bad ranges and a small arbor each refuse
//	added: 2026-12-11
func TestSceneryPlanChecksEachDocumentedLimit(t *testing.T) {
	for name, bad := range map[string]string{
		"title":         strings.Replace(sceneryHut, `"title":"T"`, `"title":""`, 1),
		"ground":        strings.Replace(sceneryHut, `"stone"`, `"mud"`, 1),
		"light":         strings.Replace(sceneryHut, `"daylight"`, `"night"`, 1),
		"no elements":   strings.Replace(sceneryHut, `[{"name":"hut","kind":"box","at":[0,0,0],"size":[2,2,2],"color":"red"}]`, `[]`, 1),
		"colour":        strings.Replace(sceneryHut, `"red"`, `"pink"`, 1),
		"base too high": strings.Replace(sceneryHut, `"at":[0,0,0]`, `"at":[0,0,99]`, 1),
		"far repeat":    strings.Replace(sceneryHut, `"color":"red"`, `"color":"red","repeat":3,"step":[200,0]`, 1),
		"small arbor":   strings.Replace(strings.Replace(sceneryHut, `"box"`, `"arbor"`, 1), `[2,2,2]`, `[1,1,1]`, 1),
		"too long":      sceneryHut[:len(sceneryHut)-2] + strings.Repeat(" ", 9000) + "]}",
	} {
		if _, err := readSceneryPlan(bad); err == nil {
			t.Errorf("%s: a bad plan was read", name)
		}
	}
}

// TestSceneryPlanAcceptsAStackUnderOvercastLight
//
//	tests: readSceneryPlan, buildSceneryStudy, sceneryShape.stack, sceneryWorld
//	behaviour: a tapered stack under overcast light is read and composed with its title
//	added: 2026-12-11
//	anti-test of: TestSceneryPlanChecksEachDocumentedLimit
func TestSceneryPlanAcceptsAStackUnderOvercastLight(t *testing.T) {
	// A broken implementation that refuses every plan passes the
	// positive test and fails here.
	plan, err := readSceneryPlan(`{"title":"Overcast stack","ground":"stone","light":"overcast","elements":[{"name":"flue","kind":"stack","at":[0,0,0],"size":[2,2,8],"color":"brick"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := buildSceneryStudy(plan)
	if err != nil || !strings.Contains(string(raw), "Overcast stack") {
		t.Fatalf("stack plan: %v", err)
	}
}

// TestSceneryIslandSettlementRefusesWhatItCannotSettle
//
//	tests: settleIsland
//	behaviour: a dry ground, no landform, two landforms or a repeated landform are left unchanged
//	added: 2026-12-11
func TestSceneryIslandSettlementRefusesWhatItCannotSettle(t *testing.T) {
	const brief = "a workshop on an island"
	fresh := func() sceneryPlan {
		plan, err := readSceneryPlan(testSceneryCoast)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	dry := fresh()
	dry.Ground = "sand"
	none := fresh()
	none.Elements = slices.DeleteFunc(none.Elements, func(element sceneryElement) bool { return element.Kind == "landform" })
	two := fresh()
	two.Elements = append(two.Elements, two.Elements[0])
	repeated := fresh()
	repeated.Elements[0].Repeat = 2
	for name, plan := range map[string]sceneryPlan{"dry ground": dry, "no landform": none, "two landforms": two, "repeated landform": repeated} {
		before := plan.Elements[1].At
		if settleIsland(brief, &plan) || plan.Elements[1].At != before {
			t.Errorf("%s: the plan was settled", name)
		}
	}
	plan := fresh()
	if settleIsland("a workshop beside the water", &plan) {
		t.Error("a brief without an island was settled")
	}
}

// TestSceneryIslandSettlementRaisesBuildingsToTheTop
//
//	tests: settleIsland
//	behaviour: a building at the wrong height is set on the landform top
//	added: 2026-12-11
//	anti-test of: TestSceneryIslandSettlementRefusesWhatItCannotSettle
func TestSceneryIslandSettlementRaisesBuildingsToTheTop(t *testing.T) {
	// A broken implementation that never settles passes the positive
	// test and leaves the building low here.
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	plan.Elements[1].At[2] = 0
	if !settleIsland("a workshop on an island", &plan) || plan.Elements[1].At[2] != plan.Elements[0].At[2]+plan.Elements[0].Size[2] {
		t.Fatalf("workshop base %v", plan.Elements[1].At)
	}
}

// TestSceneryBriefRefusesIslandsWithoutWaterOrSupport
//
//	tests: checkSceneryBrief, onSceneryIsland, asksForIsland
//	behaviour: an island on dry ground, or a building off every landform top, is refused
//	added: 2026-12-11
func TestSceneryBriefRefusesIslandsWithoutWaterOrSupport(t *testing.T) {
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	dry := plan
	dry.Ground = "sand"
	if err := checkSceneryBrief("a workshop on an island", dry); err == nil {
		t.Error("an island on dry ground was accepted")
	}
	off := plan
	off.Elements = slices.Clone(plan.Elements)
	off.Elements[1].At = [3]float64{60, 60, 1.1}
	if err := checkSceneryBrief("a workshop on an island", off); err == nil || !strings.Contains(err.Error(), "place workshop on the island") {
		t.Errorf("a building off the island was accepted: %v", err)
	}
	if asksForIsland("a harbour without an island") || asksForIsland("a plain harbour") {
		t.Error("an island was asked for")
	}
}

// TestSceneryBriefIgnoresBriefsWithoutAnIslandClaim
//
//	tests: checkSceneryBrief, asksForIsland
//	behaviour: a brief with no island, or an island with no building claim, leaves the plan unchecked
//	added: 2026-12-11
//	anti-test of: TestSceneryBriefRefusesIslandsWithoutWaterOrSupport
func TestSceneryBriefIgnoresBriefsWithoutAnIslandClaim(t *testing.T) {
	// A broken implementation that checks every brief for an island
	// passes the positive test and refuses a plain harbour here.
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	for _, brief := range []string{"a quiet harbour", "an island harbour"} {
		if err := checkSceneryBrief(brief, plan); err != nil {
			t.Errorf("%q was checked: %v", brief, err)
		}
	}
	if !asksForIsland("an island harbour") {
		t.Error("an island was not asked for")
	}
}

// TestSceneryExhibitRefusesMissingFloatingAndNarrowBodies
//
//	tests: checkSceneryExhibit
//	behaviour: no body, a body above the ground, and a plinth narrower than the body are each refused
//	added: 2026-12-11
func TestSceneryExhibitRefusesMissingFloatingAndNarrowBodies(t *testing.T) {
	plinth := sceneryElement{Name: "plinth", Kind: "box", At: [3]float64{2, -3, 0}, Size: [3]float64{6, 6, .4}}
	body := sceneryElement{Name: "body", Kind: "capsule", At: [3]float64{2, -3, .4}, Size: [3]float64{4, 4, 8}}
	floating := body
	floating.At[2] = 3
	narrow := plinth
	narrow.Size = [3]float64{2, 2, .4}
	for name, elements := range map[string][]sceneryElement{
		"no body":  {plinth},
		"floating": {floating},
		"narrow":   {narrow, body},
	} {
		if err := checkSceneryExhibit(sceneryPlan{Elements: elements}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestSceneryExhibitAcceptsAGroundedBodyWithOrWithoutAPlinth
//
//	tests: checkSceneryExhibit
//	behaviour: a body on the ground, or on a wide ground-level plinth, is accepted
//	added: 2026-12-11
//	anti-test of: TestSceneryExhibitRefusesMissingFloatingAndNarrowBodies
func TestSceneryExhibitAcceptsAGroundedBodyWithOrWithoutAPlinth(t *testing.T) {
	// A broken implementation that refuses every exhibit passes the
	// positive test and fails here.
	plinth := sceneryElement{Name: "plinth", Kind: "box", At: [3]float64{2, -3, 0}, Size: [3]float64{6, 6, .4}}
	body := sceneryElement{Name: "body", Kind: "capsule", At: [3]float64{2, -3, .4}, Size: [3]float64{4, 4, 8}}
	grounded := body
	grounded.At = [3]float64{0, 0, 0}
	if err := checkSceneryExhibit(sceneryPlan{Elements: []sceneryElement{grounded}}); err != nil {
		t.Errorf("a grounded body was refused: %v", err)
	}
	if err := checkSceneryExhibit(sceneryPlan{Elements: []sceneryElement{plinth, body}}); err != nil {
		t.Errorf("a supported body was refused: %v", err)
	}
}

// TestSceneryMoveReadsOnlyPositiveMetricCompassMoves
//
//	tests: readSceneryMove, sceneryMove.axisAndOffset
//	behaviour: a positive metric distance and a compass direction give a signed offset on one axis
//	added: 2026-12-11
//	anti-test of: TestSceneryMoveMatchesOnlyUniqueWholeTokensAndPrefersExactIDs
func TestSceneryMoveReadsOnlyPositiveMetricCompassMoves(t *testing.T) {
	// A broken implementation that guesses a move from any words
	// passes the name test and reads these refusals as moves.
	for _, tail := range []string{"2 metres west", "by 1 metre north", "3 m south", "0.5 meters east"} {
		move, err := readSceneryMove("walk", tail)
		if err != nil || move.distance <= 0 {
			t.Errorf("%q: %+v, %v", tail, move, err)
		}
	}
	for _, tail := range []string{"left", "0 metres west", "2 metres upward", ""} {
		if _, err := readSceneryMove("walk", tail); err == nil {
			t.Errorf("%q was read as a move", tail)
		}
	}
	axis, offset := sceneryMove{"walk", "west", 2}.axisAndOffset()
	if axis != 0 || offset != -2 {
		t.Errorf("west gave axis %d offset %g", axis, offset)
	}
	if axis, offset = (sceneryMove{"walk", "south", 3}).axisAndOffset(); axis != 1 || offset != -3 {
		t.Errorf("south gave axis %d offset %g", axis, offset)
	}
}

// TestSceneryOriginRefusesWhatItCannotVerify
//
//	tests: readSceneryOrigin, sceneryGroupPaths, checkSceneryGroup, sceneryCoordinateChanges
//	behaviour: a missing plan, a bad plan, a mismatching set, changed groups and bad coordinates refuse
//	added: 2026-12-11
func TestSceneryOriginRefusesWhatItCannotVerify(t *testing.T) {
	bare := t.TempDir()
	put(t, bare, "original.yaml", "scene: {name: x}\n")
	if authored, names, err := readSceneryOrigin(filepath.Join(bare, "original.yaml")); authored != nil || names != nil || err != nil {
		t.Errorf("a set with no plan file gave %v %v %v", authored, names, err)
	}
	broken := t.TempDir()
	put(t, broken, "original.yaml", "scene: {name: x}\n")
	put(t, broken, sceneryPlanFile, "{")
	if _, _, err := readSceneryOrigin(filepath.Join(broken, "original.yaml")); err == nil {
		t.Error("a broken plan file was read")
	}
	folder := t.TempDir()
	put(t, folder, "original.yaml", "scene: {name: x}\n")
	if err := os.Mkdir(filepath.Join(folder, sceneryPlanFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readSceneryOrigin(filepath.Join(folder, "original.yaml")); err == nil {
		t.Error("a plan folder was read as a plan file")
	}
	empty := t.TempDir()
	put(t, empty, "original.yaml", "scene: {name: x}\n")
	put(t, empty, sceneryPlanFile, "{}")
	if _, _, err := readSceneryOrigin(filepath.Join(empty, "original.yaml")); err == nil {
		t.Error("an empty plan was verified")
	}
	missing := t.TempDir()
	plan, err := readSceneryPlan(testSceneryCoast)
	if err != nil {
		t.Fatal(err)
	}
	put(t, missing, sceneryPlanFile, fmt.Sprintf(`{"Plan":%s}`, testSceneryCoast))
	if _, _, err := readSceneryOrigin(filepath.Join(missing, "original.yaml")); err == nil {
		t.Error("a plan with no set beside it was verified")
	}
	raw, err := buildSceneryStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	different := t.TempDir()
	put(t, different, "original.yaml", string(raw)+"# a later edit\n")
	put(t, different, sceneryPlanFile, fmt.Sprintf(`{"Plan":%s}`, testSceneryCoast))
	if _, _, err := readSceneryOrigin(filepath.Join(different, "original.yaml")); err == nil ||
		!strings.Contains(err.Error(), "does not reproduce") {
		t.Errorf("a plan that does not rebuild the set was verified: %v", err)
	}
	authored, err := setdoc.NewDocument("original.yaml", raw)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := sceneryGroupPaths(authored, "walk")
	if err != nil || len(paths) == 0 {
		t.Fatalf("group paths %v, %v", paths, err)
	}
	other, err := sceneryGroupPaths(authored, "vessel")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSceneryGroup(authored, authored, "walk", other); err == nil {
		t.Error("another group's parts were taken for walk")
	}
	size, err := setdoc.NewPath("scene", "world", "boxes", strings.TrimSuffix(paths[0].String(), ".middle")[len("scene.world.boxes."):], "size")
	if err != nil {
		t.Fatal(err)
	}
	grown, err := authored.WithSequenceNumbers([]setdoc.SequenceNumberChange{{Path: size, Index: 0, Value: 9}})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSceneryGroup(authored, grown, "walk", paths); err == nil || !strings.Contains(err.Error(), "geometry differs") {
		t.Errorf("a changed group was accepted: %v", err)
	}
	name, err := setdoc.NewPath("scene", "name")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneryCoordinateChanges(authored, authored, []*setdoc.Path{name}, 0, 1); err == nil {
		t.Error("a scalar was moved as a coordinate")
	}
	if _, err := sceneryCoordinateChanges(authored, authored, paths, 0, 1e-30); err == nil {
		t.Error("an unplaceable distance was accepted")
	}
	small, err := setdoc.NewDocument("small.yaml", []byte(sceneryHutSet))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneryCoordinateChanges(authored, small, paths, 0, 1); err == nil {
		t.Error("a missing active coordinate was moved")
	}
}

// twoArborsRig is a loop over a built scenery set whose plan has two
// elements that share the word arbor in their names.
func twoArborsRig(t *testing.T) *loopRig {
	t.Helper()
	plan, err := readSceneryPlan(`{"title":"Two arbors","ground":"grass","light":"daylight","elements":[{"name":"arbor-north","kind":"arbor","at":[0,6,0],"size":[6,3,3],"color":"wood"},{"name":"arbor-south","kind":"arbor","at":[0,-6,0],"size":[6,3,3],"color":"wood"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := buildSceneryStudy(plan)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "original.yaml")
	put(t, dir, "original.yaml", string(raw))
	data, err := json.Marshal(sceneryDraft{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, sceneryPlanFile, string(data))
	noSettings(t)
	inputs, err := readInputs(dir, &loopOptions{scene: source}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	if err := rememberSource(rig.folder, source); err != nil {
		t.Fatal(err)
	}
	return rig
}

// TestSceneryMoveRefusesATargetThatNamesSeveralElements
//
//	tests: rashLoop.proposeSceneryMove, resolveSceneryMoveName
//	behaviour: a move naming only a shared word is handled and refused with the choices
//	added: 2026-12-11
func TestSceneryMoveRefusesATargetThatNamesSeveralElements(t *testing.T) {
	rig := twoArborsRig(t)
	handled, err := rig.loop.proposeSceneryMove(t.Context(), request{words: "move the arbor 2 metres west", source: rig.loop.session.Document()})
	if !handled || err == nil || !strings.Contains(err.Error(), "several scenery elements") {
		t.Fatalf("handled=%t err=%v", handled, err)
	}
}

// TestSceneryMoveLeavesOtherRequestsToTheirOwnRoutes
//
//	tests: rashLoop.proposeSceneryMove
//	behaviour: words that are not a move, or that move the camera or light, are not handled here
//	added: 2026-12-11
//	anti-test of: TestSceneryMoveRefusesATargetThatNamesSeveralElements
func TestSceneryMoveLeavesOtherRequestsToTheirOwnRoutes(t *testing.T) {
	// A broken implementation that handles every request mentioning a
	// move passes the positive test and takes the camera here.
	rig := twoArborsRig(t)
	for _, words := range []string{"make the water bluer", "move the camera 2 metres west", "move the light 1 metre north"} {
		if handled, err := rig.loop.proposeSceneryMove(t.Context(), request{words: words, source: rig.loop.session.Document()}); handled || err != nil {
			t.Errorf("%q: handled=%t err=%v", words, handled, err)
		}
	}
}

// sceneryHutSet is a set with a box and no spheres.
const sceneryHutSet = "scene:\n  name: hut\n  world:\n    boxes:\n      hut:\n        middle: [0, 0, 0]\n"

// TestSceneryOriginAcceptsLegacyAndModernReceipts
//
//	tests: readSceneryOrigin, translateSceneryGroup, sceneryGroupPaths
//	behaviour: both receipts verify, and a group is moved without touching other parts
//	added: 2026-12-11
//	anti-test of: TestSceneryOriginRefusesWhatItCannotVerify
func TestSceneryOriginAcceptsLegacyAndModernReceipts(t *testing.T) {
	// A broken implementation that refuses every receipt passes the
	// positive test and fails here.
	for _, modern := range []bool{false, true} {
		source := sceneryMoveFixture(t, modern)
		authored, names, err := readSceneryOrigin(source)
		if err != nil || authored == nil || !slices.Contains(names, "walk") {
			t.Fatalf("modern=%t: %v %v", modern, names, err)
		}
		candidate, parts, err := translateSceneryGroup(authored, authored, sceneryMove{"walk", "west", 2})
		if err != nil || parts < 10 || candidate == nil {
			t.Fatalf("modern=%t: %d parts, %v", modern, parts, err)
		}
		if _, _, err := translateSceneryGroup(authored, authored, sceneryMove{"ghost", "west", 2}); err == nil {
			t.Error("a group that does not exist was moved")
		}
	}
	spheres, err := setdoc.NewDocument("hut.yaml", []byte(sceneryHutSet))
	if err != nil {
		t.Fatal(err)
	}
	if paths, err := sceneryGroupPaths(spheres, "hut"); err != nil || len(paths) != 1 {
		t.Errorf("a set with no spheres gave %v, %v", paths, err)
	}
}

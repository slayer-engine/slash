package humanpatch

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

const (
	// leftChartWords asks for the left chart diameter to be 4.3 cm.
	leftChartWords = "Set the left chart diameter to 4.3 cm."

	// leftChartEdit is the patch that makes the left chart 43 mm.
	leftChartEdit = `{"left_reference_chart_diameter_mm":43}`

	// statureWords asks for a stature of 1.54 metres.
	statureWords = "Set the stature to 1.54 m."

	// zerosOfAHugeNumber is how many zeros make a number no float64 holds.
	zerosOfAHugeNumber = 400 // chosen: far past the 309 digits a float64 holds
)

// applied is the fixture with the patch wire resolved on it, or stops
// the test.
func applied(t *testing.T, wire string) *setdoc.Document {
	t.Helper()
	got, _, err := Editor{}.Resolve(source(t, humanFixture), parsed(t, wire))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// targetCase is a request in words, the patch applied, and whether the
// check must refuse the pair.
type targetCase struct {
	words, wire string
	refused     bool
}

// checkCases applies each case's patch to the fixture and stops the test
// on any case the check does not judge as the case says.
func checkCases(t *testing.T, cases []targetCase) {
	t.Helper()
	doc, editor := source(t, humanFixture), Editor{}
	for _, one := range cases {
		after := applied(t, one.wire)
		if err := editor.CheckTarget(one.words, doc, after); (err != nil) != one.refused {
			t.Errorf("%q with %s, refused %t, got %v", one.words, one.wire, one.refused, err)
		}
	}
}

// TestLiteralTargetsConfirmCompoundDimensionsAndAnatomicalSides
//
//	tests: Editor.CheckTarget
//	behaviour: requests that name each changed dimension and side with its value are confirmed
//	added: 2026-12-09
func TestLiteralTargetsConfirmCompoundDimensionsAndAnatomicalSides(t *testing.T) {
	checkCases(t, []targetCase{
		{"For the nose, the breadth multiplier is 1.09. Use 1.54 m from sole to crown.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, false},
		{"Set the adult stature to 154 centimetres and nasal breadth to 1.09.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, false},
		{"Set the left chart diameter to 4.3 cm.", `{"left_reference_chart_diameter_mm":43}`, false},
	})
}

// TestLiteralTargetsRefuseWhatTheWordsDoNotAuthorise
//
//	tests: Editor.CheckTarget
//	behaviour: a wrong side, value, extra change, missing change or ambiguous wording is refused
//	added: 2026-12-11
//	anti-test of: TestLiteralTargetsConfirmCompoundDimensionsAndAnatomicalSides
func TestLiteralTargetsRefuseWhatTheWordsDoNotAuthorise(t *testing.T) {
	// A CheckTarget that confirms every pair passes the positive, which
	// holds only pairs that agree, and confirms these.
	checkCases(t, []targetCase{
		{"Set the left chart diameter to 43 mm.", `{"right_reference_chart_diameter_mm":43}`, true},
		{"Set the nose breadth to 1.09.", `{"nasal_breadth_ratio":1.08}`, true},
		{"Set the nose breadth to 1.09.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, true},
		{"Set the nose breadth to 1.09 and stature to 1.54 m.", `{"nasal_breadth_ratio":1.09}`, true},
		{"Is the stature 1.54 m?", `{"stature_m":1.54}`, true},
		{"Set the stature to 1.54.", `{"stature_m":1.54}`, true},
		{"Use stature 1.54 m or 1.56 m.", `{"stature_m":1.54}`, true},
		{"Use shoulder depth 1.05.", `{"shoulder_breadth_ratio":1.05}`, true},
		{"Use nasal breadth 1.09%.", `{"nasal_breadth_ratio":1.09}`, true},
	})
}

// TestWordsWithNoTargetPassAnUnchangedScene
//
//	tests: Editor.CheckTarget
//	behaviour: words that ask for no dimension pass a scene that did not change
//	added: 2026-12-11
func TestWordsWithNoTargetPassAnUnchangedScene(t *testing.T) {
	doc := source(t, humanFixture)
	if err := (Editor{}).CheckTarget("Describe the pose of the figure.", doc, doc); err != nil {
		t.Fatal(err)
	}
}

// TestWordsWithNoTargetRefuseAChangedScene
//
//	tests: Editor.CheckTarget
//	behaviour: words that ask for no dimension are refused a scene whose stature changed
//	added: 2026-12-11
//	anti-test of: TestWordsWithNoTargetPassAnUnchangedScene
func TestWordsWithNoTargetRefuseAChangedScene(t *testing.T) {
	// A CheckTarget that passes whenever the words name no dimension
	// passes the positive and lets the changed stature through here.
	after := applied(t, statureEdit)
	err := (Editor{}).CheckTarget("Describe the pose of the figure.", source(t, humanFixture), after)
	if err == nil {
		t.Fatal("a change with no request was accepted")
	}
}

// TestCheckTargetRefusesScenesItCannotCompare
//
//	tests: Editor.CheckTarget
//	behaviour: a scene holding a value that cannot be read cannot be compared, so the check is refused
//	added: 2026-12-11
func TestCheckTargetRefusesScenesItCannotCompare(t *testing.T) {
	bad := source(t, "a: !!int abc\n")
	if err := (Editor{}).CheckTarget(statureWords, bad, source(t, humanFixture)); err == nil {
		t.Fatal("an unreadable scene was compared")
	}
}

// TestCheckTargetComparesReadableScenes
//
//	tests: Editor.CheckTarget
//	behaviour: a request for the hip ratio the scene already holds passes between readable scenes
//	added: 2026-12-11
//	anti-test of: TestCheckTargetRefusesScenesItCannotCompare
func TestCheckTargetComparesReadableScenes(t *testing.T) {
	doc := source(t, humanFixture)
	if err := (Editor{}).CheckTarget("Set the hip breadth to 1.02.", doc, doc); err != nil {
		t.Fatal(err)
	}
}

// TestCheckTargetRefusesAProposedSceneItCannotLocate
//
//	tests: Editor.CheckTarget
//	behaviour: a proposed scene with no native human cannot confirm a stature, so the check is refused
//	added: 2026-12-11
func TestCheckTargetRefusesAProposedSceneItCannotLocate(t *testing.T) {
	after := source(t, "scene:\n  name: x\n")
	if err := (Editor{}).CheckTarget(statureWords, source(t, humanFixture), after); err == nil {
		t.Fatal("a scene with no human confirmed a stature")
	}
}

// TestCheckTargetLocatesTheProposedScene
//
//	tests: Editor.CheckTarget
//	behaviour: the same request passes when the proposed scene holds the human with that stature
//	added: 2026-12-11
//	anti-test of: TestCheckTargetRefusesAProposedSceneItCannotLocate
func TestCheckTargetLocatesTheProposedScene(t *testing.T) {
	err := (Editor{}).CheckTarget(statureWords, source(t, humanFixture), applied(t, statureEdit))
	if err != nil {
		t.Fatal(err)
	}
}

// TestAskedTargetNeedsOneExplicitValue
//
//	tests: Editor.CheckTarget
//	behaviour: a request that names the stature and gives no number is refused
//	added: 2026-12-11
func TestAskedTargetNeedsOneExplicitValue(t *testing.T) {
	doc := source(t, humanFixture)
	if err := (Editor{}).CheckTarget("Set the stature to a lot.", doc, doc); err == nil {
		t.Fatal("a request with no number was accepted")
	}
}

// TestAskedTargetWithOneValueIsRead
//
//	tests: Editor.CheckTarget
//	behaviour: a request for the nasal ratio the scene already holds, with its number, passes
//	added: 2026-12-11
//	anti-test of: TestAskedTargetNeedsOneExplicitValue
func TestAskedTargetWithOneValueIsRead(t *testing.T) {
	doc := source(t, humanFixture)
	if err := (Editor{}).CheckTarget("Set the nose breadth to 1.0.", doc, doc); err != nil {
		t.Fatal(err)
	}
}

// TestConflictingValuesForOneFieldAreRefused
//
//	tests: Editor.CheckTarget
//	behaviour: two clauses that give the stature two values are refused
//	added: 2026-12-11
func TestConflictingValuesForOneFieldAreRefused(t *testing.T) {
	doc := source(t, humanFixture)
	words := "Set the stature to 1.54 m. Set the stature to 1.60 m."
	if err := (Editor{}).CheckTarget(words, doc, doc); err == nil {
		t.Fatal("two values for one field were accepted")
	}
}

// TestRepeatedSameValueIsOneTarget
//
//	tests: Editor.CheckTarget
//	behaviour: two clauses that give the stature the same value are one target and pass
//	added: 2026-12-11
//	anti-test of: TestConflictingValuesForOneFieldAreRefused
func TestRepeatedSameValueIsOneTarget(t *testing.T) {
	doc := source(t, humanFixture)
	words := "Set the stature to 1.7 m. Set the stature to 1.7 m."
	if err := (Editor{}).CheckTarget(words, doc, doc); err != nil {
		t.Fatal(err)
	}
}

// TestTwoDimensionsInOneClauseAreNoTarget
//
//	tests: Editor.CheckTarget
//	behaviour: a clause naming stature and shoulders gives no target, so a changed stature is refused
//	added: 2026-12-11
func TestTwoDimensionsInOneClauseAreNoTarget(t *testing.T) {
	words := "Set the stature, shoulder breadth to 1.1."
	err := (Editor{}).CheckTarget(words, source(t, humanFixture), applied(t, statureEdit))
	if err == nil {
		t.Fatal("a clause of two dimensions authorised a change")
	}
}

// TestTwoClausesAreTwoTargets
//
//	tests: Editor.CheckTarget
//	behaviour: stature and hip in separate clauses are two targets, and both changes pass
//	added: 2026-12-11
//	anti-test of: TestTwoDimensionsInOneClauseAreNoTarget
func TestTwoClausesAreTwoTargets(t *testing.T) {
	words := "Set the stature to 1.54 m; set the hip breadth to 1.04."
	after := applied(t, `{"stature_m":1.54,"hip_breadth_ratio":1.04}`)
	if err := (Editor{}).CheckTarget(words, source(t, humanFixture), after); err != nil {
		t.Fatal(err)
	}
}

// TestBothSidesInOneClauseAreNoTarget
//
//	tests: Editor.CheckTarget
//	behaviour: a chart clause naming left and right gives no target, so a changed left chart is refused
//	added: 2026-12-11
func TestBothSidesInOneClauseAreNoTarget(t *testing.T) {
	words := "Set left right chart diameter to 4.3 cm."
	err := (Editor{}).CheckTarget(words, source(t, humanFixture), applied(t, leftChartEdit))
	if err == nil {
		t.Fatal("a clause of both sides authorised a change")
	}
}

// TestOneSideInAClauseIsATarget
//
//	tests: Editor.CheckTarget
//	behaviour: a chart clause naming only the left makes a target that the left change meets
//	added: 2026-12-11
//	anti-test of: TestBothSidesInOneClauseAreNoTarget
func TestOneSideInAClauseIsATarget(t *testing.T) {
	err := (Editor{}).CheckTarget(leftChartWords, source(t, humanFixture), applied(t, leftChartEdit))
	if err != nil {
		t.Fatal(err)
	}
}

// TestRightChartDiameterIsChecked
//
//	tests: Editor.CheckTarget
//	behaviour: a right chart request passes when the right chart was changed to that diameter
//	added: 2026-12-11
func TestRightChartDiameterIsChecked(t *testing.T) {
	after := applied(t, `{"right_reference_chart_diameter_mm":43}`)
	err := (Editor{}).CheckTarget("Set the right chart diameter to 4.3 cm.", source(t, humanFixture), after)
	if err != nil {
		t.Fatal(err)
	}
}

// TestRightChartTargetRefusesTheLeftChange
//
//	tests: Editor.CheckTarget
//	behaviour: a right chart request is refused when only the left chart was changed
//	added: 2026-12-11
//	anti-test of: TestRightChartDiameterIsChecked
func TestRightChartTargetRefusesTheLeftChange(t *testing.T) {
	err := (Editor{}).CheckTarget("Set the right chart diameter to 4.3 cm.", source(t, humanFixture), applied(t, leftChartEdit))
	if err == nil {
		t.Fatal("the left change met a right request")
	}
}

// TestSharedChartDiameterIsChecked
//
//	tests: Editor.CheckTarget
//	behaviour: a chart request with no side passes when the shared chart was changed to that diameter
//	added: 2026-12-11
func TestSharedChartDiameterIsChecked(t *testing.T) {
	after := applied(t, `{"reference_chart_diameter_mm":40}`)
	err := (Editor{}).CheckTarget("Set the chart diameter to 4 cm.", source(t, humanFixture), after)
	if err != nil {
		t.Fatal(err)
	}
}

// TestSharedChartTargetRefusesASideChange
//
//	tests: Editor.CheckTarget
//	behaviour: a chart request with no side is refused when a side change leaves no one shared value
//	added: 2026-12-11
//	anti-test of: TestSharedChartDiameterIsChecked
func TestSharedChartTargetRefusesASideChange(t *testing.T) {
	err := (Editor{}).CheckTarget("Set the chart diameter to 4 cm.", source(t, humanFixture), applied(t, leftChartEdit))
	if err == nil {
		t.Fatal("a side change met a shared request")
	}
}

// TestLiteralNumberTooLargeForAFloatIsRefused
//
//	tests: Editor.CheckTarget
//	behaviour: a stature of four hundred digits cannot be read as a float64 and is refused
//	added: 2026-12-11
func TestLiteralNumberTooLargeForAFloatIsRefused(t *testing.T) {
	doc := source(t, humanFixture)
	words := "Set the stature to 1" + strings.Repeat("0", zerosOfAHugeNumber) + " m."
	if err := (Editor{}).CheckTarget(words, doc, doc); err == nil {
		t.Fatal("a number past the float range was accepted")
	}
}

// TestLiteralNumberThatFitsIsRead
//
//	tests: Editor.CheckTarget
//	behaviour: a stature of 1.7 metres is read and passes when the scene holds exactly that
//	added: 2026-12-11
//	anti-test of: TestLiteralNumberTooLargeForAFloatIsRefused
func TestLiteralNumberThatFitsIsRead(t *testing.T) {
	doc := source(t, humanFixture)
	if err := (Editor{}).CheckTarget("Set the stature to 1.7 m.", doc, doc); err != nil {
		t.Fatal(err)
	}
}

// TestTargetNeedsAControlTheSceneHolds
//
//	tests: Editor.CheckTarget
//	behaviour: a shoulder request is refused when the scene has no proportions mapping to hold it
//	added: 2026-12-11
func TestTargetNeedsAControlTheSceneHolds(t *testing.T) {
	bare := strings.Replace(humanFixture, "        proportions: {hip-breadth: 1.02}\n", "", 1)
	doc := source(t, bare)
	if err := (Editor{}).CheckTarget("Set the shoulder breadth to 1.05.", doc, doc); err == nil {
		t.Fatal("a control the scene lacks was confirmed")
	}
}

// TestTargetOfAControlTheSceneHoldsIsConfirmed
//
//	tests: Editor.CheckTarget
//	behaviour: the same shoulder request passes when the scene holds the mapping and the ratio was written
//	added: 2026-12-11
//	anti-test of: TestTargetNeedsAControlTheSceneHolds
func TestTargetOfAControlTheSceneHoldsIsConfirmed(t *testing.T) {
	after := applied(t, `{"shoulder_breadth_ratio":1.05}`)
	err := (Editor{}).CheckTarget("Set the shoulder breadth to 1.05.", source(t, humanFixture), after)
	if err != nil {
		t.Fatal(err)
	}
}

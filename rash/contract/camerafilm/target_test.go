package camerafilm

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

const (
	// unreadable is a set file that opens but whose values cannot be compared.
	unreadable = "a: !!int abc\n"

	// unreadableWide is unreadable beside a film that holds the 53 degrees.
	unreadableWide = unreadable + "scene: {film: {wide: 53}}\n"

	// noFilm is a set file with no film at all.
	noFilm = "a: 1\n"

	// fieldOfViewWords asks for a 53 degree field of view.
	fieldOfViewWords = "Use a 53 degree field of view."

	// hugeDigits is how many digits a number too large for a float64 has.
	hugeDigits = 400 // chosen: far past the 309 digits a float64 holds
)

// TestLiteralTargetIsCheckedAgainstResolvedState
//
//	tests: Editor.CheckTarget
//	behaviour: a literal field of view passes only when the scene holds it and changes nothing else
//	added: 2026-12-09
func TestLiteralTargetIsCheckedAgainstResolvedState(t *testing.T) {
	before, err := setdoc.NewDocument("scene.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	editor := Editor{}
	const words = "Use a 53 degree field of view."
	if err := editor.CheckTarget(words, before, before); err == nil {
		t.Fatal("48 passed for 53")
	}
	exact, err := before.WithNumber(fieldPath("wide"), 53)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.CheckTarget(words, before, exact); err != nil {
		t.Fatal(err)
	}
	if err := editor.CheckTarget(words, exact, exact); err != nil {
		t.Fatal("already satisfied", err)
	}
	other, err := exact.WithNumber(fieldPath("rays"), 6)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.CheckTarget(words, exact, other); err == nil {
		t.Fatal("wrong additional edit passed")
	}
}

// TestUnsupportedWordingIsNotTargeted
//
//	tests: Editor.CheckTarget
//	behaviour: negated, conditional and relative field of view wording gives no target to check
//	added: 2026-12-11
//	anti-test of: TestLiteralTargetIsCheckedAgainstResolvedState
func TestUnsupportedWordingIsNotTargeted(t *testing.T) {
	before := mustFilm(t, source)
	for _, free := range []string{"Don't use a 53 degree field of view.", "If exposure is 2, use a 53 degree field of view.", "Increase the field of view by 53 degrees."} {
		if err := (Editor{}).CheckTarget(free, before, before); err != nil {
			t.Fatalf("read a target into %q", free)
		}
	}
}

// TestRelativeExposureUsesTheTurnInput
//
//	tests: Editor.CheckTarget
//	behaviour: halving or doubling is checked against the exposure the scene held before the turn
//	added: 2026-12-09
func TestRelativeExposureUsesTheTurnInput(t *testing.T) {
	editor := Editor{}
	before, err := setdoc.NewDocument("scene.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	const halve = "Halve the exposure for this image and preserve the film dimensions."
	wrong := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":1.25}`)
	if err := editor.CheckTarget(halve, before, wrong); err == nil ||
		!strings.Contains(err.Error(), "requested exposure 0.2; proposed scene has 0.5") {
		t.Fatalf("wrong multiply passed the measured request: %v", err)
	}
	if err := editor.CheckTarget(halve, before, before); err == nil {
		t.Fatal("decline passed a direct request with an unmet exposure target")
	}
	half := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":0.5}`)
	if err := editor.CheckTarget(halve, before, half); err != nil {
		t.Fatal(err)
	}
	doubled := applyFilmProposal(t, half, `{"field":"exposure","op":"multiply","value":2}`)
	if err := editor.CheckTarget("Double the exposure.", half, doubled); err != nil {
		t.Fatal(err)
	}
	if err := editor.CheckTarget("Double the exposure.", before, doubled); err == nil {
		t.Fatal("the previous turn's target passed against a different starting exposure")
	}
}

// TestRelativeExposurePreservesEveryOtherField
//
//	tests: Editor.CheckTarget
//	behaviour: a halved exposure with any other film field also changed is refused, naming that field
//	added: 2026-12-09
func TestRelativeExposurePreservesEveryOtherField(t *testing.T) {
	before, err := setdoc.NewDocument("scene.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	half := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":0.5}`)
	for _, other := range []struct {
		field string
		value float64
	}{{"width", 800}, {"height", 480}, {"rays", 3}, {"wide", 60}} {
		path := fieldPath(other.field)
		withOtherChange, err := half.WithNumber(path, other.value)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Editor{}).CheckTarget("Halve the exposure.", before, withOtherChange); err == nil ||
			!strings.Contains(err.Error(), path.String()) {
			t.Errorf("other edit to %s was accepted: %v", other.field, err)
		}
	}
}

// TestRelativeExposureAllowsTheExposureChangeAlone
//
//	tests: Editor.CheckTarget
//	behaviour: a halved exposure with no other film field changed passes the same request
//	added: 2026-12-11
//	anti-test of: TestRelativeExposurePreservesEveryOtherField
func TestRelativeExposureAllowsTheExposureChangeAlone(t *testing.T) {
	before := mustFilm(t, source)
	half := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":0.5}`)
	if err := (Editor{}).CheckTarget("Halve the exposure.", before, half); err != nil {
		t.Fatal(err)
	}
}

// TestRelativeExposureConditionalAndNegatedRequestsDecline
//
//	tests: Editor.CheckTarget
//	behaviour: conditional and negated mentions of exposure pass an unchanged scene and refuse an edited one
//	added: 2026-12-09
//	anti-test of: TestRelativeExposureUsesTheTurnInput
func TestRelativeExposureConditionalAndNegatedRequestsDecline(t *testing.T) {
	before, err := setdoc.NewDocument("scene.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	after := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":0.5}`)
	for _, words := range []string{
		"If the field of view changes, halve the exposure.",
		"Halve the exposure if the image looks bright.",
		"Do not halve the exposure.",
		"Don't double exposure.",
		"Halve the exposure and increase the frame width.",
	} {
		if err := (Editor{}).CheckTarget(words, before, before); err != nil {
			t.Errorf("an unchanged scene was refused for %q: %v", words, err)
		}
		if err := (Editor{}).CheckTarget(words, before, after); err == nil {
			t.Errorf("an edit was accepted for %q", words)
		}
	}
}

// TestLiteralNumberTooLargeForAFloatIsRefused
//
//	tests: Editor.CheckTarget
//	behaviour: a literal exposure of four hundred digits cannot be read as a float64 and is refused
//	added: 2026-12-11
func TestLiteralNumberTooLargeForAFloatIsRefused(t *testing.T) {
	before := mustFilm(t, source)
	words := "set the exposure to " + strings.Repeat("9", hugeDigits) + "."
	if err := (Editor{}).CheckTarget(words, before, before); err == nil {
		t.Fatal("a number past the float range was accepted")
	}
}

// TestLiteralNumberThatFitsIsChecked
//
//	tests: Editor.CheckTarget
//	behaviour: a literal exposure of 2 is read, and passes when the scene holds exactly that
//	added: 2026-12-11
//	anti-test of: TestLiteralNumberTooLargeForAFloatIsRefused
func TestLiteralNumberThatFitsIsChecked(t *testing.T) {
	before := mustFilm(t, source)
	after, err := before.WithNumber(fieldPath("exposure"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Editor{}).CheckTarget("set the exposure to 2.", before, after); err != nil {
		t.Fatal(err)
	}
}

// TestConditionalRequestRefusesAnUnreadableScene
//
//	tests: Editor.CheckTarget
//	behaviour: a conditional exposure request cannot be judged when the earlier scene cannot be compared
//	added: 2026-12-11
func TestConditionalRequestRefusesAnUnreadableScene(t *testing.T) {
	bad := mustFilm(t, unreadable)
	after := mustFilm(t, source)
	if err := (Editor{}).CheckTarget("Do not halve the exposure.", bad, after); err == nil {
		t.Fatal("an unreadable scene was compared")
	}
}

// TestConditionalRequestOnAReadableSceneDeclines
//
//	tests: Editor.CheckTarget
//	behaviour: the same conditional request on scenes that can be compared passes when nothing changed
//	added: 2026-12-11
//	anti-test of: TestConditionalRequestRefusesAnUnreadableScene
func TestConditionalRequestOnAReadableSceneDeclines(t *testing.T) {
	good := mustFilm(t, source)
	if err := (Editor{}).CheckTarget("Do not halve the exposure.", good, good); err != nil {
		t.Fatal(err)
	}
}

// TestRelativeExposureNeedsTheAuthoredExposure
//
//	tests: Editor.CheckTarget
//	behaviour: a direct request to halve is refused when the earlier scene holds no exposure to halve
//	added: 2026-12-11
func TestRelativeExposureNeedsTheAuthoredExposure(t *testing.T) {
	after := mustFilm(t, source)
	if err := (Editor{}).CheckTarget("Halve the exposure.", mustFilm(t, noFilm), after); err == nil {
		t.Fatal("a scene with no exposure was halved")
	}
}

// TestRelativeExposureReadsTheAuthoredExposure
//
//	tests: Editor.CheckTarget
//	behaviour: the same request passes when the earlier scene holds the exposure and the later one halves it
//	added: 2026-12-11
//	anti-test of: TestRelativeExposureNeedsTheAuthoredExposure
func TestRelativeExposureReadsTheAuthoredExposure(t *testing.T) {
	before := mustFilm(t, source)
	half := applyFilmProposal(t, before, `{"field":"exposure","op":"multiply","value":0.5}`)
	if err := (Editor{}).CheckTarget("Halve the exposure.", before, half); err != nil {
		t.Fatal(err)
	}
}

// TestLiteralTargetNeedsTheAchievedSetting
//
//	tests: Editor.CheckTarget
//	behaviour: a literal field of view is refused when the proposed scene holds no field of view
//	added: 2026-12-11
func TestLiteralTargetNeedsTheAchievedSetting(t *testing.T) {
	before := mustFilm(t, source)
	if err := (Editor{}).CheckTarget(fieldOfViewWords, before, mustFilm(t, noFilm)); err == nil {
		t.Fatal("a scene with no field of view met a target")
	}
}

// TestLiteralTargetReadsTheAchievedSetting
//
//	tests: Editor.CheckTarget
//	behaviour: the same request passes when the proposed scene holds exactly 53 degrees
//	added: 2026-12-11
//	anti-test of: TestLiteralTargetNeedsTheAchievedSetting
func TestLiteralTargetReadsTheAchievedSetting(t *testing.T) {
	before := mustFilm(t, source)
	exact, err := before.WithNumber(fieldPath("wide"), 53)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Editor{}).CheckTarget(fieldOfViewWords, before, exact); err != nil {
		t.Fatal(err)
	}
}

// TestLiteralTargetRefusesAnUnreadableScene
//
//	tests: Editor.CheckTarget
//	behaviour: a literal request is refused when the earlier scene cannot be compared with the later
//	added: 2026-12-11
func TestLiteralTargetRefusesAnUnreadableScene(t *testing.T) {
	bad := mustFilm(t, unreadableWide)
	after := mustFilm(t, "scene: {film: {wide: 53}}\n")
	if err := (Editor{}).CheckTarget(fieldOfViewWords, bad, after); err == nil {
		t.Fatal("an unreadable scene was compared")
	}
}

// TestLiteralTargetComparesAReadableScene
//
//	tests: Editor.CheckTarget
//	behaviour: the same request passes when both scenes can be compared and only the field of view moved
//	added: 2026-12-11
//	anti-test of: TestLiteralTargetRefusesAnUnreadableScene
func TestLiteralTargetComparesAReadableScene(t *testing.T) {
	before := mustFilm(t, "scene: {film: {wide: 48}}\n")
	after := mustFilm(t, "scene: {film: {wide: 53}}\n")
	if err := (Editor{}).CheckTarget(fieldOfViewWords, before, after); err != nil {
		t.Fatal(err)
	}
}

// applyFilmProposal resolves the same model action the editor uses in Rash.
func applyFilmProposal(t *testing.T, doc *setdoc.Document, wire string) *setdoc.Document {
	t.Helper()
	editor := Editor{}
	action, err := editor.Parse([]byte(wire), nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _, err := editor.Resolve(doc, action)
	if err != nil {
		t.Fatal(err)
	}
	return after
}

package camerafilm

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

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
	for _, free := range []string{"Don't use a 53 degree field of view.", "If exposure is 2, use a 53 degree field of view.", "Increase the field of view by 53 degrees."} {
		if err := editor.CheckTarget(free, before, before); err != nil {
			t.Fatalf("read a target into %q", free)
		}
	}
}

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

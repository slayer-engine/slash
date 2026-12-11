package humanpatch

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
)

const humanFixture = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: study
  setting: space
  light: none
  film: {width: 64, height: 48, rays: 1}
  cameras:
    front:
      location: {at: [0, -4, 1]}
      orientation: {look_at: [0, 0, 1]}
  recipes:
    specimen:
      kind: adult-human-neutral
      human:
        stature: 1.70 # preserve
        proportions: {hip-breadth: 1.02}
        chest:
          common: {areola-radius: 0.019}
          left: {width: 0.084}
          right: {width: 0.087}
  set:
    things: {}
`

func source(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	doc, err := setdoc.NewDocument("study.set.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestAbsolutePatchChangesOnlyTheRequestedConstructorControls(t *testing.T) {
	doc, editor := source(t, humanFixture), Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(state.JSON()); !strings.Contains(got, `"nasal_breadth_ratio":1`) || !strings.Contains(got, `"right_reference_chart_diameter_mm":38`) {
		t.Fatalf("effective state %s", got)
	}
	answer, err := editor.Parse([]byte(`{"nasal_breadth_ratio":1.09,"stature_m":1.54}`), state)
	if err != nil {
		t.Fatal(err)
	}
	result, paths, err := editor.Resolve(doc, answer)
	if err != nil {
		t.Fatal(err)
	}
	want := "scene.recipes.specimen.human.proportions.nasal-breadth scene.recipes.specimen.human.stature"
	if strings.Join(paths, " ") != want {
		t.Errorf("changed paths %v, want %s", paths, want)
	}
	text := string(result.Bytes())
	if !strings.Contains(text, "stature: 1.54 # preserve") || !strings.Contains(text, "hip-breadth: 1.02") || string(doc.Bytes()) != humanFixture {
		t.Errorf("source conservation failed: %s", text)
	}
}

func TestAbsolutePatchRefusesInvalidWireBeforeApplying(t *testing.T) {
	editor := Editor{}
	for _, wire := range []string{`null`, `[]`, `{} {}`, `{"stature_m":null}`, `{"stature_m":"1.7"}`, `{"stature_m":170}`, `{"stature_m":1.7,"stature_m":1.8}`, `{"stature_cm":170}`, `{"shoulder_breadth_ratio":0.90}`, `{"reference_chart_diameter_mm":19}`, `{"reference_chart_diameter_mm":40,"left_reference_chart_diameter_mm":40}`} {
		if _, err := editor.Parse([]byte(wire), nil); err == nil {
			t.Errorf("accepted %s", wire)
		}
	}
}

func TestChartDiameterIsConvertedOnlyAtTheAnatomicalSide(t *testing.T) {
	doc, editor := source(t, humanFixture), Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := editor.Parse([]byte(`{"left_reference_chart_diameter_mm":43}`), state)
	if err != nil {
		t.Fatal(err)
	}
	result, paths, err := editor.Resolve(doc, answer)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(paths, " ") != "scene.recipes.specimen.human.chest.left.areola-radius" {
		t.Errorf("changed %v", paths)
	}
	text := string(result.Bytes())
	if !strings.Contains(text, "areola-radius: 0.0215") || !strings.Contains(text, "common: {areola-radius: 0.019}") || !strings.Contains(text, "right: {width: 0.087}") {
		t.Errorf("sided chart edit disturbed source: %s", text)
	}
}

func TestNamedStudyProvidesAnUnauthoredCurrentValue(t *testing.T) {
	fixture := strings.Replace(humanFixture, "adult-human-neutral", "adult-human-male-study", 1)
	fixture = strings.Replace(fixture, "        stature: 1.70 # preserve\n", "", 1)
	fixture = strings.Replace(fixture, "common: {areola-radius: 0.019}", "common: {}", 1)
	doc, editor := source(t, fixture), Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"stature_m":1.7`, `"reference_chart_diameter_mm":null`, `"left_reference_chart_diameter_mm":26`, `"right_reference_chart_diameter_mm":25.2`} {
		if !strings.Contains(string(state.JSON()), part) {
			t.Errorf("missing %s in %s", part, state.JSON())
		}
	}
	answer, err := editor.Parse([]byte(`{"reference_chart_diameter_mm":40}`), state)
	if err != nil {
		t.Fatal(err)
	}
	result, paths, err := editor.Resolve(doc, answer)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || !strings.Contains(string(result.Bytes()), `common: {"areola-radius": 0.02}`) {
		t.Errorf("expected common mapping and its new leaf, got %v, %s", paths, result.Bytes())
	}
}

func TestDisallowedSharedAliasCannotApplyEvenWithAStaleState(t *testing.T) {
	fixture := strings.Replace(humanFixture, "left: {width: 0.084}", "left: {areola-radius: 0.021, width: 0.084}", 1)
	doc, editor := source(t, fixture), Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := editor.Schema(state)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(state.JSON()), `"reference_chart_diameter_mm"`) || strings.Contains(string(schema), `"reference_chart_diameter_mm":{"maximum"`) {
		t.Errorf("shared alias should be unavailable: state %s, schema %s", state.JSON(), schema)
	}
	raw := []byte(`{"reference_chart_diameter_mm":40}`)
	if _, err := editor.Parse(raw, state); err == nil {
		t.Error("shared chart accepted despite a side override")
	}
	answer, err := editor.Parse(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, paths, err := editor.Resolve(doc, answer)
	if err == nil || result != nil || len(paths) != 0 || string(doc.Bytes()) != fixture {
		t.Errorf("stale patch was not refused atomically: result %v, paths %v, error %v", result, paths, err)
	}
}

func TestAmbiguousRecipeAndMissingParentAreRefused(t *testing.T) {
	editor := Editor{}
	extra := "    second:\n      kind: adult-human-neutral\n      human: {}\n  set:"
	ambiguous := strings.Replace(humanFixture, "  set:", extra, 1)
	if _, err := editor.Cut(source(t, ambiguous)); err == nil {
		t.Error("two authored native humans were accepted")
	}
	fixture := strings.Replace(humanFixture, "        proportions: {hip-breadth: 1.02}\n", "", 1)
	state, err := editor.Cut(source(t, fixture))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := editor.Parse([]byte(`{"hip_breadth_ratio":1.04}`), state); err == nil {
		t.Error("a missing parent mapping was silently created")
	}
}

func TestDeclineAndAlreadySatisfiedTargetsLeaveSourceBytesAlone(t *testing.T) {
	doc, editor := source(t, humanFixture), Editor{}
	for _, wire := range []string{`{}`, `{"hip_breadth_ratio":1.02,"reference_chart_diameter_mm":38}`} {
		answer, err := editor.Parse([]byte(wire), nil)
		if err != nil {
			t.Fatal(err)
		}
		result, paths, err := editor.Resolve(doc, answer)
		if err != nil || result != doc || len(paths) != 0 {
			t.Errorf("%s changed an already satisfied result: paths %v, error %v", wire, paths, err)
		}
	}
}

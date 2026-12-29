package humanpatch

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	setmocks "github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

// The editor must satisfy the contract interface it stands for.
var _ contract.Contract = Editor{}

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

const (
	// statureEdit asks for a stature of 1.54 metres.
	statureEdit = `{"stature_m":1.54}`

	// hipEdit asks for a hip ratio other than the fixture's 1.02.
	hipEdit = `{"hip_breadth_ratio":1.04}`

	// nameLine is the fixture's scene name.
	nameLine = "  name: study\n"

	// settingLine is the fixture's setting, a key of schema version 2 only.
	settingLine = "  setting: space\n"

	// schemaLine is the fixture's first line, its schema.
	schemaLine = "$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json\n"

	// recipeBody is the fixture's recipes, from the key to the set.
	recipeBody = "  recipes:\n    specimen:\n      kind: adult-human-neutral\n" +
		"      human:\n        stature: 1.70 # preserve\n" +
		"        proportions: {hip-breadth: 1.02}\n        chest:\n" +
		"          common: {areola-radius: 0.019}\n" +
		"          left: {width: 0.084}\n          right: {width: 0.087}\n"
)

func source(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	doc, err := setdoc.NewDocument("study.set.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// studyFixture is the fixture with a named male study, no authored
// stature and an empty common chart mapping.
func studyFixture() string {
	fixture := strings.Replace(humanFixture, "adult-human-neutral", "adult-human-male-study", 1)
	fixture = strings.Replace(fixture, "        stature: 1.70 # preserve\n", "", 1)
	return strings.Replace(fixture, "common: {areola-radius: 0.019}", "common: {}", 1)
}

// parsed reads wire against no state as an action or stops the test.
func parsed(t *testing.T, wire string) contract.Action {
	t.Helper()
	action, err := Editor{}.Parse([]byte(wire), nil)
	if err != nil {
		t.Fatal(err)
	}
	return action
}

// cutOf is the state the editor cuts from text or stops the test.
func cutOf(t *testing.T, text string) *contract.State {
	t.Helper()
	state, err := Editor{}.Cut(source(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestAbsolutePatchChangesOnlyTheRequestedConstructorControls
//
//	tests: Editor.Cut, Editor.Parse, Editor.Resolve
//	behaviour: a patch of two controls changes those two paths only and keeps comments and the source
//	added: 2026-12-09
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

// TestAbsolutePatchRefusesInvalidWireBeforeApplying
//
//	tests: Editor.Parse
//	behaviour: non-objects, repeated keys, wrong units, unknown fields and overlapping charts are refused
//	added: 2026-12-09
//	anti-test of: TestAbsolutePatchChangesOnlyTheRequestedConstructorControls
func TestAbsolutePatchRefusesInvalidWireBeforeApplying(t *testing.T) {
	editor := Editor{}
	for _, wire := range []string{`null`, `[]`, `{} {}`, `{"stature_m":null}`, `{"stature_m":"1.7"}`, `{"stature_m":170}`, `{"stature_m":1.7,"stature_m":1.8}`, `{"stature_cm":170}`, `{"shoulder_breadth_ratio":0.90}`, `{"reference_chart_diameter_mm":19}`, `{"reference_chart_diameter_mm":40,"left_reference_chart_diameter_mm":40}`} {
		if _, err := editor.Parse([]byte(wire), nil); err == nil {
			t.Errorf("accepted %s", wire)
		}
	}
}

// TestChartDiameterIsConvertedOnlyAtTheAnatomicalSide
//
//	tests: Editor.Resolve
//	behaviour: a left chart diameter becomes the left radius and leaves the common and right charts alone
//	added: 2026-12-09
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

// TestNamedStudyProvidesAnUnauthoredCurrentValue
//
//	tests: Editor.Cut, Editor.Resolve
//	behaviour: a named study gives values the scene never wrote, and a shared chart edit adds its own key
//	added: 2026-12-09
func TestNamedStudyProvidesAnUnauthoredCurrentValue(t *testing.T) {
	doc, editor := source(t, studyFixture()), Editor{}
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

// TestRightChartDiameterIsConvertedAtTheRightSide
//
//	tests: Editor.Resolve
//	behaviour: a right chart diameter becomes the right radius and leaves the left and common charts alone
//	added: 2026-12-11
//	anti-test of: TestChartDiameterIsConvertedOnlyAtTheAnatomicalSide
func TestRightChartDiameterIsConvertedAtTheRightSide(t *testing.T) {
	// A Resolve that writes a requested right diameter to the left radius
	// passes the positive, which asks for the left, and fails here.
	got := applied(t, `{"right_reference_chart_diameter_mm":43}`)
	text := string(got.Bytes())
	if !strings.Contains(text, "right: {areola-radius: 0.0215, width: 0.087}") {
		t.Errorf("the right radius is not 0.0215: %s", text)
	}
	if !strings.Contains(text, "left: {width: 0.084}") ||
		!strings.Contains(text, "common: {areola-radius: 0.019}") {
		t.Errorf("a right edit disturbed the left or common chart: %s", text)
	}
}

// TestNamedStudyYieldsToAnAuthoredValue
//
//	tests: Editor.Cut
//	behaviour: a named study's stature is shown as the authored stature when the scene writes one
//	added: 2026-12-11
//	anti-test of: TestNamedStudyProvidesAnUnauthoredCurrentValue
func TestNamedStudyYieldsToAnAuthoredValue(t *testing.T) {
	// A Cut that always shows the study's own stature, 1.7, passes the
	// positive, whose scene writes none, and fails here at 1.62.
	fixture := strings.Replace(studyFixture(), "      human:\n",
		"      human:\n        stature: 1.62\n", 1)
	if got := string(cutOf(t, fixture).JSON()); !strings.Contains(got, `"stature_m":1.62`) {
		t.Fatalf("got %s", got)
	}
}

// TestDisallowedSharedAliasCannotApplyEvenWithAStaleState
//
//	tests: Editor.Cut, Editor.Schema, Editor.Parse, Editor.Resolve
//	behaviour: with a side radius written, the shared chart is hidden, refused, and refused again when stale
//	added: 2026-12-09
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

// TestSharedChartIsOfferedWithoutASideOverride
//
//	tests: Editor.Cut, Editor.Schema, Editor.Parse
//	behaviour: with no side radius written, the shared chart is in the state and schema and is accepted
//	added: 2026-12-11
//	anti-test of: TestDisallowedSharedAliasCannotApplyEvenWithAStaleState
func TestSharedChartIsOfferedWithoutASideOverride(t *testing.T) {
	editor := Editor{}
	state := cutOf(t, humanFixture)
	schema, err := editor.Schema(state)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(state.JSON()), `"reference_chart_diameter_mm"`) || !strings.Contains(string(schema), `"reference_chart_diameter_mm":{"maximum"`) {
		t.Errorf("shared chart should be available: state %s, schema %s", state.JSON(), schema)
	}
	if _, err := editor.Parse([]byte(`{"reference_chart_diameter_mm":40}`), state); err != nil {
		t.Errorf("shared chart refused: %v", err)
	}
}

// TestAmbiguousRecipeAndMissingParentAreRefused
//
//	tests: Editor.Cut, Editor.Parse
//	behaviour: two native humans are refused by Cut, and a missing parent mapping is never created
//	added: 2026-12-09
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

// TestOneRecipeAndItsParentAreAccepted
//
//	tests: Editor.Cut, Editor.Parse
//	behaviour: one native human with its proportions mapping is cut and a hip edit is accepted
//	added: 2026-12-11
//	anti-test of: TestAmbiguousRecipeAndMissingParentAreRefused
func TestOneRecipeAndItsParentAreAccepted(t *testing.T) {
	state := cutOf(t, humanFixture)
	if _, err := (Editor{}).Parse([]byte(hipEdit), state); err != nil {
		t.Fatal(err)
	}
}

// TestDeclineAndAlreadySatisfiedTargetsLeaveSourceBytesAlone
//
//	tests: Editor.Parse, Editor.Resolve
//	behaviour: an empty patch and one asking for the values already held give back the same document
//	added: 2026-12-09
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

// TestResolveRefusesAnAlreadySatisfiedPatchOnAnUnreadableScene
//
//	tests: Editor.Resolve
//	behaviour: the same satisfied patch is refused when setdoc cannot compare a scene slayer reads
//	added: 2026-12-11
//	anti-test of: TestDeclineAndAlreadySatisfiedTargetsLeaveSourceBytesAlone
func TestResolveRefusesAnAlreadySatisfiedPatchOnAnUnreadableScene(t *testing.T) {
	// With no $schema line, slayer's reader takes the scene name as the
	// word it is written as, so the scene reads and only setdoc, which
	// decodes the tagged value, cannot compare it. A Resolve that drops
	// the Changed error passes the positive and gives the document here.
	fixture := strings.Replace(humanFixture, schemaLine, "", 1)
	fixture = strings.Replace(fixture, settingLine, "", 1)
	fixture = strings.Replace(fixture, nameLine, "  name: !!int abc\n", 1)
	got, paths, err := Editor{}.Resolve(source(t, fixture), parsed(t, `{"hip_breadth_ratio":1.02}`))
	if err == nil || got != nil || paths != nil || !strings.Contains(err.Error(), "not readable") {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestEditorNameAndVersion
//
//	tests: Editor.Name, Editor.Version
//	behaviour: the editor is called human-patch and is at version 1
//	added: 2026-12-11
func TestEditorNameAndVersion(t *testing.T) {
	editor := Editor{}
	if editor.Name() != "human-patch" || editor.Version() != 1 {
		t.Fatalf("got %q %d", editor.Name(), editor.Version())
	}
}

// TestEditorNameAndVersionAreTheConstants
//
//	tests: Editor.Name, Editor.Version
//	behaviour: the name and version stay the same over repeated calls, on two editors
//	added: 2026-12-11
//	anti-test of: TestEditorNameAndVersion
func TestEditorNameAndVersionAreTheConstants(t *testing.T) {
	// A Version that counts its calls passes the positive, which calls
	// it once, and fails on the second call here.
	reader := setmocks.NewMockReader(gomock.NewController(t))
	for _, editor := range []Editor{{}, {Reader: reader}} {
		for range 3 {
			if editor.Name() != Name || editor.Version() != Version {
				t.Fatalf("the methods give %q %d", editor.Name(), editor.Version())
			}
		}
	}
}

// TestEditorInstructionNamesEveryField
//
//	tests: Editor.Instruction
//	behaviour: the instruction names all seven wire fields
//	added: 2026-12-11
func TestEditorInstructionNamesEveryField(t *testing.T) {
	text := Editor{}.Instruction()
	for _, entry := range controls {
		if !strings.Contains(text, entry.name) {
			t.Fatalf("the instruction lacks %q", entry.name)
		}
	}
}

// TestEditorInstructionNamesNoFilmField
//
//	tests: Editor.Instruction
//	behaviour: the instruction offers no film field and no operation, only absolute dimensions
//	added: 2026-12-11
//	anti-test of: TestEditorInstructionNamesEveryField
func TestEditorInstructionNamesNoFilmField(t *testing.T) {
	text := Editor{}.Instruction()
	for _, other := range []string{"exposure", "multiply", "rays"} {
		if strings.Contains(text, other) {
			t.Fatalf("the instruction names %q", other)
		}
	}
}

// TestEditLineAndJSON
//
//	tests: Editor.Parse, edit.Line, edit.JSON, edit.Empty
//	behaviour: an edit reads its fields in control order, records canonical JSON, and gives a copy
//	added: 2026-12-11
func TestEditLineAndJSON(t *testing.T) {
	action := parsed(t, `{"stature_m":1.54,"hip_breadth_ratio":1.04}`)
	if action.Empty() || action.Line() != "stature_m set 1.54, hip_breadth_ratio set 1.04" {
		t.Fatalf("got empty %v and line %q", action.Empty(), action.Line())
	}
	const canonical = `{"hip_breadth_ratio":1.04,"stature_m":1.54}`
	first := action.JSON()
	first[0] = 'x'
	if string(action.JSON()) != canonical {
		t.Fatalf("the record is %s", action.JSON())
	}
}

// TestEmptyEditLineAndJSON
//
//	tests: Editor.Parse, edit.Line, edit.JSON, edit.Empty
//	behaviour: the empty object is the empty edit, reads no human edit, and records as the empty object
//	added: 2026-12-11
//	anti-test of: TestEditLineAndJSON
func TestEmptyEditLineAndJSON(t *testing.T) {
	action := parsed(t, `{}`)
	if !action.Empty() || action.Line() != "no human edit" || string(action.JSON()) != "{}" {
		t.Fatalf("got empty %v, line %q, json %s", action.Empty(), action.Line(), action.JSON())
	}
}

// TestSchemaListsTheFieldsOfTheState
//
//	tests: Editor.Schema
//	behaviour: a scene's state gives a schema naming the stature and its range
//	added: 2026-12-11
func TestSchemaListsTheFieldsOfTheState(t *testing.T) {
	schema, err := Editor{}.Schema(cutOf(t, humanFixture))
	if err != nil || !strings.Contains(string(schema), `"stature_m":{"maximum":2.05,"minimum":1.45`) {
		t.Fatalf("got %s and %v", schema, err)
	}
}

// TestSchemaOfAStateWithoutNumbersIsRefused
//
//	tests: Editor.Schema
//	behaviour: a state whose values are text gets no schema
//	added: 2026-12-11
//	anti-test of: TestSchemaListsTheFieldsOfTheState
func TestSchemaOfAStateWithoutNumbersIsRefused(t *testing.T) {
	state, err := contract.NewState(map[string]string{"a": "b"})
	if err != nil {
		t.Fatal(err)
	}
	schema, err := Editor{}.Schema(state)
	if err == nil || schema != nil {
		t.Fatalf("got %s and %v", schema, err)
	}
}

// TestParseRefusesAStateItCannotRead
//
//	tests: Editor.Parse
//	behaviour: a good patch is refused when the state it is read against holds text, not numbers
//	added: 2026-12-11
func TestParseRefusesAStateItCannotRead(t *testing.T) {
	state, err := contract.NewState(map[string]string{"a": "b"})
	if err != nil {
		t.Fatal(err)
	}
	action, err := Editor{}.Parse([]byte(statureEdit), state)
	if err == nil || action != nil {
		t.Fatalf("got %v and %v", action, err)
	}
}

// TestParseReadsAPatchAgainstAStateOfControls
//
//	tests: Editor.Parse
//	behaviour: the same patch is read against the cut of a human scene
//	added: 2026-12-11
//	anti-test of: TestParseRefusesAStateItCannotRead
func TestParseReadsAPatchAgainstAStateOfControls(t *testing.T) {
	action, err := Editor{}.Parse([]byte(statureEdit), cutOf(t, humanFixture))
	if err != nil || action == nil || action.Empty() {
		t.Fatalf("got %v and %v", action, err)
	}
}

// TestResolveRefusesAForeignAction
//
//	tests: Editor.Resolve
//	behaviour: a mock action and a nil edit are refused, with no document and no paths given back
//	added: 2026-12-11
func TestResolveRefusesAForeignAction(t *testing.T) {
	doc := source(t, humanFixture)
	for _, action := range []contract.Action{
		mocks.NewMockAction(gomock.NewController(t)), (*edit)(nil),
	} {
		got, paths, err := Editor{}.Resolve(doc, action)
		if err == nil || got != nil || paths != nil {
			t.Fatalf("got %v, %v and %v", got, paths, err)
		}
	}
}

// TestResolveAcceptsItsOwnParsedAction
//
//	tests: Editor.Resolve
//	behaviour: a patch this editor parsed is resolved and names the one path it changed
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesAForeignAction
func TestResolveAcceptsItsOwnParsedAction(t *testing.T) {
	got, paths, err := Editor{}.Resolve(source(t, humanFixture), parsed(t, statureEdit))
	if err != nil || got == nil || len(paths) != 1 {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveRefusesASceneItCannotLocate
//
//	tests: Editor.Resolve
//	behaviour: a patch cannot be applied to a set that holds no native human recipe
//	added: 2026-12-11
func TestResolveRefusesASceneItCannotLocate(t *testing.T) {
	got, paths, err := Editor{}.Resolve(source(t, "scene:\n  name: x\n"), parsed(t, statureEdit))
	if err == nil || got != nil || paths != nil {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveLocatesTheHumanItEdits
//
//	tests: Editor.Resolve
//	behaviour: the same patch applied to a set with one human recipe writes the stature
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesASceneItCannotLocate
func TestResolveLocatesTheHumanItEdits(t *testing.T) {
	got, _, err := Editor{}.Resolve(source(t, humanFixture), parsed(t, statureEdit))
	if err != nil || !strings.Contains(string(got.Bytes()), "stature: 1.54") {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestResolveRefusesAValueItCannotPlace
//
//	tests: Editor.Resolve
//	behaviour: a stature written with a tag cannot be spliced in place, so the patch is refused
//	added: 2026-12-11
func TestResolveRefusesAValueItCannotPlace(t *testing.T) {
	fixture := strings.Replace(humanFixture, "stature: 1.70", "stature: !!float 1.70", 1)
	got, paths, err := Editor{}.Resolve(source(t, fixture), parsed(t, statureEdit))
	if err == nil || got != nil || paths != nil {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolvePlacesAValueWrittenPlainly
//
//	tests: Editor.Resolve
//	behaviour: the same stature written plainly is spliced in place and its comment is kept
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesAValueItCannotPlace
func TestResolvePlacesAValueWrittenPlainly(t *testing.T) {
	got, _, err := Editor{}.Resolve(source(t, humanFixture), parsed(t, statureEdit))
	if err != nil || !strings.Contains(string(got.Bytes()), "stature: 1.54 # preserve") {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestCutRefusesWhatIsNotAHumanSet
//
//	tests: Editor.Cut
//	behaviour: no document, a file that is no set, and a set with no recipes each give no state
//	added: 2026-12-11
func TestCutRefusesWhatIsNotAHumanSet(t *testing.T) {
	norecipes := strings.Replace(humanFixture, recipeBody, "", 1)
	for _, doc := range []*setdoc.Document{nil, source(t, "a: 1\n"), source(t, norecipes)} {
		state, err := Editor{}.Cut(doc)
		if err == nil || state != nil {
			t.Fatalf("got %v and %v", state, err)
		}
	}
}

// TestCutOfAHumanSetNamesEachWritableControl
//
//	tests: Editor.Cut
//	behaviour: the cut of the fixture holds the authored stature and the hip ratio
//	added: 2026-12-11
//	anti-test of: TestCutRefusesWhatIsNotAHumanSet
func TestCutOfAHumanSetNamesEachWritableControl(t *testing.T) {
	got := string(cutOf(t, humanFixture).JSON())
	if !strings.Contains(got, `"stature_m":1.7`) || !strings.Contains(got, `"hip_breadth_ratio":1.02`) {
		t.Fatalf("got %s", got)
	}
}

// TestRecipeWithAnEmptyNameHasNoWritableControl
//
//	tests: Editor.Cut
//	behaviour: a human recipe whose name is empty cannot be addressed, so its state holds no control
//	added: 2026-12-11
func TestRecipeWithAnEmptyNameHasNoWritableControl(t *testing.T) {
	fixture := strings.Replace(humanFixture, "    specimen:\n", "    \"\":\n", 1)
	if got := string(cutOf(t, fixture).JSON()); got != "{}" {
		t.Fatalf("got %s", got)
	}
}

// TestRecipeWithANameHoldsTheStatureControl
//
//	tests: Editor.Cut
//	behaviour: the same recipe with a name has a state that holds the stature control
//	added: 2026-12-11
//	anti-test of: TestRecipeWithAnEmptyNameHasNoWritableControl
func TestRecipeWithANameHoldsTheStatureControl(t *testing.T) {
	if got := string(cutOf(t, humanFixture).JSON()); !strings.Contains(got, "stature_m") {
		t.Fatalf("got %s", got)
	}
}

// TestEveryProportionControlHasARange
//
//	tests: proportion, control
//	behaviour: each control made from a manufactory proportion has a low below its high, both above 0
//	added: 2026-12-11
func TestEveryProportionControlHasARange(t *testing.T) {
	found := 0
	for _, entry := range controls {
		if len(entry.tail) == 2 && entry.tail[0] == "proportions" {
			found++
			if entry.low <= 0 || entry.low >= entry.high {
				t.Fatalf("%s has range %v to %v", entry.name, entry.low, entry.high)
			}
		}
	}
	if found != 3 {
		t.Fatalf("found %d proportion controls, want 3", found)
	}
}

// TestAnUnknownProportionPanics
//
//	tests: proportion
//	behaviour: a proportion name the manufactory lacks panics, naming it, rather than give range 0 to 0
//	added: 2026-12-11
//	anti-test of: TestEveryProportionControlHasARange
func TestAnUnknownProportionPanics(t *testing.T) {
	// A proportion that returns a control with range 0 to 0 for an
	// unknown name passes the positive, which asks only known names.
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		proportion("made_up_ratio", "made-up", "no such proportion")
	}()
	message, ok := recovered.(string)
	if !ok || !strings.Contains(message, "no such proportion") {
		t.Fatalf("recovered %v, want a panic naming the proportion", recovered)
	}
}

// TestResolveGivesWhatTheReaderReads
//
//	tests: Editor.Resolve
//	behaviour: a patch resolves when the editor's reader reads the scene, and reads it twice
//	added: 2026-12-11
func TestResolveGivesWhatTheReaderReads(t *testing.T) {
	reader := setmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).
		DoAndReturn(set.DefaultReader().Read).Times(2)
	editor := Editor{Reader: reader}
	got, paths, err := editor.Resolve(source(t, humanFixture), parsed(t, statureEdit))
	if err != nil || got == nil || len(paths) != 1 {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveRefusesWhatTheReaderRefuses
//
//	tests: Editor.Resolve
//	behaviour: a patch is refused, with nothing given back, when the reader refuses the written scene
//	added: 2026-12-11
//	anti-test of: TestResolveGivesWhatTheReaderReads
func TestResolveRefusesWhatTheReaderRefuses(t *testing.T) {
	// A Resolve that never reads its result back passes the positive,
	// whose reader accepts it, and gives the document here.
	refusal := errors.New("the reader refuses the written scene")
	reader := setmocks.NewMockReader(gomock.NewController(t))
	gomock.InOrder(
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).
			DoAndReturn(set.DefaultReader().Read),
		reader.EXPECT().Read(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ string, written []byte) (set.Set, error) {
				if !strings.Contains(string(written), "stature: 1.54") {
					t.Errorf("the reader was not given the written scene: %s", written)
				}
				return set.Set{}, refusal
			}),
	)
	editor := Editor{Reader: reader}
	got, paths, err := editor.Resolve(source(t, humanFixture), parsed(t, statureEdit))
	if !errors.Is(err, refusal) || got != nil || paths != nil {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestCutRefusesWhatTheReaderRefuses
//
//	tests: Editor.Cut
//	behaviour: a scene the editor's reader refuses gives no state, and the reader's own refusal
//	added: 2026-12-11
func TestCutRefusesWhatTheReaderRefuses(t *testing.T) {
	refusal := errors.New("the reader refuses the scene")
	reader := setmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, refusal)
	state, err := Editor{Reader: reader}.Cut(source(t, humanFixture))
	if !errors.Is(err, refusal) || state != nil {
		t.Fatalf("got %v and %v", state, err)
	}
}

// TestCutReadsTheSceneThroughTheEditorsReader
//
//	tests: Editor.Cut
//	behaviour: a scene the editor's reader reads gives the state of its human, as the default reader does
//	added: 2026-12-11
//	anti-test of: TestCutRefusesWhatTheReaderRefuses
func TestCutReadsTheSceneThroughTheEditorsReader(t *testing.T) {
	// A Cut that refuses whatever its reader is given passes the
	// positive and gives no state here.
	reader := setmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).
		DoAndReturn(set.DefaultReader().Read)
	state, err := Editor{Reader: reader}.Cut(source(t, humanFixture))
	if err != nil || !strings.Contains(string(state.JSON()), `"stature_m":1.7`) {
		t.Fatalf("got %v and %v", state, err)
	}
}

// TestARecipeWithADotInItsNameIsRefused
//
//	tests: Editor.Cut
//	behaviour: a human recipe named with a dot cannot be addressed by a dotted path, so Cut refuses it
//	added: 2026-12-11
func TestARecipeWithADotInItsNameIsRefused(t *testing.T) {
	fixture := strings.Replace(humanFixture, "    specimen:\n", "    \"my.specimen\":\n", 1)
	state, err := Editor{}.Cut(source(t, fixture))
	if err == nil || state != nil || !strings.Contains(err.Error(), "addressable") {
		t.Fatalf("got %v and %v", state, err)
	}
}

// TestARecipeWithAHyphenInItsNameIsCut
//
//	tests: Editor.Cut
//	behaviour: a human recipe named with a hyphen is addressable, so Cut gives its state
//	added: 2026-12-11
//	anti-test of: TestARecipeWithADotInItsNameIsRefused
func TestARecipeWithAHyphenInItsNameIsCut(t *testing.T) {
	// A Cut that refuses every name holding punctuation passes the
	// positive and refuses the hyphen here.
	fixture := strings.Replace(humanFixture, "    specimen:\n", "    \"my-specimen\":\n", 1)
	if got := string(cutOf(t, fixture).JSON()); !strings.Contains(got, `"stature_m":1.7`) {
		t.Fatalf("got %s", got)
	}
}

package camerafilm

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

const source = "scene:\n  film: {width: 640, height: 360, wide: 48, rays: 2, exposure: 0.4} # keep me\n"

// The editor must satisfy the contract interface it stands for.
var _ contract.Contract = Editor{}

const (
	// blockFilm is a scene whose film is written one number to a line.
	blockFilm = "scene:\n  film:\n    width: 640\n    height: 360\n" +
		"    wide: 48\n    rays: 2\n    exposure: 0.4\n"

	// sharedFilm is a scene whose film is also reached by a second key.
	sharedFilm = "scene:\n  film: &shared {width: 640, height: 360, " +
		"wide: 48, rays: 2, exposure: 0.4}\n  twin: *shared\n"

	// wideEdit is an edit that sets the field of view to 80 degrees.
	wideEdit = `{"field":"wide","op":"set","value":80}`
)

// mustFilm reads text as a set file or stops the test.
func mustFilm(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	doc, err := setdoc.NewDocument("film.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// mustParseEdit reads wire as an edit or stops the test.
func mustParseEdit(t *testing.T, wire string) contract.Action {
	t.Helper()
	action, err := Editor{}.Parse([]byte(wire), nil)
	if err != nil {
		t.Fatal(err)
	}
	return action
}

// TestEditFilmInPlace
//
//	tests: Editor.Cut, Editor.Schema, Editor.Parse, Editor.Resolve
//	behaviour: each supported edit changes only its own number in the file and keeps the comment
//	added: 2026-12-09
func TestEditFilmInPlace(t *testing.T) {
	doc := mustFilm(t, source)
	editor := Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := editor.Schema(state); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ wire, from, to string }{
		{`{"field":"exposure","op":"multiply","value":0.5}`, "exposure: 0.4", "exposure: 0.2"},
		{`{"field":"width","op":"add","value":-50}`, "width: 640", "width: 590"},
		{`{"field":"wide","op":"set","value":80}`, "wide: 48", "wide: 80"},
		{"{}", "", ""},
	} {
		action, err := editor.Parse([]byte(test.wire), state)
		if err != nil {
			t.Fatal(err)
		}
		changed, paths, err := editor.Resolve(doc, action)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(changed.Bytes()); got != strings.Replace(source, test.from, test.to, 1) || action.Empty() != (len(paths) == 0) {
			t.Fatalf("%s: %q %v", test.wire, got, paths)
		}
	}
}

// TestEditFilmRefusesWhatIsOutOfBounds
//
//	tests: Editor.Cut, Editor.Parse, Editor.Resolve
//	behaviour: malformed, unknown, fractional or out-of-range edits and a partial film are all refused
//	added: 2026-12-11
//	anti-test of: TestEditFilmInPlace
func TestEditFilmRefusesWhatIsOutOfBounds(t *testing.T) {
	doc := mustFilm(t, source)
	editor := Editor{}
	state, err := editor.Cut(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, wire := range []string{`[]`, `null`, `{}{}`, `{"field":"wide","field":"rays","op":"set","value":1}`, `{"field":"width","op":"set","value":null}`, `{"field":"width","op":"set","value":45,"other":true}`, `{"field":"hip","op":"set","value":1}`, `{"field":"width","op":"times","value":1}`, `{"field":"width","op":"add","value":0.5}`, `{"field":"exposure","op":"set","value":0}`, `{"field":"wide","op":"set","value":101}`} {
		action, err := editor.Parse([]byte(wire), state)
		if err == nil {
			_, _, err = editor.Resolve(doc, action)
		}
		if err == nil {
			t.Errorf("accepted %s", wire)
		}
	}
	partial := mustFilm(t, "scene: {film: {width: 800}}")
	if _, err = editor.Cut(partial); err == nil {
		t.Error("invented missing film values")
	}
}

// TestEditorNameAndVersion
//
//	tests: Editor.Name, Editor.Version
//	behaviour: the editor is called camera-film and is at version 1
//	added: 2026-12-11
func TestEditorNameAndVersion(t *testing.T) {
	editor := Editor{}
	if editor.Name() != "camera-film" || editor.Version() != 1 {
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
	for _, editor := range []Editor{{}, {}} {
		for range 3 {
			if editor.Name() != Name || editor.Version() != Version {
				t.Fatalf("the methods give %q %d", editor.Name(), editor.Version())
			}
		}
	}
}

// TestEditorInstructionNamesTheFilmFields
//
//	tests: Editor.Instruction
//	behaviour: the instruction names each film field and the three operations
//	added: 2026-12-11
func TestEditorInstructionNamesTheFilmFields(t *testing.T) {
	text := Editor{}.Instruction()
	for _, part := range []string{"width", "height", "wide", "rays", "exposure", "set", "add", "multiply"} {
		if !strings.Contains(text, part) {
			t.Fatalf("the instruction lacks %q", part)
		}
	}
}

// TestEditorInstructionNamesNoBodyField
//
//	tests: Editor.Instruction
//	behaviour: the instruction offers no body or camera field, only the film
//	added: 2026-12-11
//	anti-test of: TestEditorInstructionNamesTheFilmFields
func TestEditorInstructionNamesNoBodyField(t *testing.T) {
	text := Editor{}.Instruction()
	for _, other := range []string{"stature", "shoulder", "hip_breadth"} {
		if strings.Contains(text, other) {
			t.Fatalf("the instruction names %q", other)
		}
	}
}

// TestEditLineAndJSON
//
//	tests: Editor.Parse, edit.Line, edit.JSON, edit.Empty
//	behaviour: an edit reads as its field, op and value, and its JSON bytes are a copy
//	added: 2026-12-11
func TestEditLineAndJSON(t *testing.T) {
	action := mustParseEdit(t, wideEdit)
	if action.Empty() || action.Line() != "wide set 80" {
		t.Fatalf("got empty %v and line %q", action.Empty(), action.Line())
	}
	first := action.JSON()
	first[0] = 'x'
	if string(action.JSON()) != wideEdit {
		t.Fatalf("the record changed to %s", action.JSON())
	}
}

// TestEmptyEditLineAndJSON
//
//	tests: Editor.Parse, edit.Line, edit.JSON, edit.Empty
//	behaviour: the empty object is the empty edit, reads no film edit, and records as the empty object
//	added: 2026-12-11
//	anti-test of: TestEditLineAndJSON
func TestEmptyEditLineAndJSON(t *testing.T) {
	action := mustParseEdit(t, `{}`)
	if !action.Empty() || action.Line() != "no film edit" || string(action.JSON()) != "{}" {
		t.Fatalf("got empty %v, line %q, json %s", action.Empty(), action.Line(), action.JSON())
	}
}

// TestResolveRefusesAForeignAction
//
//	tests: Editor.Resolve
//	behaviour: a mock action and a nil edit are refused, with no document and no paths given back
//	added: 2026-12-11
func TestResolveRefusesAForeignAction(t *testing.T) {
	doc := mustFilm(t, source)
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
//	behaviour: an edit this editor parsed is resolved and names the one path it changed
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesAForeignAction
func TestResolveAcceptsItsOwnParsedAction(t *testing.T) {
	action := mustParseEdit(t, `{"field":"rays","op":"set","value":4}`)
	got, paths, err := Editor{}.Resolve(mustFilm(t, source), action)
	if err != nil || got == nil || len(paths) != 1 || paths[0] != "scene.film.rays" {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveRefusesASceneWithoutTheNumber
//
//	tests: Editor.Resolve
//	behaviour: an edit to a number the scene's film does not hold is refused with nothing given back
//	added: 2026-12-11
func TestResolveRefusesASceneWithoutTheNumber(t *testing.T) {
	doc := mustFilm(t, "scene: {film: {width: 800}}")
	got, paths, err := Editor{}.Resolve(doc, mustParseEdit(t, wideEdit))
	if err == nil || got != nil || paths != nil {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveWritesTheNumberTheSceneHolds
//
//	tests: Editor.Resolve
//	behaviour: the same edit on a scene whose film holds the number writes it, naming the one path
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesASceneWithoutTheNumber
func TestResolveWritesTheNumberTheSceneHolds(t *testing.T) {
	// A Resolve that refuses every film passes the positive, whose film
	// lacks the number, and refuses the same edit here.
	got, paths, err := Editor{}.Resolve(mustFilm(t, source), mustParseEdit(t, wideEdit))
	if err != nil || len(paths) != 1 || !strings.Contains(string(got.Bytes()), "wide: 80") {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolveRefusesAnEditItCannotPlace
//
//	tests: Editor.Resolve
//	behaviour: a film that a second key shares cannot be edited without moving the other, so it is refused
//	added: 2026-12-11
func TestResolveRefusesAnEditItCannotPlace(t *testing.T) {
	got, paths, err := Editor{}.Resolve(mustFilm(t, sharedFilm), mustParseEdit(t, wideEdit))
	if err == nil || got != nil || paths != nil {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
}

// TestResolvePlacesAnEditInABlockFilm
//
//	tests: Editor.Resolve
//	behaviour: the same edit on a film nothing shares is placed, and only that line changes
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesAnEditItCannotPlace
func TestResolvePlacesAnEditInABlockFilm(t *testing.T) {
	got, paths, err := Editor{}.Resolve(mustFilm(t, blockFilm), mustParseEdit(t, wideEdit))
	if err != nil || len(paths) != 1 {
		t.Fatalf("got %v, %v and %v", got, paths, err)
	}
	if string(got.Bytes()) != strings.Replace(blockFilm, "wide: 48", "wide: 80", 1) {
		t.Fatalf("got %s", got.Bytes())
	}
}

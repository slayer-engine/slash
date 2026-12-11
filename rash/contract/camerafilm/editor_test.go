package camerafilm

import (
	"github.com/slayer-engine/slash/rash/setdoc"
	"strings"
	"testing"
)

const source = "scene:\n  film: {width: 640, height: 360, wide: 48, rays: 2, exposure: 0.4} # keep me\n"

func TestEditFilmInPlace(t *testing.T) {
	doc, err := setdoc.NewDocument("film.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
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
	for _, wire := range []string{`[]`, `null`, `{}{}`, `{"field":"wide","field":"rays","op":"set","value":1}`, `{"field":"width","op":"set","value":null}`, `{"field":"width","op":"set","value":45,"other":true}`, `{"field":"hip","op":"set","value":1}`, `{"field":"width","op":"times","value":1}`, `{"field":"width","op":"add","value":0.5}`, `{"field":"exposure","op":"set","value":0}`, `{"field":"wide","op":"set","value":101}`} {
		action, err := editor.Parse([]byte(wire), state)
		if err == nil {
			_, _, err = editor.Resolve(doc, action)
		}
		if err == nil {
			t.Errorf("accepted %s", wire)
		}
	}
	partial, _ := setdoc.NewDocument("partial.yaml", []byte("scene: {film: {width: 800}}"))
	if _, err = editor.Cut(partial); err == nil {
		t.Error("invented missing film values")
	}
}

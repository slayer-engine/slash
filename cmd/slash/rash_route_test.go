package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/model"
)

func TestSelectEditContract(t *testing.T) {
	for _, pair := range []struct{ words, want string }{
		{"Set the frame width to 960 pixels", "camera-film"},
		{"Widen the viewing angle by 10 degrees", "camera-film"},
		{"Make the hip width 4% larger", "body-ratio"},
		{"Change the shoulder breadth and halve exposure", ""},
		{"Lower its exposure", "camera-film"},
		{"Double it", ""},
		{"Make both shots more dramatic", ""},
		{"Bring the ship around", ""},
	} {
		got, err := requestContract(pair.words)
		if pair.want == "" {
			if err == nil {
				t.Errorf("ambiguous request %q routed to %v", pair.words, got)
			}
			continue
		}
		if err != nil || got.Name() != pair.want {
			t.Errorf("%q: %v %v", pair.words, got, err)
		}
	}
}

func TestInstalledModelsRespectConfig(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("SLAYER_CONFIG", filepath.Join(directory, "config"))
	models := filepath.Join(directory, "models")
	if err := os.Mkdir(models, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(models, "camera-film.yaml")
	if err := os.WriteFile(path, []byte("manifest"), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := installedCheckpoints(slayerconfig.Settings{})
	if err != nil || len(settings.RashCheckpoints) != 1 || settings.RashCheckpoints[0].Path != path {
		t.Fatalf("discovery: %+v %v", settings, err)
	}
	override := []slayerconfig.CheckpointPath{{Path: "/elsewhere"}}
	settings, err = installedCheckpoints(slayerconfig.Settings{RashCheckpoints: override})
	if err != nil || len(settings.RashCheckpoints) != 1 || settings.RashCheckpoints[0] != override[0] {
		t.Fatalf("override: %+v %v", settings, err)
	}
}

func TestFilmAndBodyShareUndoHistory(t *testing.T) {
	inputs := testInputs(t)
	const filmAsk = "Halve the current exposure."
	const bodyAsk = "Make the shoulders two percent broader."
	replay, err := model.NewReplay([]byte(`{"contract":"camera-film","state":{"exposure":1,"height":450,"rays":1,"wide":31,"width":350},"request":"Halve the current exposure.","reply":{"field":"exposure","op":"multiply","value":0.5}}
{"contract":"body-ratio","state":{"hip_breadth_ratio":0.98,"shoulder_breadth_ratio":1.03},"request":"Make the shoulders two percent broader.","reply":{"field":"shoulder_breadth_ratio","op":"multiply","value":1.02}}`))
	if err != nil {
		t.Fatal(err)
	}
	inputs.answerer = &answerer{source: replay, standing: standingReplay}
	rig := newRigWith(t, inputs)
	initial := rig.loop.session.Document().Hash()
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	first := rig.take(t, filmAsk)
	intermediate := rig.loop.session.Document().Hash()
	if !first.Applied() || rig.loop.contract != "camera-film" || intermediate == initial {
		t.Fatal("film edit did not apply")
	}
	rig.assesses()
	rig.draws("turn-2.png", 1, nil)
	second := rig.take(t, bodyAsk)
	final := rig.loop.session.Document().Hash()
	if !second.Applied() || rig.loop.contract != "body-ratio" || intermediate == final {
		t.Fatal("body edit did not apply")
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != intermediate {
		t.Fatalf("body undo: %v", err)
	}
	if err := rig.loop.session.Undo(); err != nil || rig.loop.session.Document().Hash() != initial {
		t.Fatalf("film undo: %v", err)
	}
	if err := rig.loop.session.Redo(); err != nil || rig.loop.session.Document().Hash() != intermediate {
		t.Fatalf("film redo: %v", err)
	}
}

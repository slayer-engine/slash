package main

import (
	"encoding/json"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// TestLocalWorldDraftKeepsNativeSceneAndFilmOverrides
//
//	tests: compileWorldDraft, localWorldDraft.sceneEnvelope
//	behaviour: a draft keeps its native stars and film overrides, and a duplicate world is refused
//	added: 2026-12-09
func TestLocalWorldDraftKeepsNativeSceneAndFilmOverrides(t *testing.T) {
	base := `{"name":"study","unit":1,"eye":[1,-6,2],"aim":[0,0,0],"wide":40,"exposure":1,"set":{"things":{}},"world":{"sky":{"stars":{"seed":29,"share":0.01,"size":0.3,"bright":0.6},"source":"eye"}},"scene_fields":{"film":{"width":300,"height":500,"rays":4}},"cannot_express":[]}`
	body, err := compileWorldDraft(base)
	if err != nil {
		t.Fatal(err)
	}
	var got rashReply
	if err = json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	film := got.Set["scene"].(map[string]any)["film"].(map[string]any)
	if film["width"] != 300.0 || film["height"] != 500.0 || film["rays"] != 4.0 || film["wide"] != 40.0 {
		t.Fatal(film)
	}
	if _, _, err := (rashSession{}).check(body, request{}); err != nil {
		t.Fatal(err)
	}
	if _, err := compileWorldDraft(strings.Replace(base, `"scene_fields":{"film"`, `"scene_fields":{"world":{},"film"`, 1)); err == nil {
		t.Fatal("duplicate world admitted")
	}
}

// TestPlanetaryArrangementRepairsTheMissingVisibleStar
//
//	tests: rashSession.arrangeBodies, bodyArrangementScene
//	behaviour: a planet with no star is sent back once and the repaired scene carries the star
//	added: 2026-12-09
func TestPlanetaryArrangementRepairsTheMissingVisibleStar(t *testing.T) {
	brief := "show a blue gas giant orbiting a star"
	chat, model, _, _ := opened(t)
	first := `{"name":"globe","bodies":[{"template":"neptune","middle":[2,-1,0],"radius":1}],"wide":40,"stars":true,"cannot_express":[]}`
	fixed := strings.Replace(first, `"bodies":[`, `"bodies":[{"template":"sol","middle":[-3,1,0],"radius":2},`, 1)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), brief).Return(first, nil)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Cond(func(words string) bool { return strings.Contains(words, "native star") })).Return(fixed, nil)
	got, _, err := chat.arrangeBodies(t.Context(), request{words: brief})
	if err != nil || !strings.Contains(got, "template: sol") {
		t.Fatal(got, err)
	}
}

// TestBodyArrangementCanComposeOtherNativeSubjects
//
//	tests: bodyArrangementScene
//	behaviour: other native bodies compose with no star required, and an unlisted body is refused
//	added: 2026-12-09
//	anti-test of: TestPlanetaryArrangementRepairsTheMissingVisibleStar
func TestBodyArrangementCanComposeOtherNativeSubjects(t *testing.T) {
	// A broken implementation that demands a star of every scene passes
	// the planetary test and refuses these bodies here.
	raw := `{"name":"A distant encounter","bodies":[{"template":"mars","middle":[0,1,1],"radius":2},{"template":"charon","middle":[-4,0,1],"radius":0.7}],"wide":45,"stars":false,"cannot_express":[]}`
	answer, err := bodyArrangementScene(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := (rashSession{}).check(answer, request{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mars", "charon", "cameras", "suns"} {
		if !strings.Contains(answer, want) {
			t.Fatal(answer)
		}
	}
	if _, err := bodyArrangementScene(strings.Replace(raw, "mars", "invented", 1)); err == nil {
		t.Fatal("unlisted body accepted")
	}
}

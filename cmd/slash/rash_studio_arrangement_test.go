package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

const studioPlanFixture = `{"name":"red dice","groups":[{"name":"dice","shape":"box","size_mm":[16,16,16],"count":3,"layout":"row","rgb":[0.8,0.1,0.1],"glass":false,"pips":false}],"table_rgb":[0.2,0.2,0.2],"key_kelvin":3200,"cannot_express":[]}`

// TestAStudioPlanBecomesATabletopSceneTheReaderAccepts
//
//	tests: buildStudioArrangement, readStudioArrangement
//	behaviour: three red dice in a row build a studio scene that the checked set reader accepts
//	added: 2026-12-11
func TestAStudioPlanBecomesATabletopSceneTheReaderAccepts(t *testing.T) {
	scene, err := buildStudioArrangement(studioPlanFixture)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := (rashSession{}).check(scene, request{words: "three red dice"}); err != nil {
		t.Fatal(err)
	}
}

// TestAStudioPlanOutOfShapeIsRefusedByName
//
//	tests: readStudioArrangement, buildStudioArrangement
//	behaviour: unknown members, missing parts, a bad group, a tiny size and a wrong size count each refuse
//	added: 2026-12-11
//	anti-test of: TestAStudioPlanBecomesATabletopSceneTheReaderAccepts
func TestAStudioPlanOutOfShapeIsRefusedByName(t *testing.T) {
	// A reader that built a scene from any JSON passes the building test and
	// fails here.
	for _, trial := range []struct{ reply, message string }{
		{`{"extra":1}`, ""},
		{strings.Replace(studioPlanFixture, `"key_kelvin":3200`, `"key_kelvin":10`, 1), "give a title"},
		{strings.Replace(studioPlanFixture, `"name":"dice"`, `"name":"Dice"`, 1), "needs a unique lower-case name"},
		{strings.Replace(studioPlanFixture, `[16,16,16]`, `[1,16,16]`, 1), "must be 2–300 mm"},
		{strings.Replace(studioPlanFixture, `[16,16,16]`, `[16,16]`, 1), "one sphere diameter or three box dimensions"},
	} {
		if _, err := readStudioArrangement(trial.reply); err == nil || !strings.Contains(err.Error(), trial.message) {
			t.Errorf("%.60q gave %v, want %q", trial.reply, err, trial.message)
		}
	}
	if _, err := buildStudioArrangement(`{"extra":1}`); err == nil {
		t.Error("a scene was built from a bad plan")
	}
}

// TestAModelThatCannotAnswerStructuredStillGivesAStudioScene
//
//	tests: rashSession.arrangeStudio
//	behaviour: a plan is built into a checked scene, also when the first structured request is unavailable
//	added: 2026-12-11
func TestAModelThatCannotAnswerStructuredStillGivesAStudioScene(t *testing.T) {
	asked := request{words: "three red dice"}
	plain, plainModel, _, _ := opened(t)
	plainModel.EXPECT().Complete(gomock.Any(), arrangeStudioInstruction, asked.words).Return(studioPlanFixture, nil)
	scene, _, err := plain.arrangeStudio(t.Context(), asked)
	if err != nil || scene == "" {
		t.Fatalf("got %q, %v", scene, err)
	}
	fallback, fallbackModel, _, _ := opened(t)
	gomock.InOrder(
		fallbackModel.EXPECT().Complete(gomock.Any(), arrangeStudioInstruction, asked.words).Return("", errNativeStructuredUnavailable),
		fallbackModel.EXPECT().Complete(gomock.Any(), arrangeStudioInstruction, asked.words).Return(studioPlanFixture, nil),
	)
	if scene, _, err := fallback.arrangeStudio(t.Context(), asked); err != nil || scene == "" {
		t.Fatalf("the fallback gave %q, %v", scene, err)
	}
}

// TestAStudioPlanTheModelCannotGetRightIsRefusedAfterItsAttempts
//
//	tests: rashSession.arrangeStudio
//	behaviour: bad plans are retried then refused as a tabletop plan, and a model failure ends it at once
//	added: 2026-12-11
//	anti-test of: TestAModelThatCannotAnswerStructuredStillGivesAStudioScene
func TestAStudioPlanTheModelCannotGetRightIsRefusedAfterItsAttempts(t *testing.T) {
	// A session that took the first plan whatever it held passes the scene
	// test and fails here.
	asked := request{words: "three red dice"}
	chat, model, _, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), arrangeStudioInstruction, gomock.Any()).Return("not a plan", nil).Times(studioArrangementAttempts)
	_, _, err := chat.arrangeStudio(t.Context(), asked)
	var refusal visualPlanRefusal
	if !errors.As(err, &refusal) {
		t.Fatalf("got %v", err)
	}
	wants(t, out.String(), "Tabletop plan:")
	down, downModel, _, _ := opened(t)
	downModel.EXPECT().Complete(gomock.Any(), arrangeStudioInstruction, asked.words).Return("", errors.New("model down"))
	if _, _, err := down.arrangeStudio(t.Context(), asked); err == nil || !strings.Contains(err.Error(), "model down") {
		t.Fatalf("got %v", err)
	}
}

// TestTheTabletopReplyFormatNamesEveryPlanField
//
//	tests: studioArrangementFormat
//	behaviour: the format lets the model answer with a plan of the groups, table and key or decline
//	added: 2026-12-11
func TestTheTabletopReplyFormatNamesEveryPlanField(t *testing.T) {
	raw, err := json.Marshal(studioArrangementFormat())
	if err != nil {
		t.Fatal(err)
	}
	wants(t, string(raw), "anyOf", "key_kelvin", "table_rgb", "size_mm", "cannot_express", "decline")
}

// TestADeclineIsNotAStudioPlan
//
//	tests: readStudioArrangement
//	behaviour: a decline reply is refused as a plan
//	added: 2026-12-11
//	anti-test of: TestTheTabletopReplyFormatNamesEveryPlanField
func TestADeclineIsNotAStudioPlan(t *testing.T) {
	// A reader that took the decline branch of the format as a plan passes
	// the format test and fails here.
	if _, err := readStudioArrangement(`{"decline":true}`); err == nil {
		t.Fatal("a decline was read as a plan")
	}
}

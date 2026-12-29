package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// The briefs the session tests ask with: each is taken by one early path
// of ask.
const (
	tabletopBrief = "a tabletop still life of three ceramic tiles lined up " +
		"in a row"
	planetBrief  = "show a blue gas giant orbiting a star"
	skyBrief     = "a sunset sky with clouds over a flat plain"
	lettersBrief = "Show the freestanding three-dimensional word GLOW in " +
		"brass on a cream plinth, with a warm spotlight and blue fill."
	voxelBrief = "a voxel dragon"
	// modelDown is what the model mock says when it fails.
	modelDown = "model down"
)

// studioPlan is a tabletop plan the studio planner accepts.
const studioPlan = `{"name":"ceramic tiles","groups":[{"name":"tile",` +
	`"shape":"box","size_mm":[28,8,42],"count":3,"layout":"row",` +
	`"rgb":[0.32,0.6,0.75],"glass":false,"pips":false}],` +
	`"table_rgb":[0.07,0.08,0.09],"key_kelvin":3200,"cannot_express":[]}`

// bodiesPlan is a planetary plan the body planner accepts.
const bodiesPlan = `{"name":"globe","bodies":[{"template":"sol",` +
	`"middle":[-3,1,0],"radius":2},{"template":"neptune",` +
	`"middle":[2,-1,0],"radius":1}],"wide":40,"stars":true,` +
	`"cannot_express":[]}`

// plannedLettering is a lettering plan the lettering studio accepts.
const plannedLettering = `{"title":"Warm letter study","words":"GLOW",` +
	`"font":"go-bold","lettering_rgb":[0.75,0.55,0.25],` +
	`"floor_rgb":[0.025,0.028,0.033],"plinth_rgb":[0.82,0.74,0.60],` +
	`"key_kelvin":3200,"fill_rgb":[0.16,0.29,0.75],"cannot_express":[]}`

// worldDraft is a world draft the local author accepts.
const worldDraft = `{"name":"study","unit":1,"eye":[1,-6,2],` +
	`"aim":[0,0,0],"wide":40,"exposure":1,"set":{"things":{}},` +
	`"world":{"sky":{"stars":{"seed":29,"share":0.01,"size":0.3,` +
	`"bright":0.6},"source":"eye"}},"cannot_express":[]}`

// saysAll fails the test unless the text holds every part.
func saysAll(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in %q", part, text)
		}
	}
}

// saysNone fails the test if the text holds any of the parts.
func saysNone(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("unexpected %q in %q", part, text)
		}
	}
}

// answersBy has the model answer each call by its instruction.
func answersBy(model *mocks.MockModeller,
	answer func(instruction, prompt string) (string, error)) {
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, instruction,
			prompt string) (string, error) {
			return answer(instruction, prompt)
		}).AnyTimes()
}

// grounded is a session with the schema fragments the local author
// quotes, so the world and planet paths are open to it.
func grounded(t *testing.T) (rashSession, *mocks.MockModeller,
	*mocks.MockDrawer, *strings.Builder) {
	t.Helper()
	chat, model, drawer, out := opened(t)
	fragments, err := authorSchemaGrounding(set.EcosystemV2Schema())
	if err != nil {
		t.Fatal(err)
	}
	chat.authorSchema = fragments
	var seen strings.Builder
	chat.out = &seen
	_ = out
	return chat, model, drawer, &seen
}

// encoding replaces the encoder with a generated mock until the test ends.
func encoding(t *testing.T) *MocksceneEncoder {
	t.Helper()
	was := encoder
	mock := NewMocksceneEncoder(gomock.NewController(t))
	encoder = mock
	t.Cleanup(func() { encoder = was })
	return mock
}

// serving replaces the server book with a generated mock that gives out
// the model, and a readier whose server always answers, until the test
// ends.
func serving(t *testing.T, model Modeller) {
	t.Helper()
	control := gomock.NewController(t)
	readier := mocks.NewMockReadier(control)
	readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(true).
		AnyTimes()
	book := NewMockserverBook(control)
	book.EXPECT().Model(gomock.Any()).Return(model).AnyTimes()
	book.EXPECT().Readier(gomock.Any()).Return(readier).AnyTimes()
	was := servers
	servers = book
	t.Cleanup(func() { servers = was })
}

// onFiles replaces the file system with a generated mock until the test
// ends.
func onFiles(t *testing.T) *MockfileSystem {
	t.Helper()
	was := files
	mock := NewMockfileSystem(gomock.NewController(t))
	files = mock
	t.Cleanup(func() { files = was })
	return mock
}

// TestASetThatCannotBeEncodedIsRefusedWithItsText
//
//	tests: rashSession.check
//	behaviour: a set the encoder cannot write is refused and the answer text comes back
//	added: 2026-12-11
func TestASetThatCannotBeEncodedIsRefusedWithItsText(t *testing.T) {
	chat, _, _, _ := opened(t)
	encoding(t).EXPECT().Marshal(gomock.Any()).
		Return(nil, errors.New("no yaml"))
	answer := goodAnswer(t, nil)
	text, _, err := chat.check(answer, request{})
	if err == nil || err.Error() != "no yaml" || text != answer {
		t.Fatalf("got %q, %v", text, err)
	}
}

// TestASetTheEncoderWritesIsAcceptedAndComesBackAsYAML
//
//	tests: rashSession.check
//	behaviour: a good answer is written as YAML with the schema line and accepted
//	added: 2026-12-11
//	anti-test of: TestASetThatCannotBeEncodedIsRefusedWithItsText
func TestASetTheEncoderWritesIsAcceptedAndComesBackAsYAML(t *testing.T) {
	// A check that refused every answer, whatever the encoder said,
	// passes the positive and fails here.
	chat, _, _, _ := opened(t)
	text, _, err := chat.check(goodAnswer(t, nil), request{})
	if err != nil || !strings.Contains(text, schemaKey) {
		t.Fatalf("got %q, %v", text, err)
	}
}

// TestAnInvalidStudioPlanFallsBackToTheWholeSceneAndAModelFailureEnds
//
//	tests: rashSession.ask
//	behaviour: a refused tabletop plan is said and the whole scene is tried, a model failure ends it
//	added: 2026-12-11
func TestAnInvalidStudioPlanFallsBackToTheWholeSceneAndAModelFailureEnds(
	t *testing.T) {
	chat, model, _, out := opened(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if instruction == arrangeStudioInstruction {
			return "no plan", nil
		}
		return badAnswer(t), nil
	})
	_, _, err := chat.ask(t.Context(), request{words: tabletopBrief})
	var given refusal
	if !errors.As(err, &given) ||
		given.attempts != rashAttempts+studioArrangementAttempts {
		t.Fatalf("got %v", err)
	}
	saysAll(t, out.String(), "Composing the tabletop arrangement",
		"local tabletop plan")
	saysAll(t, err.Error(), "local tabletop plan")
	chat, model, _, out = opened(t)
	answersBy(model, func(string, string) (string, error) {
		return "", errors.New(modelDown)
	})
	_, _, err = chat.ask(t.Context(), request{words: tabletopBrief})
	if err == nil || err.Error() != modelDown {
		t.Fatalf("got %v", err)
	}
	saysNone(t, out.String(), "Attempt")
}

// TestAValidStudioPlanIsReturnedWithoutAskingForTheWholeScene
//
//	tests: rashSession.ask
//	behaviour: a tabletop plan the reader accepts is the answer and the whole scene is never asked
//	added: 2026-12-11
//	anti-test of: TestAnInvalidStudioPlanFallsBackToTheWholeSceneAndAModelFailureEnds
func TestAValidStudioPlanIsReturnedWithoutAskingForTheWholeScene(
	t *testing.T) {
	// An ask that threw away a good plan and went on to the whole
	// scene passes the positive, whose plans are all bad, and fails here.
	chat, model, _, out := opened(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if instruction != arrangeStudioInstruction {
			t.Error("the whole scene was asked")
		}
		return studioPlan, nil
	})
	text, _, err := chat.ask(t.Context(), request{words: tabletopBrief})
	if err != nil || text == "" {
		t.Fatalf("got %q, %v", text, err)
	}
	saysNone(t, out.String(), "Attempt")
}

// TestARefusedPlanetaryPlanIsSaidAndTheWholeSceneIsTried
//
//	tests: rashSession.ask
//	behaviour: a refused body plan is said as the native world draft and the whole scene follows
//	added: 2026-12-11
func TestARefusedPlanetaryPlanIsSaidAndTheWholeSceneIsTried(t *testing.T) {
	chat, model, _, out := grounded(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if strings.HasPrefix(instruction, arrangeBodiesInstruction) {
			return "no plan", nil
		}
		return badAnswer(t), nil
	})
	_, _, err := chat.ask(t.Context(), request{words: planetBrief})
	var given refusal
	if !errors.As(err, &given) {
		t.Fatalf("got %v", err)
	}
	saysAll(t, out.String(), "Composing native world bodies",
		"native world draft", "Attempt 1")
	saysAll(t, err.Error(), "native world draft")
}

// TestAValidPlanetaryPlanIsReturnedWithoutTheWholeScene
//
//	tests: rashSession.ask
//	behaviour: a body plan the reader accepts is the answer and no whole-scene attempt is made
//	added: 2026-12-11
//	anti-test of: TestARefusedPlanetaryPlanIsSaidAndTheWholeSceneIsTried
func TestAValidPlanetaryPlanIsReturnedWithoutTheWholeScene(t *testing.T) {
	// An ask that discarded the plan and went on to the whole scene
	// passes the positive, whose plans are bad, and fails here.
	chat, model, _, out := grounded(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if !strings.HasPrefix(instruction, arrangeBodiesInstruction) {
			t.Error("the whole scene was asked")
		}
		return bodiesPlan, nil
	})
	text, _, err := chat.ask(t.Context(), request{words: planetBrief})
	if err != nil || !strings.Contains(text, "template: sol") {
		t.Fatalf("got %q, %v", text, err)
	}
	saysNone(t, out.String(), "Attempt")
}

// TestAModelFailureEndsTheWholeSceneAtOnce
//
//	tests: rashSession.ask
//	behaviour: a model that fails is not asked again and its error is the answer
//	added: 2026-12-11
func TestAModelFailureEndsTheWholeSceneAtOnce(t *testing.T) {
	chat, model, _, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return("", errors.New(modelDown)).Times(1)
	_, _, err := chat.ask(t.Context(), request{words: "a clay ball"})
	if err == nil || err.Error() != modelDown {
		t.Fatalf("got %v", err)
	}
	saysNone(t, out.String(), "Attempt")
}

// TestAnInvalidAnswerIsSentBackAndTheNextAnswerIsTaken
//
//	tests: rashSession.ask
//	behaviour: a refused answer is retried and the next good answer is the result
//	added: 2026-12-11
//	anti-test of: TestAModelFailureEndsTheWholeSceneAtOnce
func TestAnInvalidAnswerIsSentBackAndTheNextAnswerIsTaken(t *testing.T) {
	// An ask that stopped at the first problem of any kind passes the
	// positive and fails here.
	chat, model, _, out := opened(t)
	calls := 0
	answersBy(model, func(string, string) (string, error) {
		calls++
		if calls == 1 {
			return badAnswer(t), nil
		}
		return goodAnswer(t, nil), nil
	})
	text, _, err := chat.ask(t.Context(), request{words: "a clay ball"})
	if err != nil || text == "" || calls != 2 {
		t.Fatalf("got %q, %v after %d calls", text, err, calls)
	}
	saysAll(t, out.String(), "Attempt 1", "Attempt 2")
}

// TestARefusedLetteringPlanIsJoinedToTheRefusal
//
//	tests: rashSession.ask
//	behaviour: after three bad answers a refused lettering plan is part of the refusal
//	added: 2026-12-11
func TestARefusedLetteringPlanIsJoinedToTheRefusal(t *testing.T) {
	chat, model, _, out := opened(t)
	lettering := mocks.NewMockModeller(gomock.NewController(t))
	chat.letteringModel = lettering
	answersBy(model, func(string, string) (string, error) {
		return badAnswer(t), nil
	})
	answersBy(lettering, func(string, string) (string, error) {
		return "no plan", nil
	})
	_, _, err := chat.ask(t.Context(), request{words: lettersBrief})
	var given refusal
	if !errors.As(err, &given) || given.attempts != rashAttempts+1 {
		t.Fatalf("got %v", err)
	}
	saysAll(t, err.Error(), "local lettering plan")
	saysAll(t, out.String(), "Trying one bounded local lettering plan.")
}

// TestAGoodLetteringPlanAnswersAfterThreeBadAnswers
//
//	tests: rashSession.ask
//	behaviour: after three bad answers a lettering plan the reader accepts is the answer
//	added: 2026-12-11
//	anti-test of: TestARefusedLetteringPlanIsJoinedToTheRefusal
func TestAGoodLetteringPlanAnswersAfterThreeBadAnswers(t *testing.T) {
	// An ask that kept the lettering plan's refusal whatever it was
	// passes the positive and fails here.
	chat, model, _, _ := opened(t)
	lettering := mocks.NewMockModeller(gomock.NewController(t))
	chat.letteringModel = lettering
	answersBy(model, func(string, string) (string, error) {
		return badAnswer(t), nil
	})
	answersBy(lettering, func(string, string) (string, error) {
		return plannedLettering, nil
	})
	text, _, err := chat.ask(t.Context(), request{words: lettersBrief})
	if err != nil || text == "" {
		t.Fatalf("got %q, %v", text, err)
	}
}

// TestARefusedWorldDraftIsJoinedToTheRefusal
//
//	tests: rashSession.ask
//	behaviour: after three bad answers a refused world draft is part of the refusal
//	added: 2026-12-11
func TestARefusedWorldDraftIsJoinedToTheRefusal(t *testing.T) {
	chat, model, _, out := grounded(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if strings.HasPrefix(instruction, worldDraftRules) {
			return "no draft", nil
		}
		return badAnswer(t), nil
	})
	_, _, err := chat.ask(t.Context(), request{words: skyBrief})
	var given refusal
	if !errors.As(err, &given) || given.attempts != rashAttempts+1 {
		t.Fatalf("got %v", err)
	}
	saysAll(t, err.Error(), "local world draft")
	saysAll(t, out.String(), "Trying a local set and world draft")
}

// TestAGoodWorldDraftAnswersAfterThreeBadAnswers
//
//	tests: rashSession.ask
//	behaviour: after three bad answers a world draft the reader accepts is the answer
//	added: 2026-12-11
//	anti-test of: TestARefusedWorldDraftIsJoinedToTheRefusal
func TestAGoodWorldDraftAnswersAfterThreeBadAnswers(t *testing.T) {
	// An ask that gave up after the whole-scene attempts passes the
	// positive and fails here.
	chat, model, _, _ := grounded(t)
	answersBy(model, func(instruction, _ string) (string, error) {
		if strings.HasPrefix(instruction, worldDraftRules) {
			return worldDraft, nil
		}
		return badAnswer(t), nil
	})
	text, _, err := chat.ask(t.Context(), request{words: skyBrief})
	if err != nil || text == "" {
		t.Fatalf("got %q, %v", text, err)
	}
}

// TestAStandaloneServerThatDoesNotAnswerIsSaidByItsAddress
//
//	tests: rashSession.ready
//	behaviour: a standalone local server that does not answer is refused naming its endpoint
//	added: 2026-12-11
func TestAStandaloneServerThatDoesNotAnswerIsSaidByItsAddress(t *testing.T) {
	chat, _, _, _ := opened(t)
	readier := mocks.NewMockReadier(gomock.NewController(t))
	readier.EXPECT().Answers(gomock.Any(), "http://127.0.0.1:1").Return(false)
	chat.readier = readier
	chat.target = rashTarget{standalone: true, endpoint: "http://127.0.0.1:1"}
	err := chat.ready(t.Context())
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("got %v", err)
	}
}

// TestAStandaloneServerThatAnswersIsReady
//
//	tests: rashSession.ready
//	behaviour: a standalone local server that answers is ready and nothing else is run
//	added: 2026-12-11
//	anti-test of: TestAStandaloneServerThatDoesNotAnswerIsSaidByItsAddress
func TestAStandaloneServerThatAnswersIsReady(t *testing.T) {
	// A ready that refused every standalone target passes the positive
	// and fails here.
	chat, _, _, _ := opened(t)
	readier := mocks.NewMockReadier(gomock.NewController(t))
	readier.EXPECT().Answers(gomock.Any(), "http://127.0.0.1:1").Return(true)
	chat.readier = readier
	chat.target = rashTarget{standalone: true, endpoint: "http://127.0.0.1:1"}
	if err := chat.ready(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// handleCase is one way a request ends badly, and what handle says.
type handleCase struct {
	name    string
	words   string
	prepare func(chat *rashSession, model *mocks.MockModeller,
		drawer *mocks.MockDrawer)
	says string
}

// TestHandleReportsEachWayARequestFails
//
//	tests: rashSession.handle
//	behaviour: a voxel, model, queue, draw, picture or save failure is said, and a queue is no failure
//	added: 2026-12-11
func TestHandleReportsEachWayARequestFails(t *testing.T) {
	good := func(model *mocks.MockModeller) {
		answersBy(model, func(string, string) (string, error) {
			return goodAnswer(t, nil), nil
		})
	}
	for _, item := range []handleCase{
		{"voxels", voxelBrief, func(chat *rashSession,
			model *mocks.MockModeller, _ *mocks.MockDrawer) {
			answersBy(model, func(string, string) (string, error) {
				return "", errors.New(modelDown)
			})
		}, "rash: " + modelDown},
		{"model", "a clay ball", func(chat *rashSession,
			model *mocks.MockModeller, _ *mocks.MockDrawer) {
			answersBy(model, func(string, string) (string, error) {
				return "", errors.New(modelDown)
			})
		}, "rash: " + modelDown},
		{"draw", "a clay ball", func(chat *rashSession,
			model *mocks.MockModeller, drawer *mocks.MockDrawer) {
			good(model)
			drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(errors.New("no gpu"))
		}, "rash: no gpu"},
		{"save", "a clay ball", func(chat *rashSession,
			model *mocks.MockModeller, _ *mocks.MockDrawer) {
			good(model)
			chat.renders = filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(chat.renders, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "not a directory"},
	} {
		t.Run(item.name, func(t *testing.T) {
			chat, model, drawer, out := opened(t)
			item.prepare(&chat, model, drawer)
			err := chat.handle(t.Context(), request{words: item.words})
			if err == nil {
				t.Fatal("no error")
			}
			saysAll(t, out.String()+err.Error(), item.says)
		})
	}
	chat, model, drawer, out := opened(t)
	good(model)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(queuedPreview{receipt: renderReceipt{Sequence: 7}})
	if err := chat.handle(t.Context(), request{words: "a clay ball"}); err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.String(), "Azazel job 7", "no omissions")
}

// TestHandleSaysItCannotShowAPictureItDrew
//
//	tests: rashSession.handle
//	behaviour: a picture that cannot be shown is an error even though it was drawn
//	added: 2026-12-11
func TestHandleSaysItCannotShowAPictureItDrew(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	writer := NewMockWriter(gomock.NewController(t))
	writer.EXPECT().Write(gomock.Any()).Return(0, errors.New("pipe")).
		AnyTimes()
	chat.out = writer
	err := chat.handle(t.Context(), request{words: "a clay ball"})
	if err == nil || err.Error() != "pipe" {
		t.Fatalf("got %v", err)
	}
}

// TestHandleDrawsAGoodAnswerAndSaysThePicture
//
//	tests: rashSession.handle
//	behaviour: a good answer is saved, drawn, shown by its path and its omissions are said
//	added: 2026-12-11
//	anti-test of: TestHandleReportsEachWayARequestFails
func TestHandleDrawsAGoodAnswerAndSaysThePicture(t *testing.T) {
	// A handle that reported an error for every request passes the
	// positive's failures and fails here.
	chat, model, drawer, out := opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	if err := chat.handle(t.Context(), request{words: "a clay ball"}); err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.String(), pictureName, "no omissions")
	saysNone(t, out.String(), "rash:")
}

// TestHandleSaysItCannotShowAPictureItDrewWhenTheOutputIsGood
//
//	tests: rashSession.handle
//	behaviour: a picture drawn to a working output is shown and handle returns nil
//	added: 2026-12-11
//	anti-test of: TestHandleSaysItCannotShowAPictureItDrew
func TestHandleSaysItCannotShowAPictureItDrewWhenTheOutputIsGood(
	t *testing.T) {
	// A handle that returned an error for every picture it showed passes
	// the positive, whose output fails, and fails here, where it works.
	chat, model, drawer, out := opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	if err := chat.handle(t.Context(), request{words: "a clay ball"}); err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.String(), setFileName[:4])
}

// TestSaveSaysEachFileFailureAndWritesNothingMore
//
//	tests: rashSession.save
//	behaviour: a folder, a temporary folder or a file that cannot be made is the error given
//	added: 2026-12-11
func TestSaveSaysEachFileFailureAndWritesNothingMore(t *testing.T) {
	fault := errors.New("disk")
	for _, stage := range []string{"folder", "temporary", "file"} {
		t.Run(stage, func(t *testing.T) {
			chat, _, _, _ := opened(t)
			system := onFiles(t)
			ok := func(call *gomock.Call, failing bool) {
				if failing {
					call.Return(fault)
				} else {
					call.Return(nil)
				}
			}
			ok(system.EXPECT().MkdirAll(gomock.Any(), gomock.Any()),
				stage == "folder")
			if stage != "folder" {
				made := system.EXPECT().MkdirTemp(gomock.Any(), gomock.Any())
				if stage == "temporary" {
					made.Return("", fault)
				} else {
					made.Return("/srv/frames/one", nil)
					ok(system.EXPECT().WriteFile("/srv/frames/one/"+
						setFileName, gomock.Any(), gomock.Any()), true)
				}
			}
			path, err := chat.save("text")
			if !errors.Is(err, fault) || path != "" {
				t.Fatalf("got %q, %v", path, err)
			}
		})
	}
}

// TestSaveWritesTheSetInANewDatedFolder
//
//	tests: rashSession.save
//	behaviour: a set is written as rash.yaml in a new dated folder under the renders frames
//	added: 2026-12-11
//	anti-test of: TestSaveSaysEachFileFailureAndWritesNothingMore
func TestSaveWritesTheSetInANewDatedFolder(t *testing.T) {
	// A save that returned an error whatever the disk said passes the
	// positive and fails here.
	chat, _, _, _ := opened(t)
	path, err := chat.save("text")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "text" ||
		!strings.HasPrefix(path, filepath.Join(chat.renders, stillsName)) {
		t.Fatalf("got %q, %q, %v", path, raw, err)
	}
}

// TestSketchStopsWhereItCannotGoOn
//
//	tests: rashSession.sketch
//	behaviour: an unready server, an unwritable folder or output, or a failed landscape plan ends it
//	added: 2026-12-11
func TestSketchStopsWhereItCannotGoOn(t *testing.T) {
	chat, _, _, _ := opened(t)
	readier := mocks.NewMockReadier(gomock.NewController(t))
	readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
	chat.readier = readier
	chat.target = rashTarget{standalone: true, endpoint: "http://127.0.0.1:1"}
	err := chat.sketch(t.Context(), request{words: "a clay ball"}, nil)
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("not ready: %v", err)
	}
	chat, model, _, _ := opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	writer := NewMockWriter(gomock.NewController(t))
	writer.EXPECT().Write(gomock.Any()).Return(0, errors.New("pipe")).
		AnyTimes()
	err = chat.sketch(t.Context(), request{words: "a clay ball"}, writer)
	if err == nil || err.Error() != "pipe" {
		t.Fatalf("output: %v", err)
	}
	chat, model, _, _ = opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	chat.renders = filepath.Join(t.TempDir(), "file")
	if err = os.WriteFile(chat.renders, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err = chat.sketch(t.Context(), request{words: "a clay ball"}, nil)
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("folder: %v", err)
	}
	chat, model, _, _ = grounded(t)
	answersBy(model, func(string, string) (string, error) {
		return "", errors.New(modelDown)
	})
	err = chat.sketch(t.Context(), request{words: landscapeBrief(t, chat)}, nil)
	if err == nil || err.Error() != modelDown {
		t.Fatalf("landscape: %v", err)
	}
}

// landscapeBrief is a sky brief that names one native kind, so the
// landscape planner is offered it.
func landscapeBrief(t *testing.T, chat rashSession) string {
	t.Helper()
	for _, name := range manufacture.KindNames() {
		brief := skyBrief + " with a " + strings.ReplaceAll(name, "-", " ")
		if len(chat.landscapeOffer(request{words: brief})) != 0 {
			return brief
		}
	}
	t.Fatal("no native kind can be offered to the landscape planner")
	return ""
}

// TestSketchSaysThePathAndThePreviewWhenAllGoesWell
//
//	tests: rashSession.sketch
//	behaviour: a good answer is saved, its path written to the output and its preview said
//	added: 2026-12-11
//	anti-test of: TestSketchStopsWhereItCannotGoOn
func TestSketchSaysThePathAndThePreviewWhenAllGoesWell(t *testing.T) {
	// A sketch that returned the first error of any kind, as the
	// positive's cases do, and so never reached the preview, passes the
	// positive and fails here.
	chat, model, drawer, out := opened(t)
	answersBy(model, func(string, string) (string, error) {
		return goodAnswer(t, nil), nil
	})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	var path strings.Builder
	err := chat.sketch(t.Context(), request{words: "a clay ball"}, &path)
	if err != nil {
		t.Fatal(err)
	}
	saysAll(t, path.String(), setFileName)
	saysAll(t, out.String(), "Preview", pictureName)
}

// TestPromptsAnswerAToolLineWithoutAskingTheModel
//
//	tests: rashSession.prompts
//	behaviour: a tools line is answered by the tool command and the model is never asked
//	added: 2026-12-11
func TestPromptsAnswerAToolLineWithoutAskingTheModel(t *testing.T) {
	chat, _, _, out := opened(t)
	lines := []string{"tools one two three", "exit"}
	chat.prompts(t.Context(), func(string) (string, error) {
		line := lines[0]
		lines = lines[1:]
		return line, nil
	}, "> ")
	saysAll(t, out.String(), "tool")
}

// TestPromptsAskTheModelForAnOrdinaryLine
//
//	tests: rashSession.prompts
//	behaviour: an ordinary line is sent to the model and drawn
//	added: 2026-12-11
//	anti-test of: TestPromptsAnswerAToolLineWithoutAskingTheModel
func TestPromptsAskTheModelForAnOrdinaryLine(t *testing.T) {
	// A prompt that took every line for a tool command passes the
	// positive and fails here, where the model must be asked once.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil).Times(1)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	lines := []string{"a clay ball", "exit"}
	chat.prompts(t.Context(), func(string) (string, error) {
		line := lines[0]
		lines = lines[1:]
		return line, nil
	}, "> ")
	saysAll(t, out.String(), pictureName)
}

// unsetRenders takes the renders variable out of the environment for
// the test, and puts back what was there at its end.
func unsetRenders(t *testing.T) {
	t.Helper()
	t.Setenv(renderHomeVariable, "")
	if err := os.Unsetenv(renderHomeVariable); err != nil {
		t.Fatal(err)
	}
}

// rashHere is a handler context whose output and errors share one buffer,
// in a checkout with the set schema and a settings file.
func rashHere(t *testing.T, settings string,
	input string) (*shell, interp.HandlerContext, *strings.Builder) {
	t.Helper()
	root := t.TempDir()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	put(t, root, "settings", settings+"\nrenders "+t.TempDir()+"\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "settings"))
	unsetRenders(t)
	t.Setenv(openAIKey, "fixture-key")
	var out strings.Builder
	here := interp.HandlerContext{Dir: root, Stdout: &out, Stderr: &out,
		Stdin: strings.NewReader(input)}
	return &shell{root: root}, here, &out
}

// TestRashStopsBeforeASessionWhereTheOptionsOrTheMachineryAnswer
//
//	tests: shell.rash
//	behaviour: a bad option, a tools line or an engine request is answered without opening a session
//	added: 2026-12-11
func TestRashStopsBeforeASessionWhereTheOptionsOrTheMachineryAnswer(
	t *testing.T) {
	inside, here, out := rashHere(t, "rash-local-endpoint http://127.0.0.1:1",
		"")
	if err := inside.rash(t.Context(), here, []string{"--provider"}); err == nil {
		t.Error("a provider without a name was taken")
	}
	out.Reset()
	if err := inside.rash(t.Context(), here, []string{"tools"}); err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.String(), "No MCP servers configured")
	err := inside.rash(t.Context(), here, []string{"design a new engine"})
	if err == nil || !strings.Contains(err.Error()+out.String(),
		"choose an engine family") {
		t.Fatalf("got %v", err)
	}
	out.Reset()
	err = inside.rash(t.Context(), here, []string{"list gadget families"})
	if err != nil || !strings.Contains(out.String(), "reciprocating engine") {
		t.Fatalf("got %v, %q", err, out)
	}
}

// TestRashOpensASessionForARequestNothingBeforeItTakes
//
//	tests: shell.rash
//	behaviour: a plain request reaches the session, which fails here on a missing schema
//	added: 2026-12-11
//	anti-test of: TestRashStopsBeforeASessionWhereTheOptionsOrTheMachineryAnswer
func TestRashOpensASessionForARequestNothingBeforeItTakes(t *testing.T) {
	// A rash that answered every request in its options step passes the
	// positive and fails here, where the session must be reached.
	inside, here, out := rashHere(t, "rash-openai-model fixture", "")
	inside.root = t.TempDir()
	err := inside.rash(t.Context(), here, []string{"--provider", "openai",
		"a clay ball"})
	if err == nil || !strings.Contains(out.String(), "no set schema") {
		t.Fatalf("got %v, %q", err, out)
	}
}

// TestACloudRashThatFailsExitsFailedAndAPromptGoesOn
//
//	tests: shell.authorRash
//	behaviour: a failed one-shot exits with the failed status and a failed prompt line does not end the prompt
//	added: 2026-12-11
func TestACloudRashThatFailsExitsFailedAndAPromptGoesOn(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inside, here, _ := rashHere(t, "rash-openai-model fixture", "")
	err := inside.rash(ctx, here, []string{"--provider=openai", "a clay ball"})
	if err != interp.ExitStatus(statusFailed) {
		t.Fatalf("got %v", err)
	}
	inside, here, out := rashHere(t, "rash-openai-model fixture",
		"a clay ball\nexit\n")
	err = inside.rash(ctx, here, []string{"--provider=openai"})
	if err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.String(), "rash:")
}

// TestACloudRashThatIsAnsweredDrawsAndExitsClean
//
//	tests: shell.authorRash
//	behaviour: a one-shot cloud request the model answers is drawn and the command succeeds
//	added: 2026-12-11
//	anti-test of: TestACloudRashThatFailsExitsFailedAndAPromptGoesOn
func TestACloudRashThatIsAnsweredDrawsAndExitsClean(t *testing.T) {
	// An authorRash that exited failed whatever happened passes the
	// positive and fails here, where the request succeeds.
	inside, here, out := rashHere(t, "rash-openai-model fixture", "")
	control := gomock.NewController(t)
	model := mocks.NewMockModeller(control)
	drawer := mocks.NewMockDrawer(control)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, []string{}), nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	serving(t, model)
	inside.drawer = drawer
	err := inside.rash(t.Context(), here, []string{"--provider=openai",
		"a clay ball"})
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	saysAll(t, out.String(), pictureName)
	saysNone(t, out.String(), "rash:")
}

// TestOpeningARashRefusesWhatItCannotSetUp
//
//	tests: shell.openRash
//	behaviour: bad settings, an unset native adapter, a schema fault or a relative renders path is refused
//	added: 2026-12-11
func TestOpeningARashRefusesWhatItCannotSetUp(t *testing.T) {
	inside, here, _ := rashHere(t, "nonsense 1", "")
	if _, _, err := inside.openRash(here, rashOpenAI); err == nil {
		t.Error("bad settings were taken")
	}
	inside, here, _ = rashHere(t, "rash-openai-model fixture", "")
	if _, _, err := inside.openRash(here, rashMLX); err == nil ||
		!strings.Contains(err.Error(), "--provider mlx needs") {
		t.Errorf("native adapter: %v", err)
	}
	t.Setenv(renderHomeVariable, "relative")
	if _, _, err := inside.openRash(here, rashOpenAI); err == nil ||
		!strings.Contains(err.Error(), renderHomeVariable) {
		t.Errorf("relative renders: %v", err)
	}
	unsetRenders(t)
	for _, stage := range []string{"source", "compact", "ground"} {
		book := NewMockschemaBook(gomock.NewController(t))
		was := schemas
		schemas = book
		t.Cleanup(func() { schemas = was })
		fault := errors.New(stage)
		source := book.EXPECT().Source(gomock.Any())
		if stage == "source" {
			source.Return(nil, fault)
		} else {
			source.Return([]byte("{}"), nil)
			compact := book.EXPECT().Compact(gomock.Any())
			if stage == "compact" {
				compact.Return(nil, fault)
			} else {
				compact.Return([]byte("{}"), nil)
				book.EXPECT().Ground(gomock.Any()).Return(nil, fault)
			}
		}
		inside, here, _ = rashHere(t, "rash-local-endpoint http://127.0.0.1:1", "")
		if _, _, err := inside.openRash(here, rashLocal); !errors.Is(err, fault) {
			t.Errorf("%s: %v", stage, err)
		}
	}
}

// TestOpeningARashGivesASessionForTheSelectedModel
//
//	tests: shell.openRash
//	behaviour: good settings give a session on the configured cloud model and its name
//	added: 2026-12-11
//	anti-test of: TestOpeningARashRefusesWhatItCannotSetUp
func TestOpeningARashGivesASessionForTheSelectedModel(t *testing.T) {
	// An openRash that refused every provider passes the positive and
	// fails here.
	inside, here, _ := rashHere(t, "rash-openai-model fixture", "")
	chat, name, err := inside.openRash(here, rashOpenAI)
	if err != nil || name != "fixture" || !chat.target.remote() {
		t.Fatalf("got %q, %v", name, err)
	}
}

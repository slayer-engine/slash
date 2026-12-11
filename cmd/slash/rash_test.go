package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
	yaml "gopkg.in/yaml.v3"
)

// tinyPicture stands in for a drawn PNG.
var tinyPicture = []byte("\x89PNG fixture")

// answerJSON is the model's answer: the set as JSON, and what it left
// out.
func answerJSON(t *testing.T, set map[string]any, cannot []string) string {
	t.Helper()
	raw, err := json.Marshal(rashReply{Set: set, Cannot: cannot})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// clayBall is the golden clay ball as a mapping.
func clayBall(t *testing.T) map[string]any {
	t.Helper()
	var set map[string]any
	if err := yaml.Unmarshal(sets.ClayBall(), &set); err != nil {
		t.Fatal(err)
	}
	return set
}

// goodAnswer is a set the reader accepts.
func goodAnswer(t *testing.T, cannot []string) string {
	return answerJSON(t, clayBall(t), cannot)
}

// badAnswer is a set the reader refuses.
func badAnswer(t *testing.T) string {
	return answerJSON(t, map[string]any{"nonsense": 1}, nil)
}

// clayStanza is the clay ball's sphere, as a stanza to be kept.
func clayStanza(radius float64) map[string]any {
	return map[string]any{"clay ball": map[string]any{
		"material": "clay", "middle": []any{0.0, 0.0, 0.0},
		"radius": radius, "source": "eye"}}
}

// opened is a session with mocks, writing into the buffer.
func opened(t *testing.T) (rashSession, *mocks.MockModeller,
	*mocks.MockDrawer, *bytes.Buffer) {
	t.Helper()
	control := gomock.NewController(t)
	model := mocks.NewMockModeller(control)
	drawer := mocks.NewMockDrawer(control)
	var out bytes.Buffer
	return rashSession{model: model, drawer: drawer, readier: alwaysUp{},
		instruction: "instruction", renders: t.TempDir(), out: &out,
		now: fixedNow}, model, drawer, &out
}

// alwaysUp is a Readier whose server always answers and whose hook must
// never be run.
type alwaysUp struct{}

// Answers says the server answers.
func (alwaysUp) Answers(context.Context, string) bool { return true }

// RunHook fails: a server that answers needs no hook.
func (alwaysUp) RunHook(context.Context, string, int, string,
	string) error {
	return errors.New("a hook was run for a server that answers")
}

// fixedNow is the day the tests are set on.
func fixedNow() time.Time {
	return time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
}

// paints makes the mock drawer write a picture where it is asked to, and
// records the set path it was given.
func paints(t *testing.T, drawer *mocks.MockDrawer, setPath *string) {
	t.Helper()
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, given, picture string) error {
			*setPath = given
			return os.WriteFile(picture, tinyPicture, fileMode)
		})
}

func TestRashDrawsAGoodAnswerAndSaysWhatItLeftOut(t *testing.T) {
	chat, model, drawer, out := opened(t)
	var asked string
	model.EXPECT().Complete(gomock.Any(), "instruction", gomock.Any()).
		DoAndReturn(func(_ context.Context, _, text string) (string, error) {
			asked = text
			return goodAnswer(t, []string{"speed is not drawn"}), nil
		})
	var setPath string
	paints(t, drawer, &setPath)
	err := chat.handle(t.Context(), request{words: "a clay ball at 8 knots"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "a clay ball at 8 knots") {
		t.Errorf("the request words were not sent:\n%s", asked)
	}
	folder := filepath.Base(filepath.Dir(setPath))
	if !strings.HasPrefix(folder, "2026-11-30-rash-") {
		t.Errorf("folder %q is not named by date and rash", folder)
	}
	if _, err = os.Stat(setPath); err != nil {
		t.Errorf("the set is not saved beside the frame: %v", err)
	}
	for _, want := range []string{pictureName, "The model reported these omissions:",
		"  - speed is not drawn"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRashSaysWhenNothingWasLeftOut(t *testing.T) {
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "The model reported no omissions.") {
		t.Errorf("no plain statement of an empty list:\n%s", out.String())
	}
	if strings.Contains(out.String(), "The model reported these omissions:") {
		t.Errorf("an empty list was printed as a list:\n%s", out.String())
	}
}

func TestRashSendsTheReadersErrorBack(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	_, _, refusalError := chat.check(badAnswer(t), request{})
	if refusalError == nil {
		t.Fatal("the reader accepted a set of nonsense")
	}
	var second string
	gomock.InOrder(
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(badAnswer(t), nil),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _, asked string) (string,
				error) {
				second = asked
				return goodAnswer(t, nil), nil
			}))
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second, refusalError.Error()) {
		t.Errorf("the second request lacks the reader's exact error:\n%s",
			second)
	}
}

func TestRashGivesUpAtTheLimitAndDrawsNothing(t *testing.T) {
	chat, model, _, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(badAnswer(t), nil).Times(rashAttempts)
	err := chat.handle(t.Context(), request{words: "a ball"})
	if _, refused := err.(refusal); !refused {
		t.Fatalf("got %v, want a refusal", err)
	}
	for _, want := range []string{"refused after 3 tries", "The last set:",
		"nonsense"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	entries, _ := os.ReadDir(filepath.Join(chat.renders, stillsName))
	if len(entries) != nothing {
		t.Errorf("a refused set left %d folders", len(entries))
	}
}

func TestRashKeepsAGivenStanza(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	var asked string
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, text string) (string, error) {
			asked = text
			return goodAnswer(t, nil), nil
		})
	var setPath string
	paints(t, drawer, &setPath)
	given := request{words: "at dawn", given: clayStanza(1)}
	if err := chat.handle(t.Context(), given); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "do not change it") ||
		!strings.Contains(asked, "radius: 1") {
		t.Errorf("the model was not given the stanza as fixed:\n%s", asked)
	}
}

func TestRashRefusesAnAnswerThatAltersTheStanza(t *testing.T) {
	chat, model, _, out := opened(t)
	var again string
	gomock.InOrder(
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(goodAnswer(t, nil), nil),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _, text string) (string,
				error) {
				again = text
				return goodAnswer(t, nil), nil
			}),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(goodAnswer(t, nil), nil))
	err := chat.handle(t.Context(), request{given: clayStanza(2)})
	if _, refused := err.(refusal); !refused {
		t.Fatalf("got %v, want a refusal", err)
	}
	if !strings.Contains(again, "must come back unchanged") ||
		!strings.Contains(again, "was given as") {
		t.Errorf("the difference was not sent back:\n%s", again)
	}
	if !strings.Contains(out.String(), "refused after 3 tries") {
		t.Errorf("no refusal printed:\n%s", out.String())
	}
}

func TestRashPromptReadsUntilAnEmptyLineAndExit(t *testing.T) {
	chat, model, drawer, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	lines := []string{"a ball", exitWord, "never read"}
	var prompts []string
	read := func(prompt string) (string, error) {
		prompts = append(prompts, prompt)
		line := lines[0]
		lines = lines[1:]
		return line, nil
	}
	chat.prompts(t.Context(), read, "rash (m)> ")
	if len(prompts) != 2 || prompts[0] != "rash (m)> " {
		t.Errorf("prompts were %q", prompts)
	}
}

func TestRashPromptRefusesAWordSplitStanzaWithTheHint(t *testing.T) {
	chat, _, _, out := opened(t)
	lines := []string{"orca: kind: orca pose: spyhop", ""}
	read := func(string) (string, error) {
		line := lines[0]
		lines = lines[1:]
		return line, nil
	}
	chat.prompts(t.Context(), read, "rash> ")
	if !strings.Contains(out.String(), "quote it") {
		t.Errorf("no hint:\n%s", out.String())
	}
}

func TestInstructionTellsTheModelASpeedIsTheWake(t *testing.T) {
	text := instructionFor([]byte(`{"type":"object"}`),
		[]string{"alfa-hero", "orca"}, string(sets.ClayBall()))
	for _, want := range []string{"Speed is not motion",
		"surface-wake", "m/s", "0.5144", "alfa-hero, orca",
		`{"type":"object"}`, "radius: 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("instruction lacks %q", want)
		}
	}
	if strings.Contains(text, "speed is not drawn") {
		t.Error("instruction tells the model speed cannot be drawn")
	}
}

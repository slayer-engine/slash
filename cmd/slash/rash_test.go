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

// TestRashSaysTheDrawersFailureAndLeavesOutTheOmissions
//
//	tests: rashSession.handle
//	behaviour: a drawer that fails gives its error, said with the rash prefix, and no omission list
//	added: 2026-12-11
//	anti-test of: TestRashDrawsAGoodAnswerAndSaysWhatItLeftOut
func TestRashSaysTheDrawersFailureAndLeavesOutTheOmissions(t *testing.T) {
	// A session that ignored the drawer's error passes the positive, whose
	// drawer paints, and lists the omissions of a picture never drawn here.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, []string{"speed is not drawn"}), nil)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errors.New("no gpu"))
	err := chat.handle(t.Context(), request{words: "a ball"})
	if err == nil || !strings.Contains(out.String(), "rash: no gpu") ||
		strings.Contains(out.String(), "omissions") {
		t.Errorf("got %v:\n%s", err, out.String())
	}
}

// TestRashDrawsAGoodAnswerAndSaysWhatItLeftOut
//
//	tests: rashSession.handle
//	behaviour: a good answer is sent the words, saved in a dated folder, drawn and its omissions listed
//	added: 2026-12-09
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

// TestRashListsEveryOmissionOnItsOwnLine
//
//	tests: rashSession.handle
//	behaviour: two omissions are each listed and the plain statement of none is not made
//	added: 2026-12-11
//	anti-test of: TestRashSaysWhenNothingWasLeftOut
func TestRashListsEveryOmissionOnItsOwnLine(t *testing.T) {
	// A session that always said there were no omissions passes the
	// positive, whose list is empty, and lists nothing here.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, []string{"speed is not drawn", "wind is not drawn"}), nil)
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
	wants(t, out.String(), "  - speed is not drawn\n", "  - wind is not drawn\n")
	if strings.Contains(out.String(), "reported no omissions") {
		t.Errorf("said there were none:\n%s", out.String())
	}
}

// TestRashSaysWhenNothingWasLeftOut
//
//	tests: rashSession.handle
//	behaviour: an answer that left nothing out says so plainly and prints no list
//	added: 2026-12-09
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

// TestRashAsksOnceWhenTheFirstAnswerIsAccepted
//
//	tests: rashSession.handle
//	behaviour: an answer the reader accepts is the only one asked for
//	added: 2026-12-11
//	anti-test of: TestRashSendsTheReadersErrorBack
func TestRashAsksOnceWhenTheFirstAnswerIsAccepted(t *testing.T) {
	// A session that always asked a second time passes the positive, which
	// needs two answers, and makes a second call the mock refuses here.
	chat, model, drawer, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
}

// TestRashSendsTheReadersErrorBack
//
//	tests: rashSession.handle, rashSession.check
//	behaviour: a refused set is asked again with the reader's exact error and the next answer is drawn
//	added: 2026-12-09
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

// TestRashDrawsAnAnswerThatComesOnTheLastTry
//
//	tests: rashSession.handle
//	behaviour: two refused sets and then a good one are drawn and not refused
//	added: 2026-12-11
//	anti-test of: TestRashGivesUpAtTheLimitAndDrawsNothing
func TestRashDrawsAnAnswerThatComesOnTheLastTry(t *testing.T) {
	// A session that gave up one try early passes the positive, which
	// refuses every try, and gives up on the good third answer here.
	chat, model, drawer, out := opened(t)
	gomock.InOrder(
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(badAnswer(t), nil).Times(rashAttempts-1),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(goodAnswer(t, nil), nil))
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "refused after") {
		t.Errorf("a drawn answer was refused:\n%s", out.String())
	}
}

// TestRashGivesUpAtTheLimitAndDrawsNothing
//
//	tests: rashSession.handle
//	behaviour: after three refused sets the refusal and the last set are said and nothing is saved
//	added: 2026-12-09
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

// TestRashSaysNothingOfAStanzaWhenNoneIsGiven
//
//	tests: rashSession.handle
//	behaviour: a request with no stanza is sent without the words that hold a stanza fixed
//	added: 2026-12-11
//	anti-test of: TestRashKeepsAGivenStanza
func TestRashSaysNothingOfAStanzaWhenNoneIsGiven(t *testing.T) {
	// A session that always told the model to keep a stanza passes the
	// positive, which gives one, and does so here with none.
	chat, model, drawer, _ := opened(t)
	var asked string
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, text string) (string, error) {
			asked = text
			return goodAnswer(t, nil), nil
		})
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "at dawn"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(asked, "do not change it") {
		t.Errorf("the model was told to keep a stanza there was not:\n%s", asked)
	}
}

// TestRashKeepsAGivenStanza
//
//	tests: rashSession.handle
//	behaviour: a given stanza is sent to the model as fixed, with its text
//	added: 2026-12-09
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

// TestRashDrawsAnAnswerThatHoldsTheStanza
//
//	tests: rashSession.handle
//	behaviour: an answer that holds the given stanza unchanged is drawn and not refused
//	added: 2026-12-11
//	anti-test of: TestRashRefusesAnAnswerThatAltersTheStanza
func TestRashDrawsAnAnswerThatHoldsTheStanza(t *testing.T) {
	// A session that refused every answer when a stanza was given passes
	// the positive and refuses a faithful one here.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{given: clayStanza(1)}); err != nil {
		t.Fatalf("got %v:\n%s", err, out.String())
	}
	if setPath == "" || strings.Contains(out.String(), "refused after") {
		t.Errorf("nothing was drawn:\n%s", out.String())
	}
}

// TestRashRefusesAnAnswerThatAltersTheStanza
//
//	tests: rashSession.handle
//	behaviour: an answer that changes the given stanza is sent back with the difference and then refused
//	added: 2026-12-09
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

// TestRashPromptStopsWhenTheInputFails
//
//	tests: rashSession.prompts
//	behaviour: a line that arrives with a read error is not answered and the prompt ends
//	added: 2026-12-11
//	anti-test of: TestRashPromptReadsUntilAnEmptyLineAndExit
func TestRashPromptStopsWhenTheInputFails(t *testing.T) {
	// A prompt that ignored the read error passes the positive, whose reads
	// succeed, and asks the model (which the mock refuses) here.
	chat, _, _, _ := opened(t)
	var reads int
	read := func(string) (string, error) {
		reads++
		return "a ball", errors.New("input closed")
	}
	chat.prompts(t.Context(), read, "rash> ")
	if reads != 1 {
		t.Errorf("read %d times", reads)
	}
}

// TestRashPromptReadsUntilAnEmptyLineAndExit
//
//	tests: rashSession.prompts
//	behaviour: a prompt answers a line, reads the next, and stops at exit without reading on
//	added: 2026-12-09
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

// TestRashPromptGivesNoHintForAPlainDescription
//
//	tests: rashSession.prompts
//	behaviour: a plain description typed at the prompt is drawn and no quoting hint is said
//	added: 2026-12-11
//	anti-test of: TestRashPromptRefusesAWordSplitStanzaWithTheHint
func TestRashPromptGivesNoHintForAPlainDescription(t *testing.T) {
	// A prompt that always said to quote passes the positive and says it
	// here over a request it should have drawn.
	chat, model, drawer, out := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	lines := []string{"a clay ball", ""}
	read := func(string) (string, error) {
		line := lines[0]
		lines = lines[1:]
		return line, nil
	}
	chat.prompts(t.Context(), read, "rash> ")
	if setPath == "" || strings.Contains(out.String(), "quote it") {
		t.Errorf("drawn %q:\n%s", setPath, out.String())
	}
}

// TestRashPromptRefusesAWordSplitStanzaWithTheHint
//
//	tests: rashSession.prompts
//	behaviour: a stanza typed with its words split is refused with a hint to quote it
//	added: 2026-12-09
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

// TestInstructionNamesTheKindsItIsGiven
//
//	tests: instructionFor
//	behaviour: the instruction lists the kinds it is given and no others
//	added: 2026-12-11
//	anti-test of: TestInstructionTellsTheModelASpeedIsTheWake
func TestInstructionNamesTheKindsItIsGiven(t *testing.T) {
	// An instruction that named a fixed list of kinds passes the positive,
	// whose kinds are that list, and names them here.
	text := instructionFor([]byte(`{"type":"object"}`),
		[]string{"zebra", "okapi"}, string(sets.ClayBall()))
	if !strings.Contains(text, "The manufactory's kinds: zebra, okapi") ||
		strings.Contains(text, "kinds: alfa-hero") {
		t.Errorf("the kinds are wrong:\n%s", text)
	}
}

// TestInstructionTellsTheModelASpeedIsTheWake
//
//	tests: instructionFor
//	behaviour: the instruction teaches that speed is a wake, with the schema, kinds and an example
//	added: 2026-12-09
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

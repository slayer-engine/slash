package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// answer is one reply of a model, or the error it fails with.
type answer struct {
	reply string
	err   error
}

// answering serves the shell a generated model that gives the answers in
// order and then the last one again. It does not open a connection.
func answering(t *testing.T, answers ...answer) {
	t.Helper()
	model := mocks.NewMockModeller(gomock.NewController(t))
	var given int
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(context.Context, string, string) (string, error) {
			next := answers[min(given, len(answers)-1)]
			given++
			return next.reply, next.err
		}).AnyTimes()
	serving(t, model)
}

// servingDown serves the shell a model and a readier whose server never
// answers, until the test ends.
func servingDown(t *testing.T) {
	t.Helper()
	control := gomock.NewController(t)
	readier := mocks.NewMockReadier(control)
	readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false).AnyTimes()
	book := NewMockserverBook(control)
	book.EXPECT().Model(gomock.Any()).Return(mocks.NewMockModeller(control)).AnyTimes()
	book.EXPECT().Readier(gomock.Any()).Return(readier).AnyTimes()
	was := servers
	servers = book
	t.Cleanup(func() { servers = was })
}

// shellCheckout is a checkout with the shell, a queue and a model that
// answers the reply, and the shell's streams as buffers.
func shellCheckout(t *testing.T, reply string) (*shell, interp.HandlerContext, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	root := smallCheckout(t)
	mockedFollowup(t, root, reply)
	t.Chdir(root)
	var out, errs bytes.Buffer
	here := interp.HandlerContext{Dir: root, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errs}
	return &shell{root: root}, here, &out, &errs
}

// brokenSettings points SLAYER_CONFIG at a settings file the reader refuses.
func brokenSettings(t *testing.T) {
	t.Helper()
	broken := filepath.Join(t.TempDir(), "settings")
	if err := os.WriteFile(broken, []byte("incoming-days 0\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", broken)
}

// closedOutput is a generated writer that refuses every write.
func closedOutput(t *testing.T) *MockWriter {
	t.Helper()
	closed := NewMockWriter(gomock.NewController(t))
	closed.EXPECT().Write(gomock.Any()).Return(0, errBookRefused).AnyTimes()
	return closed
}

// TestAnInlineEngineDesignRefusedOnceIsAskedAgainAndKept
//
//	tests: shell.sketchGeneratedEngine
//	behaviour: a first reply that is no design is refused aloud and the second is built and printed
//	added: 2026-12-11
func TestAnInlineEngineDesignRefusedOnceIsAskedAgainAndKept(t *testing.T) {
	inside, here, out, errs := shellCheckout(t, "")
	answering(t, answer{reply: "not a design"}, answer{reply: inlineEngineFixture})
	found, err := inside.sketchGeneratedEngine(t.Context(), here, rashLocal, request{words: "design a new 3-cylinder engine"})
	if !found || err != nil {
		t.Fatalf("got %v, %v: %s", found, err, errs)
	}
	wants(t, errs.String(), "Inline engine design 1 refused", "Model design  3 cylinders")
	if _, err := readRenderSource(strings.TrimSpace(out.String())); err != nil {
		t.Fatal(err)
	}
}

// TestAnInlineEngineBriefTheModelOrTheServerFailsIsGivenBack
//
//	tests: shell.sketchGeneratedEngine
//	behaviour: bad settings, a down server, a failed model, bad designs and a wide bore each end it
//	added: 2026-12-11
//	anti-test of: TestAnInlineEngineDesignRefusedOnceIsAskedAgainAndKept
func TestAnInlineEngineBriefTheModelOrTheServerFailsIsGivenBack(t *testing.T) {
	// A route that built whatever the model last said passes the positive
	// test and fails here.
	narrow := strings.Replace(inlineEngineFixture, `"bore_mm":74`, `"bore_mm":60`, 1)
	for _, trial := range []struct {
		name, words string
		prepare     func(t *testing.T)
		message     string
	}{
		{"bad settings", "design a new 3-cylinder engine", brokenSettings, ""},
		{"server down", "design a new 3-cylinder engine", servingDown, "does not answer"},
		{"model fails", "design a new 3-cylinder engine", func(t *testing.T) {
			answering(t, answer{err: errBookRefused})
		}, errBookRefused.Error()},
		{"never a design", "design a new 3-cylinder engine", func(t *testing.T) {
			answering(t, answer{reply: "not a design"})
		}, "could not choose valid inline engine parameters"},
		{"wide bore", "design a new oversquare 3-cylinder engine", func(t *testing.T) {
			answering(t, answer{reply: narrow})
		}, "bore wider than its stroke"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			inside, here, _, _ := shellCheckout(t, "")
			trial.prepare(t)
			found, err := inside.sketchGeneratedEngine(t.Context(), here, rashLocal, request{words: trial.words})
			if !found || err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, %v, want %q", found, err, trial.message)
			}
		})
	}
}

// TestAnInlineEngineDesignIsStagedAndItsPathPrinted
//
//	tests: rashSession.finishInlineEngine
//	behaviour: a checked design is saved with its receipt, its path printed and a preview asked
//	added: 2026-12-11
func TestAnInlineEngineDesignIsStagedAndItsPathPrinted(t *testing.T) {
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, drawer, _ := opened(t)
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var out bytes.Buffer
	origin := inlineEngineOrigin{Request: "words", Model: "model", RawReply: inlineEngineFixture, Design: design}
	if err := chat.finishInlineEngine(t.Context(), interp.HandlerContext{Stdout: &out}, origin); err != nil {
		t.Fatal(err)
	}
	if _, err := readRenderSource(strings.TrimSpace(out.String())); err != nil {
		t.Fatal(err)
	}
}

// TestAnInlineEngineThatFailsItsCheckOrCannotBeWrittenOrPrintedIsGivenBack
//
//	tests: rashSession.finishInlineEngine
//	behaviour: a design the native check refuses, each disk refusal and a closed output are given back
//	added: 2026-12-11
//	anti-test of: TestAnInlineEngineDesignIsStagedAndItsPathPrinted
func TestAnInlineEngineThatFailsItsCheckOrCannotBeWrittenOrPrintedIsGivenBack(t *testing.T) {
	// A finisher that went on past a failed step passes the positive test
	// and fails here.
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	extra := design
	extra.Phases = append(slices.Clone(design.Phases), 10)
	for _, trial := range []struct {
		name   string
		design inlineEngineDesign
		spoil  func(t *testing.T, chat *rashSession) *interp.HandlerContext
	}{
		{"native check", extra, func(t *testing.T, chat *rashSession) *interp.HandlerContext { return nil }},
		{"receipt encoding", design, func(t *testing.T, chat *rashSession) *interp.HandlerContext {
			refusingDisk(t, "MarshalIndent", 1)
			return nil
		}},
		{"packet folder", design, func(t *testing.T, chat *rashSession) *interp.HandlerContext {
			file := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(file, nil, fileMode); err != nil {
				t.Fatal(err)
			}
			chat.renders = filepath.Join(file, "renders")
			return nil
		}},
		{"closed output", design, func(t *testing.T, chat *rashSession) *interp.HandlerContext {
			return &interp.HandlerContext{Stdout: closedOutput(t)}
		}},
	} {
		t.Run(trial.name, func(t *testing.T) {
			chat, _, _, _ := opened(t)
			here := interp.HandlerContext{Stdout: &bytes.Buffer{}}
			if closed := trial.spoil(t, &chat); closed != nil {
				here = *closed
			}
			origin := inlineEngineOrigin{Request: "words", Model: "model", RawReply: inlineEngineFixture, Design: trial.design}
			if err := chat.finishInlineEngine(t.Context(), here, origin); err == nil {
				t.Fatal("a failed step was passed over")
			}
		})
	}
}

// TestAFictionalExteriorIsDraftedThroughTheShellAndStaged
//
//	tests: shell.sketchFictionalPowerStation
//	behaviour: the brief is answered by the model's plan, built, saved and its path printed
//	added: 2026-12-11
func TestAFictionalExteriorIsDraftedThroughTheShellAndStaged(t *testing.T) {
	inside, here, out, errs := shellCheckout(t, "")
	answering(t, answer{reply: fictionalPowerTestPlan})
	found, err := inside.sketchFictionalPowerStation(t.Context(), here, rashLocal, request{words: "design a new fictional nuclear power station"})
	if !found || err != nil {
		t.Fatalf("got %v, %v: %s", found, err, errs)
	}
	wants(t, errs.String(), "Fictional exterior concept")
	if _, err := readRenderSource(strings.TrimSpace(out.String())); err != nil {
		t.Fatal(err)
	}
}

// TestAFictionalExteriorWhoseSettingsOrServerFailAreGivenBack
//
//	tests: shell.sketchFictionalPowerStation, rashSession.sketchPowerConcept
//	behaviour: bad settings and a server that does not answer are given back before any model is asked
//	added: 2026-12-11
//	anti-test of: TestAFictionalExteriorIsDraftedThroughTheShellAndStaged
func TestAFictionalExteriorWhoseSettingsOrServerFailAreGivenBack(t *testing.T) {
	// A route that skipped opening the session passes the positive test and
	// fails here.
	for name, prepare := range map[string]func(t *testing.T){"bad settings": brokenSettings, "server down": servingDown} {
		t.Run(name, func(t *testing.T) {
			inside, here, _, _ := shellCheckout(t, "")
			prepare(t)
			found, err := inside.sketchFictionalPowerStation(t.Context(), here, rashLocal, request{words: "design a new fictional nuclear power station"})
			if !found || err == nil {
				t.Fatalf("got %v, %v", found, err)
			}
		})
	}
}

// TestEveryExteriorPlanTheCheckAcceptsCompilesAndVerifies
//
//	tests: compileFictionalPower, fictionalPowerPlan.check
//	behaviour: all thirty-six plans of the offered choices pass the check, compile and verify
//	added: 2026-12-11
func TestEveryExteriorPlanTheCheckAcceptsCompilesAndVerifies(t *testing.T) {
	count := 0
	for domes := 1; domes <= 3; domes++ {
		for towers := 1; towers <= 2; towers++ {
			for palette := range fictionalPowerPalettes {
				for _, light := range []string{"daylight", "dusk"} {
					plan := fictionalPowerPlan{Domes: domes, CoolingTowers: towers, Palette: palette, Light: light}
					if err := plan.check(); err != nil {
						t.Fatalf("%+v: %v", plan, err)
					}
					if _, err := compileFictionalPower(plan); err != nil {
						t.Fatalf("%+v: %v", plan, err)
					}
					count++
				}
			}
		}
	}
	if count != 36 {
		t.Fatalf("%d plans were tried", count)
	}
}

// TestAnExteriorPlanOutsideTheOfferedChoicesFailsTheCheck
//
//	tests: fictionalPowerPlan.check
//	behaviour: too few or many domes, towers, an unknown palette or light and the empty plan are refused
//	added: 2026-12-11
//	anti-test of: TestEveryExteriorPlanTheCheckAcceptsCompilesAndVerifies
func TestAnExteriorPlanOutsideTheOfferedChoicesFailsTheCheck(t *testing.T) {
	// A check that accepted every plan passes the positive test and fails
	// here, where the compile would then be reached with a plan it was
	// never meant to take.
	good := fictionalPowerPlan{Domes: 2, CoolingTowers: 1, Palette: "ivory", Light: "dusk"}
	for _, plan := range []fictionalPowerPlan{
		{}, {Domes: 0, CoolingTowers: 1, Palette: "ivory", Light: "dusk"}, {Domes: 4, CoolingTowers: 1, Palette: "ivory", Light: "dusk"},
		{Domes: 2, CoolingTowers: 0, Palette: "ivory", Light: "dusk"}, {Domes: 2, CoolingTowers: 3, Palette: "ivory", Light: "dusk"},
		{Domes: 2, CoolingTowers: 1, Palette: "plaid", Light: "dusk"}, {Domes: 2, CoolingTowers: 1, Palette: "ivory", Light: "noon"},
	} {
		if err := plan.check(); err == nil {
			t.Errorf("%+v was accepted", plan)
		}
	}
	if err := good.check(); err != nil {
		t.Errorf("%+v: %v", good, err)
	}
}

// TestAWorkshopPlanRefusedOnceIsDraftedAgainAndStaged
//
//	tests: shell.sketchWorkshop
//	behaviour: a first reply that is no plan is refused aloud and the second is built, saved and printed
//	added: 2026-12-11
func TestAWorkshopPlanRefusedOnceIsDraftedAgainAndStaged(t *testing.T) {
	inside, here, out, errs := shellCheckout(t, "")
	answering(t, answer{reply: "not a plan"}, answer{reply: testWorkshopDrum})
	found, err := inside.sketchWorkshop(t.Context(), here, rashLocal, request{words: "invent a winding drum with two flywheels"})
	if !found || err != nil {
		t.Fatalf("got %v, %v: %s", found, err, errs)
	}
	wants(t, errs.String(), "draft 1:", "Twin flywheel winding drum")
	if _, err := readRenderSource(strings.TrimSpace(out.String())); err != nil {
		t.Fatal(err)
	}
}

// TestAWorkshopBriefThatCannotBeAskedDraftedOrSavedIsGivenBack
//
//	tests: shell.sketchWorkshop
//	behaviour: bad settings, a failed model, bad plans, each disk refusal and a closed output are given back
//	added: 2026-12-11
//	anti-test of: TestAWorkshopPlanRefusedOnceIsDraftedAgainAndStaged
func TestAWorkshopBriefThatCannotBeAskedDraftedOrSavedIsGivenBack(t *testing.T) {
	// A route that went on past a failed step passes the positive test and
	// fails here.
	const far = `{"title":"t","parts":[{"name":"a","kind":"base","at":[0,0,2400],"size":[50,50,50],"finish":"paint","repeat":{"count":2,"step":[0,0,200]}}]}`
	good := func(t *testing.T) { answering(t, answer{reply: testWorkshopDrum}) }
	for _, trial := range []struct {
		name    string
		prepare func(t *testing.T)
		closed  bool
	}{
		{"bad settings", brokenSettings, false},
		{"model fails", func(t *testing.T) { answering(t, answer{err: errBookRefused}) }, false},
		{"never a plan", func(t *testing.T) { answering(t, answer{reply: "not a plan"}) }, false},
		{"a plan that cannot be built", func(t *testing.T) { answering(t, answer{reply: far}) }, false},
		{"plan encoding", func(t *testing.T) { good(t); refusingDisk(t, "MarshalIndent", 1) }, false},
		{"receipt encoding", func(t *testing.T) { good(t); refusingDisk(t, "MarshalIndent", 2) }, false},
		{"packet folder", func(t *testing.T) {
			good(t)
			file := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(file, nil, fileMode); err != nil {
				t.Fatal(err)
			}
			t.Setenv(renderHomeVariable, filepath.Join(file, "renders"))
		}, false},
		{"closed output", good, true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			inside, here, _, _ := shellCheckout(t, "")
			trial.prepare(t)
			if trial.closed {
				here.Stdout = closedOutput(t)
			}
			found, err := inside.sketchWorkshop(t.Context(), here, rashLocal, request{words: "invent a winding drum with two flywheels"})
			if !found || err == nil {
				t.Fatalf("got %v, %v", found, err)
			}
		})
	}
}

// artistRun runs the rash command with the lines as its input and says
// what it printed and whether it failed.
func artistRun(t *testing.T, work workflow, lines string, args ...string) (string, bool) {
	t.Helper()
	var out, errs bytes.Buffer
	work.ctx, work.stderr = t.Context(), &errs
	code := toolFor(work).RunWith(append([]string{"rash"}, args...), strings.NewReader(lines), &out, &errs)
	return out.String() + errs.String(), code != 0
}

// TestTheArtistAnswersAToolCommandAndTakesALineAsASketch
//
//	tests: workflow.artist, shell.artistSession
//	behaviour: a tools line is answered and a described scene is sketched and then talked to in place
//	added: 2026-12-11
func TestTheArtistAnswersAToolCommandAndTakesALineAsASketch(t *testing.T) {
	inside, _, _, _ := shellCheckout(t, answerJSON(t, clayBall(t), []string{}))
	work := workflow{inside: inside, directory: inside.root}
	if text, failed := artistRun(t, work, "", "tools"); failed || !strings.Contains(text, "No MCP servers configured") {
		t.Fatalf("tools: failed=%v: %s", failed, text)
	}
	text, failed := artistRun(t, work, "new sketch a clay ball\nexit\n")
	if failed {
		t.Fatalf("the sketch failed: %s", text)
	}
	wants(t, text, "Working set")
}

// TestTheArtistGivesBackOrSaysWhatItCannotOpenOrReadAsTheTerminalAllows
//
//	tests: workflow.artist, shell.artistSession
//	behaviour: a bad theme, no checkout, a failed sketch, tool or read and a short inventory are handled
//	added: 2026-12-11
//	anti-test of: TestTheArtistAnswersAToolCommandAndTakesALineAsASketch
func TestTheArtistGivesBackOrSaysWhatItCannotOpenOrReadAsTheTerminalAllows(t *testing.T) {
	// An artist that took every line as a sketch and every failure as the
	// end of the session passes the positive test and fails here.
	inside, here, out, _ := shellCheckout(t, "")
	work := workflow{inside: inside, directory: inside.root}
	if _, failed := artistRun(t, work, "", "--theme", "nonesuch"); !failed {
		t.Error("an unknown theme opened a session")
	}
	if _, failed := artistRun(t, workflow{inside: inside, directory: inside.root}, "", "--provider", "openai", "a clay ball"); !failed {
		t.Error("a remote provider with no answer opened a session")
	}
	onFiles(t).EXPECT().Getwd().Return("", errBookRefused)
	if _, failed := artistRun(t, workflow{}, ""); !failed {
		t.Error("an unknown directory opened a session")
	}
	brokenSettings(t)
	live := NewMockartistScreen(gomock.NewController(t))
	live.EXPECT().Live(gomock.Any(), gomock.Any()).Return(true).AnyTimes()
	was := artistTerminal
	artistTerminal = live
	t.Cleanup(func() { artistTerminal = was })
	here.Stdin = strings.NewReader("\ntool\nmake a clay ball\nexit\n")
	if err := inside.artistSession(t.Context(), here, ""); err != nil {
		t.Fatalf("a live session ended with %v", err)
	}
	wants(t, out.String(), "Describe your picture", "usage: tools [SERVER [NAME]]")
	idle := NewMockartistScreen(gomock.NewController(t))
	idle.EXPECT().Live(gomock.Any(), gomock.Any()).Return(false).AnyTimes()
	artistTerminal = idle
	for _, line := range []string{"tool", "make a clay ball"} {
		here.Stdin = strings.NewReader(line + "\n")
		if err := inside.artistSession(t.Context(), here, ""); err == nil {
			t.Errorf("%q ended quietly with no terminal", line)
		}
	}
	inside.read = func(string) (string, error) { return "", errBookRefused }
	if err := inside.artistSession(t.Context(), here, ""); !errors.Is(err, errBookRefused) {
		t.Errorf("a reader that fails gave %v", err)
	}
	inside.read = nil
	inventoryOf(t, nil, errBookRefused)
	here.Stdin = strings.NewReader("list rotary engines\n")
	if err := inside.artistSession(t.Context(), here, ""); !errors.Is(err, errBookRefused) {
		t.Errorf("an unreadable inventory gave %v", err)
	}
}

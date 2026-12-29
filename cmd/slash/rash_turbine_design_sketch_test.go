package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// turbineWords is a request for an original two-stage copper turbine.
const turbineWords = "design a new two-stage turbine with copper blades"

// turbineReply is a design that keeps the request's stages and finish.
const turbineReply = `{"rotor_blades":[11,17],"stator_vanes":[8,12],"finish":"copper","row_spacing_mm":165}`

// turbineRun is a shell, a configured local model and a session whose
// model, readier and drawer are mocks.
type turbineRun struct {
	inside       *shell
	here         interp.HandlerContext
	model        *mocks.MockModeller
	drawer       *mocks.MockDrawer
	readier      *mocks.MockReadier
	sessions     *MockturbineSessions
	out, notices *bytes.Buffer
	renders      string
}

// newTurbineRun configures a local model through a Crush file, a renders
// folder, and makes the turbine sketch open the run's own session.
func newTurbineRun(t *testing.T) *turbineRun {
	t.Helper()
	root, renders := t.TempDir(), t.TempDir()
	crush, err := filepath.Abs("testdata/crush-local.json")
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, "config", "rash-crush-config "+crush+"\nrash-local-model ollama explicit-qwen\nrenders "+renders+"\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	t.Setenv("SLAYER_RENDERS", renders)
	control := gomock.NewController(t)
	run := &turbineRun{inside: &shell{root: root}, model: mocks.NewMockModeller(control),
		drawer: mocks.NewMockDrawer(control), readier: mocks.NewMockReadier(control),
		sessions: NewMockturbineSessions(control), out: &bytes.Buffer{}, notices: &bytes.Buffer{}, renders: renders}
	run.here = interp.HandlerContext{Dir: root, Stdout: run.out, Stderr: run.notices}
	run.sessions.EXPECT().Open(gomock.Any(), root, gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ interp.HandlerContext, _ string, target rashTarget, _ slayerconfig.Settings) rashSession {
			return rashSession{target: target, model: run.model, readier: run.readier,
				drawer: run.drawer, out: run.notices, now: fixedNow}
		}).AnyTimes()
	restore := turbineChat
	turbineChat = run.sessions
	t.Cleanup(func() { turbineChat = restore })
	return run
}

// sketch asks for the turbine from the local provider.
func (run *turbineRun) sketch(words string) (bool, error) {
	return run.inside.sketchTurbineDesign(context.Background(), run.here, rashLocal, request{words: words})
}

// TestTurbineSketchSavesACheckedExhibitAndPreviewsIt
//
//	tests: shell.sketchTurbineDesign
//	behaviour: a design that keeps the request is saved as a set with its mechanism and previewed
//	added: 2026-12-11
func TestTurbineSketchSavesACheckedExhibitAndPreviewsIt(t *testing.T) {
	run := newTurbineRun(t)
	run.readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(true)
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, turbineWords).Return(turbineReply, nil)
	run.drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	handled, err := run.sketch(turbineWords)
	if !handled || err != nil {
		t.Fatalf("handled %t, %v", handled, err)
	}
	path := strings.TrimSpace(run.out.String())
	if _, err := os.Stat(path); err != nil || !strings.HasPrefix(path, run.renders) {
		t.Fatalf("the saved set %q is not in the renders folder: %v", path, err)
	}
	wants(t, run.notices.String(), "designed 2 turbine stages", "Finish copper", "Preview skipped")
}

// TestTurbineSketchLeavesOtherRequestsAlone
//
//	tests: shell.sketchTurbineDesign
//	behaviour: a cloud provider, a given source or a request for an existing machine is not handled
//	added: 2026-12-11
//	anti-test of: TestTurbineSketchSavesACheckedExhibitAndPreviewsIt
func TestTurbineSketchLeavesOtherRequestsAlone(t *testing.T) {
	// A broken implementation that takes every turbine request passes
	// the positive test and handles these.
	run := newTurbineRun(t)
	if handled, err := run.inside.sketchTurbineDesign(context.Background(), run.here, rashOpenAI, request{words: turbineWords}); handled || err != nil {
		t.Fatalf("a cloud request was handled: %t, %v", handled, err)
	}
	if handled, _ := run.sketch("open the existing LM2500 turbine"); handled {
		t.Fatal("an existing machine was handled")
	}
}

// TestTurbineSketchAsksAgainWhenAReplyBreaksTheRequest
//
//	tests: shell.sketchTurbineDesign
//	behaviour: a reply with the wrong stage count is sent back with its correction and the next one is saved
//	added: 2026-12-11
func TestTurbineSketchAsksAgainWhenAReplyBreaksTheRequest(t *testing.T) {
	run := newTurbineRun(t)
	run.readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(true)
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, turbineWords).Return(`{"rotor_blades":[11],"stator_vanes":[8],"finish":"copper","row_spacing_mm":165}`, nil)
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, turbineWords, "Previous reply", "Correction", "2 stages")
			return turbineReply, nil
		})
	run.drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if handled, err := run.sketch(turbineWords); !handled || err != nil {
		t.Fatalf("handled %t, %v", handled, err)
	}
	wants(t, run.notices.String(), "Turbine design needs a revision")
}

// TestTurbineSketchGivesUpWhenEveryReplyBreaksTheRequest
//
//	tests: shell.sketchTurbineDesign
//	behaviour: three replies that break the request end in the last refusal and save nothing
//	added: 2026-12-11
//	anti-test of: TestTurbineSketchAsksAgainWhenAReplyBreaksTheRequest
func TestTurbineSketchGivesUpWhenEveryReplyBreaksTheRequest(t *testing.T) {
	// A broken implementation that asks forever, or saves the last
	// reply anyway, passes the positive test and fails here.
	run := newTurbineRun(t)
	run.readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(true)
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, gomock.Any()).Return("not json", nil).Times(rashAttempts)
	handled, err := run.sketch(turbineWords)
	if !handled || err == nil || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("handled %t, %v", handled, err)
	}
	if entries, _ := os.ReadDir(run.renders); len(entries) != 0 {
		t.Fatalf("a refused design left %d files", len(entries))
	}
}

// TestTurbineSketchStopsWhereItsDependenciesFail
//
//	tests: shell.sketchTurbineDesign
//	behaviour: a bad config, a silent server, a model error, an unwritable folder or a failed preview stops it
//	added: 2026-12-11
//	anti-test of: TestTurbineSketchSavesACheckedExhibitAndPreviewsIt
func TestTurbineSketchStopsWhereItsDependenciesFail(t *testing.T) {
	// A broken implementation that swallows a failure and reports a
	// saved exhibit passes the positive test and fails here.
	run := newTurbineRun(t)
	config := os.Getenv("SLAYER_CONFIG")
	good, _ := os.ReadFile(config)
	put(t, filepath.Dir(config), "config", "incoming-days 0\n")
	if _, err := run.sketch(turbineWords); err == nil {
		t.Error("an unreadable configuration was accepted")
	}
	put(t, filepath.Dir(config), "config", "rash-crush-config /nonexistent/crush.json\n")
	if _, err := run.sketch(turbineWords); err == nil {
		t.Error("a missing Crush file was accepted")
	}
	put(t, filepath.Dir(config), "config", string(good))
	run.readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
	if _, err := run.sketch(turbineWords); err == nil {
		t.Error("a model server that does not answer was accepted")
	}
	run.readier.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(true).Times(3)
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, gomock.Any()).Return("", errors.New("model down"))
	if _, err := run.sketch(turbineWords); err == nil || !strings.Contains(err.Error(), "model down") {
		t.Errorf("a model failure was lost: %v", err)
	}
	run.model.EXPECT().Complete(gomock.Any(), turbineDesignInstruction, gomock.Any()).Return(turbineReply, nil).Times(2)
	file := filepath.Join(t.TempDir(), "file")
	put(t, filepath.Dir(file), "file", "x")
	t.Setenv("SLAYER_RENDERS", file)
	if _, err := run.sketch(turbineWords); err == nil {
		t.Error("a renders folder that is a file was accepted")
	}
	t.Setenv("SLAYER_RENDERS", run.renders)
	run.drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("no gpu"))
	if _, err := run.sketch(turbineWords); err == nil || !strings.Contains(err.Error(), "preview unavailable") {
		t.Errorf("a failed preview was lost: %v", err)
	}
}

// TestLocalTurbineSessionsTalkToTheTargetAndWriteToTheShell
//
//	tests: localTurbineSessions.Open
//	behaviour: the real session carries the target, writes to the shell's error stream and works in its folder
//	added: 2026-12-11
func TestLocalTurbineSessionsTalkToTheTargetAndWriteToTheShell(t *testing.T) {
	var notices bytes.Buffer
	here := interp.HandlerContext{Dir: t.TempDir(), Stderr: &notices}
	target := rashTarget{model: "explicit-qwen"}
	chat := localTurbineSessions{}.Open(here, "root", target, slayerconfig.Settings{})
	if chat.target.model != "explicit-qwen" || chat.out != &notices || chat.model == nil || chat.drawer == nil {
		t.Fatalf("session %+v", chat)
	}
	if ready, _ := chat.readier.(localReadier); ready.directory != here.Dir {
		t.Fatalf("readier works in %q", ready.directory)
	}
}

// TestTurbineSessionsAreTheLocalOnesUntilATestSwapsThem
//
//	tests: localTurbineSessions.Open
//	behaviour: outside a test's swap the turbine sketch opens the local session
//	added: 2026-12-11
//	anti-test of: TestLocalTurbineSessionsTalkToTheTargetAndWriteToTheShell
func TestTurbineSessionsAreTheLocalOnesUntilATestSwapsThem(t *testing.T) {
	// A broken implementation whose default session is nil passes the
	// positive test and fails here.
	if _, local := turbineChat.(localTurbineSessions); !local {
		t.Fatalf("the default turbine sessions are %T", turbineChat)
	}
}

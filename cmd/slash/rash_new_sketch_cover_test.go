package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// mockedSteps puts a generated mock of the shell's artist steps in place of
// the real ones, and puts the real ones back when the test ends. A test that
// holds it does not run in parallel.
func mockedSteps(t *testing.T) *MockartistSteps {
	t.Helper()
	steps := NewMockartistSteps(gomock.NewController(t))
	previous := artistStepsOf
	artistStepsOf = func(*shell) artistSteps { return steps }
	t.Cleanup(func() { artistStepsOf = previous })
	return steps
}

// writesPath is a sketch step that writes path to the standard output it
// is given, as the sketch verb does.
func writesPath(path string) func(context.Context, interp.HandlerContext,
	[]string) error {
	return func(_ context.Context, here interp.HandlerContext, _ []string) error {
		_, err := here.Stdout.Write([]byte(path + "\n"))
		return err
	}
}

// TestANewSketchReplacesTheWorkingSetWhenItStarts
//
//	tests: rashLoop.startNewSketch
//	behaviour: a started sketch becomes the loop's session and the old working set is named
//	added: 2026-12-11
//	anti-test of: TestStartingANewSketchKeepsTheOldSetOnFailure
func TestANewSketchReplacesTheWorkingSetWhenItStarts(t *testing.T) {
	// A loop that never switches passes the positive and keeps the old
	// session here.
	rig := newRig(t)
	next := newRig(t).loop
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		return next, nil
	}
	session := next.session
	rig.loop.command(t.Context(), "start a new scene of a quiet cove")
	wants(t, rig.out.String(), "Previous working set")
	if rig.loop.session != session {
		t.Error("the session was not replaced")
	}
}

// TestNewSketchIsNotTakenWhereNoSketchCanStart
//
//	tests: rashLoop.startNewSketch
//	behaviour: with no way to start a sketch the new sketch words are not taken and say nothing
//	added: 2026-12-11
//	anti-test of: TestSketchCanAskForItsSubjectAndListAWholeFamily
func TestNewSketchIsNotTakenWhereNoSketchCanStart(t *testing.T) {
	// A loop that asks for a subject whatever it can start passes the
	// positive and prints the question here.
	rig := newRig(t)
	rig.loop.startSketch = nil
	if rig.loop.startNewSketch(t.Context(), "new sketch") || rig.out.Len() != 0 {
		t.Errorf("taken, and said %q", rig.out)
	}
}

// TestAGadgetThatBuildsEndsTheRequestWithoutAnError
//
//	tests: rashSession.handle
//	behaviour: a gadget route that builds the set ends the request with no error and no model call
//	added: 2026-12-11
//	anti-test of: TestBareRashGadgetGoesThroughTheAuthoredRoute
func TestAGadgetThatBuildsEndsTheRequestWithoutAnError(t *testing.T) {
	// A handler that reports every gadget route as a failure passes the
	// positive and fails this. The mock model has no expectation.
	chat, _, _, _ := opened(t)
	chat.authorGadget = func(context.Context, request) (bool, error) {
		return true, nil
	}
	if err := chat.handle(t.Context(), request{words: "show me a gearbox"}); err != nil {
		t.Errorf("got %v", err)
	}
}

// TestAnArtistSketchOpensTheSetTheSketchWrote
//
//	tests: shell.newArtistSketch
//	behaviour: the loop is opened over the absolute path the sketch verb wrote
//	added: 2026-12-11
func TestAnArtistSketchOpensTheSetTheSketchWrote(t *testing.T) {
	steps := mockedSteps(t)
	path := filepath.Join(t.TempDir(), "scene.set.yaml")
	var out bytes.Buffer
	here := interp.HandlerContext{Stdout: &out}
	want := &rashLoop{}
	steps.EXPECT().Sketch(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(writesPath(path))
	steps.EXPECT().Open(gomock.Any(), here, &loopOptions{scene: path}).
		Return(want, nil)
	got, err := (&shell{}).newArtistSketch(t.Context(), here, "a cove")
	if err != nil || got != want {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAnArtistSketchRefusesAPathThatIsNotAbsolute
//
//	tests: shell.newArtistSketch
//	behaviour: a relative path from the sketch verb is refused and no loop is opened
//	added: 2026-12-11
//	anti-test of: TestAnArtistSketchOpensTheSetTheSketchWrote
func TestAnArtistSketchRefusesAPathThatIsNotAbsolute(t *testing.T) {
	// A shell that opens whatever the verb wrote passes the positive and
	// calls Open here, which the mock does not allow.
	steps := mockedSteps(t)
	var out bytes.Buffer
	steps.EXPECT().Sketch(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(writesPath("scene.set.yaml"))
	got, err := (&shell{}).newArtistSketch(t.Context(),
		interp.HandlerContext{Stdout: &out}, "a cove")
	if err == nil || got != nil ||
		!strings.Contains(err.Error(), "did not return a working set path") {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAnArtistSketchThatFailsIsNotOpened
//
//	tests: shell.newArtistSketch
//	behaviour: an error of the sketch verb is returned as it is and nothing is opened
//	added: 2026-12-11
func TestAnArtistSketchThatFailsIsNotOpened(t *testing.T) {
	steps := mockedSteps(t)
	failed := errors.New("the sketch verb failed")
	steps.EXPECT().Sketch(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(failed)
	got, err := (&shell{}).newArtistSketch(t.Context(),
		interp.HandlerContext{Stdout: &bytes.Buffer{}}, "a cove")
	if !errors.Is(err, failed) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAnArtistSketchThatCannotBeOpenedSaysWhy
//
//	tests: shell.newArtistSketch
//	behaviour: an error from opening the loop is returned as it is
//	added: 2026-12-11
//	anti-test of: TestAnArtistSketchThatFailsIsNotOpened
func TestAnArtistSketchThatCannotBeOpenedSaysWhy(t *testing.T) {
	// A shell that returns the sketch error but drops the open error
	// passes the positive and fails this.
	steps := mockedSteps(t)
	failed := errors.New("the loop would not open")
	path := filepath.Join(t.TempDir(), "scene.set.yaml")
	steps.EXPECT().Sketch(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(writesPath(path))
	steps.EXPECT().Open(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(nil, failed)
	got, err := (&shell{}).newArtistSketch(t.Context(),
		interp.HandlerContext{Stdout: &bytes.Buffer{}}, "a cove")
	if !errors.Is(err, failed) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// unreadableCatalogue makes the gadget catalogue fail to read, and puts the
// real one back when the test ends. A test that holds it does not run in
// parallel.
func unreadableCatalogue(t *testing.T, failed error) {
	t.Helper()
	previous := gadgetInventory
	mock := NewMockgadgetSpecimens(gomock.NewController(t))
	mock.EXPECT().Specimens().Return(nil, failed).AnyTimes()
	gadgetInventory = mock
	t.Cleanup(func() { gadgetInventory = previous })
}

// TestACatalogueThatCannotBeReadStopsANewSketch
//
//	tests: rashLoop.startNewSketch
//	behaviour: an unreadable catalogue is said and no sketch is started
//	added: 2026-12-11
func TestACatalogueThatCannotBeReadStopsANewSketch(t *testing.T) {
	rig := newRig(t)
	started := 0
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		started++
		return nil, errors.New("not reached")
	}
	unreadableCatalogue(t, errors.New("the catalogue is unreadable"))
	if !rig.loop.startNewSketch(t.Context(), "new sketch a quiet cove") ||
		started != 0 {
		t.Errorf("started %d", started)
	}
	wants(t, rig.out.String(), "the catalogue is unreadable")
}

// TestACatalogueThatCanBeReadLetsANewSketchStart
//
//	tests: rashLoop.startNewSketch
//	behaviour: with a readable catalogue the same words start the sketch
//	added: 2026-12-11
//	anti-test of: TestACatalogueThatCannotBeReadStopsANewSketch
func TestACatalogueThatCanBeReadLetsANewSketchStart(t *testing.T) {
	// A loop that refuses every new sketch passes the positive and
	// starts none here.
	rig := newRig(t)
	started := 0
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		started++
		return newRig(t).loop, nil
	}
	if !rig.loop.startNewSketch(t.Context(), "new sketch a quiet cove") ||
		started != 1 {
		t.Errorf("started %d", started)
	}
}

// TestTheShellOpensTheLoopOverASceneItCanRead
//
//	tests: shellSteps.Open
//	behaviour: the shell's open step gives a loop over the scene in its options
//	added: 2026-12-11
func TestTheShellOpensTheLoopOverASceneItCanRead(t *testing.T) {
	rig := newShellRig(t)
	options, err := parseLoopOptions(goodArgs())
	if err != nil {
		t.Fatal(err)
	}
	loop, err := shellSteps{rig.inside}.Open(t.Context(), rig.here, options)
	if err != nil || loop == nil || loop.folder == "" {
		t.Errorf("%v, %v", loop, err)
	}
}

// TestTheShellDoesNotOpenALoopOverAMissingScene
//
//	tests: shellSteps.Open
//	behaviour: a scene that is not there gives an error and no loop
//	added: 2026-12-11
//	anti-test of: TestTheShellOpensTheLoopOverASceneItCanRead
func TestTheShellDoesNotOpenALoopOverAMissingScene(t *testing.T) {
	// An open step that makes a loop whatever it is given passes the
	// positive and makes one here.
	rig := newShellRig(t)
	options, err := parseLoopOptions([]string{"--scene", "missing.set.yaml",
		eyesWords})
	if err != nil {
		t.Fatal(err)
	}
	loop, err := shellSteps{rig.inside}.Open(t.Context(), rig.here, options)
	if err == nil || loop != nil {
		t.Errorf("%v, %v", loop, err)
	}
}

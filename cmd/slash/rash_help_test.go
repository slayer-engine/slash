package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/contract/camerafilm"
	"github.com/slayer-engine/slash/rash/contract/humanpatch"
)

// helpFilm is the film a camera-film loop needs in its scene.
const helpFilm = "scene:\n  film: {width: 350, height: 450, rays: 1, " +
	"wide: 31, exposure: 1}\n"

// helpScene is a scene a camera-film loop can open, with the extra
// lines of YAML added under scene.
func helpScene(extra string) string {
	return helpFilm + extra
}

// twoCameras is a scene block naming two cameras.
const twoCameras = "  cameras:\n    front: {}\n    side: {}\n"

// helpRig is a camera-film loop over the scene text, with output in a
// buffer.
func helpRig(t *testing.T, scene string) *loopRig {
	t.Helper()
	inputs := testInputs(t)
	inputs.agreement = camerafilm.Editor{}
	inputs.document = routeDocument(t, scene)
	return newRigWith(t, inputs)
}

// collectedExamples is the sample requests the loop would give, as the
// phrases of each label.
func collectedExamples(loop *rashLoop) map[string][]string {
	groups := map[string][]string{}
	loop.eachRefineExample(func(label string, phrases ...string) {
		groups[label] = append(groups[label], phrases...)
	})
	return groups
}

// TestRefineHelpAnswersBeforeTakingATurn
//
//	tests: wantsRefineHelp, rashLoop.refineHelp
//	behaviour: a whole help question prints the guide and takes no turn and changes no scene
//	added: 2026-12-09
func TestRefineHelpAnswersBeforeTakingATurn(t *testing.T) {
	rig := newRig(t)
	before := rig.loop.session.Document().Hash()
	for _, words := range []string{"help", "?", "What can I do here?", "  HOW  DO I USE THIS? "} {
		t.Run(words, func(t *testing.T) {
			rig.loop.command(t.Context(), words)
			text := rig.out.String()
			rig.out.Reset()
			wants(t, text, "Refine this set", "Add 7 degrees to the field of view.",
				"show", "undo", "redo", "keep", "log", "exit")
			if len(rig.loop.session.Turns()) != 0 || rig.loop.session.Document().Hash() != before {
				t.Fatal("help changed the working set or recorded a turn")
			}
		})
	}
}

// TestRefineHelpLeavesAnEditBeginningWithHelpOnTheEditRoute
//
//	tests: wantsRefineHelp
//	behaviour: an edit that only begins with the word help goes to the edit route, not the guide
//	added: 2026-12-09
//	anti-test of: TestRefineHelpAnswersBeforeTakingATurn
func TestRefineHelpLeavesAnEditBeginningWithHelpOnTheEditRoute(t *testing.T) {
	// A check that matches any line starting with help passes the
	// positive and fails here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "Help me adjust the exposure.")
	text := rig.out.String()
	if strings.Contains(text, "Refine this set") || !strings.Contains(text, "no recorded reply") {
		t.Fatalf("edit route replied %q", text)
	}
}

// TestRefineAtATerminalShowsTheGuideBeforeReading
//
//	tests: rashLoop.refineExamples, rashTabHint
//	behaviour: opening refine at a terminal prints the guide first, and help prints the commands
//	added: 2026-12-09
func TestRefineAtATerminalShowsTheGuideBeforeReading(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	copied(t, humanFixture, root)
	copied(t, replayFixture, root)
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	refine := []string{"refine", "human.set.yaml", "--replay", "rash-replay.jsonl"}
	for _, entry := range []string{"direct", "shell"} {
		t.Run(entry, func(t *testing.T) {
			args, leave := refine, "exit\r"
			if entry == "shell" {
				args, leave = []string{"shell"}, "exit\rexit\r"
			}
			term := inTerminal(t, root, args...)
			if entry == "shell" {
				term.readUntil(t, "slash (slayer")
				term.typeKeys(t, "refine human.set.yaml --replay rash-replay.jsonl\r")
			}
			text := term.readUntil(t, "rash> ")
			wants(t, text, "Working set", "Describe one change", "Add 7 degrees to the field of view.", "Type help")
			term.typeKeys(t, "what can I do here?\r")
			term.readUntil(t, "Mark the latest edit as kept")
			term.finish(t, leave)
		})
	}
}

// TestRefineScriptStartsWithoutTheTerminalGuide
//
//	tests: rashLoop.prompts
//	behaviour: a script piped in gets only its prompt and echo, with no guide before it
//	added: 2026-12-09
//	anti-test of: TestRefineAtATerminalShowsTheGuideBeforeReading
func TestRefineScriptStartsWithoutTheTerminalGuide(t *testing.T) {
	// A loop that prints the guide whether or not a person is at a
	// terminal passes the positive and fails here.
	rig := newRig(t)
	read := scripted(strings.NewReader("exit\n"), rig.out)
	rig.loop.prompts(t.Context(), read)
	if got := rig.out.String(); got != "rash> exit\n" {
		t.Fatalf("script transcript %q", got)
	}
}

// TestRefineHelpIsDiscoverableFromSlash
//
//	tests: tool
//	behaviour: help for slash and for refine succeeds, prints to standard output and names the file
//	added: 2026-12-09
func TestRefineHelpIsDiscoverableFromSlash(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"refine", "--help"}} {
		var out, errs bytes.Buffer
		status := tool().RunWith(args, strings.NewReader(""), &out, &errs)
		if status != 0 || errs.Len() != 0 {
			t.Fatalf("%v exited %d, stderr %s", args, status, &errs)
		}
		wants(t, out.String(), "refine", "FILE", "describe", "help")
	}
}

// TestRefineWithNoSetFileIsAnErrorAndNoHelp
//
//	tests: tool
//	behaviour: refine with no set file fails on standard error and prints no help to standard output
//	added: 2026-12-11
//	anti-test of: TestRefineHelpIsDiscoverableFromSlash
func TestRefineWithNoSetFileIsAnErrorAndNoHelp(t *testing.T) {
	// A command that prints its help for every call, whatever the
	// arguments, passes the positive and fails here.
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"refine"}, strings.NewReader(""), &out, &errs)
	if status == 0 || out.Len() != 0 ||
		!strings.Contains(errs.String(), "refine needs a set file") {
		t.Errorf("exit %d, stdout %q, stderr %q", status, &out, &errs)
	}
}

// TestRefineStatusPreservesThePendingChoice
//
//	tests: rashLoop.command
//	behaviour: status reports the working set and keeps a pending sketch choice, changing nothing
//	added: 2026-12-09
func TestRefineStatusPreservesThePendingChoice(t *testing.T) {
	rig := newRig(t)
	rig.loop.awaitSketchSubject = true
	before := rig.loop.session.Document().Hash()
	rig.loop.command(t.Context(), "status")
	if !rig.loop.awaitSketchSubject || len(rig.loop.session.Turns()) != 0 ||
		rig.loop.session.Document().Hash() != before {
		t.Fatal("status changed the scene or prompt state")
	}
	wants(t, rig.out.String(), "Working set", "Describe your new scene", "Recorded turns 0")
}

// TestRefineStatusWithNoPendingChoiceDoesNotAskForANewScene
//
//	tests: rashLoop.command
//	behaviour: status with no pending sketch choice reports the set and does not ask for a new scene
//	added: 2026-12-11
//	anti-test of: TestRefineStatusPreservesThePendingChoice
func TestRefineStatusWithNoPendingChoiceDoesNotAskForANewScene(t *testing.T) {
	// A status that always prints the new-scene line passes the positive
	// and fails here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "status")
	text := rig.out.String()
	wants(t, text, "Working set", "Recorded turns 0")
	if strings.Contains(text, "Describe your new scene") {
		t.Errorf("asked for a new scene: %q", text)
	}
}

// TestRefineShowOpensTheConsoleOnTheWorkingCopy
//
//	tests: rashLoop.show
//	behaviour: show at a terminal starts the slayer console on the working copy of the scene
//	added: 2026-12-09
func TestRefineShowOpensTheConsoleOnTheWorkingCopy(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nprintf 'Slayer %s\\n' \"$@\"\n")
	if err := os.Chmod(filepath.Join(root, "bin/slayer"), 0o755); err != nil {
		t.Fatal(err)
	}
	copied(t, humanFixture, root)
	copied(t, replayFixture, root)
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	term := inTerminal(t, root, "refine", "human.set.yaml", "--replay", "rash-replay.jsonl")
	term.readUntil(t, "rash> ")
	term.typeKeys(t, "show\r")
	text := term.readUntil(t, "Slayer --source-path")
	wants(t, text, "Slayer watch", "Slayer --console", "scene.set.yaml")
	term.finish(t, "exit\r")
}

// TestAnotherCommandDoesNotOpenTheConsole
//
//	tests: rashLoop.command
//	behaviour: a command other than show or preview does not run the preview or console
//	added: 2026-12-11
//	anti-test of: TestRefineShowOpensTheConsoleOnTheWorkingCopy
func TestAnotherCommandDoesNotOpenTheConsole(t *testing.T) {
	// A loop that opens the console for every command passes the
	// positive and fails here.
	rig := newRig(t)
	rig.loop.runPreview = func(context.Context, string, string, string) error {
		t.Error("the preview ran for status")
		return nil
	}
	rig.loop.command(t.Context(), "status")
}

// TestExamplesNameAnotherCameraAndTheFilmOfTheScene
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with two cameras and explicit film offers a camera example and a film example
//	added: 2026-12-11
func TestExamplesNameAnotherCameraAndTheFilmOfTheScene(t *testing.T) {
	groups := collectedExamples(helpRig(t, helpScene(twoCameras)).loop)
	if !slices.Contains(groups["Camera"], "camera side") ||
		len(groups["Film"]) == 0 {
		t.Errorf("got %v", groups)
	}
}

// TestASceneWithOneCameraOffersNoCameraExample
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with one camera offers no camera example, though its film is still offered
//	added: 2026-12-11
//	anti-test of: TestExamplesNameAnotherCameraAndTheFilmOfTheScene
func TestASceneWithOneCameraOffersNoCameraExample(t *testing.T) {
	// A guide that always offers a camera example passes the positive
	// and fails here.
	groups := collectedExamples(helpRig(t,
		helpScene("  cameras:\n    front: {}\n")).loop)
	if _, offered := groups["Camera"]; offered || len(groups["Film"]) == 0 {
		t.Errorf("got %v", groups)
	}
}

// TestAGadgetSceneOffersGadgetExamplesAndNoSketchExample
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with a gadget recipe offers gadget examples, even at a sketch prompt
//	added: 2026-12-11
func TestAGadgetSceneOffersGadgetExamplesAndNoSketchExample(t *testing.T) {
	rig := helpRig(t, helpScene("  recipes:\n    engine:\n      gadget-assembly: {}\n"))
	rig.loop.localSketch = sketchNothing
	groups := collectedExamples(rig.loop)
	if !slices.Contains(groups["Gadget"], "What views does engine have?") {
		t.Errorf("got %v", groups)
	}
	if _, offered := groups["Sketch"]; offered {
		t.Errorf("a gadget scene was offered a sketch: %v", groups)
	}
}

// sketchNothing is a sketch opener that opens nothing, for a loop that
// only needs to have one.
func sketchNothing() (rashSession, string, error) {
	return rashSession{}, "", nil
}

// TestAPlainSceneAtASketchPromptOffersSketchExamplesAndNoGadget
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with no gadget or voxels at a sketch prompt offers sketch examples only
//	added: 2026-12-11
//	anti-test of: TestAGadgetSceneOffersGadgetExamplesAndNoSketchExample
func TestAPlainSceneAtASketchPromptOffersSketchExamplesAndNoGadget(t *testing.T) {
	// A guide that offers sketches for every scene, or gadgets for
	// every scene, passes the positive and fails here.
	rig := helpRig(t, helpScene(twoCameras))
	rig.loop.localSketch = sketchNothing
	groups := collectedExamples(rig.loop)
	if len(groups["Sketch"]) == 0 {
		t.Errorf("no sketch examples: %v", groups)
	}
	if _, offered := groups["Gadget"]; offered {
		t.Errorf("gadget examples for a scene with none: %v", groups)
	}
}

// TestAVoxelSceneOffersVoxelExamplesNamingItsGrid
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with a voxel grid offers examples that name the grid and no sketch example
//	added: 2026-12-11
func TestAVoxelSceneOffersVoxelExamplesNamingItsGrid(t *testing.T) {
	rig := helpRig(t, helpScene("  world:\n    voxels:\n      arch: {}\n"))
	rig.loop.localSketch = sketchNothing
	groups := collectedExamples(rig.loop)
	if !slices.Contains(groups["Voxel"], "Turn the voxel grid arch to 45 degrees.") ||
		len(groups[""]) == 0 {
		t.Errorf("got %v", groups)
	}
	if _, offered := groups["Sketch"]; offered {
		t.Errorf("a voxel scene was offered a sketch: %v", groups)
	}
}

// TestAFilmSceneWithNoGridsOffersNoVoxelExamples
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a scene with no voxel grid offers no voxel example and no unlabelled one
//	added: 2026-12-11
//	anti-test of: TestAVoxelSceneOffersVoxelExamplesNamingItsGrid
func TestAFilmSceneWithNoGridsOffersNoVoxelExamples(t *testing.T) {
	// A guide that offers voxel examples to every scene passes the
	// positive and fails here.
	groups := collectedExamples(helpRig(t, helpScene(twoCameras)).loop)
	_, voxel := groups["Voxel"]
	_, resize := groups[""]
	if voxel || resize {
		t.Errorf("got %v", groups)
	}
}

// TestAHumanPatchLoopOffersTheStatureExample
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a loop on the human-patch contract offers the stature example
//	added: 2026-12-11
func TestAHumanPatchLoopOffersTheStatureExample(t *testing.T) {
	rig := helpRig(t, helpScene(twoCameras))
	rig.loop.contract = humanpatch.Name
	groups := collectedExamples(rig.loop)
	if !slices.Contains(groups["Human"], "Set the stature to 1.54 m.") {
		t.Errorf("got %v", groups)
	}
}

// TestAFilmLoopOffersNoHumanExample
//
//	tests: rashLoop.eachRefineExample
//	behaviour: a loop on the camera-film contract offers no human example
//	added: 2026-12-11
//	anti-test of: TestAHumanPatchLoopOffersTheStatureExample
func TestAFilmLoopOffersNoHumanExample(t *testing.T) {
	// A guide that offers a human example whatever the contract passes
	// the positive and fails here.
	groups := collectedExamples(helpRig(t, helpScene(twoCameras)).loop)
	if _, offered := groups["Human"]; offered {
		t.Errorf("got %v", groups)
	}
}

// TestHelpAtASketchPromptSaysHowToAcceptOrDiscard
//
//	tests: rashLoop.refineHelp
//	behaviour: help at a sketch prompt says to type accept or discard
//	added: 2026-12-11
func TestHelpAtASketchPromptSaysHowToAcceptOrDiscard(t *testing.T) {
	rig := newRig(t)
	rig.loop.localSketch = sketchNothing
	rig.loop.refineHelp()
	wants(t, rig.out.String(), "accept", "discard", "try again")
}

// TestHelpWithNoSketchPromptDoesNotMentionAcceptOrDiscard
//
//	tests: rashLoop.refineHelp
//	behaviour: help where no sketch is proposed does not mention accept or discard
//	added: 2026-12-11
//	anti-test of: TestHelpAtASketchPromptSaysHowToAcceptOrDiscard
func TestHelpWithNoSketchPromptDoesNotMentionAcceptOrDiscard(t *testing.T) {
	// A help that always prints the sketch line passes the positive and
	// fails here.
	rig := newRig(t)
	rig.loop.refineHelp()
	if strings.Contains(rig.out.String(), "discard") {
		t.Errorf("got %q", rig.out.String())
	}
}

// TestHelpWhereAnotherSceneCanBeStartedListsHowToStartOne
//
//	tests: rashLoop.refineHelp
//	behaviour: help where another scene can be started lists the three ways to start one
//	added: 2026-12-11
func TestHelpWhereAnotherSceneCanBeStartedListsHowToStartOne(t *testing.T) {
	rig := newRig(t)
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		return nil, nil
	}
	rig.loop.refineHelp()
	wants(t, rig.out.String(), "start another scene", "gadget catalog",
		"three-cylinder inline engine", "new sketch make a gold voxel arch")
}

// TestHelpWhereNoSceneCanBeStartedDoesNotListHowToStartOne
//
//	tests: rashLoop.refineHelp
//	behaviour: help where no scene can be started does not offer to start another
//	added: 2026-12-11
//	anti-test of: TestHelpWhereAnotherSceneCanBeStartedListsHowToStartOne
func TestHelpWhereNoSceneCanBeStartedDoesNotListHowToStartOne(t *testing.T) {
	// A help that always lists the new-scene lines passes the positive
	// and fails here.
	rig := newRig(t)
	rig.loop.refineHelp()
	if strings.Contains(rig.out.String(), "gadget catalog") {
		t.Errorf("got %q", rig.out.String())
	}
}

// TestAnInteractiveGuideTellsHowToCompleteAPhrase
//
//	tests: rashLoop.refineExamples, rashTabHint
//	behaviour: the guide of an interactive loop says to press Tab to complete and Enter to send
//	added: 2026-12-11
func TestAnInteractiveGuideTellsHowToCompleteAPhrase(t *testing.T) {
	rig := newRig(t)
	rig.loop.interactive = true
	rig.loop.refineExamples()
	wants(t, rig.out.String(), "Press Tab to complete a phrase", "Press Enter to send it.")
}

// TestAGuideThatIsNotInteractiveDoesNotMentionTab
//
//	tests: rashLoop.refineExamples
//	behaviour: the guide of a loop that is not interactive does not mention Tab
//	added: 2026-12-11
//	anti-test of: TestAnInteractiveGuideTellsHowToCompleteAPhrase
func TestAGuideThatIsNotInteractiveDoesNotMentionTab(t *testing.T) {
	// A guide that always prints the Tab hint passes the positive and
	// fails here.
	rig := newRig(t)
	rig.loop.refineExamples()
	if strings.Contains(rig.out.String(), "Tab") {
		t.Errorf("got %q", rig.out.String())
	}
}

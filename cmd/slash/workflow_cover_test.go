package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slayer/sets"
)

// workflowSubmitted is a client that accepts every job as already done.
const workflowSubmitted = "submit) printf '%s\\n' '{\"sequence\":1,\"state\":\"succeeded\"}';;"

// workflowRun runs the workflow tool, and gives its output, its
// diagnostics and its exit code.
func workflowRun(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errs bytes.Buffer
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	code := made.RunWith(args, strings.NewReader(""), &out, &errs)
	return out.String(), errs.String(), code
}

// workflowFixture is a checkout with a clay ball, a renderer, and an
// Azazel client that answers with the cases given. The test stands in it.
func workflowFixture(t *testing.T, cases string) string {
	t.Helper()
	checkout := renderCheckout(t)
	put(t, checkout, "scene.yaml", string(sets.ClayBall()))
	queue := renderScript(t, cases)
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv(renderHomeVariable, t.TempDir())
	t.Setenv(queueVariable, queue.root)
	t.Setenv(azazelVariable, queue.binary)
	t.Chdir(checkout)
	return checkout
}

// workflowProgram writes an executable file, replacing what was there.
func workflowProgram(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

// workflowOutside stands in a folder that is no checkout.
func workflowOutside(t *testing.T) {
	t.Helper()
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv(checkoutEnvironment, "")
	t.Chdir(t.TempDir())
}

// TestRenderSubmitsAJobAndPrintsItsReceiptAndOutput
//
//	tests: workflow.render, workflow.printSubmission, newRenderFolder
//	behaviour: render submits the set to Azazel and prints the job's state and where its picture goes
//	added: 2026-12-11
//	anti-test of: TestRenderDryRunChecksArgumentsWithoutStartingWork
func TestRenderSubmitsAJobAndPrintsItsReceiptAndOutput(t *testing.T) {
	workflowFixture(t, workflowSubmitted)
	out, errs, code := workflowRun(t, "render", "scene.yaml")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	wants(t, out, "Azazel job 1 succeeded", "Output ", "preview.png")
}

// TestRenderWaitPrintsTheFinishedReceiptWhenTheOutputExists
//
//	tests: workflow.render, workflow.waitForRender
//	behaviour: render --wait ends with the finished receipt once every requested output is on disk
//	added: 2026-12-11
func TestRenderWaitPrintsTheFinishedReceiptWhenTheOutputExists(t *testing.T) {
	workflowFixture(t, "submit) out=$(grep -o '\"--out\",\"[^\"]*\"' \"$4\" | cut -d'\"' -f4); : > \"$out\"; "+
		"printf '%s\\n' '{\"sequence\":1,\"state\":\"succeeded\"}';;")
	out, errs, code := workflowRun(t, "render", "--wait", "scene.yaml")
	if code != 0 || strings.Count(out, "Azazel job 1 succeeded") != 2 {
		t.Fatalf("exit %d, output %q, errors %q", code, out, errs)
	}
}

// TestRenderWaitRefusesASuccessWhoseOutputIsMissing
//
//	tests: workflow.waitForRender
//	behaviour: render --wait fails when a success has no picture, or when the queue cannot be asked
//	added: 2026-12-11
//	anti-test of: TestRenderWaitPrintsTheFinishedReceiptWhenTheOutputExists
func TestRenderWaitRefusesASuccessWhoseOutputIsMissing(t *testing.T) {
	workflowFixture(t, workflowSubmitted)
	_, errs, code := workflowRun(t, "render", "--wait", "scene.yaml")
	if code == 0 || !strings.Contains(errs, "reported success but") {
		t.Fatalf("exit %d, errors %q", code, errs)
	}
	workflowFixture(t, "submit) printf '%s\\n' '{\"sequence\":1,\"state\":\"running\"}';;\nstatus) exit 1;;")
	_, errs, code = workflowRun(t, "render", "--wait", "scene.yaml")
	if code == 0 || !strings.Contains(errs, "run Azazel status") {
		t.Fatalf("exit %d, errors %q", code, errs)
	}
}

// TestRenderRefusesWhatItCannotSubmit
//
//	tests: workflow.render, newRenderFolder, workflow.located
//	behaviour: bad files, workers, queues, renders paths, films and places each stop render
//	added: 2026-12-11
func TestRenderRefusesWhatItCannotSubmit(t *testing.T) {
	checkout := workflowFixture(t, workflowSubmitted)
	put(t, checkout, "gpu.yaml", strings.Replace(slashCheckJob, "renderer: cpu", "renderer: gpu-native", 1))
	put(t, checkout, "film.yaml", renderFilm(""))
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"missing file", "", []string{"render", "missing.yaml"}, nil},
		{"workers on a gpu job", "applies to CPU renders", []string{"render", "--cpu-workers", "2", "gpu.yaml"}, nil},
		{"film preview", "use final for films", []string{"render", "film.yaml"}, nil},
		{"no queue", "no Azazel queue", []string{"render", "scene.yaml"},
			func(t *testing.T) { t.Setenv(queueVariable, "") }},
		{"relative renders", "absolute renders path", []string{"render", "scene.yaml"},
			func(t *testing.T) { t.Setenv(renderHomeVariable, "relative") }},
		{"renders is a file", "", []string{"render", "scene.yaml"},
			func(t *testing.T) { t.Setenv(renderHomeVariable, filepath.Join(checkout, "scene.yaml")) }},
		{"outside a checkout", "not inside a slayer checkout", []string{"render", "scene.yaml"}, workflowOutside},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// TestRenderPrintsTheHoldOfAPausedQueue
//
//	tests: workflow.printSubmission, renderQueue.submit
//	behaviour: a job accepted into a paused queue is printed with the hold and is not an error
//	added: 2026-12-11
//	anti-test of: TestRenderRefusesWhatItCannotSubmit
func TestRenderPrintsTheHoldOfAPausedQueue(t *testing.T) {
	workflowFixture(t, "submit) printf '%s\\n' '{\"sequence\":1,\"state\":\"queued\"}';;\n"+
		"status) printf '%s\\n' '{\"paused\":\"hold\",\"jobs\":[{\"sequence\":1,\"state\":\"queued\"}]}';;")
	out, errs, code := workflowRun(t, "render", "scene.yaml")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	wants(t, out, "Azazel job 1 queued", "paused: hold")
}

// TestRenderStatusPrintsEachStateOfAJob
//
//	tests: workflow.renderStatus, printRenderReceipt, readRenderQueue
//	behaviour: render-status prints a job's state, the held reason, and any dispatch problem
//	added: 2026-12-11
func TestRenderStatusPrintsEachStateOfAJob(t *testing.T) {
	workflowFixture(t, "status) printf '%s\\n' '{\"jobs\":["+
		"{\"sequence\":1,\"state\":\"succeeded\"},"+
		"{\"sequence\":2,\"state\":\"failed\",\"result\":{\"reason\":\"no light\"}},"+
		"{\"sequence\":3,\"state\":\"queued\",\"held\":\"memory\"},"+
		"{\"sequence\":4,\"state\":\"running\"}]}';;")
	for _, trial := range []struct{ number, want string }{
		{"1", "Azazel job 1 succeeded"},
		{"2", "no light"},
		{"3", "Dispatch is idle"},
		{"4", "Azazel job 4 running"},
	} {
		out, errs, code := workflowRun(t, "render-status", trial.number)
		if code != 0 || !strings.Contains(out, trial.want) {
			t.Errorf("job %s: exit %d, output %q, errors %q", trial.number, code, out, errs)
		}
	}
}

// TestRenderStatusRefusesBadNumbersQueuesAndClients
//
//	tests: workflow.renderStatus, readRenderQueue
//	behaviour: render-status refuses a missing or bad job number, no queue, or an unknown job
//	added: 2026-12-11
//	anti-test of: TestRenderStatusPrintsEachStateOfAJob
func TestRenderStatusRefusesBadNumbersQueuesAndClients(t *testing.T) {
	workflowFixture(t, "status) printf '%s\\n' '{\"jobs\":[]}';;")
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"no number", "one Azazel job number", []string{"render-status"}, nil},
		{"not a number", "positive Azazel job number", []string{"render-status", "abc"}, nil},
		{"zero", "positive Azazel job number", []string{"render-status", "0"}, nil},
		{"unknown job", "no Azazel job numbered 9", []string{"render-status", "9"}, nil},
		{"no queue", "no Azazel queue", []string{"render-status", "1"},
			func(t *testing.T) { t.Setenv(queueVariable, "") }},
		{"settings that will not read", "", []string{"render-status", "1"}, func(t *testing.T) {
			t.Setenv("SLAYER_CONFIG", t.TempDir())
		}},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// TestAssessRunsTheCheckoutRendererOnTheFile
//
//	tests: workflow.assess, workflow.command, checkoutSlayer
//	behaviour: assess runs the checkout's slayer on the file, naming the original of a working copy
//	added: 2026-12-11
func TestAssessRunsTheCheckoutRendererOnTheFile(t *testing.T) {
	checkout := workflowFixture(t, workflowSubmitted)
	workflowProgram(t, filepath.Join(checkout, "bin", "slayer"), "#!/bin/sh\necho slayer-ran \"$@\"\n")
	out, errs, code := workflowRun(t, "assess", "scene.yaml")
	if code != 0 || !strings.Contains(out, "slayer-ran assess ") || strings.Contains(out, "--source-path") {
		t.Fatalf("exit %d, output %q, errors %q", code, out, errs)
	}
	original := filepath.Join(checkout, "authored.yaml")
	put(t, checkout, "copy/"+edits.SceneFile, string(sets.ClayBall()))
	put(t, checkout, "copy/"+sourceRecord, `"`+original+`"`)
	out, errs, code = workflowRun(t, "assess", "copy/"+edits.SceneFile)
	if code != 0 || !strings.Contains(out, "--source-path "+original) {
		t.Fatalf("exit %d, output %q, errors %q", code, out, errs)
	}
}

// TestAssessRefusesWhatItCannotRun
//
//	tests: workflow.assess, checkoutSlayer, workflow.command
//	behaviour: assess refuses no file, no checkout, no or odd renderer, a bad record or a failing check
//	added: 2026-12-11
//	anti-test of: TestAssessRunsTheCheckoutRendererOnTheFile
func TestAssessRefusesWhatItCannotRun(t *testing.T) {
	checkout := workflowFixture(t, workflowSubmitted)
	slayer := filepath.Join(checkout, "bin", "slayer")
	outside := filepath.Join(t.TempDir(), "elsewhere")
	workflowProgram(t, outside, "#!/bin/sh\nexit 0\n")
	put(t, checkout, "bad/"+edits.SceneFile, "scene: {}\n")
	put(t, checkout, "bad/"+sourceRecord, "7")
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"no file", "needs one set or job file", []string{"assess"}, nil},
		{"outside a checkout", "not inside a slayer checkout", []string{"assess", "scene.yaml"}, workflowOutside},
		{"bad record", "absolute authored path", []string{"assess", "bad/" + edits.SceneFile}, nil},
		{"not built", "is not built", []string{"assess", "scene.yaml"},
			func(t *testing.T) { _ = os.Remove(slayer) }},
		{"linked outside", "outside the checkout", []string{"assess", "scene.yaml"}, func(t *testing.T) {
			_ = os.Remove(slayer)
			if err := os.Symlink(outside, slayer); err != nil {
				t.Fatal(err)
			}
		}},
		{"not executable", "not an executable file", []string{"assess", "scene.yaml"}, func(t *testing.T) {
			_ = os.Remove(slayer)
			put(t, checkout, "bin/slayer", "text")
		}},
		{"failing check", "slayer assess", []string{"assess", "scene.yaml"}, func(t *testing.T) {
			workflowProgram(t, slayer, "#!/bin/sh\nexit 3\n")
		}},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// TestTestVerbRunsGameFromTheCheckoutRoot
//
//	tests: workflow.test, workflow.command
//	behaviour: test and test release run Game from the checkout root with the declared arguments
//	added: 2026-12-11
func TestTestVerbRunsGameFromTheCheckoutRoot(t *testing.T) {
	checkout := workflowFixture(t, workflowSubmitted)
	bin := t.TempDir()
	workflowProgram(t, filepath.Join(bin, "game"), "#!/bin/sh\necho game-ran \"$@\" in $(pwd -P)\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	resolved, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		args []string
		want string
	}{
		{[]string{"test"}, "game-ran check in " + resolved},
		{[]string{"test", "release"}, "game-ran run ship-ready in " + resolved},
	} {
		out, errs, code := workflowRun(t, trial.args...)
		if code != 0 || !strings.Contains(out, trial.want) {
			t.Errorf("%v: exit %d, output %q, errors %q", trial.args, code, out, errs)
		}
	}
}

// TestTestVerbRefusesUnknownScopesFailingGameAndOutsideCheckouts
//
//	tests: workflow.test, workflow.located
//	behaviour: test refuses an unknown scope, a failing Game, or a place that is no checkout
//	added: 2026-12-11
//	anti-test of: TestTestVerbRunsGameFromTheCheckoutRoot
func TestTestVerbRefusesUnknownScopesFailingGameAndOutsideCheckouts(t *testing.T) {
	workflowFixture(t, workflowSubmitted)
	bin := t.TempDir()
	workflowProgram(t, filepath.Join(bin, "game"), "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"unknown scope", "usage: test [release]", []string{"test", "everything"}, nil},
		{"failing game", "game check", []string{"test"}, nil},
		{"outside a checkout", "not inside a slayer checkout", []string{"test"}, workflowOutside},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// TestSketchRefusesNoWordsAnEmptySourceAndUnreachablePlaces
//
//	tests: workflow.sketch
//	behaviour: sketch refuses no words, an empty --from, a missing source set or a place with no checkout
//	added: 2026-12-11
//	anti-test of: TestSketchSavesASetFromARecordedLocalModelReply
func TestSketchRefusesNoWordsAnEmptySourceAndUnreachablePlaces(t *testing.T) {
	workflowFixture(t, workflowSubmitted)
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"no words", "needs words describing a scene", []string{"sketch"}, nil},
		{"empty source", "--from needs a set file", []string{"sketch", "--from=", "a ball"}, nil},
		{"missing source", "cannot read source set", []string{"sketch", "--from", "missing.yaml", "a ball"}, nil},
		{"engineering question", "engineering conversation",
			[]string{"sketch", "how does the azazel render queue work"}, nil},
		{"engine without a family", "", []string{"sketch", "design an engine"}, nil},
		{"outside a checkout", "not inside a slayer checkout", []string{"sketch", "a ball"}, workflowOutside},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// TestRefineRefusesNoFileBadThemesMissingSetsAndOutsideCheckouts
//
//	tests: workflow.refine, workflow.refineTheme
//	behaviour: refine refuses no file, an unknown theme, a set that is not there, and no checkout
//	added: 2026-12-11
func TestRefineRefusesNoFileBadThemesMissingSetsAndOutsideCheckouts(t *testing.T) {
	workflowFixture(t, workflowSubmitted)
	for _, trial := range []struct {
		name, want string
		args       []string
		before     func(t *testing.T)
	}{
		{"no file", "refine needs a set file", []string{"refine"}, nil},
		{"unknown theme", "unknown theme", []string{"refine", "--theme", "loud", "scene.yaml"}, nil},
		{"missing set", "", []string{"refine", "missing.yaml"}, nil},
		{"outside a checkout", "not inside a slayer checkout", []string{"refine", "scene.yaml"}, workflowOutside},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if trial.before != nil {
				trial.before(t)
			}
			_, errs, code := workflowRun(t, trial.args...)
			if code == 0 || !strings.Contains(errs, trial.want) {
				t.Fatalf("exit %d, errors %q", code, errs)
			}
		})
	}
}

// refineFixture is a checkout with the human set and the recorded replies.
func refineFixture(t *testing.T) string {
	t.Helper()
	checkout := renderCheckout(t)
	for _, name := range []string{"human.set.yaml", "rash-replay.jsonl"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, checkout, name, string(raw))
	}
	t.Setenv("SLAYER_RENDERS", t.TempDir())
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv("NO_COLOR", "1")
	t.Chdir(checkout)
	return checkout
}

// TestRefineAnswersAWordTurnGivenOnTheLine
//
//	tests: workflow.refine, workflow.refineTheme
//	behaviour: refine with words runs one recorded turn on a working copy and ends
//	added: 2026-12-11
func TestRefineAnswersAWordTurnGivenOnTheLine(t *testing.T) {
	refineFixture(t)
	out, errs, code := workflowRun(t, "refine", "human.set.yaml", "--replay", "rash-replay.jsonl",
		"Set the hip breadth multiplier to 1.04, keeping shoulder breadth unchanged.")
	if code != 0 {
		t.Fatalf("exit %d, output %q, errors %q", code, out, errs)
	}
}

// TestRefineInAShellOpensThePromptAndEndsWithItsInput
//
//	tests: workflow.refine, workflow.refineTheme
//	behaviour: refine typed in a shell with no words opens the prompt and ends when input ends
//	added: 2026-12-11
//	anti-test of: TestRefineAnswersAWordTurnGivenOnTheLine
func TestRefineInAShellOpensThePromptAndEndsWithItsInput(t *testing.T) {
	checkout := refineFixture(t)
	out := session(t, checkout, "refine human.set.yaml --replay rash-replay.jsonl\nexit\necho done=$?\n")
	wants(t, out, "Working set", "done=0")
}

// TestRefineDryRunNamesTheCopyWithoutOpeningASession
//
//	tests: workflow.refine
//	behaviour: refine --dry-run says which set it would copy and opens nothing, even outside a checkout
//	added: 2026-12-11
//	anti-test of: TestRefineRefusesNoFileBadThemesMissingSetsAndOutsideCheckouts
func TestRefineDryRunNamesTheCopyWithoutOpeningASession(t *testing.T) {
	workflowOutside(t)
	out, errs, code := workflowRun(t, "refine", "--dry-run", "scene.yaml")
	if code != 0 || !strings.Contains(out, "Refine a copy of scene.yaml") {
		t.Fatalf("exit %d, output %q, errors %q", code, out, errs)
	}
}

// TestShellWorkflowRunsOnlyOutsideAView
//
//	tests: shell.runWorkflow
//	behaviour: a workflow verb typed inside a virtual view is refused with its name
//	added: 2026-12-11
func TestShellWorkflowRunsOnlyOutsideAView(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "manufactory/manufacture/animals/whales/whales.go", "package whales\n")
	out := session(t, root, "taxa\nrender-status 1 2>&1\n")
	wants(t, out, "render-status runs only outside a view")
}

// TestShellWorkflowPrintsAJobStatusAtTheCheckout
//
//	tests: shell.runWorkflow, workflow.screen
//	behaviour: render-status typed at the checkout prints the job through the shell's own screen
//	added: 2026-12-11
//	anti-test of: TestShellWorkflowRunsOnlyOutsideAView
func TestShellWorkflowPrintsAJobStatusAtTheCheckout(t *testing.T) {
	checkout := workflowFixture(t, "status) printf '%s\\n' '{\"jobs\":[{\"sequence\":1,\"state\":\"succeeded\"}]}';;")
	out := session(t, checkout, "render-status 1\n")
	wants(t, out, "Azazel job 1 succeeded")
}

// TestIsGameTestClaimsTheWorkflowForms
//
//	tests: isGameTest
//	behaviour: no arguments, release, --help and --dry-run belong to the test verb
//	added: 2026-12-11
func TestIsGameTestClaimsTheWorkflowForms(t *testing.T) {
	for _, args := range [][]string{nil, {"release"}, {"--help"}, {"--dry-run"}} {
		if !isGameTest(args) {
			t.Errorf("%v was left to the shell", args)
		}
	}
}

// TestIsGameTestLeavesShellExpressionsToTheInterpreter
//
//	tests: isGameTest
//	behaviour: a test expression such as -d . or a bare word is not the workflow verb
//	added: 2026-12-11
//	anti-test of: TestIsGameTestClaimsTheWorkflowForms
func TestIsGameTestLeavesShellExpressionsToTheInterpreter(t *testing.T) {
	for _, args := range [][]string{{"-d", "."}, {"word"}} {
		if isGameTest(args) {
			t.Errorf("%v was claimed", args)
		}
	}
}

// TestSlashWorkflowRefusesAnUnknownVerb
//
//	tests: toolFor
//	behaviour: asking for help on a verb that does not exist is an error, not a help page
//	added: 2026-12-11
//	anti-test of: TestSlashWorkflowHelpOffersItsCommands
func TestSlashWorkflowRefusesAnUnknownVerb(t *testing.T) {
	out, _, code := workflowRun(t, "frobnicate", "--help")
	if code == 0 || strings.Contains(out, "frobnicate") {
		t.Fatalf("exit %d, output %q", code, out)
	}
}

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"mvdan.cc/sh/v3/expand"
)

// TestSessionADocumentedFolderSaysItsNoticeAndNoGap
//
//	tests: shell.noticeOf
//	behaviour: entering a folder with a PACKAGE.md says its notice and not the gap line
//	added: 2026-12-11
//	anti-test of: TestSessionGapAndSilence
func TestSessionADocumentedFolderSaysItsNoticeAndNoGap(t *testing.T) {
	out := session(t, smallCheckout(t), "cd manufactory/manufacture/animals/whales\n")
	wants(t, out, "# The whale maker.\n")
	if strings.Contains(out, gapLine) {
		t.Errorf("the gap was said:\n%s", out)
	}
}

// TestCdBelowTheRootIsAllowed
//
//	tests: shell.guard
//	behaviour: cd into a folder below the root moves there and is not refused
//	added: 2026-12-11
//	anti-test of: TestCdAboveRootRefused
func TestCdBelowTheRootIsAllowed(t *testing.T) {
	out := session(t, smallCheckout(t), "cd plain 2>&1\npwd\n")
	wants(t, out, "slash (plain rc-v0.1.10) > pwd")
	if strings.Contains(out, "will not go above") {
		t.Errorf("cd below the root was refused:\n%s", out)
	}
}

// TestWhatReadsAFolderInsideTheRoot
//
//	tests: shell.what
//	behaviour: what reads the PACKAGE.md of a folder inside the root and refuses nothing
//	added: 2026-12-11
//	anti-test of: TestWhatRefusals
func TestWhatReadsAFolderInsideTheRoot(t *testing.T) {
	out := session(t, smallCheckout(t),
		"what manufactory/manufacture/animals/whales 2>&1\necho what=$?\n")
	wants(t, out, "**What it is.** The whale maker.", "\nwhat=0\n")
}

// TestWhichModelNamesAKindTheBooksHold
//
//	tests: shell.whichModel
//	behaviour: which-model names the package whose profile book holds the kind asked for
//	added: 2026-12-11
//	anti-test of: TestWhichRefusals
func TestWhichModelNamesAKindTheBooksHold(t *testing.T) {
	out := session(t, smallCheckout(t), "which-model orca\n")
	wants(t, out, "animals/whales: ", "- orca\n")
}

// TestWhichSetSaysNothingForAnUnnamedScene
//
//	tests: shell.whichSet
//	behaviour: which-set of a scene the registry does not hold says so and lists no scene
//	added: 2026-12-11
//	anti-test of: TestWhichSetNamedScene
func TestWhichSetSaysNothingForAnUnnamedScene(t *testing.T) {
	out := session(t, smallCheckout(t), "which-set zeppelin-nowhere\n")
	wants(t, out, `nothing in the scenes says "zeppelin-nowhere"`)
	if strings.Contains(out, "scene/named") {
		t.Errorf("a scene was named:\n%s", out)
	}
}

// TestOtherProgramsStillRunFromPATH
//
//	tests: shell.commands, shell.diskOnly
//	behaviour: a program that is not slayer is found on PATH and runs
//	added: 2026-12-11
//	anti-test of: TestSlayerIsNotFromPath
func TestOtherProgramsStillRunFromPATH(t *testing.T) {
	elsewhere := t.TempDir()
	executable(t, elsewhere, "shell-elsewhere", "#!/bin/sh\necho from PATH\n")
	t.Setenv("PATH", elsewhere+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out := session(t, smallCheckout(t), "shell-elsewhere\n"); !strings.Contains(out, "from PATH\n") {
		t.Errorf("a program on PATH did not run: %q", out)
	}
}

// TestAnExampleThatIsMissingIsReported
//
//	tests: toolFor
//	behaviour: slash's own verbs fail the example check when the tests hold none of their examples
//	added: 2026-12-11
//	anti-test of: TestToolHoldsItsExamples
func TestAnExampleThatIsMissingIsReported(t *testing.T) {
	// A pzm that never checked for the examples passes the positive, where
	// all are present, and fails here.
	var errs bytes.Buffer
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	err := made.Examples(fstest.MapFS{"empty_test.go": {
		Data: []byte("package main\n")}})
	if err == nil || !strings.Contains(err.Error(), "Example") {
		t.Fatalf("Examples returned %v", err)
	}
}

// TestPreflightDoesNotReceiveAVariableThatIsNotExported
//
//	tests: shell.commands
//	behaviour: a shell variable that is not exported is not in the environment of the checkout slayer
//	added: 2026-12-11
//	anti-test of: TestPreflightReceivesTheShellsEffectiveEnvironment
func TestPreflightDoesNotReceiveAVariableThatIsNotExported(t *testing.T) {
	root := smallCheckout(t)
	t.Setenv("SLAYER_CACHE", "")
	os.Unsetenv("SLAYER_CACHE")
	executable(t, root, "bin/slayer",
		"#!/bin/sh\nprintf 'cache=%s\\n' \"${SLAYER_CACHE-unset}\"\n")
	out := session(t, root, "SLAYER_CACHE=/private\npre-flight\n")
	wants(t, out, "cache=unset\n")
	if strings.Contains(out, "cache=/private") {
		t.Errorf("an unexported variable was passed: %q", out)
	}
}

// TestDirectoryCommandsFollowALinkThatStaysInsideTheCheckout
//
//	tests: shell.what, shell.guard
//	behaviour: what and cd follow a link whose target is inside the checkout
//	added: 2026-12-11
//	anti-test of: TestDirectoryCommandsFollowOnlyLinksInsideTheCheckout
func TestDirectoryCommandsFollowALinkThatStaysInsideTheCheckout(t *testing.T) {
	root := smallCheckout(t)
	if err := os.Symlink(root+"/manufactory/manufacture", root+"/away"); err != nil {
		t.Fatal(err)
	}
	out := session(t, root, "what away 2>&1\necho what=$?\ncd away 2>&1\necho cd=$?\n")
	wants(t, out, "The manufactory makes objects.", "\nwhat=0\n", "\ncd=0\n")
}

// TestBuiltinDirectoryCommandsInsideTheCheckoutAreAllowed
//
//	tests: shell.guard
//	behaviour: command cd, builtin cd, pushd and popd inside the checkout move and are not refused
//	added: 2026-12-11
//	anti-test of: TestDirectoryBuiltinAliasesAndStackUseTheSameCheckoutBoundary
func TestBuiltinDirectoryCommandsInsideTheCheckoutAreAllowed(t *testing.T) {
	root := smallCheckout(t)
	out := session(t, root, "command cd plain 2>&1\npwd\nbuiltin cd .. 2>&1\n"+
		"pushd plain 2>&1\npopd 2>&1\npwd\n")
	if strings.Contains(out, "will not") || !strings.HasSuffix(out, root+"\n") {
		t.Fatalf("transcript is %q", out)
	}
}

// TestCheckoutCommandsAcceptTargetsInsideTheCheckout
//
//	tests: shell.commands, withinCheckout
//	behaviour: a link to a file inside the checkout is run as the slayer and read as a package file
//	added: 2026-12-11
//	anti-test of: TestCheckoutCommandsRejectExternalFileTargets
func TestCheckoutCommandsAcceptTargetsInsideTheCheckout(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/local", "#!/bin/sh\nprintf 'local executable ran\\n'\n")
	for link, target := range map[string]string{
		"bin/slayer":       "local",
		"plain/PACKAGE.md": "../manufactory/manufacture/PACKAGE.md",
	} {
		if err := os.Symlink(target, root+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
	out := session(t, root, "pre-flight 2>&1\necho bin=$?\nwhat plain 2>&1\necho what=$?\n")
	wants(t, out, "local executable ran", "\nbin=0\n", "The manufactory makes objects.", "\nwhat=0\n")
}

// TestReadsOfPresentFilesReachTheCaller
//
//	tests: hasGoFiles, topComment
//	behaviour: a folder with Go source is seen to have it and a set's top comment is read whole
//	added: 2026-12-11
//	anti-test of: TestReadFailuresReachTheCaller
func TestReadsOfPresentFilesReachTheCaller(t *testing.T) {
	root := t.TempDir()
	put(t, root, "pkg/code.go", "package pkg\n")
	put(t, root, "set.yaml", "# first words\n# more words\nscene: {}\n")
	comment, err := topComment(filepath.Join(root, "set.yaml"))
	if !hasGoFiles(root+"/pkg") || err != nil || comment != "first words more words" {
		t.Fatalf("hasGoFiles %v, comment %q, error %v", hasGoFiles(root+"/pkg"),
			comment, err)
	}
}

// TestProfileKindsOfAFolderWithNoBooksAreNone
//
//	tests: profileKinds
//	behaviour: a folder with no profile book, or a book with no profiles, gives no kinds and no error
//	added: 2026-12-11
//	anti-test of: TestProfileBooksReadKindsAndRejectUnreadablePaths
func TestProfileKindsOfAFolderWithNoBooksAreNone(t *testing.T) {
	root := t.TempDir()
	if got, err := profileKinds(root); err != nil || len(got) != 0 {
		t.Fatalf("empty folder gave %v, %v", got, err)
	}
	put(t, root, "empty-profiles.yaml", "other: 1\n")
	if got, err := profileKinds(root); err != nil || len(got) != 0 {
		t.Fatalf("book with no profiles gave %v, %v", got, err)
	}
}

// TestShellLookupsAnswerInAWellFormedCheckout
//
//	tests: shell.what, shell.whichModel, shell.whichSet
//	behaviour: what, which-model and which-set all answer and succeed in a checkout that has what they read
//	added: 2026-12-11
//	anti-test of: TestShellReportsEachLookupRefusal
func TestShellLookupsAnswerInAWellFormedCheckout(t *testing.T) {
	out := session(t, smallCheckout(t), "what manufactory/manufacture 2>&1\necho what=$?\n"+
		"which-model orca 2>&1\necho model=$?\nwhich-set zappy 2>&1\necho set=$?\n")
	wants(t, out, "\nwhat=0\n", "\nmodel=0\n", "\nset=0\n")
}

// TestShellEntryAtTheRootOpensTheShell
//
//	tests: walkFrom
//	behaviour: slash shell begun in a usable checkout runs its input and succeeds
//	added: 2026-12-11
//	anti-test of: TestShellEntryAcceptsOnlyAUsableCheckout
func TestShellEntryAtTheRootOpensTheShell(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("echo opened\n"), &out, &errs)
	if status != 0 || errs.Len() != 0 || !strings.Contains(out.String(), "opened\n") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(), errs.String())
	}
}

// TestShellRunsACommandOnceItIsCompleted
//
//	tests: shell.command
//	behaviour: a command that is finished on a later line runs, so what it makes exists
//	added: 2026-12-11
//	anti-test of: TestShellRunsCompleteMultilineCommandAndLeavesUnfinishedInputAlone
func TestShellRunsACommandOnceItIsCompleted(t *testing.T) {
	root := smallCheckout(t)
	out := session(t, root, "echo made > created && (\necho inner\n)\n")
	wants(t, out, "inner\n")
	if _, err := os.Stat(filepath.Join(root, "created")); err != nil {
		t.Fatalf("the completed command did not run: %v", err)
	}
}

// TestExecuteRunsAValidCommand
//
//	tests: shell.execute
//	behaviour: execute runs a valid command to its output and says nothing of an error
//	added: 2026-12-11
//	anti-test of: TestExecuteRejectsSyntaxAndReportsCancellation
func TestExecuteRunsAValidCommand(t *testing.T) {
	var output bytes.Buffer
	root := smallCheckout(t)
	inside, err := open(root, root, nil, &output)
	if err != nil {
		t.Fatal(err)
	}
	inside.execute(context.Background(), "echo fine")
	if output.String() != "fine\n" {
		t.Fatalf("output is %q", output.String())
	}
}

// TestFindRootStopsAtTheNearestSlayerModule
//
//	tests: findRoot
//	behaviour: when a nested folder is itself a slayer module the nested folder is the root
//	added: 2026-12-11
//	anti-test of: TestFindRootSkipsNestedModule
func TestFindRootStopsAtTheNearestSlayerModule(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	put(t, root, "nested/go.mod", "module "+moduleName+"\n")
	got, err := findRoot(filepath.Join(root, "nested"))
	if err != nil || got != filepath.Join(root, "nested") {
		t.Fatalf("findRoot = %q, %v", got, err)
	}
}

// TestBranchOfAShortHeadIsKeptWhole
//
//	tests: branch
//	behaviour: a detached head shorter than a short hash is given whole
//	added: 2026-12-11
//	anti-test of: TestBranch
func TestBranchOfAShortHeadIsKeptWhole(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".git/HEAD", "abc\n")
	if got := branch(root); got != "abc" {
		t.Fatalf("branch = %q; want abc", got)
	}
}

// TestWithinCheckoutRefusesALinkThatLeaves
//
//	tests: within, withinCheckout
//	behaviour: a path that is inside by name but is a link out is not within the checkout
//	added: 2026-12-11
//	anti-test of: TestWithin
func TestWithinCheckoutRefusesALinkThatLeaves(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "out")
	if !within(root, link) || withinCheckout(root, link) {
		t.Errorf("within %v, withinCheckout %v; want true, false",
			within(root, link), withinCheckout(root, link))
	}
	if !withinCheckout(root, root) {
		t.Error("the root is not within itself")
	}
}

// TestLocateCheckoutFromAnExecutableOutsideAnyCheckoutRefuses
//
//	tests: locateCheckout
//	behaviour: with no setting and a binary outside any checkout locating a checkout fails with advice
//	added: 2026-12-11
//	anti-test of: TestLocateCheckoutUsesTheExecutableAndAllowsAnOverride
func TestLocateCheckoutFromAnExecutableOutsideAnyCheckoutRefuses(t *testing.T) {
	settingsText(t, "team Night_Owls\n")
	binary := filepath.Join(t.TempDir(), "slash")
	put(t, filepath.Dir(binary), "slash", "")
	start := func() (string, error) { return binary, nil }
	_, err := locateCheckout(t.TempDir(), start)
	if err == nil || !strings.Contains(err.Error(), "run Slash from a checked-out") {
		t.Fatalf("locateCheckout returned %v", err)
	}
}

// TestCodeObservesNothingForADifferentTest
//
//	tests: observedTest.Write
//	behaviour: run lines of other tests, and of a longer subtest name, are not the one asked for
//	added: 2026-12-11
//	anti-test of: TestCodeObservesExactSubtestEvenAcrossWrites
func TestCodeObservesNothingForADifferentTest(t *testing.T) {
	seen := observedTest{name: "TestRoot/alpha"}
	seen.Write([]byte("=== RUN   TestOther\n=== RUN   TestRoot/alphabet\n=== RUN   TestRoot/alp"))
	if seen.found {
		t.Fatal("matched a test that was not asked for")
	}
}

// TestCodeProgressStaysHiddenWhileOutputIsFlowing
//
//	tests: codeProgress.tick, codeStream.Write
//	behaviour: no status is drawn after a partial line of output, and a full line is passed on alone
//	added: 2026-12-11
//	anti-test of: TestCodeProgressClearsBeforeProgramOutput
func TestCodeProgressStaysHiddenWhileOutputIsFlowing(t *testing.T) {
	var display bytes.Buffer
	start := time.Now()
	progress := &codeProgress{out: &display, label: "Game test", quietSince: start}
	stream := codeStream{progress: progress, out: &display}
	stream.Write([]byte("partial"))
	progress.tick(start.Add(time.Hour))
	stream.Write([]byte(" line\n"))
	if display.String() != "partial line\n" {
		t.Fatalf("display is %q", display.String())
	}
}

// TestTurtlePipelineOfSucceedingCommandsExitsZero
//
//	tests: turtleCommands
//	behaviour: a pipeline of commands that all succeed exits zero and writes what flowed through it
//	added: 2026-12-11
//	anti-test of: TestTurtlePipelinesForwardStreamsAndPreserveFailure
func TestTurtlePipelineOfSucceedingCommandsExitsZero(t *testing.T) {
	root := smallCheckout(t)
	out := session(t, root, "printf 'ball\\n' | tee saved | cat > received\necho pipeline=$?\n")
	wants(t, out, "\npipeline=0\n")
	raw, err := os.ReadFile(filepath.Join(root, "received"))
	if err != nil || string(raw) != "ball\n" {
		t.Fatalf("received = %q, %v", raw, err)
	}
}

// TestNestedCommandsThatAreNotSlayerRunTheirOwnProgram
//
//	tests: turtleCommands
//	behaviour: nested env and xargs of an ordinary program run it and never hand off to the checkout slayer
//	added: 2026-12-11
//	anti-test of: TestNestedTurtleCommandsUseTheSameCheckoutHandoff
func TestNestedCommandsThatAreNotSlayerRunTheirOwnProgram(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'checkout|%s\\n' \"$1\"\n")
	out := session(t, root, "env printf 'plain\\n'\nprintf 'x\\n' | xargs echo got\n")
	wants(t, out, "\nplain\n", "\ngot x\n")
	if strings.Contains(out, "checkout|") {
		t.Fatalf("the checkout slayer ran: %q", out)
	}
}

// TestTurtleFileOperationsAtTheRootStayAtTheRoot
//
//	tests: turtleCommands
//	behaviour: file operations from the root make their files at the root and not in a folder below
//	added: 2026-12-11
//	anti-test of: TestTurtleFileOperationsUseShellDirectory
func TestTurtleFileOperationsAtTheRootStayAtTheRoot(t *testing.T) {
	root := smallCheckout(t)
	out := session(t, root, "cp plain/notes.txt copy.txt\ncat copy.txt\n")
	wants(t, out, "\nno code here\n")
	if _, err := os.Stat(filepath.Join(root, "copy.txt")); err != nil {
		t.Errorf("the copy is not at the root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "plain", "copy.txt")); !os.IsNotExist(err) {
		t.Errorf("the copy is in the folder below: %v", err)
	}
}

// TestNestedTurtleDirectoryChangeAtTheRootRunsSlayerFromTheRoot
//
//	tests: turtleCommands
//	behaviour: execdir on a file at the root runs the checkout slayer from the root folder
//	added: 2026-12-11
//	anti-test of: TestNestedTurtleDirectoryChangeKeepsSlayerInTheCheckout
func TestNestedTurtleDirectoryChangeAtTheRootRunsSlayerFromTheRoot(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'child leaf=%s\\n' \"${PWD##*/}\"\n")
	out := session(t, root, "find . -maxdepth 1 -name go.mod -execdir pre-flight ';'\n")
	wants(t, out, "\nchild leaf="+filepath.Base(root)+"\n")
}

// TestEffectiveEnvironmentOfNothingVisitsNothing
//
//	tests: effectiveEnvironment.Each
//	behaviour: Each over an empty environment never calls the visitor
//	added: 2026-12-11
//	anti-test of: TestEffectiveEnvironmentEachCanStopAtTheFirstEntry
func TestEffectiveEnvironmentOfNothingVisitsNothing(t *testing.T) {
	env := effectiveEnvironment{expand.ListEnviron()}
	calls := 0
	env.Each(func(string, expand.Variable) bool {
		calls++
		return true
	})
	if calls != 0 {
		t.Fatalf("the visitor was called %d times", calls)
	}
}

// TestTurtleNestedProgramsThatSucceedExitZero
//
//	tests: turtleCommands
//	behaviour: nested env and xargs of the checkout slayer pass on its zero exit
//	added: 2026-12-11
//	anti-test of: TestTurtleNestedProgramsPreserveExitAndRefuseMissingCommands
func TestTurtleNestedProgramsThatSucceedExitZero(t *testing.T) {
	root := smallCheckout(t)
	executable(t, root, "bin/slayer", "#!/bin/sh\nprintf 'ok\\n'\n")
	out := session(t, root, "env -i slayer pre-flight\necho child=$?\n"+
		"printf 'item\\n' | xargs pre-flight\necho xargs=$?\n")
	wants(t, out, "\nchild=0\n", "\nxargs=0\n")
}

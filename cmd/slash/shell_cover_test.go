package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"

	"github.com/slayer-engine/slash/cmd/slash/incoming"
	"github.com/slayer-engine/slash/cmd/slash/incoming/mocks"
)

// shellRemoteRow is what git remote -v says of one remote.
const shellRemoteRow = "origin\t/srv/roots/project-road.git (fetch)\n" +
	"origin\t/srv/roots/project-road.git (push)"

// shellPreviewTool is slash with a workflow standing in the checkout at
// root, with its errors in errs.
func shellPreviewTool(t *testing.T, root string, errs *bytes.Buffer) *pzm.Tool {
	t.Helper()
	return toolFor(workflow{ctx: t.Context(), stderr: errs, directory: root,
		inside: &shell{root: root, tools: realTools}})
}

// shellArgumentLogger puts a bin/slayer in root that writes the arguments
// it is given, one to a line, to args.txt beside it.
func shellArgumentLogger(t *testing.T, root string) string {
	t.Helper()
	executable(t, root, "bin/slayer",
		"#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+root+"/args.txt\"\n")
	return filepath.Join(root, "args.txt")
}

// shellPreviewAtATerminal runs args as slash at a pseudo terminal and gives
// the status and what slash said of itself.
func shellPreviewAtATerminal(t *testing.T, root string,
	args ...string) (int, string) {
	t.Helper()
	var errs bytes.Buffer
	_, slave := terminalPair(t)
	status := shellPreviewTool(t, root, &errs).RunWith(args, slave, slave, &errs)
	return status, errs.String()
}

// shellLoggedArguments are the lines the checkout's slayer wrote.
func shellLoggedArguments(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// TestPreviewDefaultsToTheCPURendererAtATerminal
//
//	tests: workflow.preview
//	behaviour: at a terminal preview runs the checkout slayer watch on the file with the CPU renderer
//	added: 2026-12-11
func TestPreviewDefaultsToTheCPURendererAtATerminal(t *testing.T) {
	root := smallCheckout(t)
	logged := shellArgumentLogger(t, root)
	status, said := shellPreviewAtATerminal(t, root, "preview", "set.yaml")
	if status != 0 {
		t.Fatalf("preview exit %d: %s", status, said)
	}
	want := []string{"watch", "--console", filepath.Join(root, "set.yaml"),
		"--renderer=cpu"}
	if got := shellLoggedArguments(t, logged); !equalLines(got, want) {
		t.Fatalf("slayer was given %q; want %q", got, want)
	}
}

// TestPreviewPassesEveryFlagAndTheAuthoredSource
//
//	tests: workflow.preview
//	behaviour: preview hands on each flag it is given and the source a working set came from
//	added: 2026-12-11
//	anti-test of: TestPreviewDefaultsToTheCPURendererAtATerminal
func TestPreviewPassesEveryFlagAndTheAuthoredSource(t *testing.T) {
	root := smallCheckout(t)
	logged := shellArgumentLogger(t, root)
	origin := filepath.Join(t.TempDir(), "authored.yaml")
	put(t, root, sourceRecord, fmt.Sprintf("%q", origin))
	file := filepath.Join(root, edits.SceneFile)
	status, said := shellPreviewAtATerminal(t, root, "preview", "--camera",
		"north", "--label", "dawn", "--emoji", "1F30A", "--renderer", "gpu",
		file)
	if status != 0 {
		t.Fatalf("preview exit %d: %s", status, said)
	}
	want := []string{"watch", "--console", file, "--source-path", origin,
		"--camera=north", "--label=dawn", "--emoji=1F30A", "--renderer=gpu"}
	if got := shellLoggedArguments(t, logged); !equalLines(got, want) {
		t.Fatalf("slayer was given %q; want %q", got, want)
	}
}

// equalLines says whether two lists of lines are the same.
func equalLines(got, want []string) bool {
	return strings.Join(got, "\n") == strings.Join(want, "\n")
}

// TestPreviewRefusesWhatItCannotShow
//
//	tests: workflow.preview
//	behaviour: preview refuses no file, no checkout, no terminal, no built slayer and a bad source record
//	added: 2026-12-11
func TestPreviewRefusesWhatItCannotShow(t *testing.T) {
	root := smallCheckout(t)
	var errs bytes.Buffer
	t.Run("no file", func(t *testing.T) {
		status := shellPreviewTool(t, root, &errs).RunWith(
			[]string{"preview"}, nil, io.Discard, &errs)
		shellRefused(t, status, errs.String(), "needs one set or job file")
	})
	t.Run("no checkout", func(t *testing.T) {
		t.Chdir(t.TempDir())
		errs.Reset()
		status := tool().RunWith([]string{"preview", "set.yaml"}, nil,
			io.Discard, &errs)
		shellRefused(t, status, errs.String(), "not inside a slayer checkout")
	})
	t.Run("no terminal", func(t *testing.T) {
		errs.Reset()
		status := shellPreviewTool(t, root, &errs).RunWith(
			[]string{"preview", "set.yaml"}, strings.NewReader(""),
			io.Discard, &errs)
		shellRefused(t, status, errs.String(), "needs a terminal")
	})
	t.Run("slayer not built", func(t *testing.T) {
		status, said := shellPreviewAtATerminal(t, root, "preview", "set.yaml")
		shellRefused(t, status, said, notBuilt)
	})
	t.Run("source record unreadable", func(t *testing.T) {
		shellArgumentLogger(t, root)
		if err := os.Mkdir(filepath.Join(root, sourceRecord), 0o755); err != nil {
			t.Fatal(err)
		}
		status, said := shellPreviewAtATerminal(t, root, "preview",
			filepath.Join(root, edits.SceneFile))
		shellRefused(t, status, said, sourceRecord)
	})
}

// shellRefused fails unless the status is one and the diagnostic holds want.
func shellRefused(t *testing.T, status int, said, want string) {
	t.Helper()
	if status != 1 || !strings.Contains(said, want) {
		t.Fatalf("status %d, diagnostic %q; want 1 and %q", status, said, want)
	}
}

// TestPreviewDryRunNamesTheFileAndNeedsNothing
//
//	tests: workflow.preview
//	behaviour: preview --dry-run names the file and runs nothing, with no checkout and no terminal
//	added: 2026-12-11
//	anti-test of: TestPreviewRefusesWhatItCannotShow
func TestPreviewDryRunNamesTheFileAndNeedsNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"preview", "--dry-run", "set.yaml"},
		nil, &out, &errs)
	if status != 0 || !strings.Contains(out.String(), "Console preview set.yaml") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// shellLoopRig is a loop over the human scene, as the rash tests make one.
func shellLoopRig(t *testing.T) *loopRig {
	t.Helper()
	return newRig(t)
}

// TestConsolePreviewShowsALabelAnEmojiOrTheFailure
//
//	tests: rashLoop.consolePreview
//	behaviour: consolePreview hands a label or an emoji code to the viewer and says why it failed
//	added: 2026-12-11
func TestConsolePreviewShowsALabelAnEmojiOrTheFailure(t *testing.T) {
	rig := shellLoopRig(t)
	var shown [][2]string
	var failure error
	rig.loop.runPreview = func(_ context.Context, path, label, emoji string) error {
		if path != filepath.Join(rig.folder, edits.SceneFile) {
			t.Errorf("previewed %q", path)
		}
		shown = append(shown, [2]string{label, emoji})
		return failure
	}
	rig.loop.consolePreview(t.Context(), "dawn")
	rig.loop.consolePreview(t.Context(), "emoji  1F30A ")
	failure = errors.New("no room on the screen")
	rig.loop.consolePreview(t.Context(), "")
	if len(shown) != 3 || shown[0] != [2]string{"dawn", ""} ||
		shown[1] != [2]string{"", "1F30A"} {
		t.Errorf("the viewer was given %q", shown)
	}
	if !strings.Contains(rig.out.String(), "no room on the screen") {
		t.Errorf("the failure was not said: %q", rig.out.String())
	}
}

// TestConsolePreviewWithoutAViewerSaysSo
//
//	tests: rashLoop.consolePreview
//	behaviour: consolePreview with no viewer says it needs a terminal and shows nothing
//	added: 2026-12-11
//	anti-test of: TestConsolePreviewShowsALabelAnEmojiOrTheFailure
func TestConsolePreviewWithoutAViewerSaysSo(t *testing.T) {
	rig := shellLoopRig(t)
	rig.loop.consolePreview(t.Context(), "dawn")
	if !strings.Contains(rig.out.String(), "Console preview needs a terminal") {
		t.Errorf("said %q", rig.out.String())
	}
}

// TestSessionStatusSaysAProposalIsWaiting
//
//	tests: rashLoop.sessionStatus
//	behaviour: sessionStatus tells a person with a pending proposal to accept or discard it
//	added: 2026-12-11
func TestSessionStatusSaysAProposalIsWaiting(t *testing.T) {
	rig := shellLoopRig(t)
	rig.loop.pending = &edits.Revision{}
	rig.loop.sessionStatus()
	if !strings.Contains(rig.out.String(), "Type accept or discard.") {
		t.Errorf("said %q", rig.out.String())
	}
}

// TestSessionStatusSaysNothingOfAProposalWhenNoneIsPending
//
//	tests: rashLoop.sessionStatus
//	behaviour: sessionStatus with nothing pending names the working set and not a proposal
//	added: 2026-12-11
//	anti-test of: TestSessionStatusSaysAProposalIsWaiting
func TestSessionStatusSaysNothingOfAProposalWhenNoneIsPending(t *testing.T) {
	rig := shellLoopRig(t)
	rig.loop.sessionStatus()
	said := rig.out.String()
	if !strings.Contains(said, "Working set") ||
		strings.Contains(said, "accept or discard") {
		t.Errorf("said %q", said)
	}
}

// TestChoiceHintNamesTheReplyForEachPendingChoice
//
//	tests: rashLoop.choiceHint
//	behaviour: choiceHint says what to reply for an engine choice, a sketch subject and a part
//	added: 2026-12-11
func TestChoiceHintNamesTheReplyForEachPendingChoice(t *testing.T) {
	for name, want := range map[string]string{
		"engine":  "Reply inline or turbine.",
		"subject": "Describe your new scene, or type cancel.",
		"part":    "Choose a part by name.",
	} {
		rig := shellLoopRig(t)
		switch name {
		case "engine":
			rig.loop.chooseEngine = true
		case "subject":
			rig.loop.awaitSketchSubject = true
		default:
			rig.loop.gadgetChoice = &gadgetPlacementChoice{}
		}
		rig.loop.choiceHint()
		if !strings.Contains(rig.out.String(), want) {
			t.Errorf("%s: said %q; want %q", name, rig.out.String(), want)
		}
	}
}

// TestChoiceHintIsSilentWhenNothingIsPending
//
//	tests: rashLoop.choiceHint
//	behaviour: choiceHint says nothing when no choice is waiting for a reply
//	added: 2026-12-11
//	anti-test of: TestChoiceHintNamesTheReplyForEachPendingChoice
func TestChoiceHintIsSilentWhenNothingIsPending(t *testing.T) {
	rig := shellLoopRig(t)
	rig.loop.choiceHint()
	if rig.out.Len() != 0 {
		t.Errorf("said %q", rig.out.String())
	}
}

// TestACommandOfAViewRunsItsItem
//
//	tests: shell.commands, shell.viewOnce
//	behaviour: a view that is not the taxa runs the item a command names, from the folder that holds it
//	added: 2026-12-11
func TestACommandOfAViewRunsItsItem(t *testing.T) {
	root := smallCheckout(t)
	shown := NewMockview(gomock.NewController(t))
	shown.EXPECT().title().Return("probe").AnyTimes()
	shown.EXPECT().where("item").Return([]string{"folder"})
	shown.EXPECT().run(gomock.Any(), "folder", "item", []string{"one"}).
		DoAndReturn(func(here interp.HandlerContext, _, _ string, _ []string) error {
			fmt.Fprintln(here.Stdout, "item ran")
			return nil
		})
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.views = []view{shown}
	inside.loop(t.Context(), scripted(strings.NewReader("probe item one\n"), &out))
	if !strings.Contains(out.String(), "item ran\n") {
		t.Errorf("transcript is %q", out.String())
	}
}

// TestAViewItemInNoFolderIsRefused
//
//	tests: shell.commands, shell.viewOnce
//	behaviour: a view that holds no such item refuses the command and runs nothing
//	added: 2026-12-11
//	anti-test of: TestACommandOfAViewRunsItsItem
func TestAViewItemInNoFolderIsRefused(t *testing.T) {
	root := smallCheckout(t)
	shown := NewMockview(gomock.NewController(t))
	shown.EXPECT().title().Return("probe").AnyTimes()
	shown.EXPECT().where("item").Return(nil)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.views = []view{shown}
	inside.loop(t.Context(), scripted(strings.NewReader("probe item 2>&1\n"), &out))
	if !strings.Contains(out.String(), "no probe item item") {
		t.Errorf("transcript is %q", out.String())
	}
}

// TestHelpSlashPrintsTheGuideInAScript
//
//	tests: shell.slashHelp, shell.guard
//	behaviour: help slash prints the workflow guide and the key line even when input is a script
//	added: 2026-12-11
func TestHelpSlashPrintsTheGuideInAScript(t *testing.T) {
	out := session(t, smallCheckout(t), "help slash\n")
	wants(t, out, "Make a scene in Slash", "Ctrl-R searches history")
}

// TestHelpSlashWithAnArgumentIsRefused
//
//	tests: shell.slashHelp, shell.guard
//	behaviour: help slash with a further word says its usage and prints no guide
//	added: 2026-12-11
//	anti-test of: TestHelpSlashPrintsTheGuideInAScript
func TestHelpSlashWithAnArgumentIsRefused(t *testing.T) {
	out := session(t, smallCheckout(t), "help slash extra 2>&1\n")
	wants(t, out, "usage: help slash")
	if strings.Contains(out, "Make a scene in Slash") {
		t.Errorf("the guide was printed: %s", out)
	}
}

// TestWhichModelSaysWhenTheManufactoryIsNotFound
//
//	tests: shell.whichModel
//	behaviour: which-model refuses with the go command's reason when the manufactory has no folder
//	added: 2026-12-11
//	anti-test of: TestSessionNotesAndModels
func TestWhichModelSaysWhenTheManufactoryIsNotFound(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	runner := modelmocks.NewMockRunner(gomock.NewController(t))
	runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		manufactoryCommand, gomock.Any()).Return(nil, errors.New("not required"))
	withShellTools(t, func() (model.Runner, model.Opener) { return runner, nil })
	out := session(t, root, "which-model orca 2>&1\n")
	wants(t, out, "the manufactory is not found from", "not required")
}

// TestIncomingReportsEveryBranchAndOneNamedBranch
//
//	tests: shell.incomingReport
//	behaviour: incoming --all lists every branch and incoming with a branch name gives its commits
//	added: 2026-12-11
//	anti-test of: TestNoWatchNothingExtra
func TestIncomingReportsEveryBranchAndOneNamedBranch(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, true)
	inside.loop(t.Context(), scripted(strings.NewReader(
		"incoming --all | cat\nincoming origin/rc | cat\n"), &out))
	wants(t, out.String(), "origin/rc  2 ahead", "first commit")
}

// TestIncomingRefusesMoreThanOneArgument
//
//	tests: shell.incomingReport
//	behaviour: incoming with two words says its usage and reports no branch
//	added: 2026-12-11
func TestIncomingRefusesMoreThanOneArgument(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, true)
	inside.loop(t.Context(), scripted(strings.NewReader(
		"incoming one two 2>&1\n"), &out))
	wants(t, out.String(), "usage: incoming [--all | BRANCH]")
	if strings.Contains(out.String(), "merges cleanly") {
		t.Errorf("a branch was reported: %s", out.String())
	}
}

// TestIncomingOneBranchWordIsNotAUsageError
//
//	tests: shell.incomingReport
//	behaviour: incoming with exactly one word reports and does not say its usage
//	added: 2026-12-11
//	anti-test of: TestIncomingRefusesMoreThanOneArgument
func TestIncomingOneBranchWordIsNotAUsageError(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, true)
	inside.loop(t.Context(), scripted(strings.NewReader(
		"incoming --all 2>&1\n"), &out))
	if strings.Contains(out.String(), "usage: incoming") {
		t.Errorf("usage said: %s", out.String())
	}
}

// TestBadIncomingDaysStopTheShell
//
//	tests: windowSetting, keep
//	behaviour: a settings file with incoming-days at zero is refused by the window read and the shell
//	added: 2026-12-11
func TestBadIncomingDaysStopTheShell(t *testing.T) {
	settingsText(t, "incoming-days 0\n")
	if _, err := windowSetting(); err == nil {
		t.Fatal("incoming-days 0 was read")
	}
	root := smallCheckout(t)
	t.Chdir(root)
	t.Setenv(checkoutEnvironment, root)
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("echo up\n"),
		&out, &errs)
	if status != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "incoming-days") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// TestGoodIncomingDaysAreReadAndTheShellOpens
//
//	tests: windowSetting, keep
//	behaviour: a settings file with incoming-days at three gives a three day window and a shell opens
//	added: 2026-12-11
//	anti-test of: TestBadIncomingDaysStopTheShell
func TestGoodIncomingDaysAreReadAndTheShellOpens(t *testing.T) {
	settingsText(t, "incoming-days 3\n")
	got, err := windowSetting()
	if err != nil || got.days != 3 || got.where == "" {
		t.Fatalf("window = %+v, %v", got, err)
	}
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("echo up\n"),
		&out, &errs)
	if status != 0 || !strings.Contains(out.String(), "up\n") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// TestBlankLinesRunNothingAndKeepTheLastStatus
//
//	tests: shell.loop
//	behaviour: blank lines run no command, so the status of the command before them stays
//	added: 2026-12-11
func TestBlankLinesRunNothingAndKeepTheLastStatus(t *testing.T) {
	out := session(t, smallCheckout(t), "false\n\n   \necho status=$?\n")
	wants(t, out, "\nstatus=1\n")
}

// TestACommandThatDoesNothingResetsTheStatus
//
//	tests: shell.loop
//	behaviour: a no-op command is run and resets the status where a blank line does not
//	added: 2026-12-11
//	anti-test of: TestBlankLinesRunNothingAndKeepTheLastStatus
func TestACommandThatDoesNothingResetsTheStatus(t *testing.T) {
	out := session(t, smallCheckout(t), "false\n:\necho status=$?\n")
	wants(t, out, "\nstatus=0\n")
}

// TestAWalkFromOutsideTheCheckoutOpensAtTheRoot
//
//	tests: walkFrom
//	behaviour: a shell begun outside the checkout it is told of opens at that checkout's root
//	added: 2026-12-11
func TestAWalkFromOutsideTheCheckoutOpensAtTheRoot(t *testing.T) {
	root := smallCheckout(t)
	t.Chdir(t.TempDir())
	t.Setenv(checkoutEnvironment, root)
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("pwd\n"),
		&out, &errs)
	if status != 0 || !strings.HasSuffix(out.String(), root+"\n") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// TestAWalkFromInsideTheCheckoutKeepsTheStart
//
//	tests: walkFrom
//	behaviour: a shell begun in a folder of the checkout opens in that folder
//	added: 2026-12-11
//	anti-test of: TestAWalkFromOutsideTheCheckoutOpensAtTheRoot
func TestAWalkFromInsideTheCheckoutKeepsTheStart(t *testing.T) {
	root := smallCheckout(t)
	t.Chdir(filepath.Join(root, "plain"))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("pwd\n"),
		&out, &errs)
	if status != 0 || !strings.HasSuffix(out.String(), "/plain\n") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// TestTheNativeLeaseVerbRefusesArguments
//
//	tests: toolFor
//	behaviour: when the environment asks for it the native-lease verb is there and takes no words
//	added: 2026-12-11
func TestTheNativeLeaseVerbRefusesArguments(t *testing.T) {
	t.Setenv(nativeLeaseEnvironment, "1")
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{nativeLeaseArgument, "extra"}, nil, &out, &errs)
	shellRefused(t, status, errs.String(), "takes no arguments")
}

// TestTheNativeLeaseVerbIsAbsentUnlessTheEnvironmentAsks
//
//	tests: toolFor
//	behaviour: without the environment variable the native-lease verb is not one slash knows
//	added: 2026-12-11
//	anti-test of: TestTheNativeLeaseVerbRefusesArguments
func TestTheNativeLeaseVerbIsAbsentUnlessTheEnvironmentAsks(t *testing.T) {
	t.Setenv(nativeLeaseEnvironment, "")
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{nativeLeaseArgument, "extra"}, nil, &out, &errs)
	if status == 0 || strings.Contains(errs.String(), "takes no arguments") {
		t.Fatalf("status %d, diagnostic %q", status, errs.String())
	}
}

// TestInteractiveShellSaysWhenTheMCPListenerIsUnavailable
//
//	tests: keep, shell.openMCP
//	behaviour: at a terminal a malformed MCP address is said at the start and the shell still opens
//	added: 2026-12-11
//	anti-test of: TestSlashStartsAndStopsTaxaAndCodeMCP
func TestInteractiveShellSaysWhenTheMCPListenerIsUnavailable(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	terminal := inTerminal(t, smallCheckout(t), "shell", "--mcp-listen", "nowhere")
	text := terminal.readUntil(t, "slash (slayer")
	wants(t, text, "MCP unavailable", "loopback host and port")
	terminal.finish(t, "exit\r")
}

// TestOpenMCPFallsBackWhenTheDefaultPortIsTaken
//
//	tests: shell.openMCP
//	behaviour: with no address given and the default port held openMCP listens on another port
//	added: 2026-12-11
func TestOpenMCPFallsBackWhenTheDefaultPortIsTaken(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { held.Close() })
	var out bytes.Buffer
	inside := &shell{root: smallCheckout(t), out: &out,
		mcpPreferred: held.Addr().String()}
	stop, err := inside.openMCP(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if strings.Contains(out.String(), held.Addr().String()) {
		t.Errorf("listened on the held port: %q", out.String())
	}
}

// TestOpenMCPDoesNotFallBackFromAnExplicitAddress
//
//	tests: shell.openMCP
//	behaviour: an explicit address that is taken is an error and no other port is tried
//	added: 2026-12-11
//	anti-test of: TestOpenMCPFallsBackWhenTheDefaultPortIsTaken
func TestOpenMCPDoesNotFallBackFromAnExplicitAddress(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	inside := &shell{root: smallCheckout(t), out: io.Discard}
	if _, err := inside.openMCP(t.Context(), held.Addr().String()); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("openMCP returned %v", err)
	}
}

// TestOpenMCPRefusesAMalformedAddress
//
//	tests: shell.openMCP
//	behaviour: an address that is not a loopback host and port is refused before anything listens
//	added: 2026-12-11
//	anti-test of: TestSlashMCPOff
func TestOpenMCPRefusesAMalformedAddress(t *testing.T) {
	inside := &shell{root: smallCheckout(t), out: io.Discard}
	if _, err := inside.openMCP(t.Context(), "example.invalid:80"); err == nil {
		t.Fatal("a non-loopback address was accepted")
	}
}

// TestStartupRemotesSaysGitIsUnavailableOutsideARepository
//
//	tests: startupRemotes
//	behaviour: when git fails startup says remotes are unavailable and names no upstream
//	added: 2026-12-11
func TestStartupRemotesSaysGitIsUnavailableOutsideARepository(t *testing.T) {
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().RemoteList(gomock.Any()).Return("", errors.New("not a repository"))
	got := startupRemotes(t.Context(), git, time.Second)
	want := []string{"Git remotes unavailable. Incoming can report why."}
	if !equalLines(got, want) {
		t.Fatalf("startupRemotes = %q; want %q", got, want)
	}
}

// TestStartupRemotesSaysNoneForARepositoryWithoutRemotes
//
//	tests: startupRemotes
//	behaviour: when git lists no remote startup says there are none and asks for no upstream
//	added: 2026-12-11
//	anti-test of: TestStartupRemotesSaysGitIsUnavailableOutsideARepository
func TestStartupRemotesSaysNoneForARepositoryWithoutRemotes(t *testing.T) {
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().RemoteList(gomock.Any()).Return("", nil)
	got := startupRemotes(t.Context(), git, time.Second)
	if !equalLines(got, []string{"Git remotes  none"}) {
		t.Fatalf("startupRemotes = %q", got)
	}
}

// TestStartupRemotesNamesTheUpstream
//
//	tests: startupRemotes
//	behaviour: with a remote and an upstream startup names the upstream and the fetch interval
//	added: 2026-12-11
func TestStartupRemotesNamesTheUpstream(t *testing.T) {
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().RemoteList(gomock.Any()).Return(shellRemoteRow, nil)
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil)
	got := startupRemotes(t.Context(), git, time.Second)
	want := fmt.Sprintf("Incoming  origin/main · background fetch every %g minutes",
		incoming.CheckInterval.Minutes())
	if len(got) == 0 || got[len(got)-1] != want {
		t.Fatalf("startupRemotes = %q; want last line %q", got, want)
	}
}

// TestStartupRemotesGivesUpOnASlowGit
//
//	tests: startupRemotes
//	behaviour: a git that does not answer the upstream question within the budget is reported as timed out
//	added: 2026-12-11
//	anti-test of: TestStartupRemotesNamesTheUpstream
func TestStartupRemotesGivesUpOnASlowGit(t *testing.T) {
	// An implementation that waited for git however long it took passes
	// the positive, whose git answers at once, and never returns here.
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().RemoteList(gomock.Any()).Return(shellRemoteRow, nil)
	git.EXPECT().Upstream(gomock.Any()).DoAndReturn(
		func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		})
	got := startupRemotes(t.Context(), git, time.Millisecond)
	if len(got) == 0 || got[len(got)-1] != "Incoming  upstream check timed out" {
		t.Fatalf("startupRemotes = %q", got)
	}
}

// TestRemoteDisplayLabelsEachKindOfAddress
//
//	tests: remoteDisplay, remoteHost
//	behaviour: remoteDisplay labels local paths, local file urls, GitHub and other network hosts
//	added: 2026-12-11
func TestRemoteDisplayLabelsEachKindOfAddress(t *testing.T) {
	for address, want := range map[string]string{
		"file:///srv/roots/project-road.git":     "local · /srv/roots/project-road.git",
		"file://localhost/srv/roots/project.git": "local · /srv/roots/project.git",
		"/srv/roots/project-road.git":            "local · /srv/roots/project-road.git",
		"ssh://github.com/owner/project.git":     "GitHub · ssh://github.com/owner/project.git",
		"https://example.invalid/owner/p.git":    "network · https://example.invalid/owner/p.git",
		"example.invalid:owner/project.git":      "network · example.invalid:owner/project.git",
	} {
		if got := remoteDisplay(address); got != want {
			t.Errorf("remoteDisplay(%q) = %q; want %q", address, got, want)
		}
	}
}

// TestRemoteDisplayHidesAddressesItCannotShow
//
//	tests: remoteDisplay
//	behaviour: remoteDisplay hides a broken url, an unknown scheme, a remote file host and no host
//	added: 2026-12-11
//	anti-test of: TestRemoteDisplayLabelsEachKindOfAddress
func TestRemoteDisplayHidesAddressesItCannotShow(t *testing.T) {
	for _, address := range []string{"http://[::1", "ftp://example.invalid/x",
		"file://remote.invalid/x", "https:///no-host"} {
		if got := remoteDisplay(address); got != "remote (address hidden)" {
			t.Errorf("remoteDisplay(%q) = %q", address, got)
		}
	}
}

// TestRemoteLinesSkipRowsGitDoesNotMean
//
//	tests: remoteLines
//	behaviour: remoteLines passes over a row with no tab, no direction or a direction other than fetch or push
//	added: 2026-12-11
//	anti-test of: TestRemoteStartupShowsLocalAndGitHubWithoutCredentials
func TestRemoteLinesSkipRowsGitDoesNotMean(t *testing.T) {
	raw := "no tab in this row\norigin\tpath-without-direction\n" +
		"origin\t/srv/roots/project-road.git (other)\n" +
		"origin\t/srv/roots/project-road.git (fetch)"
	got := remoteLines(raw)
	want := []string{"Remote origin fetch  local · /srv/roots/project-road.git"}
	if !equalLines(got, want) {
		t.Fatalf("remoteLines = %q; want %q", got, want)
	}
}

// TestStartupGitIsNotAskedForRemotesInAScript
//
//	tests: shell.startup
//	behaviour: a shell that is not at a terminal never runs git remote -v for its startup lines
//	added: 2026-12-11
//	anti-test of: TestSlashStartupPrintsCheckoutAndRemotesOnlyAtTheTerminal
func TestStartupGitIsNotAskedForRemotesInAScript(t *testing.T) {
	root := smallCheckout(t)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	// The mock has no expectations, so any question put to git fails.
	inside.git = mocks.NewMockGit(gomock.NewController(t))
	inside.loop(context.Background(), scripted(strings.NewReader(
		"echo ready\n"), &out))
	if !strings.Contains(out.String(), "ready") {
		t.Fatalf("the script did not run: %q", out.String())
	}
}

// TestScriptRefusesWhatItCannotRun
//
//	tests: workflow.script, scriptText
//	behaviour: script refuses no file name, a missing file, a syntax error, no checkout and a bad root
//	added: 2026-12-11
func TestScriptRefusesWhatItCannotRun(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "broken.slash", "echo bad; )\n")
	var errs bytes.Buffer
	run := func(made *pzm.Tool, args ...string) int {
		errs.Reset()
		return made.RunWith(args, strings.NewReader(""), io.Discard, &errs)
	}
	t.Run("no file name", func(t *testing.T) {
		shellRefused(t, run(shellPreviewTool(t, root, &errs), "script"),
			errs.String(), "usage: slash script FILE")
	})
	t.Run("missing file", func(t *testing.T) {
		shellRefused(t, run(shellPreviewTool(t, root, &errs), "script", "absent.slash"),
			errs.String(), "absent.slash")
	})
	t.Run("syntax error", func(t *testing.T) {
		shellRefused(t, run(shellPreviewTool(t, root, &errs), "script", "broken.slash"),
			errs.String(), "broken.slash")
	})
	t.Run("no checkout", func(t *testing.T) {
		t.Chdir(t.TempDir())
		shellRefused(t, run(tool(), "script", "-"), errs.String(),
			"not inside a slayer checkout")
	})
	t.Run("root that is gone", func(t *testing.T) {
		gone := filepath.Join(t.TempDir(), "gone")
		made := toolFor(workflow{ctx: t.Context(), stderr: &errs,
			inside: &shell{root: gone, tools: realTools}})
		shellRefused(t, run(made, "script", "-"), errs.String(), "gone")
	})
}

// TestScriptDryRunNamesTheFileAndRunsNothing
//
//	tests: workflow.script
//	behaviour: script --dry-run names the file and runs nothing, though the file and the checkout are absent
//	added: 2026-12-11
//	anti-test of: TestScriptRefusesWhatItCannotRun
func TestScriptDryRunNamesTheFileAndRunsNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"script", "--dry-run", "absent.slash"},
		nil, &out, &errs)
	if status != 0 || !strings.Contains(out.String(), "Run Slash script absent.slash") {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(),
			errs.String())
	}
}

// TestLocateCheckoutRefusesSettingsThatWillNotRead
//
//	tests: locateCheckout
//	behaviour: a settings file that will not read stops the search for a checkout with its error
//	added: 2026-12-11
//	anti-test of: TestLocateCheckoutReadsTheSettingsFileAndTheEnvironmentWins
func TestLocateCheckoutRefusesSettingsThatWillNotRead(t *testing.T) {
	settingsText(t, "incoming-days 0\n")
	start := func() (string, error) { return "", errors.New("no binary") }
	if _, err := locateCheckout(t.TempDir(), start); err == nil ||
		!strings.Contains(err.Error(), "incoming-days") {
		t.Fatalf("locateCheckout returned %v", err)
	}
}

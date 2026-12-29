package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
)

// The checkpoints the tests write: a qualified one and two unqualified
// ones, each pinning a file of its own so that a test can tell which was
// verified, and a gate path that qualifies.
const (
	gateFile    = "/gates/body-ratio.json"
	firstPin    = "/weights/first.safetensors"
	secondPin   = "/weights/second.safetensors"
	thirdPin    = "/weights/third.safetensors"
	loopVersion = 1
)

// manifestSpec is a manifest as the tests write it: a name, the contract
// and version it answers, a gate (empty for none), and the one file it
// pins (empty for none).
type manifestSpec struct {
	name     string
	contract string
	version  int
	gate     string
	pin      string
}

// qualified is a manifest for the loop's contract that names a gate.
func qualified(name, pin string) manifestSpec {
	return manifestSpec{name: name, contract: "body-ratio",
		version: loopVersion, gate: gateFile, pin: pin}
}

// unqualified is a manifest for the loop's contract with no gate.
func unqualified(name, pin string) manifestSpec {
	return manifestSpec{name: name, contract: "body-ratio",
		version: loopVersion, pin: pin}
}

// content is what the pinned file holds.
func (spec manifestSpec) content() string {
	return "weights of " + spec.pin
}

// text is the manifest file.
func (spec manifestSpec) text() string {
	text := fmt.Sprintf("name: %s\ncontract: %s\nversion: %d\n"+
		"command: [game, run, native]\ndirectory: /checkout\n", spec.name,
		spec.contract, spec.version)
	if spec.pin != "" {
		sum := sha256.Sum256([]byte(spec.content()))
		text += fmt.Sprintf("pins:\n  - file: %s\n    sha256: %x\n",
			spec.pin, sum)
	}
	if spec.gate != "" {
		text += "gate: " + spec.gate + "\n"
	}
	return text
}

// checkpointName is the name a turn prints for the manifest's checkpoint:
// the name, an at sign and twelve digits of the manifest's hash.
func (spec manifestSpec) checkpointName() string {
	sum := sha256.Sum256([]byte(spec.text()))
	return fmt.Sprintf("%s@%x", spec.name, sum[:6])
}

// settingsNaming points SLAYER_CONFIG at a settings file that names these
// manifest paths, in order.
func settingsNaming(t *testing.T, paths ...string) {
	t.Helper()
	var text strings.Builder
	for _, path := range paths {
		text.WriteString("rash-checkpoint " + path + "\n")
	}
	dir := t.TempDir()
	put(t, dir, "config", text.String())
	t.Setenv("SLAYER_CONFIG", filepath.Join(dir, "config"))
}

// configured writes each manifest to a file and has the settings name
// them in order. It gives the manifest paths.
func configured(t *testing.T, specs ...manifestSpec) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for _, spec := range specs {
		put(t, dir, spec.name+".yaml", spec.text())
		paths = append(paths, filepath.Join(dir, spec.name+".yaml"))
	}
	settingsNaming(t, paths...)
	return paths
}

// toolRig is the mock runner and opener a configured checkpoint is made
// with.
type toolRig struct {
	runner *modelmocks.MockRunner
	opener *modelmocks.MockOpener
}

// newTools is the mocks, and the loopTools that gives them.
func newTools(t *testing.T) (*toolRig, loopTools) {
	t.Helper()
	control := gomock.NewController(t)
	rig := &toolRig{runner: modelmocks.NewMockRunner(control),
		opener: modelmocks.NewMockOpener(control)}
	return rig, func() (model.Runner, model.Opener) {
		return rig.runner, rig.opener
	}
}

// opens expects the pinned file of spec to be opened once, and to hold
// what it should.
func (rig *toolRig) opens(spec manifestSpec) {
	content := spec.content()
	file := io.NopCloser(strings.NewReader(content))
	rig.opener.EXPECT().Open(spec.pin).Return(file, nil)
}

// chosenFrom reads the inputs for the loop with no replay, so that the
// settings the test wrote choose what answers.
func chosenFrom(t *testing.T, tools loopTools) (*loopInputs, error) {
	t.Helper()
	settings, _, err := slayerconfig.Read()
	if err != nil {
		t.Fatal(err)
	}
	return readInputs(".", &loopOptions{scene: humanFixture}, settings,
		tools)
}

// TestAQualifiedCheckpointAnswersAndItsFilesAreVerified
//
//	tests: readInputs, configuredAnswerer, standingOf
//	behaviour: a manifest that names a gate answers as a qualified command and its pins are opened
//	added: 2026-12-09
func TestAQualifiedCheckpointAnswersAndItsFilesAreVerified(t *testing.T) {
	rig, tools := newTools(t)
	first := qualified("first", firstPin)
	configured(t, first)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil {
		t.Fatal(err)
	}
	if _, isCommand := inputs.answerer.source.(*model.Command); !isCommand ||
		inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v", inputs.answerer)
	}
}

// TestACheckpointWithNoGateIsUnqualified
//
//	tests: readInputs, standingOf
//	behaviour: the same manifest with no gate answers as an unqualified command
//	added: 2026-12-09
//	anti-test of: TestAQualifiedCheckpointAnswersAndItsFilesAreVerified
func TestACheckpointWithNoGateIsUnqualified(t *testing.T) {
	// A standing that is always qualified passes the positive and fails
	// this.
	rig, tools := newTools(t)
	first := unqualified("first", firstPin)
	configured(t, first)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "unqualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestAQualifiedCheckpointIsChosenOverAnEarlierUnqualifiedOne
//
//	tests: readInputs, chosenManifest
//	behaviour: a qualified manifest later in the list is chosen over an unqualified earlier one
//	added: 2026-12-09
func TestAQualifiedCheckpointIsChosenOverAnEarlierUnqualifiedOne(t *testing.T) {
	rig, tools := newTools(t)
	first, second := unqualified("first", firstPin), qualified("second",
		secondPin)
	configured(t, first, second)
	rig.opens(second)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestTheFirstCheckpointIsChosenWhenNoneIsQualified
//
//	tests: readInputs, chosenManifest
//	behaviour: with no qualified manifest the first that answers the contract is chosen
//	added: 2026-12-09
//	anti-test of: TestAQualifiedCheckpointIsChosenOverAnEarlierUnqualifiedOne
func TestTheFirstCheckpointIsChosenWhenNoneIsQualified(t *testing.T) {
	// A chooser that always takes the last manifest passes the positive
	// and opens the second pin here.
	rig, tools := newTools(t)
	first, second := unqualified("first", firstPin), unqualified("second",
		secondPin)
	configured(t, first, second)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "unqualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestACheckpointOfAnotherContractOrVersionIsNotChosen
//
//	tests: readInputs, chosenManifest
//	behaviour: manifests for another contract or version are passed over for one that answers
//	added: 2026-12-09
func TestACheckpointOfAnotherContractOrVersionIsNotChosen(t *testing.T) {
	rig, tools := newTools(t)
	other := qualified("other", firstPin)
	other.contract = "hand-ratio"
	newer := qualified("newer", secondPin)
	newer.version = loopVersion + 1
	plain := unqualified("plain", thirdPin)
	configured(t, other, newer, plain)
	rig.opens(plain)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "unqualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestNoCheckpointIsChosenWhenNoneAnswersTheContract
//
//	tests: readInputs, chosenManifest
//	behaviour: with only manifests for another contract or version nothing answers and it says so
//	added: 2026-12-09
//	anti-test of: TestACheckpointOfAnotherContractOrVersionIsNotChosen
func TestNoCheckpointIsChosenWhenNoneAnswersTheContract(t *testing.T) {
	// A chooser that ignores the contract passes the positive and uses
	// one of these.
	_, tools := newTools(t)
	other := qualified("other", firstPin)
	other.contract = "hand-ratio"
	newer := qualified("newer", secondPin)
	newer.version = loopVersion + 1
	configured(t, other, newer)
	inputs, err := chosenFrom(t, tools)
	if err != nil {
		t.Fatal(err)
	}
	missing, ok := inputs.answerer.source.(missingSpecialist)
	if !ok {
		t.Fatal("a manifest for a different contract or version was used")
	}
	failWith(t, missing.err, "no checkpoint is configured for body-ratio")
}

// TestAReplayFileWinsOverAConfiguredCheckpoint
//
//	tests: readInputs, replayAnswerer
//	behaviour: a replay file is the answerer even when a checkpoint is configured
//	added: 2026-12-09
func TestAReplayFileWinsOverAConfiguredCheckpoint(t *testing.T) {
	_, tools := newTools(t)
	configured(t, qualified("first", firstPin))
	settings, _, err := slayerconfig.Read()
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := readInputs(".", &loopOptions{scene: humanFixture,
		replay: replayFixture}, settings, tools)
	if err != nil || inputs.answerer.standing != "replay" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestAConfiguredCheckpointAnswersWhenThereIsNoReplayFile
//
//	tests: readInputs, configuredAnswerer
//	behaviour: with no replay file the configured checkpoint answers and the standing is not replay
//	added: 2026-12-11
//	anti-test of: TestAReplayFileWinsOverAConfiguredCheckpoint
func TestAConfiguredCheckpointAnswersWhenThereIsNoReplayFile(t *testing.T) {
	// An answerer that is always the replay passes the positive and
	// fails this.
	rig, tools := newTools(t)
	first := qualified("first", firstPin)
	configured(t, first)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing == standingReplay {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestAManifestThatWillNotReadIsARefusalAndNotSkipped
//
//	tests: readInputs, readManifest
//	behaviour: a named manifest file that is not there is a refusal even beside a good one
//	added: 2026-12-09
func TestAManifestThatWillNotReadIsARefusalAndNotSkipped(t *testing.T) {
	_, tools := newTools(t)
	paths := configured(t, qualified("first", firstPin))
	settingsNaming(t, paths[0], filepath.Join(t.TempDir(), "gone.yaml"))
	_, err := chosenFrom(t, tools)
	failWith(t, err, "the manifest")
	failWith(t, err, "will not read")
}

// TestAManifestThatIsNotOneCarriesTheModelPackagesMessage
//
//	tests: readInputs, readManifest
//	behaviour: a file that is not a manifest is refused with the model package's own message
//	added: 2026-12-09
//	anti-test of: TestAManifestThatWillNotReadIsARefusalAndNotSkipped
func TestAManifestThatIsNotOneCarriesTheModelPackagesMessage(t *testing.T) {
	// A reader that wraps only the file error passes the positive and
	// loses the model package's message here.
	_, tools := newTools(t)
	paths := configured(t, qualified("first", firstPin))
	dir := t.TempDir()
	put(t, dir, "bad.yaml", "name: bad\n")
	settingsNaming(t, filepath.Join(dir, "bad.yaml"), paths[0])
	_, err := chosenFrom(t, tools)
	failWith(t, err, "rash/model:")
	failWith(t, err, "bad.yaml")
}

// TestTheLoopRefusesACheckpointWhoseFilesDoNotVerify
//
//	tests: readInputs, configuredAnswerer
//	behaviour: a checkpoint whose pinned file differs is refused and no session folder is made
//	added: 2026-12-09
func TestTheLoopRefusesACheckpointWhoseFilesDoNotVerify(t *testing.T) {
	rig := newShellRig(t)
	configured(t, qualified("first", firstPin))
	tools, give := newTools(t)
	rig.inside.tools = give
	tools.opener.EXPECT().Open(firstPin).Return(
		io.NopCloser(strings.NewReader("other weights")), nil)
	err := rig.run(t, "--scene", "human.set.yaml", eyesWords)
	if err == nil || !strings.Contains(rig.errs.String(), "did not verify") {
		t.Errorf("got %v, stderr %q", err, rig.errs.String())
	}
	if _, err := os.Stat(filepath.Join(rig.renders, stillsName)); err == nil {
		t.Error("a session folder was made for a checkpoint that was refused")
	}
}

// TestOnlyTheChosenCheckpointsPinsAreOpened
//
//	tests: readInputs, chosenManifest
//	behaviour: of two manifests only the chosen one has its pinned file opened
//	added: 2026-12-11
//	anti-test of: TestTheLoopRefusesACheckpointWhoseFilesDoNotVerify
func TestOnlyTheChosenCheckpointsPinsAreOpened(t *testing.T) {
	// A loop that verifies every manifest passes the positive and opens
	// the second pin here, which the mock opener does not allow.
	rig, tools := newTools(t)
	first, second := qualified("first", firstPin), unqualified("second",
		secondPin)
	configured(t, first, second)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestASettingsFileThatIsRefusedStopsTheLoop
//
//	tests: readInputs
//	behaviour: a settings file naming a relative manifest path stops the loop with the reason
//	added: 2026-12-09
func TestASettingsFileThatIsRefusedStopsTheLoop(t *testing.T) {
	rig := newShellRig(t)
	settingsNaming(t, "relative/manifest.yaml")
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", eyesWords)
	if err == nil || !strings.Contains(rig.errs.String(),
		"not an absolute path") || !strings.Contains(rig.errs.String(),
		"rash-checkpoint") {
		t.Errorf("got %v, stderr %q", err, rig.errs.String())
	}
}

// TestASettingsFileThatNamesAnAbsolutePathDoesNotStopTheLoop
//
//	tests: readInputs
//	behaviour: a settings file naming an absolute manifest path lets a replayed loop run
//	added: 2026-12-11
//	anti-test of: TestASettingsFileThatIsRefusedStopsTheLoop
func TestASettingsFileThatNamesAnAbsolutePathDoesNotStopTheLoop(t *testing.T) {
	// A loop that refuses every settings file passes the positive and
	// fails this.
	rig := newShellRig(t)
	configured(t, qualified("first", firstPin))
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", eyesWords)
	if err != nil || rig.errs.Len() != 0 {
		t.Errorf("got %v, stderr %q", err, rig.errs.String())
	}
}

// TestAManifestWithNoPinsIsMadeWithTheRealTools
//
//	tests: readInputs, realTools
//	behaviour: a manifest with no pins needs no file and is made with the real runner and opener
//	added: 2026-12-09
func TestAManifestWithNoPinsIsMadeWithTheRealTools(t *testing.T) {
	configured(t, qualified("bare", ""))
	inputs, err := chosenFrom(t, realTools)
	if err != nil || inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

// TestAManifestWithAPinNeedsItsFileOnDisk
//
//	tests: readInputs, realTools
//	behaviour: a manifest that pins a file that is not on disk is refused by the real opener
//	added: 2026-12-11
//	anti-test of: TestAManifestWithNoPinsIsMadeWithTheRealTools
func TestAManifestWithAPinNeedsItsFileOnDisk(t *testing.T) {
	// A loop that skips verification passes the positive and makes the
	// answerer here.
	configured(t, qualified("pinned", filepath.Join(t.TempDir(), "absent")))
	if _, err := chosenFrom(t, realTools); err == nil {
		t.Error("a pin to a file that is not there was accepted")
	}
}

// TestRealToolsAreAnExecRunnerAndAFileOpener
//
//	tests: realTools
//	behaviour: the real tools are a runner and an opener
//	added: 2026-12-09
func TestRealToolsAreAnExecRunnerAndAFileOpener(t *testing.T) {
	runner, opener := realTools()
	if runner == nil || opener == nil {
		t.Errorf("got %v and %v", runner, opener)
	}
}

// TestTheLoopContractIsBodyRatioVersionOne
//
//	tests: loopContract
//	behaviour: the contract the loop edits by is body-ratio at the loop's version
//	added: 2026-12-11
//	anti-test of: TestRealToolsAreAnExecRunnerAndAFileOpener
func TestTheLoopContractIsBodyRatioVersionOne(t *testing.T) {
	// A loopContract that gave another contract passes the positive,
	// which is about the tools, and fails this.
	agreement := loopContract()
	if agreement.Name() != "body-ratio" || agreement.Version() != loopVersion {
		t.Errorf("got %s %d", agreement.Name(), agreement.Version())
	}
}

// firstLine is the first line a turn prints when the checkpoint called
// "qwen@0123456789ab" answers it in elapsed, with this standing.
func firstLine(t *testing.T, standing string, elapsed time.Duration) string {
	t.Helper()
	checkpoint := modelmocks.NewMockModel(gomock.NewController(t))
	checkpoint.EXPECT().Answer(gomock.Any(), gomock.Any()).DoAndReturn(
		func(context.Context, *model.Request) (*model.Reply, error) {
			return model.NewReply([]byte("{}"), "qwen@0123456789ab", elapsed)
		})
	inputs := testInputs(t)
	inputs.answerer = &answerer{standing: standing, source: checkpoint}
	rig := newRigWith(t, inputs)
	rig.take(t, eyesWords)
	return rig.said()[0]
}

// TestTheFirstLineNamesAQualifiedCheckpointAndItsSeconds
//
//	tests: answerer
//	behaviour: a qualified checkpoint's turn heading names it and its seconds to a tenth
//	added: 2026-12-09
func TestTheFirstLineNamesAQualifiedCheckpointAndItsSeconds(t *testing.T) {
	got := firstLine(t, "qualified", 14240*time.Millisecond)
	want := "1  body-ratio, qwen@0123456789ab, qualified, 14.2s"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestTheFirstLineNamesAnUnqualifiedCheckpointAndRoundsTheSeconds
//
//	tests: answerer
//	behaviour: an unqualified checkpoint's heading says so and rounds its seconds up
//	added: 2026-12-09
//	anti-test of: TestTheFirstLineNamesAQualifiedCheckpointAndItsSeconds
func TestTheFirstLineNamesAnUnqualifiedCheckpointAndRoundsTheSeconds(
	t *testing.T) {
	// A heading that always says qualified, or truncates, passes the
	// positive and fails this.
	got := firstLine(t, "unqualified", 14260*time.Millisecond)
	want := "1  body-ratio, qwen@0123456789ab, unqualified, 14.3s"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestTheFirstLineOfAReplayedTurnSaysReplayAndNoSeconds
//
//	tests: answerer
//	behaviour: a replayed turn's heading says replay and gives no seconds
//	added: 2026-12-09
func TestTheFirstLineOfAReplayedTurnSaysReplayAndNoSeconds(t *testing.T) {
	rig := newRig(t)
	rig.take(t, eyesWords)
	if got := rig.said()[0]; got != "1  "+heading {
		t.Errorf("got %q", got)
	}
}

// TestTheFirstLineOfACheckpointTurnIsNotTheReplayHeading
//
//	tests: answerer
//	behaviour: a checkpoint's turn heading is not the replay heading
//	added: 2026-12-11
//	anti-test of: TestTheFirstLineOfAReplayedTurnSaysReplayAndNoSeconds
func TestTheFirstLineOfACheckpointTurnIsNotTheReplayHeading(t *testing.T) {
	// A heading that is always the replay's passes the positive and
	// fails this.
	if got := firstLine(t, "qualified", time.Second); got == "1  "+heading {
		t.Errorf("got the replay heading %q", got)
	}
}

// TestTheLoopIsAnsweredByTheConfiguredCheckpointWithNoReplay
//
//	tests: readInputs, configuredAnswerer
//	behaviour: with no replay the loop's turn is answered by the configured checkpoint's process
//	added: 2026-12-09
func TestTheLoopIsAnsweredByTheConfiguredCheckpointWithNoReplay(t *testing.T) {
	rig := newShellRig(t)
	first := qualified("first", firstPin)
	configured(t, first)
	tools, give := newTools(t)
	rig.inside.tools = give
	tools.opens(first)
	var directory, input string
	tools.runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context,
		dir string, _, _ []string, given []byte) ([]byte, error) {
		directory, input = dir, string(given)
		return []byte("{}\n"), nil
	})
	err := rig.run(t, "--scene", "human.set.yaml", eyesWords)
	if err != nil {
		t.Fatal(err)
	}
	output := strings.TrimSuffix(rig.out.String(), "\n")
	wantLines(t, strings.Split(output, "\n"), "1  body-ratio, "+first.checkpointName()+", qualified, 0.0s",
		"   declined", declinedReport,
		"   no edit; the scene is unchanged")
	if directory != "/checkout" || !strings.Contains(input, eyesWords) {
		t.Errorf("ran in %q with input %q", directory, input)
	}
}

// TestTheLoopIsAnsweredByAReplayEvenWithACheckpointConfigured
//
//	tests: readInputs, replayAnswerer
//	behaviour: with a replay file and a configured checkpoint the checkpoint is not made or run
//	added: 2026-12-09
//	anti-test of: TestTheLoopIsAnsweredByTheConfiguredCheckpointWithNoReplay
func TestTheLoopIsAnsweredByAReplayEvenWithACheckpointConfigured(t *testing.T) {
	// A loop that always runs the checkpoint passes the positive and
	// opens a pin here, which the mock opener does not allow.
	rig := newShellRig(t)
	configured(t, qualified("first", firstPin))
	_, give := newTools(t)
	rig.inside.tools = give
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", eyesWords)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rig.out.String(), "1  "+heading+"\n") {
		t.Errorf("printed %q", rig.out.String())
	}
}

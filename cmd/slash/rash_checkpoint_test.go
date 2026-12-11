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

// anti-test of TestAQualifiedCheckpointAnswersAndItsFilesAreVerified: the
// same manifest with no gate.
func TestACheckpointWithNoGateIsUnqualified(t *testing.T) {
	rig, tools := newTools(t)
	first := unqualified("first", firstPin)
	configured(t, first)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "unqualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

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

// anti-test of the one above: no checkpoint is qualified, so the first
// is chosen.
func TestTheFirstCheckpointIsChosenWhenNoneIsQualified(t *testing.T) {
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

// anti-test of the one above: a second qualified checkpoint does not
// replace the first.
func TestALaterQualifiedCheckpointDoesNotReplaceTheFirstOne(t *testing.T) {
	rig, tools := newTools(t)
	first, second := qualified("first", firstPin), qualified("second",
		secondPin)
	configured(t, first, second)
	rig.opens(first)
	inputs, err := chosenFrom(t, tools)
	if err != nil || inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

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

// anti-test of the one above: with only those two, none is chosen.
func TestNoCheckpointIsChosenWhenNoneAnswersTheContract(t *testing.T) {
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

func TestAManifestThatWillNotReadIsARefusalAndNotSkipped(t *testing.T) {
	_, tools := newTools(t)
	paths := configured(t, qualified("first", firstPin))
	settingsNaming(t, paths[0], filepath.Join(t.TempDir(), "gone.yaml"))
	_, err := chosenFrom(t, tools)
	failWith(t, err, "the manifest")
	failWith(t, err, "will not read")
}

func TestAManifestThatIsNotOneCarriesTheModelPackagesMessage(t *testing.T) {
	_, tools := newTools(t)
	paths := configured(t, qualified("first", firstPin))
	dir := t.TempDir()
	put(t, dir, "bad.yaml", "name: bad\n")
	settingsNaming(t, filepath.Join(dir, "bad.yaml"), paths[0])
	_, err := chosenFrom(t, tools)
	failWith(t, err, "rash/model:")
	failWith(t, err, "bad.yaml")
}

func TestFilesThatDoNotVerifyAreARefusalAndNoOtherIsTried(t *testing.T) {
	rig, tools := newTools(t)
	first, second := qualified("first", firstPin), unqualified("second",
		secondPin)
	configured(t, first, second)
	rig.opener.EXPECT().Open(firstPin).Return(
		io.NopCloser(strings.NewReader("other weights")), nil)
	_, err := chosenFrom(t, tools)
	failWith(t, err, "did not verify")
	failWith(t, err, firstPin)
}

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

func TestAManifestWithNoPinsIsMadeWithTheRealTools(t *testing.T) {
	configured(t, qualified("bare", ""))
	inputs, err := chosenFrom(t, realTools)
	if err != nil || inputs.answerer.standing != "qualified" {
		t.Errorf("got %+v, %v", inputs, err)
	}
}

func TestRealToolsAreAnExecRunnerAndAFileOpener(t *testing.T) {
	runner, opener := realTools()
	if runner == nil || opener == nil {
		t.Errorf("got %v and %v", runner, opener)
	}
}

// fakeModel is a model that declines every request, and says which
// checkpoint took how long.
type fakeModel struct {
	checkpoint string
	elapsed    time.Duration
}

// Answer gives the empty action.
func (fake fakeModel) Answer(context.Context, *model.Request) (*model.Reply,
	error) {
	return model.NewReply([]byte("{}"), fake.checkpoint, fake.elapsed)
}

// firstLine is the first line a turn prints when the checkpoint called
// "qwen@0123456789ab" answers it in elapsed, with this standing.
func firstLine(t *testing.T, standing string, elapsed time.Duration) string {
	t.Helper()
	inputs := testInputs(t)
	inputs.answerer = &answerer{standing: standing,
		source: fakeModel{checkpoint: "qwen@0123456789ab", elapsed: elapsed}}
	rig := newRigWith(t, inputs)
	rig.take(t, eyesWords)
	return rig.said()[0]
}

func TestTheFirstLineNamesAQualifiedCheckpointAndItsSeconds(t *testing.T) {
	got := firstLine(t, "qualified", 14240*time.Millisecond)
	want := "1  body-ratio, qwen@0123456789ab, qualified, 14.2s"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// anti-test of the one above: the standing and the seconds change.
func TestTheFirstLineNamesAnUnqualifiedCheckpointAndRoundsTheSeconds(
	t *testing.T) {
	got := firstLine(t, "unqualified", 14260*time.Millisecond)
	want := "1  body-ratio, qwen@0123456789ab, unqualified, 14.3s"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTheFirstLineOfAReplayedTurnSaysReplayAndNoSeconds(t *testing.T) {
	rig := newRig(t)
	rig.take(t, eyesWords)
	if got := rig.said()[0]; got != "1  "+heading {
		t.Errorf("got %q", got)
	}
}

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

// anti-test of the one above: the same settings and a replay file, and
// the checkpoint is not made or run.
func TestTheLoopIsAnsweredByAReplayEvenWithACheckpointConfigured(t *testing.T) {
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

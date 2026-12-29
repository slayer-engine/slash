package model_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/slayer-engine/slash/rash/contract"
	contractmocks "github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"
)

// Command and the generated Runner mock must satisfy their interfaces.
var (
	_ model.Model  = (*model.Command)(nil)
	_ model.Runner = (*modelmocks.MockRunner)(nil)
)

// tickStep is how far the test clock moves each time it is read.
const tickStep = 250 * time.Millisecond

// checkoutDirectory is the directory the pinned manifests run in.
const checkoutDirectory = "/checkout"

// checkpointDigits is how many digits of the manifest's hash name the
// checkpoint.
const checkpointDigits = 12

// unitRatio and wideHip are the two ratios of the state the Command
// tests ask against.
const (
	unitRatio = 1.0
	wideHip   = 1.04
)

// failingExit is the status of the program that fails on purpose.
const failingExit = 3

// repeatedLetters is how many two-byte letters the long standard error
// holds, and keptLetters how many of them survive when only the last
// 600 bytes are kept and a letter cut in half is dropped.
const (
	repeatedLetters = 400
	keptLetters     = 299
)

// epoch is the moment the test clock starts at.
func epoch() time.Time {
	return time.Unix(0, 0)
}

// ticks is a clock that moves by step each time it is read.
func ticks(step time.Duration) func() time.Time {
	moment := epoch()
	return func() time.Time {
		now := moment
		moment = moment.Add(step)
		return now
	}
}

// gameArgv is the command of the pinned manifests.
func gameArgv() []string {
	return []string{"game", "run", "native-human-action"}
}

// sortedEnvironment is defaultEnvironment as the runner must get it.
func sortedEnvironment() []string {
	return []string{"A=one", "B=two"}
}

// contractVersioned is a mock contract with the name and version given.
func contractVersioned(
	t *testing.T, name string, version int,
) contract.Contract {
	t.Helper()
	mock := contractmocks.NewMockContract(gomock.NewController(t))
	mock.EXPECT().Name().Return(name).AnyTimes()
	mock.EXPECT().Version().Return(version).AnyTimes()
	return mock
}

// versionedRequest is a request under the contract given, against the
// two ratios, or stops the test.
func versionedRequest(
	t *testing.T, agreement contract.Contract, words string,
) *model.Request {
	t.Helper()
	state := stateOf(t, unitRatio, wideHip)
	request, err := model.NewRequest(agreement, state, words)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	return request
}

// bodyRatioRequest is a request the pinned manifests answer.
func bodyRatioRequest(t *testing.T, words string) *model.Request {
	t.Helper()
	agreement := contractVersioned(t, contractName, contractVersion)
	return versionedRequest(t, agreement, words)
}

// bench holds the mocks a Command is made over.
type bench struct {
	t      *testing.T
	runner *modelmocks.MockRunner
	opener *modelmocks.MockOpener
}

// newBench makes a bench whose mocks fail the test on any call they
// were not told to expect.
func newBench(t *testing.T) *bench {
	t.Helper()
	ctrl := gomock.NewController(t)
	return &bench{t: t, runner: modelmocks.NewMockRunner(ctrl),
		opener: modelmocks.NewMockOpener(ctrl)}
}

// command makes the Command over manifest, the opener giving both pinned
// files once, or stops the test.
func (rig *bench) command(
	manifest *model.Manifest, now func() time.Time,
) *model.Command {
	rig.t.Helper()
	expectBoth(rig.opener, streamOf(rig.t, adapterContent),
		streamOf(rig.t, readoutContent))
	command, err := model.NewCommand(manifest, rig.runner, rig.opener, now)
	if err != nil {
		rig.t.Fatalf("NewCommand: %v", err)
	}
	return command
}

// ready makes the Command over the default pinned manifest and the
// stepping clock.
func (rig *bench) ready() *model.Command {
	rig.t.Helper()
	manifest := pinnedAs(rig.t, defaultEnvironment)
	return rig.command(manifest, ticks(tickStep))
}

// anyRun is an expectation of one run of whatever.
func (rig *bench) anyRun() *gomock.Call {
	return rig.runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any())
}

// capturing is a run that keeps its standard input in seen and gives
// output.
func capturing(
	seen *[]byte, output string,
) func(context.Context, string, []string, []string, []byte) ([]byte, error) {
	return func(
		_ context.Context, _ string, _, _ []string, input []byte,
	) ([]byte, error) {
		*seen = input
		return bytesOf(output), nil
	}
}

// wantNoReply stops the test unless err is a refusal holding each part,
// and reply is nil.
func wantNoReply(
	t *testing.T, reply *model.Reply, err error, parts ...string,
) {
	t.Helper()
	if !refused(err) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("err = %v, want it to hold %q", err, part)
		}
	}
	if reply != nil {
		t.Fatalf("reply = %v, want nil on a refusal", reply)
	}
}

// TestCommandAnswersWithStandardOutput
//
//	tests: NewCommand, Command.Answer
//	behaviour: a request is run with its input, and the reply is the output
//	added: 2026-12-09
func TestCommandAnswersWithStandardOutput(t *testing.T) {
	rig := newBench(t)
	command := rig.ready()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var seen []byte
	rig.runner.EXPECT().Run(ctx, checkoutDirectory, sortedEnvironment(),
		gameArgv(), gomock.Any()).DoAndReturn(
		capturing(&seen, "  \n"+hipReply+"\n "))
	reply, err := command.Answer(ctx, bodyRatioRequest(t, hipWords))
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	hash := pinnedAs(t, defaultEnvironment).Hash()
	if string(reply.Raw()) != hipReply ||
		reply.Checkpoint() != checkpointOne+"@"+hash[:checkpointDigits] ||
		reply.Elapsed() != tickStep {
		t.Fatalf("reply = %q, %q, %v", reply.Raw(), reply.Checkpoint(),
			reply.Elapsed())
	}
	state := stateOf(t, unitRatio, wideHip)
	want := `{"source":` + string(state.JSON()) + `,"request":"` + hipWords +
		`"}`
	if string(seen) != want {
		t.Fatalf("input = %s, want %s", seen, want)
	}
}

// checkpointOne is the name the pinned manifests give their checkpoint.
const checkpointOne = "checkpoint-one"

// TestCommandAnswersUnderTheManifestsContract
//
//	tests: NewCommand, Command.Answer
//	behaviour: a request under the manifest's name and version is run
//	added: 2026-12-11
func TestCommandAnswersUnderTheManifestsContract(t *testing.T) {
	rig := newBench(t)
	command := rig.ready()
	rig.anyRun().Return(bytesOf(hipReply), nil)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	if err != nil || string(reply.Raw()) != hipReply {
		t.Fatalf("Answer = %v, %v, want %s", reply, err, hipReply)
	}
}

// contractFault is a contract the manifest does not answer, and the
// parts of the refusal that name both it and the manifest's.
type contractFault struct {
	agreement contract.Contract
	parts     []string
}

// contractFaults is a contract of another name and one of another
// version, the other thing being the manifest's.
func contractFaults(t *testing.T) []contractFault {
	t.Helper()
	return []contractFault{
		{contractVersioned(t, "other-contract", contractVersion),
			[]string{`"other-contract"`, `"body-ratio"`}},
		{contractVersioned(t, contractName, contractVersion+1),
			[]string{"version 2", "version 1"}},
	}
}

// TestCommandRefusesAContractOfAnotherNameOrVersion
//
//	tests: NewCommand, Command.Answer
//	behaviour: a contract of another name or version is refused, unrun
//	added: 2026-12-09
//	anti-test of: TestCommandAnswersUnderTheManifestsContract
func TestCommandRefusesAContractOfAnotherNameOrVersion(t *testing.T) {
	command := newBench(t).ready()
	for _, fault := range contractFaults(t) {
		reply, err := command.Answer(context.Background(),
			versionedRequest(t, fault.agreement, hipWords))
		wantNoReply(t, reply, err, fault.parts...)
	}
}

// TestCommandRefusesAFailedRun
//
//	tests: NewCommand, Command.Answer
//	behaviour: a run that fails is refused, with its cause wrapped
//	added: 2026-12-09
//	anti-test of: TestCommandAnswersWithStandardOutput
func TestCommandRefusesAFailedRun(t *testing.T) {
	rig := newBench(t)
	command := rig.ready()
	cause := errors.New("exit status 3")
	rig.anyRun().Return(nil, cause)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	wantNoReply(t, reply, err, checkpointOne)
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want it to wrap %v", err, cause)
	}
}

// silences is standard output that says nothing.
func silences() []string {
	return []string{"", " \n\t "}
}

// TestCommandRefusesSilence
//
//	tests: NewCommand, Command.Answer
//	behaviour: nothing, or only space, on standard output is refused
//	added: 2026-12-09
//	anti-test of: TestCommandAnswersOnAnythingBetweenTheSpace
func TestCommandRefusesSilence(t *testing.T) {
	for _, output := range silences() {
		rig := newBench(t)
		command := rig.ready()
		rig.anyRun().Return(bytesOf(output), nil)
		reply, err := command.Answer(context.Background(),
			bodyRatioRequest(t, hipWords))
		wantNoReply(t, reply, err, "said nothing")
	}
}

// TestCommandAnswersOnAnythingBetweenTheSpace
//
//	tests: NewCommand, Command.Answer
//	behaviour: the smallest answer there is, inside space, is an answer
//	added: 2026-12-09
func TestCommandAnswersOnAnythingBetweenTheSpace(t *testing.T) {
	rig := newBench(t)
	command := rig.ready()
	rig.anyRun().Return(bytesOf(" "+emptyReply+" "), nil)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	if err != nil || string(reply.Raw()) != emptyReply {
		t.Fatalf("Answer = %v, %v, want the reply %s", reply, err,
			emptyReply)
	}
}

// TestCommandAnswersARequestMadeByNewRequest
//
//	tests: NewCommand, Command.Answer
//	behaviour: a made request is run in the manifest's directory and command
//	added: 2026-12-11
func TestCommandAnswersARequestMadeByNewRequest(t *testing.T) {
	rig := newBench(t)
	command := rig.ready()
	rig.runner.EXPECT().Run(gomock.Any(), checkoutDirectory, gomock.Any(),
		gameArgv(), gomock.Any()).Return(bytesOf(emptyReply), nil)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	if err != nil || !strings.HasPrefix(reply.Checkpoint(), checkpointOne+"@") {
		t.Fatalf("Answer = %v, %v, want the checkpoint %s", reply, err,
			checkpointOne)
	}
}

// TestCommandRefusesARequestWithNothingInIt
//
//	tests: NewCommand, Command.Answer
//	behaviour: a nil request or one made without NewRequest is refused, unrun
//	added: 2026-12-09
//	anti-test of: TestCommandAnswersARequestMadeByNewRequest
func TestCommandRefusesARequestWithNothingInIt(t *testing.T) {
	command := newBench(t).ready()
	for _, request := range unusableRequests() {
		reply, err := command.Answer(context.Background(), request)
		wantNoReply(t, reply, err)
	}
}

// TestCommandRefusesWordsThatAreNotText
//
//	tests: NewCommand, Command.Answer
//	behaviour: words that are not valid UTF-8 are refused before any run
//	added: 2026-12-09
//	anti-test of: TestInputParsesBackForAwkwardWords
func TestCommandRefusesWordsThatAreNotText(t *testing.T) {
	command := newBench(t).ready()
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, "set \xff to one"))
	wantNoReply(t, reply, err, "JSON")
}

// TestCommandMeasuresTheRunWithItsClock
//
//	tests: NewCommand, Command.Answer, Reply.Elapsed
//	behaviour: the reply took as long as the clock moved around the run
//	added: 2026-12-11
func TestCommandMeasuresTheRunWithItsClock(t *testing.T) {
	rig := newBench(t)
	manifest := pinnedAs(t, defaultEnvironment)
	command := rig.command(manifest, ticks(slowAnswer))
	rig.anyRun().Return(bytesOf(emptyReply), nil)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	if err != nil || reply.Elapsed() != slowAnswer {
		t.Fatalf("Answer = %v, %v, want a time of %v", reply, err, slowAnswer)
	}
}

// TestCommandRefusesATimeThatRanBackwards
//
//	tests: NewCommand, Command.Answer
//	behaviour: a clock that goes back, so the time is negative, is refused
//	added: 2026-12-09
//	anti-test of: TestCommandMeasuresTheRunWithItsClock
func TestCommandRefusesATimeThatRanBackwards(t *testing.T) {
	rig := newBench(t)
	manifest := pinnedAs(t, defaultEnvironment)
	command := rig.command(manifest, ticks(-tickStep))
	rig.anyRun().Return(bytesOf(emptyReply), nil)
	reply, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	wantNoReply(t, reply, err, "negative")
}

// environmentCase is an environment as written, and what the runner
// must be given for it.
type environmentCase struct {
	written string
	want    []string
}

// environmentCases is environments out of order, and ones where the
// order of the names and of the text of NAME=value differ.
func environmentCases() []environmentCase {
	return []environmentCase{
		{"  B: two\n  A: one\n", []string{"A=one", "B=two"}},
		{"  A1: y\n  A: x\n", []string{"A=x", "A1=y"}},
		{"  C: z\n", []string{"C=z"}},
		{"  A: x\n  A1: y\n  B: z\n", []string{"A=x", "A1=y", "B=z"}},
	}
}

// TestCommandGivesTheRunnerNoEnvironmentWhereNoneIsWritten
//
//	tests: NewCommand, Command.Answer
//	behaviour: a manifest with no environment gives the runner an empty list
//	added: 2026-12-11
//	anti-test of: TestCommandGivesTheRunnerTheEnvironmentSortedByName
func TestCommandGivesTheRunnerNoEnvironmentWhereNoneIsWritten(t *testing.T) {
	rig := newBench(t)
	command := rig.command(pinnedAs(t, ""), ticks(tickStep))
	rig.runner.EXPECT().Run(gomock.Any(), checkoutDirectory, []string{},
		gameArgv(), gomock.Any()).Return(bytesOf(emptyReply), nil)
	_, err := command.Answer(context.Background(),
		bodyRatioRequest(t, hipWords))
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
}

// TestCommandGivesTheRunnerTheEnvironmentSortedByName
//
//	tests: NewCommand, Command.Answer
//	behaviour: the environment reaches the runner as NAME=value, by name
//	added: 2026-12-09
func TestCommandGivesTheRunnerTheEnvironmentSortedByName(t *testing.T) {
	for _, found := range environmentCases() {
		t.Run(found.written, func(t *testing.T) {
			rig := newBench(t)
			command := rig.command(pinnedAs(t, found.written),
				ticks(tickStep))
			rig.runner.EXPECT().Run(gomock.Any(), checkoutDirectory,
				found.want, gameArgv(), gomock.Any()).Return(
				bytesOf(emptyReply), nil)
			_, err := command.Answer(context.Background(),
				bodyRatioRequest(t, hipWords))
			if err != nil {
				t.Fatalf("Answer: %v", err)
			}
		})
	}
}

// TestNewCommandMakesTheModelFromAllFourArguments
//
//	tests: NewCommand
//	behaviour: a manifest, runner, opener and clock make a command
//	added: 2026-12-11
func TestNewCommandMakesTheModelFromAllFourArguments(t *testing.T) {
	command := newBench(t).ready()
	if command == nil {
		t.Fatalf("NewCommand made no command")
	}
}

// TestNewCommandRefusesWhatIsMissing
//
//	tests: NewCommand
//	behaviour: a missing manifest, runner, opener or clock is refused
//	added: 2026-12-09
//	anti-test of: TestNewCommandMakesTheModelFromAllFourArguments
func TestNewCommandRefusesWhatIsMissing(t *testing.T) {
	rig := newBench(t)
	manifest := pinnedAs(t, defaultEnvironment)
	clock := ticks(tickStep)
	cases := map[string]func() (*model.Command, error){
		"manifest": func() (*model.Command, error) {
			return model.NewCommand(nil, rig.runner, rig.opener, clock)
		},
		"runner": func() (*model.Command, error) {
			return model.NewCommand(manifest, nil, rig.opener, clock)
		},
		"opener": func() (*model.Command, error) {
			return model.NewCommand(manifest, rig.runner, nil, clock)
		},
		"clock": func() (*model.Command, error) {
			return model.NewCommand(manifest, rig.runner, rig.opener, nil)
		},
	}
	for name, attempt := range cases {
		command, err := attempt()
		if !refused(err) || command != nil {
			t.Fatalf("without a %s: %v, %v, want a refusal", name, command,
				err)
		}
	}
}

// TestNewCommandVerifiesAndClosesThePinnedFiles
//
//	tests: NewCommand
//	behaviour: both pinned files are opened and closed once, then it is made
//	added: 2026-12-11
func TestNewCommandVerifiesAndClosesThePinnedFiles(t *testing.T) {
	rig := newBench(t)
	var adapterCloses, readoutCloses int
	adapter := streamFrom(t, strings.NewReader(adapterContent), nil,
		&adapterCloses)
	readout := streamFrom(t, strings.NewReader(readoutContent), nil,
		&readoutCloses)
	expectBoth(rig.opener, adapter, readout)
	manifest := pinnedAs(t, defaultEnvironment)
	_, err := model.NewCommand(manifest, rig.runner, rig.opener,
		ticks(tickStep))
	if err != nil || adapterCloses != 1 || readoutCloses != 1 {
		t.Fatalf("NewCommand = %v, closed %d and %d, want once each", err,
			adapterCloses, readoutCloses)
	}
}

// TestNewCommandRefusesAManifestThatDoesNotVerify
//
//	tests: NewCommand
//	behaviour: a pinned file that will not open means no command, cause kept
//	added: 2026-12-09
//	anti-test of: TestNewCommandVerifiesAndClosesThePinnedFiles
func TestNewCommandRefusesAManifestThatDoesNotVerify(t *testing.T) {
	rig := newBench(t)
	cause := errors.New("no such file")
	rig.opener.EXPECT().Open(adapterFile).Return(nil, cause)
	manifest := pinnedAs(t, defaultEnvironment)
	command, err := model.NewCommand(manifest, rig.runner, rig.opener,
		ticks(tickStep))
	if !refused(err) || !errors.Is(err, cause) || command != nil {
		t.Fatalf("NewCommand = %v, %v, want a refusal wrapping %v", command,
			err, cause)
	}
}

// pinnedShelf is a generated Opener that gives the two files of the
// pinned manifests, held in memory, as many times as it is asked.
func pinnedShelf(stop stopper) *modelmocks.MockOpener {
	stop.Helper()
	files := map[string][]byte{adapterFile: bytesOf(adapterContent),
		readoutFile: bytesOf(readoutContent)}
	opener := modelmocks.NewMockOpener(gomock.NewController(stop))
	opener.EXPECT().Open(gomock.Any()).DoAndReturn(
		func(name string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(files[name])), nil
		}).AnyTimes()
	return opener
}

// stopper is what a helper needs of a test to stop it: both testing.T
// and rapid.T have it, and gomock takes it as its reporter.
type stopper interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// scribe makes the standard input of a Command for a state and words.
type scribe struct {
	agreement contract.Contract
	manifest  *model.Manifest
}

// input is what the Command writes on standard input for the request.
func (writer *scribe) input(
	stop stopper, state *contract.State, words string,
) []byte {
	stop.Helper()
	var written []byte
	runner := modelmocks.NewMockRunner(gomock.NewController(stop))
	runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any()).
		DoAndReturn(capturing(&written, emptyReply)).AnyTimes()
	command, err := model.NewCommand(writer.manifest, runner,
		pinnedShelf(stop), ticks(tickStep))
	if err != nil {
		stop.Fatalf("NewCommand: %v", err)
	}
	request, err := model.NewRequest(writer.agreement, state, words)
	if err != nil {
		stop.Fatalf("NewRequest: %v", err)
	}
	if _, err = command.Answer(context.Background(), request); err != nil {
		stop.Fatalf("Answer: %v", err)
	}
	return written
}

// sent is the standard input as a test reads it back. A member that is
// not one of these two is an error.
type sent struct {
	Source  map[string]string `json:"source"`
	Request string            `json:"request"`
}

// wantRoundTrip stops the test unless input parses back to the state
// and the words.
func wantRoundTrip(
	stop stopper, input []byte, members map[string]string, words string,
) {
	stop.Helper()
	var back sent
	err := json.Unmarshal(input, &back, json.RejectUnknownMembers(true))
	if err != nil {
		stop.Fatalf("input %q does not parse: %v", input, err)
	}
	again, err := contract.NewState(back.Source)
	if err != nil {
		stop.Fatalf("state %v does not make a state: %v", back.Source, err)
	}
	original, _ := contract.NewState(members)
	if back.Request != words || again.Hash() != original.Hash() ||
		!maps.Equal(back.Source, members) {
		stop.Fatalf("input %q came back as %v and %q, want %v and %q", input,
			back.Source, back.Request, members, words)
	}
}

// awkwardWords is words that need care to write as JSON text.
func awkwardWords() []string {
	return []string{
		`say "hip" is 1.04`, "two\nlines", "tab\there", `back\slash`,
		"naïve café", "日本語", "\U0001F40E horse",
		"  padded  ", "</script> & <b>",
	}
}

// TestInputParsesBackForAwkwardWords
//
//	tests: NewCommand, Command.Answer
//	behaviour: quotes, newlines and non-ASCII text come back as they went
//	added: 2026-12-09
func TestInputParsesBackForAwkwardWords(t *testing.T) {
	writer := &scribe{agreement: contractVersioned(t, contractName,
		contractVersion), manifest: pinnedAs(t, defaultEnvironment)}
	members := map[string]string{"hip": "1", "shoulder": "1.04"}
	state, err := contract.NewState(members)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	for _, words := range awkwardWords() {
		wantRoundTrip(t, writer.input(t, state, words), members, words)
	}
}

// spoken says words are not empty or only space, as NewRequest needs.
func spoken(words string) bool {
	return strings.TrimSpace(words) != ""
}

// TestInputChangesWithTheWords
//
//	tests: NewCommand, Command.Answer
//	behaviour: other words on one state make other standard input
//	added: 2026-12-11
//	anti-test of: TestInputParsesBackToTheSameStateAndWords
func TestInputChangesWithTheWords(t *testing.T) {
	// A Command that keeps the input of the first request it was asked,
	// and sends it again, passes the property, which makes a new Command
	// for each input, and sends the first words twice here.
	rig := newBench(t)
	command := rig.ready()
	var first, second []byte
	rig.runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any()).DoAndReturn(capturing(&first, emptyReply))
	rig.runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any()).DoAndReturn(capturing(&second, emptyReply))
	for _, words := range []string{hipWords, shoulderWords} {
		if _, err := command.Answer(context.Background(),
			bodyRatioRequest(t, words)); err != nil {
			t.Fatalf("Answer: %v", err)
		}
	}
	if string(first) == string(second) ||
		!strings.Contains(string(first), hipWords) ||
		strings.Contains(string(first), shoulderWords) ||
		!strings.Contains(string(second), shoulderWords) ||
		strings.Contains(string(second), hipWords) {
		t.Fatalf("inputs %s and %s, want each to hold its own words only",
			first, second)
	}
}

// TestInputParsesBackToTheSameStateAndWords
//
//	tests: NewCommand, Command.Answer
//	behaviour: for any state and words, the input parses back to both
//	added: 2026-12-09
func TestInputParsesBackToTheSameStateAndWords(t *testing.T) {
	writer := &scribe{agreement: contractVersioned(t, contractName,
		contractVersion), manifest: pinnedAs(t, defaultEnvironment)}
	rapid.Check(t, func(test *rapid.T) {
		text := rapid.String()
		members := rapid.MapOf(text, text).Draw(test, "state")
		words := text.Filter(spoken).Draw(test, "words")
		state, err := contract.NewState(members)
		if err != nil {
			test.Fatalf("NewState: %v", err)
		}
		wantRoundTrip(test, writer.input(test, state, words), members, words)
	})
}

// run is one run of argv through the real runner.
func run(
	ctx context.Context, directory string, environment, argv []string,
	input string,
) (string, error) {
	output, err := model.NewExecRunner().Run(ctx, directory, environment,
		argv, bytesOf(input))
	return string(output), err
}

// shell is a shell running script.
func shell(script string) []string {
	return []string{"sh", "-c", script}
}

// program is the one program called name.
func program(name string) []string {
	return []string{name}
}

// variable is one NAME=value entry.
func variable(entry string) []string {
	return []string{entry}
}

// TestExecRunnerPassesInputToTheProgram
//
//	tests: NewExecRunner
//	behaviour: a program that echoes its input gives back what it was given
//	added: 2026-12-09
func TestExecRunnerPassesInputToTheProgram(t *testing.T) {
	output, err := run(context.Background(), "", nil, program("cat"),
		"hello\n")
	if err != nil || output != "hello\n" {
		t.Fatalf("run = %q, %v, want hello", output, err)
	}
}

// TestExecRunnerAddsTheEnvironmentToItsOwn
//
//	tests: NewExecRunner
//	behaviour: a program sees its process's variables and the added ones
//	added: 2026-12-09
func TestExecRunnerAddsTheEnvironmentToItsOwn(t *testing.T) {
	t.Setenv("RASH_MODEL_OWN", "mine")
	script := shell("echo $RASH_MODEL_OWN $NAME")
	output, err := run(context.Background(), "", variable("NAME=value"),
		script, "")
	if err != nil || output != "mine value\n" {
		t.Fatalf("run = %q, %v, want mine value", output, err)
	}
	output, err = run(context.Background(), "",
		variable("RASH_MODEL_OWN=theirs"), script, "")
	if err != nil || output != "theirs\n" {
		t.Fatalf("run = %q, %v, want theirs", output, err)
	}
}

// TestExecRunnerWithoutTheVariableSeesNone
//
//	tests: NewExecRunner
//	behaviour: the same script with nothing added sees no NAME
//	added: 2026-12-09
//	anti-test of: TestExecRunnerAddsTheEnvironmentToItsOwn
func TestExecRunnerWithoutTheVariableSeesNone(t *testing.T) {
	// The runner adds to its own process's environment, so the test
	// takes NAME out of that, whatever the person running it has set.
	t.Setenv("NAME", "set for the cleanup to restore")
	if err := os.Unsetenv("NAME"); err != nil {
		t.Fatalf("Unsetenv: %v", err)
	}
	output, err := run(context.Background(), "", nil,
		shell("echo $NAME"), "")
	if err != nil || output != "\n" {
		t.Fatalf("run = %q, %v, want an empty line", output, err)
	}
}

// resolved is path with its symbolic links followed, or stops the test.
func resolved(t *testing.T, path string) string {
	t.Helper()
	followed, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	return followed
}

// TestExecRunnerRunsInTheDirectory
//
//	tests: NewExecRunner
//	behaviour: the working directory of the program is the one given
//	added: 2026-12-09
func TestExecRunnerRunsInTheDirectory(t *testing.T) {
	folder := resolved(t, t.TempDir())
	output, err := run(context.Background(), folder, nil, shell("pwd -P"), "")
	if err != nil || strings.TrimSpace(output) != folder {
		t.Fatalf("run = %q, %v, want %s", output, err, folder)
	}
}

// TestExecRunnerRunsWhereItStandsWhenNoDirectoryIsGiven
//
//	tests: NewExecRunner
//	behaviour: with no directory given, the program stays where the test is
//	added: 2026-12-11
//	anti-test of: TestExecRunnerRunsInTheDirectory
func TestExecRunnerRunsWhereItStandsWhenNoDirectoryIsGiven(t *testing.T) {
	here, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	output, err := run(context.Background(), "", nil, shell("pwd -P"), "")
	if err != nil || strings.TrimSpace(output) != resolved(t, here) {
		t.Fatalf("run = %q, %v, want %s", output, err, here)
	}
}

// TestExecRunnerKeepsStandardErrorApart
//
//	tests: NewExecRunner
//	behaviour: a program that exits cleanly gives only its standard output
//	added: 2026-12-09
func TestExecRunnerKeepsStandardErrorApart(t *testing.T) {
	output, err := run(context.Background(), "", nil,
		shell("echo out; echo err >&2"), "")
	if err != nil || output != "out\n" {
		t.Fatalf("run = %q, %v, want out", output, err)
	}
}

// TestExecRunnerRefusesANonZeroExit
//
//	tests: NewExecRunner
//	behaviour: a non-zero exit is refused with its status and standard error
//	added: 2026-12-09
//	anti-test of: TestExecRunnerKeepsStandardErrorApart
func TestExecRunnerRefusesANonZeroExit(t *testing.T) {
	output, err := run(context.Background(), "", nil,
		shell("echo why >&2; exit 3"), "")
	var status *exec.ExitError
	if !refused(err) || !errors.As(err, &status) ||
		status.ExitCode() != failingExit ||
		!strings.Contains(err.Error(), "why") || output != "" {
		t.Fatalf("run = %q, %v, want a refusal with status 3 and why",
			output, err)
	}
}

// longStandardError is a shell script that writes two-byte letters and
// one last letter to standard error and fails.
func longStandardError() []string {
	return shell(fmt.Sprintf(`i=0; while [ $i -lt %d ]; do `+
		`printf '\303\251'; i=$((i+1)); done >&2; printf x >&2; exit 4`,
		repeatedLetters))
}

// TestExecRunnerKeepsAllOfAShortStandardError
//
//	tests: NewExecRunner
//	behaviour: a standard error under the limit is kept whole in the refusal
//	added: 2026-12-11
//	anti-test of: TestExecRunnerKeepsTheEndOfALongStandardError
func TestExecRunnerKeepsAllOfAShortStandardError(t *testing.T) {
	script := shell(`printf 'first\nlast' >&2; exit 4`)
	_, err := run(context.Background(), "", nil, script, "")
	if !refused(err) || !strings.Contains(err.Error(), "first\nlast") {
		t.Fatalf("err = %v, want all of the standard error", err)
	}
}

// TestExecRunnerKeepsTheEndOfALongStandardError
//
//	tests: NewExecRunner
//	behaviour: only the last 600 bytes are kept, cut on a letter's edge
//	added: 2026-12-09
func TestExecRunnerKeepsTheEndOfALongStandardError(t *testing.T) {
	_, err := run(context.Background(), "", nil, longStandardError(), "")
	kept := strings.Repeat("é", keptLetters) + "x"
	longer := "é" + kept
	if !refused(err) || !utf8.ValidString(err.Error()) ||
		!strings.Contains(err.Error(), kept) ||
		strings.Contains(err.Error(), longer) {
		t.Fatalf("err = %v, want the last %d letters and x", err, keptLetters)
	}
}

// TestExecRunnerRefusesAContextAlreadyCancelled
//
//	tests: NewExecRunner
//	behaviour: a cancelled context means the program is not run
//	added: 2026-12-09
//	anti-test of: TestExecRunnerPassesInputToTheProgram
func TestExecRunnerRefusesAContextAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	output, err := run(ctx, "", nil, program("cat"), "hello\n")
	if !refused(err) || !errors.Is(err, context.Canceled) || output != "" {
		t.Fatalf("run = %q, %v, want a refusal wrapping a cancel", output,
			err)
	}
}

// TestExecRunnerRunsAProgramThatExitsCleanly
//
//	tests: NewExecRunner
//	behaviour: a program that says nothing and exits zero gives no error
//	added: 2026-12-11
func TestExecRunnerRunsAProgramThatExitsCleanly(t *testing.T) {
	output, err := run(context.Background(), "", nil, shell("exit 0"), "")
	if err != nil || output != "" {
		t.Fatalf("run = %q, %v, want nothing and no error", output, err)
	}
}

// TestExecRunnerRefusesACommandThatCannotStart
//
//	tests: NewExecRunner
//	behaviour: a program that is not there, or no words at all, is refused
//	added: 2026-12-09
//	anti-test of: TestExecRunnerRunsAProgramThatExitsCleanly
func TestExecRunnerRefusesACommandThatCannotStart(t *testing.T) {
	for _, argv := range [][]string{
		program("rash-model-no-such-program"), nil,
	} {
		_, err := run(context.Background(), "", nil, argv, "")
		if !refused(err) {
			t.Fatalf("run(%q) err = %v, want a refusal", argv, err)
		}
	}
}

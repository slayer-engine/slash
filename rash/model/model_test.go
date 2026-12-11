package model_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/contract"
	contractmocks "github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
)

// Both Replay and the generated mock must satisfy Model.
var (
	_ model.Model = (*model.Replay)(nil)
	_ model.Model = (*modelmocks.MockModel)(nil)
)

// refusalPrefix opens every refusal this package makes.
const refusalPrefix = "rash/model:"

// contractName is the contract the recorded session was made under.
const contractName = "body-ratio"

// sessionPath is the recorded three-turn session.
const sessionPath = "testdata/body-ratio.jsonl"

// hipWords, questionWords and shoulderWords are the three recorded
// requests, in the order they are recorded.
const (
	hipWords = "Set the hip breadth multiplier to 1.04, " +
		"keeping shoulder breadth unchanged."
	questionWords = "What colour are the eyes?"
	shoulderWords = "Make the shoulders two percent broader."
)

// hipReply and shoulderReply are the recorded answers to hipWords and
// shoulderWords; the answer to questionWords is emptyReply.
const (
	hipReply      = `{"field":"hip_breadth_ratio","op":"set","value":1.04}`
	emptyReply    = `{}`
	shoulderReply = `{"field":"shoulder_breadth_ratio",` +
		`"op":"multiply","value":1.02}`
)

// goodLine is one well-formed line of a recorded source.
const goodLine = `{"contract":"body-ratio","state":{"a":1},` +
	`"request":"words","reply":{}}`

// slowAnswer is a time to hand to NewReply that is not zero.
const slowAnswer = 1500 * time.Millisecond

// bytesOf is text as bytes.
func bytesOf(text string) []byte {
	return []byte(text)
}

// sampleWords is words NewRequest must accept.
func sampleWords() []string {
	return []string{"a", " a ", "two words"}
}

// unusableRequests is requests with nothing in them.
func unusableRequests() []*model.Request {
	return []*model.Request{nil, {}}
}

// refusedReplies is checkpoint names and times NewReply must refuse,
// each with one thing wrong.
func refusedReplies() map[string]time.Duration {
	return map[string]time.Duration{
		"":    slowAnswer,
		"ok":  -time.Nanosecond,
		"big": -slowAnswer,
	}
}

// pair is a map of a, which is 1, and b, which takes the value given.
func pair(second int) map[string]int {
	return map[string]int{"a": 1, "b": second}
}

// ratios is the state of the body-ratio contract, as a value.
func ratios(hip, shoulder float64) map[string]float64 {
	return map[string]float64{
		"hip_breadth_ratio":      hip,
		"shoulder_breadth_ratio": shoulder,
	}
}

// stateOf makes the body-ratio state with the two ratios given.
func stateOf(t *testing.T, hip, shoulder float64) *contract.State {
	t.Helper()
	state, err := contract.NewState(ratios(hip, shoulder))
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	return state
}

// contractNamed is a mock contract that gives name when asked.
func contractNamed(t *testing.T, name string) contract.Contract {
	t.Helper()
	mock := contractmocks.NewMockContract(gomock.NewController(t))
	mock.EXPECT().Name().Return(name).AnyTimes()
	return mock
}

// requestOf makes a request under the named contract, or stops the test.
func requestOf(
	t *testing.T, name string, state *contract.State, words string,
) *model.Request {
	t.Helper()
	request, err := model.NewRequest(contractNamed(t, name), state, words)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	return request
}

// session is the Replay of the recorded three-turn session.
func session(t *testing.T) *model.Replay {
	t.Helper()
	source, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("reading %s: %v", sessionPath, err)
	}
	replay, err := model.NewReplay(source)
	if err != nil {
		t.Fatalf("NewReplay: %v", err)
	}
	return replay
}

// asked puts words to the replay under the recorded contract, against
// the two ratios given.
func asked(
	t *testing.T, replay *model.Replay, hip, shoulder float64, words string,
) (*model.Reply, error) {
	t.Helper()
	request := requestOf(t, contractName, stateOf(t, hip, shoulder), words)
	return replay.Answer(context.Background(), request)
}

func TestNewRequestKeepsWhatItWasGiven(t *testing.T) {
	agreement := contractNamed(t, contractName)
	state := stateOf(t, 0.98, 1.03)
	const words = "  Set the hip.  "
	request, err := model.NewRequest(agreement, state, words)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if request.Contract() != agreement || request.State() != state {
		t.Fatalf("contract or state changed on the way in")
	}
	if request.Words() != words {
		t.Fatalf("Words = %q, want %q as typed", request.Words(), words)
	}
}

// requestCase is one input to NewRequest.
type requestCase struct {
	name      string
	agreement contract.Contract
	state     *contract.State
	words     string
}

// refusedRequests is inputs NewRequest must refuse, each with one thing
// wrong.
func refusedRequests(t *testing.T) []requestCase {
	agreement := contractNamed(t, contractName)
	state := stateOf(t, 0.98, 1.03)
	return []requestCase{
		{"nil contract", nil, state, "words"},
		{"nil state", agreement, nil, "words"},
		{"empty words", agreement, state, ""},
		{"only spaces", agreement, state, " \t\n "},
	}
}

func TestNewRequestRefuses(t *testing.T) {
	for _, each := range refusedRequests(t) {
		request, err := model.NewRequest(each.agreement, each.state, each.words)
		if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("%s: err = %v, want a refusal", each.name, err)
		}
		if request != nil {
			t.Errorf("%s: request = %v, want nil on a refusal", each.name, request)
		}
	}
}

func TestNewRequestAcceptsTheSameInputsWithTheFaultMended(t *testing.T) {
	agreement := contractNamed(t, contractName)
	state := stateOf(t, 0.98, 1.03)
	for _, words := range sampleWords() {
		if _, err := model.NewRequest(agreement, state, words); err != nil {
			t.Errorf("words %q: err = %v, want none", words, err)
		}
	}
}

func TestNewReplyKeepsWhatItWasGiven(t *testing.T) {
	reply, err := model.NewReply(bytesOf(hipReply), "checkpoint-a", slowAnswer)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	if string(reply.Raw()) != hipReply || reply.Checkpoint() != "checkpoint-a" ||
		reply.Elapsed() != slowAnswer {
		t.Fatalf("reply = %s, %s, %v",
			reply.Raw(), reply.Checkpoint(), reply.Elapsed())
	}
}

func TestNewReplyRefuses(t *testing.T) {
	const raw = emptyReply
	for name, elapsed := range refusedReplies() {
		reply, err := model.NewReply(bytesOf(raw), name, elapsed)
		if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("checkpoint %q, %v: err = %v, want a refusal", name, elapsed, err)
		}
		if reply != nil {
			t.Errorf("checkpoint %q, %v: reply = %v, want nil", name, elapsed, reply)
		}
	}
}

func TestNewReplyAcceptsZeroTimeAndAName(t *testing.T) {
	if _, err := model.NewReply(bytesOf(emptyReply), "ok", 0); err != nil {
		t.Fatalf("a zero time was refused: %v", err)
	}
}

func TestReplyIsNotChangedByItsCaller(t *testing.T) {
	given := bytesOf(hipReply)
	reply, err := model.NewReply(given, "ok", 0)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	given[0] = 'X'
	reply.Raw()[1] = 'X'
	if string(reply.Raw()) != hipReply {
		t.Fatalf("Raw = %s, changed by its caller", reply.Raw())
	}
}

func TestReplyRawWithoutAnyChangeIsWhatWasGiven(t *testing.T) {
	reply, err := model.NewReply(bytesOf(hipReply), "ok", 0)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	if string(reply.Raw()) != hipReply {
		t.Fatalf("Raw = %s, want %s", reply.Raw(), hipReply)
	}
}

func TestReplayAnswersEachRecordedRequest(t *testing.T) {
	replay := session(t)
	for _, each := range recordedTurns() {
		reply, err := asked(t, replay, each.hip, each.shoulder, each.words)
		if err != nil {
			t.Fatalf("%q: %v", each.words, err)
		}
		if string(reply.Raw()) != each.reply {
			t.Errorf("%q: Raw = %s, want %s", each.words, reply.Raw(), each.reply)
		}
		if reply.Checkpoint() != model.ReplayCheckpoint || reply.Elapsed() != 0 {
			t.Errorf("%q: checkpoint %q, elapsed %v", each.words,
				reply.Checkpoint(), reply.Elapsed())
		}
	}
}

// turn is one recorded turn: the two ratios, the words and the reply.
type turn struct {
	hip, shoulder float64
	words, reply  string
}

// recordedTurns is the three turns of testdata/body-ratio.jsonl.
func recordedTurns() []turn {
	return []turn{
		{0.98, 1.03, hipWords, hipReply},
		{1.04, 1.03, questionWords, emptyReply},
		{1.04, 1.03, shoulderWords, shoulderReply},
	}
}

func TestReplayTellsApartRequestsThatShareAState(t *testing.T) {
	replay := session(t)
	question, err := asked(t, replay, 1.04, 1.03, questionWords)
	if err != nil {
		t.Fatal(err)
	}
	shoulders, err := asked(t, replay, 1.04, 1.03, shoulderWords)
	if err != nil {
		t.Fatal(err)
	}
	if string(question.Raw()) == string(shoulders.Raw()) {
		t.Fatalf("two requests on one state got one answer: %s", question.Raw())
	}
}

func TestReplayRefusesTheSameWordsOnAnotherState(t *testing.T) {
	replay := session(t)
	if _, err := asked(t, replay, 1.04, 1.03, shoulderWords); err != nil {
		t.Fatalf("recorded request refused: %v", err)
	}
	reply, err := asked(t, replay, 1.05, 1.03, shoulderWords)
	wantNoRecord(t, reply, err)
}

func TestReplayRefusesOtherWordsOnTheSameState(t *testing.T) {
	replay := session(t)
	reply, err := asked(t, replay, 1.04, 1.03, shoulderWords+" ")
	wantNoRecord(t, reply, err)
	reply, err = asked(t, replay, 1.04, 1.03, strings.ToLower(shoulderWords))
	wantNoRecord(t, reply, err)
}

func TestReplayRefusesTheSameRequestUnderAnotherContract(t *testing.T) {
	replay := session(t)
	request := requestOf(t, contractName, stateOf(t, 1.04, 1.03), shoulderWords)
	if _, err := replay.Answer(context.Background(), request); err != nil {
		t.Fatalf("recorded request refused: %v", err)
	}
	other := requestOf(t, "other", stateOf(t, 1.04, 1.03), shoulderWords)
	reply, err := replay.Answer(context.Background(), other)
	wantNoRecord(t, reply, err)
}

// refused says whether err is one of this package's refusals.
func refused(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), refusalPrefix)
}

// wantNoRecord stops the test unless err is a refusal for want of a
// recorded reply and reply is nil.
func wantNoRecord(t *testing.T, reply *model.Reply, err error) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) ||
		!strings.Contains(err.Error(), "no recorded reply") {
		t.Fatalf("err = %v, want a refusal naming a missing reply", err)
	}
	if reply != nil {
		t.Fatalf("reply = %v, want nil on a refusal", reply)
	}
}

func TestReplayRefusesAContextAlreadyDone(t *testing.T) {
	replay := session(t)
	request := requestOf(t, contractName, stateOf(t, 0.98, 1.03), hipWords)
	done, cancel := context.WithCancel(context.Background())
	cancel()
	reply, err := replay.Answer(done, request)
	if !refused(err) || reply != nil {
		t.Fatalf("Answer on a done context = %v, %v", reply, err)
	}
	if _, err := replay.Answer(context.Background(), request); err != nil {
		t.Fatalf("the same request on a live context: %v", err)
	}
}

func TestReplayRefusesARequestWithNothingInIt(t *testing.T) {
	replay := session(t)
	for _, request := range unusableRequests() {
		reply, err := replay.Answer(context.Background(), request)
		if !refused(err) || reply != nil {
			t.Errorf("Answer(%v) = %v, %v, want a refusal", request, reply, err)
		}
	}
}

func TestReplayReplyIsNotChangedByItsCaller(t *testing.T) {
	replay := session(t)
	first, err := asked(t, replay, 0.98, 1.03, hipWords)
	if err != nil {
		t.Fatal(err)
	}
	first.Raw()[0] = 'X'
	second, err := asked(t, replay, 0.98, 1.03, hipWords)
	if err != nil || string(second.Raw()) != hipReply {
		t.Fatalf("second = %s, %v, want %s", second.Raw(), err, hipReply)
	}
}

func TestReplayOfNothingAnswersNothing(t *testing.T) {
	replay, err := model.NewReplay(nil)
	if err != nil {
		t.Fatalf("NewReplay(nil): %v", err)
	}
	reply, err := asked(t, replay, 0.98, 1.03, hipWords)
	wantNoRecord(t, reply, err)
}

// recordLine makes one line of a recorded source from the JSON text of
// its four members.
func recordLine(name, state, request, reply string) string {
	const shape = `{"contract":%s,"state":%s,"request":%s,"reply":%s}`
	return fmt.Sprintf(shape, name, state, request, reply)
}

// badSources is sources NewReplay must refuse, each with one fault.
func badSources() map[string]string {
	const good = `"body-ratio"`
	return map[string]string{
		"not json":           "not json",
		"an array":           "[1,2]",
		"null":               "null",
		"trailing text":      goodLine + " extra",
		"one bad of two":     goodLine + "\nnot json\n",
		"contract not text":  recordLine("3", `{"a":1}`, `"w"`, "{}"),
		"empty contract":     recordLine(`""`, `{"a":1}`, `"w"`, "{}"),
		"empty request":      recordLine(good, `{"a":1}`, `""`, "{}"),
		"spaces as request":  recordLine(good, `{"a":1}`, `"  "`, "{}"),
		"state not object":   recordLine(good, "3", `"w"`, "{}"),
		"state null":         recordLine(good, "null", `"w"`, "{}"),
		"no contract":        `{"state":{"a":1},"request":"w","reply":{}}`,
		"no state":           `{"contract":"c","request":"w","reply":{}}`,
		"no request":         `{"contract":"c","state":{"a":1},"reply":{}}`,
		"no reply":           `{"contract":"c","state":{"a":1},"request":"w"}`,
		"same line twice":    goodLine + "\n" + goodLine,
		"same, keys reorder": twoOfOneState(`"w"`, `"w"`),
	}
}

// twoOfOneState is two lines whose states are one state written with
// its keys in two orders, asked in the two words given.
func twoOfOneState(first, second string) string {
	return recordLine(`"c"`, `{"a":1,"b":2}`, first, "{}") + "\n" +
		recordLine(`"c"`, `{"b":2,"a":1}`, second, "{}")
}

func TestNewReplayRefuses(t *testing.T) {
	for name, source := range badSources() {
		replay, err := model.NewReplay(bytesOf(source))
		if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
		if replay != nil {
			t.Errorf("%s: replay = %v, want nil on a refusal", name, replay)
		}
	}
}

// goodSources is sources NewReplay must accept, each close to one of
// badSources.
func goodSources() map[string]string {
	return map[string]string{
		"one line":           goodLine,
		"blank lines":        "\n" + goodLine + "\n\n  \n",
		"carriage returns":   goodLine + "\r\n",
		"two requests":       twoOfOneState(`"w"`, `"v"`),
		"two contracts":      differentContracts(),
		"two states":         differentStates(),
		"unknown member":     goodLine[:len(goodLine)-1] + `,"note":"x"}`,
		"reply of any shape": recordLine(`"c"`, `{"a":1}`, `"w"`, "null"),
	}
}

// differentContracts is two lines that differ only in contract.
func differentContracts() string {
	return recordLine(`"c"`, `{"a":1}`, `"w"`, "{}") + "\n" +
		recordLine(`"d"`, `{"a":1}`, `"w"`, "{}")
}

// differentStates is two lines that differ only in state.
func differentStates() string {
	return recordLine(`"c"`, `{"a":1}`, `"w"`, "{}") + "\n" +
		recordLine(`"c"`, `{"a":2}`, `"w"`, "{}")
}

func TestNewReplayAccepts(t *testing.T) {
	for name, source := range goodSources() {
		if _, err := model.NewReplay(bytesOf(source)); err != nil {
			t.Errorf("%s: err = %v, want none", name, err)
		}
	}
}

func TestNewReplayNamesTheLineItRefused(t *testing.T) {
	_, err := model.NewReplay(bytesOf(goodLine + "\n\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("err = %v, want it to name line 3", err)
	}
	_, err = model.NewReplay(bytesOf(goodLine + "\n" + goodLine))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v, want it to name line 2", err)
	}
}

func TestNewReplayMatchesAStateWrittenInAnyKeyOrder(t *testing.T) {
	source := recordLine(`"c"`, `{"b":2,"a":1}`, `"w"`, `{"ok":true}`)
	replay, err := model.NewReplay(bytesOf(source))
	if err != nil {
		t.Fatal(err)
	}
	live, err := contract.NewState(pair(2))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := replay.Answer(context.Background(), requestOf(t, "c", live, "w"))
	if err != nil || string(reply.Raw()) != `{"ok":true}` {
		t.Fatalf("Answer = %v, %v", reply, err)
	}
	other, err := contract.NewState(pair(3))
	if err != nil {
		t.Fatal(err)
	}
	reply, err = replay.Answer(context.Background(), requestOf(t, "c", other, "w"))
	wantNoRecord(t, reply, err)
}

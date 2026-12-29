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

// TestNewRequestKeepsWhatItWasGiven
//
//	tests: NewRequest, Request.Contract, Request.State, Request.Words
//	behaviour: a request gives back its contract, state and words as made
//	added: 2026-12-09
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

// TestNewRequestKeepsTwoRequestsApart
//
//	tests: NewRequest, Request.Contract, Request.State, Request.Words
//	behaviour: requests made from other inputs hold other parts
//	added: 2026-12-11
//	anti-test of: TestNewRequestKeepsWhatItWasGiven
func TestNewRequestKeepsTwoRequestsApart(t *testing.T) {
	first := requestOf(t, contractName, stateOf(t, 0.98, 1.03), hipWords)
	second := requestOf(t, "other", stateOf(t, 1.04, 1.03), shoulderWords)
	if first.Contract() == second.Contract() ||
		first.State() == second.State() || first.Words() == second.Words() {
		t.Fatalf("two requests made from other inputs share a part")
	}
	if first.Words() != hipWords || second.Words() != shoulderWords {
		t.Fatalf("words = %q and %q, want each as given", first.Words(),
			second.Words())
	}
}

// TestNewRequestRefuses
//
//	tests: NewRequest
//	behaviour: a nil contract, a nil state or blank words make no request
//	added: 2026-12-09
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

// TestNewRequestAcceptsTheSameInputsWithTheFaultMended
//
//	tests: NewRequest
//	behaviour: words with something in them, even padded, make a request
//	added: 2026-12-09
//	anti-test of: TestNewRequestRefuses
func TestNewRequestAcceptsTheSameInputsWithTheFaultMended(t *testing.T) {
	agreement := contractNamed(t, contractName)
	state := stateOf(t, 0.98, 1.03)
	for _, words := range sampleWords() {
		if _, err := model.NewRequest(agreement, state, words); err != nil {
			t.Errorf("words %q: err = %v, want none", words, err)
		}
	}
}

// TestNewReplyKeepsWhatItWasGiven
//
//	tests: NewReply, Reply.Raw, Reply.Checkpoint, Reply.Elapsed
//	behaviour: a reply gives back its bytes, checkpoint and time as made
//	added: 2026-12-09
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

// replyOf makes a reply or stops the test.
func replyOf(
	t *testing.T, raw, checkpoint string, elapsed time.Duration,
) *model.Reply {
	t.Helper()
	reply, err := model.NewReply(bytesOf(raw), checkpoint, elapsed)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	return reply
}

// TestNewReplyKeepsTwoRepliesApart
//
//	tests: NewReply, Reply.Raw, Reply.Checkpoint, Reply.Elapsed
//	behaviour: replies made from other inputs hold other parts
//	added: 2026-12-11
//	anti-test of: TestNewReplyKeepsWhatItWasGiven
func TestNewReplyKeepsTwoRepliesApart(t *testing.T) {
	first := replyOf(t, hipReply, "checkpoint-a", slowAnswer)
	second := replyOf(t, shoulderReply, "checkpoint-b", 0)
	if string(first.Raw()) == string(second.Raw()) ||
		first.Checkpoint() == second.Checkpoint() ||
		first.Elapsed() == second.Elapsed() {
		t.Fatalf("two replies made from other inputs share a part")
	}
	if string(second.Raw()) != shoulderReply ||
		second.Checkpoint() != "checkpoint-b" || second.Elapsed() != 0 {
		t.Fatalf("second = %s, %s, %v", second.Raw(), second.Checkpoint(),
			second.Elapsed())
	}
}

// TestNewReplyRefuses
//
//	tests: NewReply
//	behaviour: an empty checkpoint name or a negative time makes no reply
//	added: 2026-12-09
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

// TestNewReplyAcceptsZeroTimeAndAName
//
//	tests: NewReply
//	behaviour: a checkpoint name and a time of zero make a reply
//	added: 2026-12-09
//	anti-test of: TestNewReplyRefuses
func TestNewReplyAcceptsZeroTimeAndAName(t *testing.T) {
	if _, err := model.NewReply(bytesOf(emptyReply), "ok", 0); err != nil {
		t.Fatalf("a zero time was refused: %v", err)
	}
}

// TestReplyIsNotChangedByItsCaller
//
//	tests: NewReply, Reply.Raw
//	behaviour: changing the bytes given or got back leaves the reply as it was
//	added: 2026-12-09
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

// TestReplyRawKeepsTheBytesExactlyAsGiven
//
//	tests: NewReply, Reply.Raw
//	behaviour: Raw is the bytes the reply was made with, spaces and newlines and all
//	added: 2026-12-11
//	anti-test of: TestReplyIsNotChangedByItsCaller
func TestReplyRawKeepsTheBytesExactlyAsGiven(t *testing.T) {
	// A Raw that gives a trimmed or tidied copy passes the positive,
	// whose bytes have no space to trim, and gives other bytes here.
	given := " \t" + hipReply + "\n\n"
	reply, err := model.NewReply(bytesOf(given), "ok", 0)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	if string(reply.Raw()) != given {
		t.Fatalf("Raw = %q, want %q", reply.Raw(), given)
	}
}

// TestReplayAnswersEachRecordedRequest
//
//	tests: NewReplay, Replay.Answer
//	behaviour: each recorded request gets the reply recorded for it
//	added: 2026-12-09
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

// TestReplayTellsApartRequestsThatShareAState
//
//	tests: NewReplay, Replay.Answer
//	behaviour: two recorded requests on one state get their own replies
//	added: 2026-12-09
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

// TestReplayRefusesTheSameWordsOnAnotherState
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a request with no record, or with nothing in it at all, gets a refusal and no reply
//	added: 2026-12-09
//	anti-test of: TestReplayAnswersEachRecordedRequest
func TestReplayRefusesTheSameWordsOnAnotherState(t *testing.T) {
	// A Replay that answers any request with the first reply it holds
	// passes the positive, where each request is recorded, and gives a
	// reply to each of these.
	replay := session(t)
	if _, err := asked(t, replay, 1.04, 1.03, shoulderWords); err != nil {
		t.Fatalf("recorded request refused: %v", err)
	}
	reply, err := asked(t, replay, 1.05, 1.03, shoulderWords)
	wantNoRecord(t, reply, err)
	for _, request := range unusableRequests() {
		reply, err := replay.Answer(context.Background(), request)
		if !refused(err) || reply != nil {
			t.Errorf("Answer(%v) = %v, %v, want a refusal", request, reply,
				err)
		}
	}
}

// TestReplayRefusesOtherWordsOnTheSameState
//
//	tests: NewReplay, Replay.Answer
//	behaviour: words that differ from the recorded ones get no reply
//	added: 2026-12-09
//	anti-test of: TestReplayTellsApartRequestsThatShareAState
func TestReplayRefusesOtherWordsOnTheSameState(t *testing.T) {
	replay := session(t)
	reply, err := asked(t, replay, 1.04, 1.03, shoulderWords+" ")
	wantNoRecord(t, reply, err)
	reply, err = asked(t, replay, 1.04, 1.03, strings.ToLower(shoulderWords))
	wantNoRecord(t, reply, err)
}

// TestReplayAnswersARequestUnderTheRecordedContract
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a request under the recorded contract name gets its reply
//	added: 2026-12-11
func TestReplayAnswersARequestUnderTheRecordedContract(t *testing.T) {
	reply, err := asked(t, session(t), 1.04, 1.03, shoulderWords)
	if err != nil || string(reply.Raw()) != shoulderReply {
		t.Fatalf("Answer = %v, %v, want %s", reply, err, shoulderReply)
	}
}

// TestReplayRefusesTheSameRequestUnderAnotherContract
//
//	tests: NewReplay, Replay.Answer
//	behaviour: the recorded request under another contract name gets no reply
//	added: 2026-12-09
//	anti-test of: TestReplayAnswersARequestUnderTheRecordedContract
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

// TestReplayAnswersOnAContextNotDone
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a request on a context that is not done gets its reply
//	added: 2026-12-11
func TestReplayAnswersOnAContextNotDone(t *testing.T) {
	live, cancel := context.WithCancel(context.Background())
	defer cancel()
	request := requestOf(t, contractName, stateOf(t, 0.98, 1.03), hipWords)
	reply, err := session(t).Answer(live, request)
	if err != nil || string(reply.Raw()) != hipReply {
		t.Fatalf("Answer = %v, %v, want %s", reply, err, hipReply)
	}
}

// TestReplayRefusesAContextAlreadyDone
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a context already cancelled gets a refusal and no reply
//	added: 2026-12-09
//	anti-test of: TestReplayAnswersOnAContextNotDone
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

// TestReplayNamesItsCheckpointAndTakesNoTime
//
//	tests: NewRequest, Replay.Answer, Reply.Checkpoint, Reply.Elapsed
//	behaviour: a replayed reply names the replay checkpoint and took no time
//	added: 2026-12-11
func TestReplayNamesItsCheckpointAndTakesNoTime(t *testing.T) {
	reply, err := asked(t, session(t), 0.98, 1.03, hipWords)
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	if reply.Checkpoint() != model.ReplayCheckpoint || reply.Elapsed() != 0 {
		t.Fatalf("checkpoint %q, elapsed %v", reply.Checkpoint(),
			reply.Elapsed())
	}
}

// TestAReplyNotFromAReplayKeepsItsOwnCheckpointAndTime
//
//	tests: NewReply, Reply.Checkpoint, Reply.Elapsed
//	behaviour: a reply made with another checkpoint and a time keeps both, and is not the replay's
//	added: 2026-12-11
//	anti-test of: TestReplayNamesItsCheckpointAndTakesNoTime
func TestAReplyNotFromAReplayKeepsItsOwnCheckpointAndTime(t *testing.T) {
	// A Reply whose Checkpoint is always the replay's and whose Elapsed
	// is always zero passes the positive, and gives them here.
	reply := replyOf(t, hipReply, "live-checkpoint", slowAnswer)
	if reply.Checkpoint() != "live-checkpoint" ||
		reply.Checkpoint() == model.ReplayCheckpoint ||
		reply.Elapsed() != slowAnswer {
		t.Fatalf("checkpoint %q, elapsed %v", reply.Checkpoint(),
			reply.Elapsed())
	}
}

// TestReplayReplyIsNotChangedByItsCaller
//
//	tests: NewReplay, Replay.Answer, Reply.Raw
//	behaviour: changing a replayed reply leaves the recorded one as it was
//	added: 2026-12-09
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

// TestReplayGivesEachRequestItsOwnReplyThatLaterAnswersLeaveAlone
//
//	tests: NewReplay, Replay.Answer, Reply.Raw
//	behaviour: a reply held while other requests are answered is still its own
//	added: 2026-12-11
//	anti-test of: TestReplayReplyIsNotChangedByItsCaller
func TestReplayGivesEachRequestItsOwnReplyThatLaterAnswersLeaveAlone(
	t *testing.T) {
	// A Replay that gives every answer in one buffer it writes over
	// passes the positive, which asks one request and reads it again,
	// and gives the first reply the second one's bytes here.
	replay := session(t)
	first, err := asked(t, replay, 0.98, 1.03, hipWords)
	if err != nil {
		t.Fatal(err)
	}
	second, err := asked(t, replay, 1.04, 1.03, shoulderWords)
	if err != nil {
		t.Fatal(err)
	}
	if string(first.Raw()) != hipReply ||
		string(second.Raw()) != shoulderReply {
		t.Fatalf("first %s, second %s, want %s and %s", first.Raw(),
			second.Raw(), hipReply, shoulderReply)
	}
	again, err := asked(t, replay, 0.98, 1.03, hipWords)
	if err != nil || string(again.Raw()) != hipReply {
		t.Fatalf("the first request asked again gave %v, %v", again, err)
	}
}

// TestReplayOfNothingAnswersNothing
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a replay of no source holds no replies and refuses each request
//	added: 2026-12-09
func TestReplayOfNothingAnswersNothing(t *testing.T) {
	replay, err := model.NewReplay(nil)
	if err != nil {
		t.Fatalf("NewReplay(nil): %v", err)
	}
	reply, err := asked(t, replay, 0.98, 1.03, hipWords)
	wantNoRecord(t, reply, err)
}

// TestReplayOfOneLineAnswersThatLine
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a replay of one line answers the request of that line
//	added: 2026-12-11
//	anti-test of: TestReplayOfNothingAnswersNothing
func TestReplayOfOneLineAnswersThatLine(t *testing.T) {
	replay, err := model.NewReplay(bytesOf(goodLine))
	if err != nil {
		t.Fatalf("NewReplay: %v", err)
	}
	state, err := contract.NewState(map[string]int{"a": 1})
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	request := requestOf(t, contractName, state, "words")
	reply, err := replay.Answer(context.Background(), request)
	if err != nil || string(reply.Raw()) != emptyReply {
		t.Fatalf("Answer = %v, %v, want %s", reply, err, emptyReply)
	}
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

// TestNewReplayRefuses
//
//	tests: NewReplay
//	behaviour: a bad line, a repeated request or a bad state makes no replay
//	added: 2026-12-09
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

// TestNewReplayAccepts
//
//	tests: NewReplay
//	behaviour: blank lines, other members and other requests make a replay
//	added: 2026-12-09
//	anti-test of: TestNewReplayRefuses
func TestNewReplayAccepts(t *testing.T) {
	for name, source := range goodSources() {
		if _, err := model.NewReplay(bytesOf(source)); err != nil {
			t.Errorf("%s: err = %v, want none", name, err)
		}
	}
}

// TestNewReplayNamesTheLineItRefused
//
//	tests: NewReplay
//	behaviour: a refusal names the number of the line at fault
//	added: 2026-12-09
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

// TestNewReplayNamesNoLineForASourceThatIsAllGood
//
//	tests: NewReplay
//	behaviour: a source with no fault gives no refusal and a replay
//	added: 2026-12-11
//	anti-test of: TestNewReplayNamesTheLineItRefused
func TestNewReplayNamesNoLineForASourceThatIsAllGood(t *testing.T) {
	replay, err := model.NewReplay(bytesOf(goodLine + "\n\n"))
	if err != nil || replay == nil {
		t.Fatalf("NewReplay = %v, %v, want a replay", replay, err)
	}
}

// keyOrderReplay is a replay of one line whose state is written with its
// keys out of order.
func keyOrderReplay(t *testing.T) *model.Replay {
	t.Helper()
	source := recordLine(`"c"`, `{"b":2,"a":1}`, `"w"`, `{"ok":true}`)
	replay, err := model.NewReplay(bytesOf(source))
	if err != nil {
		t.Fatal(err)
	}
	return replay
}

// askedPair puts the words "w" to replay under the contract "c", against
// the state of pair with the second value given.
func askedPair(
	t *testing.T, replay *model.Replay, second int,
) (*model.Reply, error) {
	t.Helper()
	state, err := contract.NewState(pair(second))
	if err != nil {
		t.Fatal(err)
	}
	request := requestOf(t, "c", state, "w")
	return replay.Answer(context.Background(), request)
}

// TestNewReplayMatchesAStateWrittenInAnyKeyOrder
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a state written in another key order is still matched
//	added: 2026-12-09
func TestNewReplayMatchesAStateWrittenInAnyKeyOrder(t *testing.T) {
	reply, err := askedPair(t, keyOrderReplay(t), 2)
	if err != nil || string(reply.Raw()) != `{"ok":true}` {
		t.Fatalf("Answer = %v, %v", reply, err)
	}
}

// TestNewReplayDoesNotMatchAStateWithAnotherValue
//
//	tests: NewReplay, Replay.Answer
//	behaviour: a state with another value than the recorded one is no match
//	added: 2026-12-11
//	anti-test of: TestNewReplayMatchesAStateWrittenInAnyKeyOrder
func TestNewReplayDoesNotMatchAStateWithAnotherValue(t *testing.T) {
	reply, err := askedPair(t, keyOrderReplay(t), 3)
	wantNoRecord(t, reply, err)
}

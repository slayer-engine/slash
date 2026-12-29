package edits_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/check"
	checkmocks "github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/contract"
	contractmocks "github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/edits/mocks"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// The generated mocks and the checker must all satisfy the interfaces
// they stand in for.
var (
	_ edits.Store = (*mocks.MockStore)(nil)
	_ edits.Judge = (*mocks.MockJudge)(nil)
	_ edits.Judge = (*check.Checker)(nil)
)

// refusalPrefix opens every refusal this package makes.
const refusalPrefix = "rash/edits:"

// What the mocked contract and the mocked model say of themselves.
const (
	contractName    = "body-ratio"
	contractVersion = 3
	checkpointName  = "replay"
	replayMillis    = 1500
)

// zoneSeconds is how far the test clock's zone is ahead of UTC, so that
// a record that is not in UTC shows.
const zoneSeconds = 2 * 60 * 60

// startHour is the hour, in the test clock's zone, of its first reading.
const startHour = 12

// sceneName is the name every test scene is read under.
const sceneName = "scene.set.yaml"

// The scenes the tests move between. Each differs from the one before
// in hip alone, except the hand scene, which is what a person typed.
const (
	firstScene  = "hip: 1\nshoulder: 2\n"
	secondScene = "hip: 1.5\nshoulder: 2\n"
	thirdScene  = "hip: 2\nshoulder: 2\n"
	handScene   = "# by hand\nhip: 9\nshoulder: 2\n"
)

// The words, the reply and the action of an ordinary turn.
const (
	askedWords  = "make the hips wider"
	replyRaw    = `{"field":"hip","op":"set","value":1.5}`
	actionJSON  = `{"field":"hip","op":"set","value":1.5}`
	actionLine  = "set hip to 1.5"
	declinedRaw = `{}`
	shapeRaw    = `hips, please`
)

// The kinds of turn a script can be.
const (
	kindApplied = iota
	kindUnpreserved
	kindDeclined
	kindShape
	kindBounds
)

// ctxKey keys the value that tells the test's context from another.
type ctxKey struct{}

// ticker is a clock that reads a minute later each time, in a zone that
// is not UTC.
type ticker struct {
	reads int
}

// readingAt is the clock's reading numbered tick.
func readingAt(tick int) time.Time {
	zone := time.FixedZone("test", zoneSeconds)
	start := time.Date(2026, time.November, 30, startHour, 0, 0, 0, zone)
	return start.Add(time.Duration(tick) * time.Minute)
}

// now is the next reading.
func (clock *ticker) now() time.Time {
	at := readingAt(clock.reads)
	clock.reads++
	return at
}

// stamp is how the reading numbered tick is recorded: in UTC.
func stamp(tick int) string {
	return readingAt(tick).UTC().Format(time.RFC3339)
}

// agreeableChecker is the real checker over a generated reader and a
// generated assessor that pass every scene, any number of times.
func agreeableChecker(ctrl *gomock.Controller) (*check.Checker, error) {
	reader := checkmocks.NewMockReader(ctrl)
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	assessor := checkmocks.NewMockAssessor(ctrl)
	assessor.EXPECT().Assess(gomock.Any()).Return(nil).AnyTimes()
	return check.NewChecker(reader, assessor)
}

// fixture is the mocks a session runs on, and the record lines the
// mocked store was asked to append.
type fixture struct {
	t         *testing.T
	ctrl      *gomock.Controller
	store     *mocks.MockStore
	agreement *contractmocks.MockContract
	answerer  *modelmocks.MockModel
	judge     *mocks.MockJudge
	clock     *ticker
	lines     []string
	real      bool
}

// newFixture makes mocks that fail the test on a call nobody expected
// and on a call that never came.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	return &fixture{
		t:         t,
		ctrl:      ctrl,
		store:     mocks.NewMockStore(ctrl),
		agreement: contractmocks.NewMockContract(ctrl),
		answerer:  modelmocks.NewMockModel(ctrl),
		judge:     mocks.NewMockJudge(ctrl),
		clock:     new(ticker),
	}
}

// session starts a session on document over the fixture's mocks.
func (rig *fixture) session(document *setdoc.Document) (*edits.Session, error) {
	return rig.sessionOn(rig.store, document)
}

// sessionOn starts a session on document over store and the fixture's
// other mocks.
func (rig *fixture) sessionOn(store edits.Store,
	document *setdoc.Document) (*edits.Session, error) {
	return edits.NewSession(store, document, rig.agreement, rig.answerer,
		rig.judge, rig.clock.now)
}

// begin expects a start on document, and starts it.
func (rig *fixture) begin(document *setdoc.Document) *edits.Session {
	rig.t.Helper()
	rig.identity()
	inOrder(rig.startCalls(document)...)
	session, err := rig.session(document)
	if err != nil {
		rig.t.Fatalf("NewSession: %v", err)
	}
	return session
}

// startCalls is the three store calls a start makes.
func (rig *fixture) startCalls(document *setdoc.Document) []*gomock.Call {
	data, hash := bytesOf(rig.t, document), hashOf(rig.t, document)
	return []*gomock.Call{
		rig.write(copyPath(hash), data, nil),
		rig.write(edits.SceneFile, data, nil),
		rig.add(nil),
	}
}

// identity expects the contract to be asked its name and version once.
func (rig *fixture) identity() {
	rig.agreement.EXPECT().Name().Return(contractName)
	rig.agreement.EXPECT().Version().Return(contractVersion)
}

// cut expects the contract to cut before.
func (rig *fixture) cut(before *setdoc.Document, state *contract.State,
	err error) *gomock.Call {
	return rig.agreement.EXPECT().Cut(is(before)).Return(state, err)
}

// answer expects the model to be asked words against state.
func (rig *fixture) answer(ctx context.Context, state *contract.State,
	words string, reply *model.Reply, err error) *gomock.Call {
	return rig.answerer.EXPECT().Answer(is(ctx), rig.asks(state, words)).
		Return(reply, err)
}

// asks matches a request for words against state under the contract.
func (rig *fixture) asks(state *contract.State, words string) gomock.Matcher {
	return gomock.Cond(func(x *model.Request) bool {
		return x.State() == state && x.Words() == words &&
			x.Contract() == contract.Contract(rig.agreement)
	})
}

// parse expects the contract to be given the reply's bytes and state.
func (rig *fixture) parse(text string, state *contract.State,
	action contract.Action, err error) *gomock.Call {
	return rig.agreement.EXPECT().Parse(gomock.Eq(raw(text)), is(state)).
		Return(action, err)
}

// resolve expects the contract to be given before and action.
func (rig *fixture) resolve(before *setdoc.Document, action contract.Action,
	after *setdoc.Document, allowed []string, err error) *gomock.Call {
	return rig.agreement.EXPECT().Resolve(is(before), is(action)).
		Return(after, allowed, err)
}

// check expects the judge to be given before, after and allowed.
func (rig *fixture) check(before, after *setdoc.Document, allowed []string,
	report *check.Report, err error) *gomock.Call {
	return rig.judge.EXPECT().
		Check(is(before), is(after), gomock.Eq(allowed)).Return(report, err)
}

// write expects the store to be told to write data to name.
func (rig *fixture) write(name string, data []byte, err error) *gomock.Call {
	return rig.store.EXPECT().Write(name, gomock.Eq(data)).Return(err)
}

// read expects the store to be asked for name.
func (rig *fixture) read(name string, data []byte, err error) *gomock.Call {
	return rig.store.EXPECT().Read(name).Return(data, err)
}

// add expects a line to be appended to the record, and keeps it.
func (rig *fixture) add(err error) *gomock.Call {
	return rig.store.EXPECT().Append(edits.RecordFile, gomock.Any()).
		DoAndReturn(func(_ string, line []byte) error {
			rig.lines = append(rig.lines, string(line))
			return err
		})
}

// last is the newest record line the store was given.
func (rig *fixture) last() string {
	rig.t.Helper()
	if len(rig.lines) == 0 {
		rig.t.Fatal("the store was given no record line")
	}
	return rig.lines[len(rig.lines)-1]
}

// tick is the clock reading the newest record line was made at, when
// every event reads the clock once.
func (rig *fixture) tick() int {
	return len(rig.lines) - 1
}

// wantLast fails the test unless the newest record line is want.
func (rig *fixture) wantLast(want string) {
	rig.t.Helper()
	if got := rig.last(); got != want {
		rig.t.Fatalf("record line:\n got %s\nwant %s", got, want)
	}
}

// script is one scripted turn: what each mock says, and so what the
// session should record.
type script struct {
	kind       int
	words      string
	state      *contract.State
	rawReply   string
	reply      *model.Reply
	actionJSON string
	actionLine string
	empty      bool
	before     *setdoc.Document
	after      *setdoc.Document
	allowed    []string
	report     *check.Report
	cause      error
	beforeHash string
	afterHash  string
	cutErr     error
	answerErr  error
	checkErr   error
	copyErr    error
	sceneErr   error
	appendErr  error
	unrecorded bool
}

// document reads source as the test scene.
func document(t *testing.T, source string) *setdoc.Document {
	t.Helper()
	made, err := setdoc.NewDocument(sceneName, raw(source))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	return made
}

// stateOf is the state the mocked contract cuts every scene to.
func stateOf(t *testing.T) *contract.State {
	t.Helper()
	made, err := contract.NewState(map[string]any{"hip": 1.0})
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	return made
}

// replyOf is a reply of text from the test checkpoint.
func replyOf(t *testing.T, text string) *model.Reply {
	t.Helper()
	made, err := model.NewReply(
		raw(text), checkpointName, replayMillis*time.Millisecond)
	if err != nil {
		t.Fatalf("NewReply: %v", err)
	}
	return made
}

// reportFor is the real checker's report on before and after.
func reportFor(t *testing.T, before, after *setdoc.Document,
	allowed []string) *check.Report {
	t.Helper()
	checker, err := agreeableChecker(gomock.NewController(t))
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	report, err := checker.Check(before, after, allowed)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return report
}

// scripted is the start of every script: the same words, state and
// reply, on before.
func scripted(t *testing.T, kind int, before *setdoc.Document) *script {
	t.Helper()
	return &script{
		kind: kind, words: askedWords, state: stateOf(t),
		rawReply: replyRaw, reply: replyOf(t, replyRaw),
		actionJSON: actionJSON, actionLine: actionLine,
		before: before, beforeHash: hashOf(t, before),
	}
}

// appliedScript is a turn from before to after that the checker passes.
func appliedScript(t *testing.T, before, after *setdoc.Document) *script {
	t.Helper()
	play := scripted(t, kindApplied, before)
	play.after, play.afterHash = after, hashOf(t, after)
	play.allowed = paths("hip")
	play.report = reportFor(t, before, after, play.allowed)
	return play
}

// unpreservedScript is a turn whose action changed what it did not name,
// so that the checker fails it.
func unpreservedScript(t *testing.T, before, after *setdoc.Document) *script {
	t.Helper()
	play := scripted(t, kindUnpreserved, before)
	play.after, play.afterHash = after, play.beforeHash
	play.allowed = paths("shoulder")
	play.report = reportFor(t, before, after, play.allowed)
	return play
}

// declinedScript is a turn the model declined.
func declinedScript(t *testing.T, before *setdoc.Document) *script {
	t.Helper()
	play := scripted(t, kindDeclined, before)
	play.rawReply, play.reply = declinedRaw, replyOf(t, declinedRaw)
	play.actionJSON, play.empty = declinedRaw, true
	play.afterHash = play.beforeHash
	play.report = check.NewDeclined()
	return play
}

// shapeScript is a turn whose reply the contract would not parse.
func shapeScript(t *testing.T, before *setdoc.Document, cause error) *script {
	t.Helper()
	play := scripted(t, kindShape, before)
	play.rawReply, play.reply = shapeRaw, replyOf(t, shapeRaw)
	play.cause, play.afterHash = cause, play.beforeHash
	play.report = check.NewShapeRefusal(cause.Error())
	return play
}

// boundsScript is a turn whose action the contract would not resolve.
func boundsScript(t *testing.T, before *setdoc.Document, cause error) *script {
	t.Helper()
	play := scripted(t, kindBounds, before)
	play.cause, play.afterHash = cause, play.beforeHash
	play.report = check.NewBoundsRefusal(cause.Error())
	return play
}

// applied says the script's turn becomes the scene in hand.
func (play *script) applied() bool {
	return play.report.Applied()
}

// record is the line the session should write for the script's turn,
// the number-th, at clock reading tick.
func (play *script) record(number, tick int) string {
	action, reply, line := play.actionJSON, "", play.actionLine
	switch play.kind {
	case kindShape:
		action, line = "null", "refused: "+play.cause.Error()
		reply = fmt.Sprintf(`"reply":%q,`, play.rawReply)
	case kindDeclined:
		line = "declined"
	}
	return fmt.Sprintf(`{"event":"turn","number":%d,"at":%q,"words":%q,`+
		`"contract":%q,"version":%d,"checkpoint":%q,"state":%q,`+
		`"before":%q,"after":%q,"action":%s,%s"line":%q,`+
		`"declined":%t,"applied":%t,"verdicts":%s,"elapsed_ms":%d}`,
		number, stamp(tick), play.words, contractName, contractVersion,
		checkpointName, play.state.Hash(), play.beforeHash, play.afterHash,
		action, reply, line, play.kind == kindDeclined, play.applied(),
		verdictsJSON(play.report), replayMillis)
}

// verdictsJSON is the report's verdicts as the record writes them.
func verdictsJSON(report *check.Report) string {
	var parts []string
	for _, verdict := range report.Verdicts() {
		parts = append(parts, fmt.Sprintf(
			`{"name":%q,"standing":%q,"detail":%q}`, verdict.Name(),
			verdict.Standing().String(), verdict.Detail()))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// actionMock is the mock action a parse of the script gives. It expects
// to be recorded once, and to be read as a line unless it is empty.
func (rig *fixture) actionMock(play *script) *contractmocks.MockAction {
	action := contractmocks.NewMockAction(rig.ctrl)
	action.EXPECT().JSON().Return(raw(play.actionJSON))
	action.EXPECT().Empty().Return(play.empty)
	if !play.empty {
		action.EXPECT().Line().Return(play.actionLine)
	}
	return action
}

// judging expects what follows the model's answer in the script's turn:
// the parse and, as far as the script goes, the resolve and the check.
func (rig *fixture) judging(play *script) []*gomock.Call {
	if play.kind == kindShape {
		return []*gomock.Call{
			rig.parse(play.rawReply, play.state, nil, play.cause)}
	}
	action := rig.actionMock(play)
	calls := []*gomock.Call{
		rig.parse(play.rawReply, play.state, action, nil)}
	switch play.kind {
	case kindDeclined:
		return calls
	case kindBounds:
		return append(calls,
			rig.resolve(play.before, action, nil, nil, play.cause))
	}
	return append(calls,
		rig.resolve(play.before, action, play.after, play.allowed, nil),
		rig.check(play.before, play.after, play.allowed, play.report,
			play.checkErr))
}

// keeping expects what a session does with a finished turn: the new
// scene written when it applies, then the line appended. It stops at
// the first call the script makes fail. A fixture on a real folder
// expects no store calls, and a turn whose record will not encode
// expects no append.
func (rig *fixture) keeping(play *script) []*gomock.Call {
	if rig.real {
		return nil
	}
	var calls []*gomock.Call
	if play.applied() {
		data := bytesOf(rig.t, play.after)
		calls = append(calls,
			rig.write(copyPath(play.afterHash), data, play.copyErr))
		if play.copyErr != nil {
			return calls
		}
		calls = append(calls,
			rig.write(edits.SceneFile, data, play.sceneErr))
		if play.sceneErr != nil {
			return calls
		}
	}
	if play.unrecorded {
		return calls
	}
	return append(calls, rig.add(play.appendErr))
}

// takeTurn expects the script's turn, in order, as far as the script
// lets it go: it stops at the first of the cut, the words, the answer
// and the check that the script makes fail.
func (rig *fixture) takeTurn(ctx context.Context, play *script) {
	rig.t.Helper()
	if play.cutErr != nil {
		rig.cut(play.before, nil, play.cutErr)
		return
	}
	calls := []*gomock.Call{rig.cut(play.before, play.state, nil)}
	if strings.TrimSpace(play.words) == "" {
		return
	}
	reply := play.reply
	if play.answerErr != nil {
		reply = nil
	}
	calls = append(calls,
		rig.answer(ctx, play.state, play.words, reply, play.answerErr))
	if play.answerErr != nil {
		return
	}
	calls = append(calls, rig.judging(play)...)
	inOrder(calls...)
	if play.checkErr != nil {
		return
	}
	rig.identity()
	inOrder(append(calls[len(calls)-1:], rig.keeping(play)...)...)
}

// asked is a context that is not any other.
func asked() context.Context {
	return context.WithValue(context.Background(), ctxKey{}, "asked")
}

// attempt expects the script's turn and asks it of session.
func (rig *fixture) attempt(session *edits.Session,
	play *script) (*edits.Turn, error) {
	rig.t.Helper()
	ctx := asked()
	rig.takeTurn(ctx, play)
	return session.Ask(ctx, play.words)
}

// ask expects the script's turn, asks it of session and checks that
// what the session recorded is what the script says.
func (rig *fixture) ask(session *edits.Session, play *script) *edits.Turn {
	rig.t.Helper()
	turn, err := rig.attempt(session, play)
	if err != nil {
		rig.t.Fatalf("Ask: %v", err)
	}
	rig.wantLast(play.record(len(session.Turns()), rig.tick()))
	return turn
}

// inOrder makes each call come after the one before it.
func inOrder(calls ...*gomock.Call) {
	for i := 1; i < len(calls); i++ {
		calls[i].After(calls[i-1])
	}
}

// is matches the one value that is want, and no equal copy of it.
func is[Value comparable](want Value) gomock.Matcher {
	return gomock.Cond(func(x Value) bool { return x == want })
}

// raw is text as bytes.
func raw(text string) []byte {
	return []byte(text)
}

// paths is names, as the list of paths a contract allows.
func paths(names ...string) []string {
	return names
}

// bytesOf is the document as the session writes it. The test is only
// there so that the many callers keep the shape they had.
func bytesOf(t *testing.T, made *setdoc.Document) []byte {
	t.Helper()
	return made.Bytes()
}

// hashOf is the document's hash, with the test for the same reason.
func hashOf(t *testing.T, made *setdoc.Document) string {
	t.Helper()
	return made.Hash()
}

// copyPath is where the session keeps the scene with hash.
func copyPath(hash string) string {
	return edits.ScenesFolder + "/" + hash + ".yaml"
}

// startLine is the record line of a start on a scene with hash, read
// at tick.
func startLine(tick int, hash string) string {
	return fmt.Sprintf(`{"event":"start","at":%q,"contract":%q,`+
		`"version":%d,"scene":%q}`, stamp(tick), contractName,
		contractVersion, hash)
}

// markLine is the record line of event (keep, undo or redo) on turn
// number, read at tick.
func markLine(event string, number, tick int) string {
	return fmt.Sprintf(`{"event":%q,"number":%d,"at":%q}`,
		event, number, stamp(tick))
}

// handLine is the record line of a change by hand from the scene with
// hash before to the one with hash after, read at tick.
func handLine(tick int, before, after string) string {
	return fmt.Sprintf(`{"event":"by-hand","at":%q,"before":%q,"after":%q}`,
		stamp(tick), before, after)
}

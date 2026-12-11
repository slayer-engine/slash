package edits_test

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"slices"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
	contractmocks "github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/edits/mocks"
	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"
)

// The operations a drawn sequence is made of.
const (
	opApply   = "apply"
	opReject  = "reject"
	opDecline = "decline"
	opKeep    = "keep"
	opUndo    = "undo"
	opRedo    = "redo"
)

const (
	// maxOperations is the longest sequence drawn.
	maxOperations = 40

	// highestHip is the largest hip value a drawn turn sets.
	highestHip = 5
)

// operations is every operation a sequence may hold.
func operations() []string {
	return []string{opApply, opReject, opDecline, opKeep, opUndo, opRedo}
}

// plan is what the mocked contract does with the next turn.
type plan struct {
	after    *setdoc.Document
	allowed  []string
	declined bool
}

// reporter is what a run reports a broken property to: a rapid.T in a
// property test, and a stand-in that panics in the anti-tests.
type reporter interface {
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// life is one drawn run of a session over mocks, and what a person
// watching it would say it should have done.
type life struct {
	rt       reporter
	session  *edits.Session
	files    map[string][]byte
	next     plan
	afters   map[*edits.Turn]string
	redoable []*edits.Turn
	start    string
}

// readHip is the number at hip in made.
func readHip(rt reporter, made *setdoc.Document) int {
	path, err := setdoc.NewPath("hip")
	if err != nil {
		rt.Fatalf("NewPath: %v", err)
	}
	value, err := made.Number(path)
	if err != nil {
		rt.Fatalf("Number: %v", err)
	}
	return int(value)
}

// hipScene is a scene whose only value is hip.
func hipScene(rt reporter, hip int) *setdoc.Document {
	source := raw(fmt.Sprintf("hip: %d\n", hip))
	made, err := setdoc.NewDocument(sceneName, source)
	if err != nil {
		rt.Fatalf("NewDocument: %v", err)
	}
	return made
}

// hashIn is the hash of made.
func hashIn(made *setdoc.Document) string {
	return made.Hash()
}

// newLife builds the mocks and starts a session on a scene with hip 0.
func newLife(rt reporter) *life {
	ctrl := gomock.NewController(rt)
	run := &life{rt: rt, files: map[string][]byte{},
		afters: map[*edits.Turn]string{}}
	judge, err := check.NewChecker(agreeable{}, agreeable{})
	if err != nil {
		rt.Fatalf("NewChecker: %v", err)
	}
	first := hipScene(rt, 0)
	session, err := edits.NewSession(run.store(ctrl), first,
		run.contract(ctrl), run.model(ctrl), judge, new(ticker).now)
	if err != nil {
		rt.Fatalf("NewSession: %v", err)
	}
	run.session, run.start = session, hashIn(first)
	return run
}

// store is a store over a map that fails the run on any write to the
// record: the record is only ever added to.
func (run *life) store(ctrl *gomock.Controller) *mocks.MockStore {
	store := mocks.NewMockStore(ctrl)
	store.EXPECT().Write(gomock.Any(), gomock.Any()).
		DoAndReturn(run.write).AnyTimes()
	store.EXPECT().Read(gomock.Any()).
		DoAndReturn(run.read).AnyTimes()
	store.EXPECT().Append(gomock.Any(), gomock.Any()).
		DoAndReturn(run.append).AnyTimes()
	return store
}

// write is the store's Write: it keeps data, and fails the run when it
// is the record that is written.
func (run *life) write(name string, data []byte) error {
	if name == edits.RecordFile {
		run.rt.Fatalf("Write to %s: the record may only be appended to", name)
	}
	run.files[name] = slices.Clone(data)
	return nil
}

// read is the store's Read.
func (run *life) read(name string) ([]byte, error) {
	if data, found := run.files[name]; found {
		return slices.Clone(data), nil
	}
	return nil, fmt.Errorf("no file called %s", name)
}

// append is the store's Append: it adds a line to the record, and fails
// the run when it is anything else that is appended to.
func (run *life) append(name string, line []byte) error {
	if name != edits.RecordFile {
		run.rt.Fatalf("Append to %s: only the record is appended to", name)
	}
	added := append(slices.Clone(line), '\n')
	run.files[name] = append(run.files[name], added...)
	return nil
}

// contract is a contract that does what the next plan says.
func (run *life) contract(ctrl *gomock.Controller) *contractmocks.MockContract {
	agreement := contractmocks.NewMockContract(ctrl)
	state, err := contract.NewState(map[string]any{"hip": 0})
	if err != nil {
		run.rt.Fatalf("NewState: %v", err)
	}
	agreement.EXPECT().Name().Return(contractName).AnyTimes()
	agreement.EXPECT().Version().Return(contractVersion).AnyTimes()
	agreement.EXPECT().Cut(gomock.Any()).Return(state, nil).AnyTimes()
	agreement.EXPECT().Parse(gomock.Any(), gomock.Any()).
		DoAndReturn(func([]byte, *contract.State) (contract.Action, error) {
			return run.action(ctrl), nil
		}).AnyTimes()
	agreement.EXPECT().Resolve(gomock.Any(), gomock.Any()).
		DoAndReturn(run.resolve).AnyTimes()
	return agreement
}

// resolve is the contract's Resolve: the scene and paths of the plan.
func (run *life) resolve(*setdoc.Document,
	contract.Action) (*setdoc.Document, []string, error) {
	return run.next.after, run.next.allowed, nil
}

// action is the action the next plan says the model gave.
func (run *life) action(ctrl *gomock.Controller) *contractmocks.MockAction {
	action := contractmocks.NewMockAction(ctrl)
	action.EXPECT().JSON().Return(raw(declinedRaw)).AnyTimes()
	action.EXPECT().Line().Return(actionLine).AnyTimes()
	action.EXPECT().Empty().Return(run.next.declined).AnyTimes()
	return action
}

// model is a model that always answers.
func (run *life) model(ctrl *gomock.Controller) *modelmocks.MockModel {
	answerer := modelmocks.NewMockModel(ctrl)
	reply, err := model.NewReply(raw(replyRaw), checkpointName, 0)
	if err != nil {
		run.rt.Fatalf("NewReply: %v", err)
	}
	answerer.EXPECT().Answer(gomock.Any(), gomock.Any()).
		Return(reply, nil).AnyTimes()
	return answerer
}

// newest is the newest turn that match says yes to, or nil.
func (run *life) newest(match func(*edits.Turn) bool) *edits.Turn {
	turns := run.session.Turns()
	for i := len(turns) - 1; i >= 0; i-- {
		if match(turns[i]) {
			return turns[i]
		}
	}
	return nil
}

// standing says turn is applied and not undone.
func standing(turn *edits.Turn) bool {
	return turn.Applied() && turn.Word() != edits.Undone
}

// expected is the hash of the scene that should be in hand: the one the
// newest applied turn that is not undone made, or the one it started on.
func (run *life) expected() string {
	if turn := run.newest(standing); turn != nil {
		return run.afters[turn]
	}
	return run.start
}

// ask takes a turn on a plan, and notes what it should have become.
func (run *life) ask(after *setdoc.Document, allowed []string, declined bool) {
	run.next = plan{after: after, allowed: allowed, declined: declined}
	turn, err := run.session.Ask(asked(), askedWords)
	if err != nil {
		run.rt.Fatalf("Ask: %v", err)
	}
	run.afters[turn] = hashIn(after)
	run.redoable = nil
}

// step does one drawn operation and checks it was done or refused as it
// should have been.
func (run *life) step(operation string, hip int) {
	current := readHip(run.rt, run.session.Document())
	switch operation {
	case opApply:
		run.ask(hipScene(run.rt, hip), paths("hip"), false)
	case opReject:
		run.ask(hipScene(run.rt, current+1), paths("shoulder"), false)
	case opDecline:
		run.ask(run.session.Document(), nil, true)
	case opKeep:
		run.keep()
	case opUndo:
		run.undo()
	case opRedo:
		run.redo()
	}
}

// keep does a Keep, which is refused unless the newest applied turn is
// unsaid.
func (run *life) keep() {
	turn := run.newest((*edits.Turn).Applied)
	refused := turn == nil || turn.Word() != edits.Unsaid
	run.expectError(run.session.Keep(), refused)
}

// undo does an Undo, which is refused unless a turn stands.
func (run *life) undo() {
	turn := run.newest(standing)
	run.expectError(run.session.Undo(), turn == nil)
	if turn != nil {
		run.redoable = append(run.redoable, turn)
	}
}

// redo does a Redo, which is refused unless an undo is waiting.
func (run *life) redo() {
	run.expectError(run.session.Redo(), len(run.redoable) == 0)
	if len(run.redoable) > 0 {
		run.redoable = run.redoable[:len(run.redoable)-1]
	}
}

// expectError fails the run unless err is there exactly when refused.
func (run *life) expectError(err error, refused bool) {
	if (err != nil) != refused {
		run.rt.Fatalf("error %v, but refused should be %v", err, refused)
	}
}

// lines is the record as it stands, as lines.
func (run *life) lines() [][]byte {
	text := bytes.TrimSuffix(run.files[edits.RecordFile], []byte("\n"))
	return bytes.Split(text, []byte("\n"))
}

// recorded is one line of the record, as far as the check reads it.
type recorded struct {
	Event  string `json:"event"`
	Number int    `json:"number"`
}

// wantTurnsOnce fails the run unless each turn is in the record once.
func (run *life) wantTurnsOnce() {
	seen := map[int]int{}
	for _, line := range run.lines() {
		var got recorded
		if err := json.Unmarshal(line, &got); err != nil {
			run.rt.Fatalf("record line %q: %v", line, err)
		}
		if got.Event == "turn" {
			seen[got.Number]++
		}
	}
	turns := run.session.Turns()
	if len(seen) != len(turns) {
		run.rt.Fatalf("%d turns in the record, %d taken", len(seen), len(turns))
	}
	for _, turn := range turns {
		if seen[turn.Number()] != 1 {
			run.rt.Fatalf("turn %d is in the record %d times", turn.Number(),
				seen[turn.Number()])
		}
	}
}

// wantStep fails the run unless, after operation, the scene in hand is
// the one the turns say, and the record still begins with before.
func (run *life) wantStep(operation string, before []byte) {
	got, want := hashIn(run.session.Document()), run.expected()
	if got != want {
		run.rt.Fatalf("after %s the scene in hand is %s, want %s",
			operation, got, want)
	}
	if !bytes.HasPrefix(run.files[edits.RecordFile], before) {
		run.rt.Fatalf("after %s the record lost what it held", operation)
	}
}

func TestPropertyTheSceneInHandFollowsTheTurns(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		run := newLife(rt)
		generator := rapid.SampledFrom(operations())
		drawn := rapid.SliceOfN(generator, 0, maxOperations)
		for _, operation := range drawn.Draw(rt, "operations") {
			hip := rapid.IntRange(0, highestHip).Draw(rt, "hip")
			before := slices.Clone(run.files[edits.RecordFile])
			run.step(operation, hip)
			run.wantStep(operation, before)
		}
		run.wantTurnsOnce()
	})
}

// trip is what the anti-tests' reporter panics with.
type trip struct{}

// tripwire is a reporter that panics when a property is reported broken.
type tripwire struct{}

// Errorf panics with a trip.
func (tripwire) Errorf(string, ...any) { panic(trip{}) }

// Fatalf panics with a trip.
func (tripwire) Fatalf(string, ...any) { panic(trip{}) }

// tripped says fn reported a broken property.
func tripped(fn func()) (broke bool) {
	defer func() {
		if found := recover(); found != nil {
			_, broke = found.(trip)
		}
	}()
	fn()
	return false
}

// appliedRun is a run on a tripwire that has taken one applied turn,
// with the record as it stood before it.
func appliedRun() (*life, []byte) {
	run := newLife(tripwire{})
	before := slices.Clone(run.files[edits.RecordFile])
	run.step(opApply, 3)
	return run, before
}

func TestAntiPropertyNoticesAWrongScene(t *testing.T) {
	run, before := appliedRun()
	if tripped(func() { run.wantStep(opApply, before) }) {
		t.Fatal("a run that did as it should was reported broken")
	}
	run.afters[run.session.Turns()[0]] = "another scene"
	if !tripped(func() { run.wantStep(opApply, before) }) {
		t.Fatal("a scene in hand that is not the turn's was not noticed")
	}
}

func TestAntiPropertyNoticesALostRecord(t *testing.T) {
	run, before := appliedRun()
	run.files[edits.RecordFile] = raw("lost\n")
	if !tripped(func() { run.wantStep(opApply, before) }) {
		t.Fatal("a record that lost its lines was not noticed")
	}
}

func TestAntiPropertyNoticesADoubledTurn(t *testing.T) {
	run, _ := appliedRun()
	if tripped(run.wantTurnsOnce) {
		t.Fatal("a record with each turn once was reported broken")
	}
	lines := run.lines()
	last := lines[len(lines)-1]
	run.files[edits.RecordFile] = append(run.files[edits.RecordFile],
		append(slices.Clone(last), '\n')...)
	if !tripped(run.wantTurnsOnce) {
		t.Fatal("a turn recorded twice was not noticed")
	}
}

func TestAntiPropertyNoticesAWriteToTheRecord(t *testing.T) {
	run := newLife(tripwire{})
	if tripped(func() { _ = run.write(edits.SceneFile, raw("x")) }) {
		t.Fatal("a write to the scene file was reported broken")
	}
	if !tripped(func() { _ = run.write(edits.RecordFile, raw("x")) }) {
		t.Fatal("a write to the record was not noticed")
	}
}

func TestAntiPropertyNoticesAnUnexpectedRefusal(t *testing.T) {
	run := newLife(tripwire{})
	if tripped(func() { run.expectError(nil, false) }) {
		t.Fatal("a Keep that went through was reported broken")
	}
	if !tripped(func() { run.expectError(nil, true) }) {
		t.Fatal("a Keep that should have been refused was not noticed")
	}
}

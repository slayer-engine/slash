package edits_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// unknownWord is a Word that is none of the three.
const unknownWord edits.Word = 99

// TestWordSaysItselfAsItIsRecorded
//
//	tests: Word.String
//	behaviour: unsaid, kept and undone say nothing, keep and undo, as the record writes them
//	added: 2026-12-09
func TestWordSaysItselfAsItIsRecorded(t *testing.T) {
	for word, want := range map[edits.Word]string{
		edits.Unsaid: "", edits.Kept: "keep", edits.Undone: "undo",
	} {
		if got := word.String(); got != want {
			t.Fatalf("Word(%d).String() = %q, want %q", int(word), got, want)
		}
	}
}

// TestWordsDifferFromOneAnother
//
//	tests: Word.String
//	behaviour: keep and undo are told apart, and a word that is none of the three says nothing
//	added: 2026-12-09
//	anti-test of: TestWordSaysItselfAsItIsRecorded
func TestWordsDifferFromOneAnother(t *testing.T) {
	if edits.Kept.String() == edits.Undone.String() {
		t.Fatal("keep and undo must be told apart")
	}
	if unknownWord.String() != "" {
		t.Fatalf("a Word that is none of the three says %q, want nothing",
			unknownWord.String())
	}
}

// TestNewSessionWritesTheSceneAndRecordsTheStart
//
//	tests: NewSession, Session.Document, Session.Turns
//	behaviour: a new session keeps the scene it started on, has no turns and records one start line
//	added: 2026-12-09
func TestNewSessionWritesTheSceneAndRecordsTheStart(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	if session.Document() != first {
		t.Fatal("the scene in hand must be the scene it started on")
	}
	if len(session.Turns()) != 0 {
		t.Fatalf("a new session has no turns, has %d", len(session.Turns()))
	}
	rig.wantLast(startLine(0, hashOf(t, first)))
	if len(rig.lines) != 1 {
		t.Fatalf("one start was needed, got %d lines", len(rig.lines))
	}
}

// arguments are what NewSession is given, with the name of the one to
// leave out.
type arguments struct {
	rig      *fixture
	document *setdoc.Document
	without  string
}

// start calls NewSession with every argument but the one left out.
func (args arguments) start() (*edits.Session, error) {
	rig, held := args.rig, args.document
	store, agreement := rig.store, rig.agreement
	answerer, judge, now := rig.answerer, rig.judge, rig.clock.now
	switch args.without {
	case "store":
		return edits.NewSession(nil, held, agreement, answerer, judge, now)
	case "document":
		return edits.NewSession(store, nil, agreement, answerer, judge, now)
	case "contract":
		return edits.NewSession(store, held, nil, answerer, judge, now)
	case "model":
		return edits.NewSession(store, held, agreement, nil, judge, now)
	case "judge":
		return edits.NewSession(store, held, agreement, answerer, nil, now)
	}
	return edits.NewSession(store, held, agreement, answerer, judge, nil)
}

// TestNewSessionRefusesANilArgument
//
//	tests: NewSession
//	behaviour: leaving out any one of the six arguments is refused and gives no session
//	added: 2026-12-09
//	anti-test of: TestNewSessionWritesTheSceneAndRecordsTheStart
func TestNewSessionRefusesANilArgument(t *testing.T) {
	for _, without := range []string{
		"store", "document", "contract", "model", "judge", "clock",
	} {
		t.Run(without, func(t *testing.T) {
			args := arguments{rig: newFixture(t), without: without,
				document: document(t, firstScene)}
			session, err := args.start()
			wantRefusal(t, err)
			if session != nil {
				t.Fatalf("a refusal must give nil, got %v", session)
			}
		})
	}
}

// failingStart expects a start on first that stops at the store call
// numbered step, which fails with cause.
func (rig *fixture) failingStart(first *setdoc.Document, step int,
	cause error) {
	data, hash := bytesOf(rig.t, first), hashOf(rig.t, first)
	calls := []func(error) *gomock.Call{
		func(err error) *gomock.Call {
			return rig.write(copyPath(hash), data, err)
		},
		func(err error) *gomock.Call {
			return rig.write(edits.SceneFile, data, err)
		},
		rig.add,
	}
	var chain []*gomock.Call
	for i := 0; i <= step; i++ {
		var err error
		if i == step {
			err = cause
		}
		chain = append(chain, calls[i](err))
	}
	if step == len(calls)-1 {
		rig.identity()
	}
	inOrder(chain...)
}

// TestNewSessionRefusesWhenTheStoreRefuses
//
//	tests: NewSession
//	behaviour: a store that fails the copy, the scene file or the record gives a refusal wrapping the cause
//	added: 2026-12-09
func TestNewSessionRefusesWhenTheStoreRefuses(t *testing.T) {
	cause := errors.New("disk full")
	for step, name := range []string{"scene copy", "scene file", "record"} {
		t.Run(name, func(t *testing.T) {
			rig := newFixture(t)
			rig.failingStart(document(t, firstScene), step, cause)
			session, err := rig.session(document(t, firstScene))
			wantRefusal(t, err)
			if !errors.Is(err, cause) {
				t.Fatalf("the refusal must wrap the store's: %v", err)
			}
			if session != nil {
				t.Fatalf("a refusal must give nil, got %v", session)
			}
		})
	}
}

// TestAskAppliesAScene
//
//	tests: Session.Ask, Turn.Applied, Turn.Report, Session.Document
//	behaviour: a turn the checker passes is numbered one, applied, and becomes the scene in hand
//	added: 2026-12-09
func TestAskAppliesAScene(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	play := appliedScript(t, first, second)
	turn := rig.ask(session, play)
	if turn.Number() != 1 || !turn.Applied() || turn.Declined() {
		t.Fatalf("turn %d applied %v declined %v", turn.Number(),
			turn.Applied(), turn.Declined())
	}
	if turn.Line() != actionLine || turn.Word() != edits.Unsaid {
		t.Fatalf("line %q word %v", turn.Line(), turn.Word())
	}
	if turn.Report().Line() != play.report.Line() {
		t.Fatalf("report %q, want %q", turn.Report().Line(),
			play.report.Line())
	}
	if session.Document() != second {
		t.Fatal("an applied turn must become the scene in hand")
	}
	if got := session.Turns(); len(got) != 1 || got[0] != turn {
		t.Fatalf("Turns() = %v, want the one turn", got)
	}
	if strings.Contains(rig.last(), `"reply"`) {
		t.Fatal("a reply that parsed must not be recorded")
	}
}

// TestAskRecordsAnActionOnOneLine
//
//	tests: Session.Ask
//	behaviour: an action spread over lines is written to the record on the record's one line
//	added: 2026-12-09
func TestAskRecordsAnActionOnOneLine(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	spread := appliedScript(t, first, second)
	spread.actionJSON = "{\n  \"field\": \"hip\"\n}"
	if _, err := rig.attempt(session, spread); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if strings.Contains(rig.last(), "\n") ||
		!strings.Contains(rig.last(), `"action":{"field":"hip"},`) {
		t.Fatalf("the action must be on the record's one line: %q", rig.last())
	}
}

// TestAskDoesNotApplyWhatTheCheckerFailed
//
//	tests: Session.Ask, Turn.Applied, Session.Turns
//	behaviour: a turn the checker fails is still a turn but leaves the scene in hand where it was
//	added: 2026-12-09
//	anti-test of: TestAskAppliesAScene
func TestAskDoesNotApplyWhatTheCheckerFailed(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	turn := rig.ask(session, unpreservedScript(t, first, second))
	if turn.Applied() || turn.Declined() {
		t.Fatalf("applied %v declined %v, want neither", turn.Applied(),
			turn.Declined())
	}
	if turn.Line() != actionLine {
		t.Fatalf("a turn with an action has its line, got %q", turn.Line())
	}
	if session.Document() != first {
		t.Fatal("a turn that was not applied must leave the scene in hand")
	}
	if len(session.Turns()) != 1 {
		t.Fatal("a turn that was not applied is still a turn")
	}
}

// TestAskRecordsADeclinedTurn
//
//	tests: Session.Ask, Turn.Declined, Turn.Report
//	behaviour: an empty action is a declined turn with the declined report and no change of scene
//	added: 2026-12-09
func TestAskRecordsADeclinedTurn(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	turn := rig.ask(session, declinedScript(t, first))
	if !turn.Declined() || turn.Applied() || turn.Line() != "declined" {
		t.Fatalf("declined %v applied %v line %q", turn.Declined(),
			turn.Applied(), turn.Line())
	}
	if turn.Report().Line() != check.NewDeclined().Line() {
		t.Fatalf("report %q", turn.Report().Line())
	}
	if session.Document() != first {
		t.Fatal("a declined turn must leave the scene in hand")
	}
}

// TestAskRecordsAShapeRefusalAsATurn
//
//	tests: Session.Ask, Turn.Report
//	behaviour: a reply that will not parse is a turn with a failed shape verdict and its reply recorded
//	added: 2026-12-09
func TestAskRecordsAShapeRefusalAsATurn(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	cause := errors.New("not one action")
	turn := rig.ask(session, shapeScript(t, first, cause))
	if turn.Line() != "refused: not one action" || turn.Applied() {
		t.Fatalf("line %q applied %v", turn.Line(), turn.Applied())
	}
	shape := turn.Report().Verdicts()[0]
	if shape.Name() != check.Shape || shape.Standing() != check.Failed {
		t.Fatalf("shape verdict %+v, want failed", shape)
	}
	if !strings.Contains(rig.last(), `"reply":"hips, please"`) {
		t.Fatal("a reply that did not parse must be recorded as it came")
	}
	if session.Document() != first {
		t.Fatal("a refused turn must leave the scene in hand")
	}
}

// TestAskRecordsABoundsRefusalAsATurn
//
//	tests: Session.Ask, Turn.Report
//	behaviour: an action that will not resolve fails the bounds verdict while the shape verdict passes
//	added: 2026-12-09
//	anti-test of: TestAskRecordsAShapeRefusalAsATurn
func TestAskRecordsABoundsRefusalAsATurn(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	cause := errors.New("hip out of range")
	turn := rig.ask(session, boundsScript(t, first, cause))
	if turn.Line() != actionLine || turn.Applied() || turn.Declined() {
		t.Fatalf("line %q applied %v declined %v", turn.Line(),
			turn.Applied(), turn.Declined())
	}
	if shape := turn.Report().Verdicts()[0]; shape.Standing() != check.Passed {
		t.Fatalf("shape verdict %+v, want passed", shape)
	}
	bounds := turn.Report().Verdicts()[1]
	if bounds.Name() != check.Bounds || bounds.Standing() != check.Failed {
		t.Fatalf("bounds verdict %+v, want failed", bounds)
	}
	if strings.Contains(rig.last(), `"reply"`) {
		t.Fatal("a reply that parsed must not be recorded")
	}
}

// TestAskNumbersTurnsOldestFirst
//
//	tests: Session.Ask, Session.Turns, Turn.Number
//	behaviour: applied and declined turns are numbered from one, oldest first
//	added: 2026-12-09
func TestAskNumbersTurnsOldestFirst(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	third := document(t, thirdScene)
	session := rig.begin(first)
	rig.ask(session, appliedScript(t, first, second))
	rig.ask(session, declinedScript(t, second))
	rig.ask(session, appliedScript(t, second, third))
	turns := session.Turns()
	if len(turns) != 3 {
		t.Fatalf("%d turns, want 3", len(turns))
	}
	for i, turn := range turns {
		if turn.Number() != i+1 {
			t.Fatalf("turn %d is numbered %d", i+1, turn.Number())
		}
	}
	if session.Document() != third {
		t.Fatal("the scene in hand must be the last applied turn's")
	}
}

// TestTurnsGivesACopy
//
//	tests: Session.Turns
//	behaviour: changing the slice Turns gave does not change the turns the session holds
//	added: 2026-12-09
func TestTurnsGivesACopy(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	rig.ask(session, declinedScript(t, first))
	session.Turns()[0] = nil
	if session.Turns()[0] == nil {
		t.Fatal("changing the slice Turns gave must not change the session")
	}
}

// failure is one way a turn is not taken: the one change to a script
// that goes through, and whether the error is to wrap the cause of it.
type failure struct {
	name   string
	change func(*script, error)
	wraps  bool
}

// failures are the ways a turn is not taken.
func failures() []failure {
	return []failure{
		{"the scene will not cut", cutFails, true},
		{"the words are empty", wordsEmpty, false},
		{"the model gives no reply", answerFails, true},
		{"the judge errors", judgeFails, true},
		{"the scene copy will not write", copyFails, true},
		{"the scene file will not write", sceneFails, true},
		{"the record will not append", appendFails, true},
		{"the action is not JSON", unrecordable, false},
	}
}

// cutFails makes the contract refuse to cut the scene.
func cutFails(play *script, cause error) { play.cutErr = cause }

// wordsEmpty makes the person's words only spaces.
func wordsEmpty(play *script, _ error) { play.words = "  " }

// answerFails makes the model give no reply.
func answerFails(play *script, cause error) { play.answerErr = cause }

// judgeFails makes the judge unable to check.
func judgeFails(play *script, cause error) { play.checkErr = cause }

// copyFails makes the store refuse the scene's copy.
func copyFails(play *script, cause error) { play.copyErr = cause }

// sceneFails makes the store refuse the scene file.
func sceneFails(play *script, cause error) { play.sceneErr = cause }

// appendFails makes the store refuse the record.
func appendFails(play *script, cause error) { play.appendErr = cause }

// unrecordable makes the script's action something the record cannot
// hold, which no append comes of.
func unrecordable(play *script, _ error) {
	play.actionJSON, play.unrecorded = "not json", true
}

// TestAskReturnsAnErrorAndNoTurn
//
//	tests: Session.Ask
//	behaviour: a cut, model, judge or store failure gives an error and no turn, leaving no trace
//	added: 2026-12-09
func TestAskReturnsAnErrorAndNoTurn(t *testing.T) {
	cause := errors.New("it broke")
	for _, broken := range failures() {
		t.Run(broken.name, func(t *testing.T) {
			rig := newFixture(t)
			first, second := document(t, firstScene), document(t, secondScene)
			session := rig.begin(first)
			play := appliedScript(t, first, second)
			broken.change(play, cause)
			turn, err := rig.attempt(session, play)
			wantRefusal(t, err)
			if turn != nil {
				t.Fatalf("an error must give a nil turn, got %v", turn)
			}
			if len(session.Turns()) != 0 || session.Document() != first {
				t.Fatal("a turn that was not taken must leave no trace")
			}
			if broken.wraps && !errors.Is(err, cause) {
				t.Fatalf("the error must wrap the cause: %v", err)
			}
		})
	}
}

// TestAskGoesThroughWhenNothingFails
//
//	tests: Session.Ask
//	behaviour: the script that the failure table changes goes through unchanged, giving one turn
//	added: 2026-12-09
//	anti-test of: TestAskReturnsAnErrorAndNoTurn
func TestAskGoesThroughWhenNothingFails(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	turn, err := rig.attempt(session, appliedScript(t, first, second))
	if err != nil || turn == nil || len(session.Turns()) != 1 {
		t.Fatalf("the unchanged script must go through: %v, %v", turn, err)
	}
}

// TestAskTakesTheNumberAgainWhenTheRecordWillNotTake
//
//	tests: Session.Ask, Session.Turns
//	behaviour: a turn the record refused takes no number, so the retry is turn one
//	added: 2026-12-09
//	anti-test of: TestAskNumbersTurnsOldestFirst
func TestAskTakesTheNumberAgainWhenTheRecordWillNotTake(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	failing := appliedScript(t, first, second)
	failing.appendErr = errors.New("disk full")
	if _, err := rig.attempt(session, failing); err == nil {
		t.Fatal("the store refused, so Ask must")
	}
	if session.Document() != first {
		t.Fatal("the scene in hand must not move when the record failed")
	}
	rig.ask(session, appliedScript(t, first, second))
	if got := session.Turns(); len(got) != 1 || got[0].Number() != 1 {
		t.Fatalf("the retry must be turn 1, got %v", got)
	}
}

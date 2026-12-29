package edits_test

import (
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract/camerafilm"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// The film scene, the requests about it and the model's answers.
const (
	// filmScene has a field of view of 48 degrees.
	filmScene = "scene:\n  film: {width: 640, height: 360, wide: 48, " +
		"rays: 2, exposure: 0.4}\n"
	// filmWordsFifty and filmWordsAlready ask for literal fields of view.
	filmWordsFifty   = "Use a 50 degree field of view."
	filmWordsAlready = "Use a 48 degree field of view."
	// filmWireFifty sets the field of view to 50 degrees.
	filmWireFifty = `{"field":"wide","op":"set","value":50}`
	// filmWireOther sets the field of view to 53 degrees.
	filmWireOther = `{"field":"wide","op":"set","value":53}`
	// filmWireDeclined is the empty action.
	filmWireDeclined = `{}`
	// targetVerdict is the name of the verdict of a missed target.
	targetVerdict = "requested target"
)

// routed is a session on the film scene, with the real camera and film
// contract, over a real folder, and what the mocked model will answer.
type routed struct {
	rig     *fixture
	session *edits.Session
	first   *setdoc.Document
}

// routing starts a session over the camera and film contract with the
// model answering wire, and a judge that is the real checker's word.
func routing(t *testing.T, wire string) *routed {
	t.Helper()
	rig := newFixture(t)
	store, err := edits.NewFolder(t.TempDir())
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	first := document(t, filmScene)
	session, err := edits.NewSession(store, first, camerafilm.Editor{},
		rig.answerer, rig.judge, rig.clock.now)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	rig.answerer.EXPECT().Answer(gomock.Any(), gomock.Any()).
		Return(replyOf(t, wire), nil).AnyTimes()
	rig.judge.EXPECT().Check(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(before, after *setdoc.Document,
			allowed []string) (*check.Report, error) {
			return reportFor(t, before, after, allowed), nil
		}).AnyTimes()
	return &routed{rig: rig, session: session, first: first}
}

// ask asks words under the film contract, and the routed model.
func (run *routed) ask(t *testing.T, words string) *edits.Turn {
	t.Helper()
	turn, err := run.session.AskUnder(asked(), words, camerafilm.Editor{},
		run.rig.answerer)
	if err != nil {
		t.Fatalf("AskUnder: %v", err)
	}
	return turn
}

// missedTarget says the turn has a failed verdict for a missed target.
func missedTarget(turn *edits.Turn) bool {
	for _, verdict := range turn.Report().Verdicts() {
		if verdict.Name() == targetVerdict && verdict.Standing() == check.Failed {
			return true
		}
	}
	return false
}

// TestAskUnderFailsATurnThatMissesTheRequestedTarget
//
//	tests: Session.AskUnder
//	behaviour: a literal request the applied scene does not meet is a failed turn and moves nothing
//	added: 2026-12-11
func TestAskUnderFailsATurnThatMissesTheRequestedTarget(t *testing.T) {
	run := routing(t, filmWireOther)
	turn := run.ask(t, filmWordsFifty)
	if turn.Applied() || !missedTarget(turn) {
		t.Fatalf("applied %v, report %q", turn.Applied(), turn.Report().Line())
	}
	if run.session.Document() != run.first {
		t.Fatal("a turn that missed its target must leave the scene in hand")
	}
}

// TestAskUnderAppliesATurnThatMeetsTheRequestedTarget
//
//	tests: Session.AskUnder
//	behaviour: the same request met by the applied scene is a passing turn that becomes the scene
//	added: 2026-12-11
//	anti-test of: TestAskUnderFailsATurnThatMissesTheRequestedTarget
func TestAskUnderAppliesATurnThatMeetsTheRequestedTarget(t *testing.T) {
	run := routing(t, filmWireFifty)
	turn := run.ask(t, filmWordsFifty)
	if !turn.Applied() || missedTarget(turn) {
		t.Fatalf("applied %v, report %q", turn.Applied(), turn.Report().Line())
	}
	if run.session.Document() == run.first {
		t.Fatal("a turn that met its target must become the scene in hand")
	}
}

// TestAskUnderFailsADeclinedTurnThatMissesTheRequestedTarget
//
//	tests: Session.AskUnder
//	behaviour: declining a literal request the scene in hand does not meet is a turn with a missed target
//	added: 2026-12-11
func TestAskUnderFailsADeclinedTurnThatMissesTheRequestedTarget(t *testing.T) {
	run := routing(t, filmWireDeclined)
	turn := run.ask(t, filmWordsFifty)
	if !turn.Declined() || !missedTarget(turn) {
		t.Fatalf("declined %v, report %q", turn.Declined(), turn.Report().Line())
	}
}

// TestAskUnderKeepsADeclinedTurnWhenTheSceneAlreadyMeetsTheTarget
//
//	tests: Session.AskUnder
//	behaviour: declining a literal request the scene in hand already meets leaves the plain declined report
//	added: 2026-12-11
//	anti-test of: TestAskUnderFailsADeclinedTurnThatMissesTheRequestedTarget
func TestAskUnderKeepsADeclinedTurnWhenTheSceneAlreadyMeetsTheTarget(t *testing.T) {
	run := routing(t, filmWireDeclined)
	turn := run.ask(t, filmWordsAlready)
	if !turn.Declined() || missedTarget(turn) ||
		turn.Report().Line() != check.NewDeclined().Line() {
		t.Fatalf("declined %v, report %q", turn.Declined(), turn.Report().Line())
	}
}

// TestAskUnderRefusesWithoutAContractOrAModel
//
//	tests: Session.AskUnder
//	behaviour: a nil contract or a nil model is refused and takes no turn
//	added: 2026-12-11
func TestAskUnderRefusesWithoutAContractOrAModel(t *testing.T) {
	run := routing(t, filmWireFifty)
	turn, err := run.session.AskUnder(asked(), filmWordsFifty, nil,
		run.rig.answerer)
	wantRefusal(t, err)
	if turn != nil {
		t.Fatalf("a refusal must give no turn, got %v", turn)
	}
	turn, err = run.session.AskUnder(asked(), filmWordsFifty,
		camerafilm.Editor{}, nil)
	wantRefusal(t, err)
	if turn != nil || len(run.session.Turns()) != 0 {
		t.Fatalf("a refusal must give no turn, got %v", turn)
	}
}

// TestAskUnderUsesTheContractAndModelItIsGiven
//
//	tests: Session.AskUnder
//	behaviour: a turn is taken under the contract given, and the session's own mocked contract is not asked
//	added: 2026-12-11
//	anti-test of: TestAskUnderRefusesWithoutAContractOrAModel
func TestAskUnderUsesTheContractAndModelItIsGiven(t *testing.T) {
	rig := newFixture(t)
	store, err := edits.NewFolder(t.TempDir())
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	first := document(t, filmScene)
	rig.identity()
	session, err := rig.sessionOn(store, first)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	rig.answerer.EXPECT().Answer(gomock.Any(), gomock.Any()).
		Return(replyOf(t, filmWireFifty), nil)
	rig.judge.EXPECT().Check(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(before, after *setdoc.Document,
			allowed []string) (*check.Report, error) {
			return reportFor(t, before, after, allowed), nil
		})
	turn, err := session.AskUnder(asked(), filmWordsFifty,
		camerafilm.Editor{}, rig.answerer)
	if err != nil || !turn.Applied() {
		t.Fatalf("AskUnder = %v, %v", turn, err)
	}
}

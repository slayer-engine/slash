package edits_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/edits"
)

// shoulderActionJSON is an action that is not the fixture's usual one.
const shoulderActionJSON = `{"field":"shoulder"}`

// TestNewSessionTakesAStoreThatTakesEveryCall
//
//	tests: NewSession, NewFolder
//	behaviour: a store that takes every call gives a session, and its folder holds the scene and its copy
//	added: 2026-12-11
//	anti-test of: TestNewSessionRefusesWhenTheStoreRefuses
func TestNewSessionTakesAStoreThatTakesEveryCall(t *testing.T) {
	rig := newFixture(t)
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	first := document(t, firstScene)
	rig.identity()
	session, err := rig.sessionOn(store, first)
	if err != nil || session == nil {
		t.Fatalf("NewSession = %v, %v, want a session", session, err)
	}
	wantFile(t, folder, edits.SceneFile, bytesOf(t, first))
	wantFile(t, folder, filepath.Join(edits.ScenesFolder,
		hashOf(t, first)+".yaml"), bytesOf(t, first))
}

// TestAskRecordsTheActionAsGiven
//
//	tests: Session.Ask
//	behaviour: the action a reply parses to is the one recorded, whatever it says
//	added: 2026-12-11
//	anti-test of: TestAskRecordsAnActionOnOneLine
func TestAskRecordsTheActionAsGiven(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	other := appliedScript(t, first, second)
	other.actionJSON = shoulderActionJSON
	if _, err := rig.attempt(session, other); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if !strings.Contains(rig.last(), `"action":`+shoulderActionJSON+`,`) ||
		strings.Contains(rig.last(), `"field":"hip"`) {
		t.Fatalf("the record must hold the action given: %q", rig.last())
	}
}

// TestAskTakesAnActionThatIsNotEmptyAsNotDeclined
//
//	tests: Session.Ask
//	behaviour: a reply with an action is not declined, and its report is not the declined one
//	added: 2026-12-11
//	anti-test of: TestAskRecordsADeclinedTurn
func TestAskTakesAnActionThatIsNotEmptyAsNotDeclined(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	turn := rig.ask(session, appliedScript(t, first, second))
	if turn.Declined() || turn.Line() == "declined" ||
		turn.Report().Line() == check.NewDeclined().Line() {
		t.Fatalf("declined %v line %q", turn.Declined(), turn.Line())
	}
}

// TestTurnsAfterAnotherTurnHoldTheEarlierTurnsAndTheNewOne
//
//	tests: Session.Turns, Session.Ask
//	behaviour: the turns given earlier keep their count, and the next call has them and the new turn
//	added: 2026-12-11
//	anti-test of: TestTurnsGivesACopy
func TestTurnsAfterAnotherTurnHoldTheEarlierTurnsAndTheNewOne(t *testing.T) {
	// A Turns that gives a copy taken once, when the session began, passes
	// the positive, where a copy is only mutated, and gives the earlier
	// turn and no new one here.
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	rig.ask(session, declinedScript(t, first))
	earlier := session.Turns()
	rig.ask(session, declinedScript(t, first))
	later := session.Turns()
	if len(earlier) != 1 || len(later) != 2 || later[0] != earlier[0] {
		t.Fatalf("earlier %d turns, later %d, want 1 and 2 with the first kept",
			len(earlier), len(later))
	}
}

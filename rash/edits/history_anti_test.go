package edits_test

import (
	"errors"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// TestKeepAcceptsAnAppliedTurnAfterADeclinedOne
//
//	tests: Session.Keep
//	behaviour: a declined turn first does not stop Keep from taking the applied turn after it
//	added: 2026-12-11
//	anti-test of: TestKeepRefusesWhenThereIsNothingToKeep
func TestKeepAcceptsAnAppliedTurnAfterADeclinedOne(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	rig.ask(session, declinedScript(t, first))
	rig.ask(session, appliedScript(t, first, second))
	rig.add(nil)
	if err := session.Keep(); err != nil {
		t.Fatalf("Keep: %v", err)
	}
	if session.Turns()[1].Word() != edits.Kept {
		t.Fatalf("word %v, want keep", session.Turns()[1].Word())
	}
}

// TestKeepAcceptsATurnThatWasRedone
//
//	tests: Session.Keep, Session.Undo, Session.Redo
//	behaviour: a turn undone and then redone is an unsaid applied turn again, and Keep takes it
//	added: 2026-12-11
//	anti-test of: TestKeepRefusesAfterUndo
func TestKeepAcceptsATurnThatWasRedone(t *testing.T) {
	walk := undone(t)
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("Keep: %v", err)
	}
	if walk.session.Turns()[0].Word() != edits.Kept {
		t.Fatalf("word %v, want keep", walk.session.Turns()[0].Word())
	}
}

// TestKeepAcceptsTheNewestTurnWhenAnOlderOneWasKept
//
//	tests: Session.Keep
//	behaviour: a word on an older turn does not stop Keep from taking the newest applied turn
//	added: 2026-12-11
//	anti-test of: TestKeepRefusesATurnThatHasAWord
func TestKeepAcceptsTheNewestTurnWhenAnOlderOneWasKept(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("the first Keep: %v", err)
	}
	walk.rig.ask(walk.session,
		appliedScript(t, walk.scenes.second, walk.scenes.third))
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("the second Keep: %v", err)
	}
	if walk.session.Turns()[1].Word() != edits.Kept {
		t.Fatalf("word %v, want keep", walk.session.Turns()[1].Word())
	}
}

// TestUndoLeavesTheOlderTurnStanding
//
//	tests: Session.Undo
//	behaviour: undoing the newest of two turns leaves the older turn unsaid and its scene before it
//	added: 2026-12-11
//	anti-test of: TestUndoTakesBackOneTurnAtATime
func TestUndoLeavesTheOlderTurnStanding(t *testing.T) {
	walk := twoTurns(t)
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	turns := walk.session.Turns()
	if turns[0].Word() != edits.Unsaid || turns[1].Word() != edits.Undone {
		t.Fatalf("words %v and %v, want nothing and undo",
			turns[0].Word(), turns[1].Word())
	}
	walk.wantInHand(t, walk.scenes.second)
}

// TestRedoStillWorksAfterATurnThatWasNotTaken
//
//	tests: Session.Redo, Session.Ask
//	behaviour: an Ask that fails leaves what Redo could bring back, so Redo still works
//	added: 2026-12-11
//	anti-test of: TestRedoRefusesAfterANewTurn
func TestRedoStillWorksAfterATurnThatWasNotTaken(t *testing.T) {
	walk := undone(t)
	failing := appliedScript(t, walk.session.Document(), walk.scenes.second)
	failing.appendErr = errors.New("disk full")
	if _, err := walk.rig.attempt(walk.session, failing); err == nil {
		t.Fatal("the store refused, so Ask must")
	}
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	walk.wantInHand(t, walk.scenes.second)
}

// TestRefreshKeepsWhatRedoCouldBringBackWhenTheFileIsTheSame
//
//	tests: Session.Refresh, Session.Redo
//	behaviour: a Refresh that finds no edit leaves what Redo could bring back
//	added: 2026-12-11
//	anti-test of: TestRefreshClearsWhatRedoCouldBringBack
func TestRefreshKeepsWhatRedoCouldBringBackWhenTheFileIsTheSame(t *testing.T) {
	walk := undone(t)
	walk.rig.read(edits.SceneFile, bytesOf(t, walk.scenes.first), nil)
	changed, err := walk.session.Refresh()
	if err != nil || changed {
		t.Fatalf("Refresh = %v, %v, want false and no error", changed, err)
	}
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
}

// TestRefreshWithoutAnEditLeavesTheSceneInHandForTheNextTurn
//
//	tests: Session.Refresh, Session.Ask
//	behaviour: a Refresh that finds no edit keeps the scene in hand, so the next turn is taken from it
//	added: 2026-12-11
//	anti-test of: TestRefreshMakesWhatWasTakenTheNextBefore
func TestRefreshWithoutAnEditLeavesTheSceneInHandForTheNextTurn(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.read(edits.SceneFile, bytesOf(t, walk.scenes.second), nil)
	if _, err := walk.session.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if walk.session.Document() != walk.scenes.second {
		t.Fatal("a refresh that found no edit must keep the scene in hand")
	}
	walk.rig.ask(walk.session,
		appliedScript(t, walk.scenes.second, walk.scenes.third))
}

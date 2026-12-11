package edits_test

import (
	"errors"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// handNext is the scene after a turn taken on handScene.
const handNext = "# by hand\nhip: 10\nshoulder: 2\n"

// scenes are the three scenes the history tests walk through.
type scenes struct {
	first, second, third *setdoc.Document
}

// walked is a session that has taken the turns the history tests need.
type walked struct {
	rig     *fixture
	session *edits.Session
	scenes  scenes
}

// oneTurn is a session with one applied turn, first to second.
func oneTurn(t *testing.T) *walked {
	t.Helper()
	rig := newFixture(t)
	all := scenes{document(t, firstScene), document(t, secondScene),
		document(t, thirdScene)}
	session := rig.begin(all.first)
	rig.ask(session, appliedScript(t, all.first, all.second))
	return &walked{rig: rig, session: session, scenes: all}
}

// twoTurns is a session with two applied turns: first to second, then
// second to third.
func twoTurns(t *testing.T) *walked {
	t.Helper()
	walk := oneTurn(t)
	walk.rig.ask(walk.session,
		appliedScript(t, walk.scenes.second, walk.scenes.third))
	return walk
}

// inHand is the hash of the scene in hand.
func (walk *walked) inHand(t *testing.T) string {
	t.Helper()
	return hashOf(t, walk.session.Document())
}

// wantInHand fails the test unless the scene in hand is made, in content.
func (walk *walked) wantInHand(t *testing.T, made *setdoc.Document) {
	t.Helper()
	if got, want := walk.inHand(t), hashOf(t, made); got != want {
		t.Fatalf("the scene in hand is %s, want %s", got, want)
	}
}

// moves expects the store to give data for the scene copy with hash,
// and then to take it as the scene file and the record to take a line.
// A fault stops it at that call.
func (rig *fixture) moves(hash string, data []byte, writeErr, appendErr error) {
	calls := []*gomock.Call{rig.read(copyPath(hash), data, nil)}
	calls = append(calls, rig.write(edits.SceneFile, data, writeErr))
	if writeErr == nil {
		calls = append(calls, rig.add(appendErr))
	}
	inOrder(calls...)
}

// undoTo expects an Undo or a Redo to the scene made.
func (rig *fixture) undoTo(made *setdoc.Document, writeErr, appendErr error) {
	rig.moves(hashOf(rig.t, made), bytesOf(rig.t, made), writeErr, appendErr)
}

// undone is a session with one applied turn that was undone.
func undone(t *testing.T) *walked {
	t.Helper()
	walk := oneTurn(t)
	walk.rig.undoTo(walk.scenes.first, nil, nil)
	if err := walk.session.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	return walk
}

func TestKeepRecordsTheYesOnTheNewestAppliedTurn(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.ask(walk.session, declinedScript(t, walk.scenes.second))
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("Keep: %v", err)
	}
	walk.rig.wantLast(markLine("keep", 1, walk.rig.tick()))
	turns := walk.session.Turns()
	if turns[0].Word() != edits.Kept || turns[1].Word() != edits.Unsaid {
		t.Fatalf("words %v and %v, want keep and nothing",
			turns[0].Word(), turns[1].Word())
	}
}

func TestKeepRefusesWhenThereIsNothingToKeep(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	wantRefusal(t, session.Keep())
	rig.ask(session, declinedScript(t, first))
	wantRefusal(t, session.Keep())
}

func TestKeepRefusesATurnThatHasAWord(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("the first Keep: %v", err)
	}
	wantRefusal(t, walk.session.Keep())
}

func TestKeepRefusesAfterUndo(t *testing.T) {
	walk := undone(t)
	wantRefusal(t, walk.session.Keep())
}

func TestKeepLeavesTheWordWhenTheRecordWillNotTake(t *testing.T) {
	walk := oneTurn(t)
	cause := errors.New("disk full")
	walk.rig.add(cause)
	err := walk.session.Keep()
	wantRefusal(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal must wrap the store's: %v", err)
	}
	if walk.session.Turns()[0].Word() != edits.Unsaid {
		t.Fatal("a keep that was not recorded must not stand")
	}
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("the same Keep, with a store that takes it: %v", err)
	}
}

func TestUndoGivesBackTheSceneBeforeTheTurn(t *testing.T) {
	walk := undone(t)
	walk.wantInHand(t, walk.scenes.first)
	walk.rig.wantLast(markLine("undo", 1, walk.rig.tick()))
	if walk.session.Turns()[0].Word() != edits.Undone {
		t.Fatalf("word %v, want undo", walk.session.Turns()[0].Word())
	}
}

func TestUndoTakesBackOneTurnAtATime(t *testing.T) {
	walk := twoTurns(t)
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Undo(); err != nil {
		t.Fatalf("the first Undo: %v", err)
	}
	walk.wantInHand(t, walk.scenes.second)
	walk.rig.wantLast(markLine("undo", 2, walk.rig.tick()))
	walk.rig.undoTo(walk.scenes.first, nil, nil)
	if err := walk.session.Undo(); err != nil {
		t.Fatalf("the second Undo: %v", err)
	}
	walk.wantInHand(t, walk.scenes.first)
	walk.rig.wantLast(markLine("undo", 1, walk.rig.tick()))
	wantRefusal(t, walk.session.Undo())
}

func TestUndoTakesBackATurnThatWasKept(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.add(nil)
	if err := walk.session.Keep(); err != nil {
		t.Fatalf("Keep: %v", err)
	}
	walk.rig.undoTo(walk.scenes.first, nil, nil)
	if err := walk.session.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if walk.session.Turns()[0].Word() != edits.Undone {
		t.Fatalf("word %v, want undo", walk.session.Turns()[0].Word())
	}
}

func TestUndoRefusesWhenNoTurnWasApplied(t *testing.T) {
	rig := newFixture(t)
	first := document(t, firstScene)
	session := rig.begin(first)
	wantRefusal(t, session.Undo())
	rig.ask(session, declinedScript(t, first))
	wantRefusal(t, session.Undo())
}

func TestUndoFailsWithoutMovingTheScene(t *testing.T) {
	cause := errors.New("it broke")
	cases := map[string]func(*walked){
		"the copy will not read": func(walk *walked) {
			walk.rig.read(copyPath(hashOf(t, walk.scenes.first)), nil, cause)
		},
		"the copy is not the scene its name says": func(walk *walked) {
			walk.rig.read(copyPath(hashOf(t, walk.scenes.first)),
				bytesOf(t, walk.scenes.third), nil)
		},
		"the copy is not YAML": func(walk *walked) {
			walk.rig.read(copyPath(hashOf(t, walk.scenes.first)),
				raw("hip: [\n"), nil)
		},
		"the scene file will not write": func(walk *walked) {
			walk.rig.undoTo(walk.scenes.first, cause, nil)
		},
		"the record will not append": func(walk *walked) {
			walk.rig.undoTo(walk.scenes.first, nil, cause)
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			walk := oneTurn(t)
			expect(walk)
			wantRefusal(t, walk.session.Undo())
			walk.wantInHand(t, walk.scenes.second)
			if walk.session.Turns()[0].Word() != edits.Unsaid {
				t.Fatal("an undo that was not done must not stand")
			}
		})
	}
}

func TestRedoBringsBackTheTurnUndoTookAway(t *testing.T) {
	walk := undone(t)
	walk.rig.undoTo(walk.scenes.second, nil, nil)
	if err := walk.session.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	walk.wantInHand(t, walk.scenes.second)
	walk.rig.wantLast(markLine("redo", 1, walk.rig.tick()))
	if walk.session.Turns()[0].Word() != edits.Unsaid {
		t.Fatalf("word %v, want it back to unsaid",
			walk.session.Turns()[0].Word())
	}
	wantRefusal(t, walk.session.Redo())
}

func TestRedoBringsBackTurnsNewestUndoneFirst(t *testing.T) {
	walk := twoTurns(t)
	backwards := []*setdoc.Document{walk.scenes.second, walk.scenes.first}
	for _, back := range backwards {
		walk.rig.undoTo(back, nil, nil)
		if err := walk.session.Undo(); err != nil {
			t.Fatalf("Undo: %v", err)
		}
	}
	forwards := []*setdoc.Document{walk.scenes.second, walk.scenes.third}
	for number, forward := range forwards {
		walk.rig.undoTo(forward, nil, nil)
		if err := walk.session.Redo(); err != nil {
			t.Fatalf("Redo: %v", err)
		}
		walk.wantInHand(t, forward)
		walk.rig.wantLast(markLine("redo", number+1, walk.rig.tick()))
	}
}

func TestRedoRefusesWhenNothingWasUndone(t *testing.T) {
	walk := oneTurn(t)
	wantRefusal(t, walk.session.Redo())
}

func TestRedoRefusesAfterANewTurn(t *testing.T) {
	walk := undone(t)
	walk.rig.ask(walk.session, declinedScript(t, walk.session.Document()))
	wantRefusal(t, walk.session.Redo())
}

func TestRedoFailsWithoutMovingTheScene(t *testing.T) {
	cause := errors.New("it broke")
	cases := map[string]func(*walked){
		"the copy will not read": func(walk *walked) {
			walk.rig.read(copyPath(hashOf(t, walk.scenes.second)), nil, cause)
		},
		"the scene file will not write": func(walk *walked) {
			walk.rig.undoTo(walk.scenes.second, cause, nil)
		},
		"the record will not append": func(walk *walked) {
			walk.rig.undoTo(walk.scenes.second, nil, cause)
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			walk := undone(t)
			expect(walk)
			wantRefusal(t, walk.session.Redo())
			walk.wantInHand(t, walk.scenes.first)
			if walk.session.Turns()[0].Word() != edits.Undone {
				t.Fatal("a redo that was not done must leave the turn undone")
			}
			walk.rig.undoTo(walk.scenes.second, nil, nil)
			if err := walk.session.Redo(); err != nil {
				t.Fatalf("the same Redo, with a store that takes it: %v", err)
			}
		})
	}
}

func TestRefreshLeavesAFileThatIsTheSceneInHand(t *testing.T) {
	walk := oneTurn(t)
	walk.rig.read(edits.SceneFile, bytesOf(t, walk.scenes.second), nil)
	changed, err := walk.session.Refresh()
	if err != nil || changed {
		t.Fatalf("Refresh = %v, %v, want false and no error", changed, err)
	}
	walk.wantInHand(t, walk.scenes.second)
}

func TestRefreshTakesAFileThatOnlyLooksDifferent(t *testing.T) {
	texts := map[string]string{
		"respaced":  "hip:   1.5\nshoulder:    2\n",
		"a comment": "hip: 1.5 # wider\nshoulder: 2\n",
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			walk := oneTurn(t)
			hand := document(t, text)
			before := walk.inHand(t)
			inOrder(
				walk.rig.read(edits.SceneFile, raw(text), nil),
				walk.rig.write(copyPath(hashOf(t, hand)), bytesOf(t, hand), nil),
				walk.rig.add(nil),
			)
			changed, err := walk.session.Refresh()
			if err != nil || !changed {
				t.Fatalf("Refresh = %v, %v, want true and no error", changed, err)
			}
			if got := string(walk.session.Document().Bytes()); got != text {
				t.Fatalf("the scene in hand is %q, want the file's %q", got, text)
			}
			walk.rig.wantLast(handLine(walk.rig.tick(), before, hashOf(t, hand)))
			walk.rig.read(edits.SceneFile, raw(text), nil)
			changed, err = walk.session.Refresh()
			if err != nil || changed {
				t.Fatalf("the same file again = %v, %v, want false", changed, err)
			}
		})
	}
}

// handEdit expects a Refresh that finds the scene file holding
// handScene, and gives the hash of the scene in hand before it and the
// scene the person wrote.
func (walk *walked) handEdit(t *testing.T) (string, *setdoc.Document) {
	t.Helper()
	hand := document(t, handScene)
	before := walk.inHand(t)
	inOrder(
		walk.rig.read(edits.SceneFile, raw(handScene), nil),
		walk.rig.write(copyPath(hashOf(t, hand)), bytesOf(t, hand), nil),
		walk.rig.add(nil),
	)
	return before, hand
}

func TestRefreshTakesWhatAPersonWroteInTheFile(t *testing.T) {
	walk := oneTurn(t)
	before, hand := walk.handEdit(t)
	changed, err := walk.session.Refresh()
	if err != nil || !changed {
		t.Fatalf("Refresh = %v, %v, want true and no error", changed, err)
	}
	walk.wantInHand(t, hand)
	walk.rig.wantLast(handLine(walk.rig.tick(), before, hashOf(t, hand)))
}

func TestRefreshMakesWhatWasTakenTheNextBefore(t *testing.T) {
	walk := oneTurn(t)
	walk.handEdit(t)
	if _, err := walk.session.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	after := document(t, handNext)
	walk.rig.ask(walk.session,
		appliedScript(t, walk.session.Document(), after))
}

func TestRefreshClearsWhatRedoCouldBringBack(t *testing.T) {
	walk := undone(t)
	walk.handEdit(t)
	if _, err := walk.session.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	wantRefusal(t, walk.session.Redo())
}

func TestRefreshFailsWithoutMovingTheScene(t *testing.T) {
	cause := errors.New("it broke")
	hand := document(t, handScene)
	copyWrite := func(walk *walked, err error) *gomock.Call {
		return walk.rig.write(copyPath(hashOf(t, hand)), bytesOf(t, hand), err)
	}
	cases := map[string]func(*walked){
		"the file will not read": func(walk *walked) {
			walk.rig.read(edits.SceneFile, nil, cause)
		},
		"the file is not YAML": func(walk *walked) {
			walk.rig.read(edits.SceneFile, raw("hip: [\n"), nil)
		},
		"the copy will not write": func(walk *walked) {
			inOrder(
				walk.rig.read(edits.SceneFile, raw(handScene), nil),
				copyWrite(walk, cause),
			)
		},
		"the record will not append": func(walk *walked) {
			inOrder(
				walk.rig.read(edits.SceneFile, raw(handScene), nil),
				copyWrite(walk, nil),
				walk.rig.add(cause),
			)
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			walk := oneTurn(t)
			expect(walk)
			changed, err := walk.session.Refresh()
			wantRefusal(t, err)
			if changed {
				t.Fatal("a refresh that failed must say it changed nothing")
			}
			walk.wantInHand(t, walk.scenes.second)
		})
	}
}

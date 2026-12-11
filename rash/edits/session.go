// Package edits is a rash session: the scene in hand, the turns taken
// on it, and the person's keep, undo and redo. Everything it knows is in
// files in one folder, and its record is only ever added to.
package edits

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/model"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// Files a session keeps in its folder.
const (
	// SceneFile is the scene in hand, an ordinary set file.
	SceneFile = "scene.set.yaml"
	// RecordFile is the append-only record, one JSON object a line.
	RecordFile = "turns.jsonl"
	// ScenesFolder holds every scene the session has had, each named by
	// its hash, so undo and redo can give one back.
	ScenesFolder = "scenes"
)

// Store is the folder a session keeps its files in.
type Store interface {
	// Read gives the bytes of the file called name.
	Read(name string) ([]byte, error)
	// Write replaces the file called name, private to its owner.
	Write(name string, data []byte) error
	// Append adds line and a newline to the file called name, making
	// it private to its owner when it is new.
	Append(name string, line []byte) error
}

// NewFolder is the Store that is the folder at path on disk. Files are
// made with mode 0600 and folders with 0700. It refuses a path that is
// not a folder.
func NewFolder(path string) (Store, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: %q could not be opened as a "+
			"folder, which was needed: %w", path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("rash/edits: %q is not a folder, and a "+
			"folder was needed", path)
	}
	return &folder{root: path, open: openAppend}, nil
}

// Judge gives the report on a turn that parsed and resolved.
// *check.Checker is one.
type Judge interface {
	Check(before, after *setdoc.Document, allowed []string) (*check.Report, error)
}

// Word is what the person said about a turn.
type Word int

// Words a person can say. Unsaid is typing on without saying either.
const (
	Unsaid Word = iota
	Kept
	Undone
)

// String is the word as it is recorded: "", "keep" or "undo".
func (word Word) String() string {
	switch word {
	case Kept:
		return keepEvent
	case Undone:
		return undoEvent
	}
	return ""
}

// Turn is one attempt at one request, as it happened.
type Turn struct {
	number     int
	at         time.Time
	words      string
	contract   string
	version    int
	checkpoint string
	state      string
	before     string
	after      string
	action     []byte
	line       string
	declined   bool
	report     *check.Report
	word       Word
	elapsed    time.Duration
}

// Number counts the session's turns from 1.
func (turn *Turn) Number() int {
	return turn.number
}

// Checkpoint names what answered the turn, as its reply said.
func (turn *Turn) Checkpoint() string {
	return turn.checkpoint
}

// Elapsed is how long the model took to answer the turn, as its reply
// said.
func (turn *Turn) Elapsed() time.Duration {
	return turn.elapsed
}

// Line is the action in one line, or why there is none.
func (turn *Turn) Line() string {
	return turn.line
}

// Declined says the model answered with the empty action.
func (turn *Turn) Declined() bool {
	return turn.declined
}

// Report is the turn's verdicts.
func (turn *Turn) Report() *check.Report {
	return turn.report
}

// Applied says the turn became the working scene.
func (turn *Turn) Applied() bool {
	return turn.report.Applied()
}

// Word is what the person said about the turn.
func (turn *Turn) Word() Word {
	return turn.word
}

// Session is the scene in hand and its history.
type Session struct {
	store     Store
	agreement contract.Contract
	answerer  model.Model
	judge     Judge
	now       func() time.Time
	document  *setdoc.Document
	turns     []*Turn
	undone    []*Turn
}

// NewSession starts a session on document in store: it writes the scene
// file and the scene's copy under its hash, and records the start. It
// refuses a nil argument.
func NewSession(store Store, document *setdoc.Document, agreement contract.Contract,
	answerer model.Model, judge Judge, now func() time.Time) (*Session, error) {
	if store == nil || document == nil || agreement == nil ||
		answerer == nil || judge == nil || now == nil {
		return nil, fmt.Errorf("rash/edits: a session was refused, a store, " +
			"a scene, a contract, a model, a judge and a clock were all needed")
	}
	session := &Session{store: store, agreement: agreement,
		answerer: answerer, judge: judge, now: now, document: document}
	if err := session.begin(); err != nil {
		return nil, err
	}
	return session, nil
}

// Document is the scene in hand.
func (session *Session) Document() *setdoc.Document {
	return session.document
}

// Turns is the turns taken, oldest first.
func (session *Session) Turns() []*Turn {
	return slices.Clone(session.turns)
}

// Ask takes one turn on words: cut the state, ask the model, parse,
// resolve, check. A turn whose report says applied becomes the scene in
// hand and is written to the scene file. Every turn is recorded,
// applied or not, with each verdict as it stood.
//
// A reply that will not
// parse and an action that will not resolve are turns with a failed
// verdict, not errors. An error is returned only when the turn could
// not be taken or recorded: the scene will not cut, the model gave no
// reply, or the store refused. Ask clears what redo could bring back.
func (session *Session) Ask(ctx context.Context, words string) (*Turn, error) {
	return session.AskUnder(ctx, words, session.agreement, session.answerer)
}

// AskUnder takes one turn with the contract and model selected for this
// request. History and the current document belong to the same session.
func (session *Session) AskUnder(ctx context.Context, words string, agreement contract.Contract, answerer model.Model) (*Turn, error) {
	if agreement == nil || answerer == nil {
		return nil, fmt.Errorf("rash/edits: a routed turn needs a contract and a model")
	}
	request, err := session.request(words, agreement)
	if err != nil {
		return nil, err
	}
	reply, err := answerer.Answer(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the model gave no reply, "+
			"which was needed: %w", err)
	}
	found, err := session.weigh(reply, request.State(), agreement)
	if err != nil {
		return nil, err
	}
	if target, ok := agreement.(interface {
		CheckTarget(string, *setdoc.Document, *setdoc.Document) error
	}); ok && (found.declined || found.report.Applied()) {
		after := found.after
		if after == nil {
			after = session.document
		}
		if err := target.CheckTarget(words, session.document, after); err != nil {
			found.report = found.report.TargetMismatch(err.Error())
		}
	}
	turn := session.newTurn(request, reply, found)
	if err := session.commit(turn, found); err != nil {
		return nil, err
	}
	session.adopt(turn, found)
	return turn, nil
}

// Keep records the person's yes on the newest applied turn. It refuses
// when there is none, and when that turn already has a word.
func (session *Session) Keep() error {
	turn := session.newest((*Turn).Applied)
	if turn == nil {
		return fmt.Errorf("rash/edits: keep was refused, an applied turn " +
			"was needed and there is none")
	}
	if turn.word != Unsaid {
		return fmt.Errorf("rash/edits: keep was refused, turn %d already "+
			"has the word %q and an unsaid turn was needed",
			turn.number, turn.word)
	}
	if err := session.mark(keepEvent, turn); err != nil {
		return err
	}
	turn.word = Kept
	return nil
}

// Undo records the person's no on the newest applied turn that is not
// undone, and makes the scene before it the scene in hand. It refuses
// when there is none.
func (session *Session) Undo() error {
	turn := session.newest(standing)
	if turn == nil {
		return fmt.Errorf("rash/edits: undo was refused, an applied turn " +
			"that is not undone was needed and there is none")
	}
	if err := session.moveTo(turn.before, undoEvent, turn); err != nil {
		return err
	}
	turn.word = Undone
	session.undone = append(session.undone, turn)
	return nil
}

// Redo brings back the turn Undo last took away, as it was, and records
// that. Its word goes back to unsaid. It refuses when there is none.
func (session *Session) Redo() error {
	if len(session.undone) == 0 {
		return fmt.Errorf("rash/edits: redo was refused, an undone turn " +
			"was needed and there is none")
	}
	last := len(session.undone) - 1
	turn := session.undone[last]
	if err := session.moveTo(turn.after, redoEvent, turn); err != nil {
		return err
	}
	turn.word = Unsaid
	session.undone = session.undone[:last]
	return nil
}

// Refresh looks at the scene file. When its bytes are no longer the
// scene in hand, a person edited it: the file becomes the scene in
// hand, and the change is recorded as made by hand. It says whether
// that happened.
func (session *Session) Refresh() (bool, error) {
	data, err := session.store.Read(SceneFile)
	if err != nil {
		return false, fmt.Errorf("rash/edits: the scene file could not "+
			"be read, which was needed: %w", err)
	}
	if !session.differs(data) {
		return false, nil
	}
	document, err := setdoc.NewDocument(session.document.Name(), data)
	if err != nil {
		return false, fmt.Errorf("rash/edits: the scene file was left "+
			"as it was, it will not read: %w", err)
	}
	if err := session.recordByHand(document); err != nil {
		return false, err
	}
	session.document, session.undone = document, nil
	return true, nil
}

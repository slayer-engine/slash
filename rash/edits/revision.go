package edits

import (
	"errors"
	"fmt"
	"time"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// RevisionName identifies a whole-set proposal in session history.
const RevisionName = "sketch"

// ErrStaleRevision means that the working set has moved since a proposal.
var ErrStaleRevision = errors.New("the working set changed after the sketch was requested")

// Revision holds an assessed whole-set proposal tied to one working scene.
type Revision struct {
	session *Session
	turn    *Turn
	found   *finding
}

// PrepareRevision assesses a proposed replacement without changing the working
// file or the history. A person decides whether the shown changes are wanted.
func (session *Session) PrepareRevision(source, words, model string, data []byte, elapsed time.Duration) (*Revision, error) {
	if session.document.Hash() != source {
		return nil, ErrStaleRevision
	}
	after, err := setdoc.NewDocument(session.document.Name(), data)
	if err != nil {
		return nil, err
	}
	changed, err := session.document.Changed(after)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 || (len(changed) == 1 && changed[0] == "$schema") {
		return nil, errors.New("the model proposed no changes to the scene")
	}
	report, err := session.judge.Check(session.document, after, changed)
	if err != nil {
		return nil, err
	}
	report = report.ForWholeSet()
	if !report.Applied() {
		return nil, fmt.Errorf("proposal refused by Slayer: %s", report.Line())
	}
	turn := &Turn{words: words, contract: RevisionName, version: 1, checkpoint: model,
		state: source, before: source, after: after.Hash(), line: "accepted whole-set proposal",
		report: report, elapsed: elapsed}
	return &Revision{session: session, turn: turn, found: &finding{after: after, report: report}}, nil
}

// AcceptRevision applies a pending proposal against its original working file.
func (session *Session) AcceptRevision(proposal *Revision) (*Turn, error) {
	if proposal == nil || proposal.session != session {
		return nil, errors.New("this session has no such sketch proposal")
	}
	if _, err := session.Refresh(); err != nil {
		return nil, err
	}
	turn := proposal.turn
	if session.document.Hash() != turn.before {
		return nil, ErrStaleRevision
	}
	turn.number, turn.at = len(session.turns)+1, session.now().UTC()
	if err := session.commit(turn, proposal.found); err != nil {
		return nil, errors.Join(err, session.writeFile(session.document.Bytes()))
	}
	session.adopt(turn, proposal.found)
	proposal.session = nil
	return turn, nil
}

// ApplyCheckedChange assesses and records a deterministic edit with an
// explicit path allowlist. It uses the same undo and redo history as any turn.
func (session *Session) ApplyCheckedChange(source, words, name, line string,
	after *setdoc.Document, allowed []string) (*Turn, error) {
	if source != session.document.Hash() {
		return nil, ErrStaleRevision
	}
	if after == nil || after.Name() != session.document.Name() || len(allowed) == 0 {
		return nil, errors.New("a checked edit needs a candidate from the same source and allowed paths")
	}
	report, err := session.judge.Check(session.document, after, allowed)
	if err != nil {
		return nil, err
	}
	if !report.Applied() {
		return nil, fmt.Errorf("%s edit refused by Slayer: %s", name, report.Line())
	}
	turn := &Turn{words: words, contract: name, version: 1, checkpoint: "deterministic",
		state: source, before: source, after: after.Hash(), line: line, report: report}
	return session.AcceptRevision(&Revision{session: session, turn: turn,
		found: &finding{after: after, report: report}})
}

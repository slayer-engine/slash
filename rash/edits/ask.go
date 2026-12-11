package edits

import (
	"fmt"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/model"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// declinedLine is the line of a turn the model declined.
const declinedLine = "declined"

// refusedLine opens the line of a turn whose reply would not parse.
const refusedLine = "refused: "

// finding is what a model's reply came to, before it is a turn: the
// action and its line, the report, the scene the action made, and the
// raw reply when it did not parse.
type finding struct {
	action   []byte
	line     string
	declined bool
	report   *check.Report
	after    *setdoc.Document
	raw      []byte
}

// standing says turn is applied and not undone: the turns Undo looks for.
func standing(turn *Turn) bool {
	return turn.Applied() && turn.word != Undone
}

// newest is the newest turn that match says yes to, or nil.
func (session *Session) newest(match func(*Turn) bool) *Turn {
	for i := len(session.turns) - 1; i >= 0; i-- {
		if match(session.turns[i]) {
			return session.turns[i]
		}
	}
	return nil
}

// request cuts the scene in hand to a state and asks of it words.
func (session *Session) request(words string, agreement contract.Contract) (*model.Request, error) {
	state, err := agreement.Cut(session.document)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the scene was not cut to a "+
			"state, which was needed to ask against: %w", err)
	}
	request, err := model.NewRequest(agreement, state, words)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the request was refused, and "+
			"no turn was taken: %w", err)
	}
	return request, nil
}

// weigh parses reply against state and, when it parsed and is not
// empty, resolves and checks it. A reply that will not parse and an
// action that will not resolve are findings with a failed verdict; an
// error is returned only when the judge cannot say.
func (session *Session) weigh(reply *model.Reply,
	state *contract.State, agreement contract.Contract) (*finding, error) {
	action, err := agreement.Parse(reply.Raw(), state)
	if err != nil {
		return &finding{
			raw:    reply.Raw(),
			line:   refusedLine + err.Error(),
			report: check.NewShapeRefusal(err.Error()),
		}, nil
	}
	found := &finding{action: action.JSON()}
	if action.Empty() {
		found.declined, found.line = true, declinedLine
		found.report = check.NewDeclined()
		return found, nil
	}
	found.line = action.Line()
	return session.resolve(action, found, agreement)
}

// resolve applies action to the scene in hand and has the judge check
// the result.
func (session *Session) resolve(action contract.Action,
	found *finding, agreement contract.Contract) (*finding, error) {
	after, allowed, err := agreement.Resolve(session.document, action)
	if err != nil {
		found.report = check.NewBoundsRefusal(err.Error())
		return found, nil
	}
	report, err := session.judge.Check(session.document, after, allowed)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the judge could not check the "+
			"turn, which was needed: %w", err)
	}
	found.report, found.after = report, after
	return found, nil
}

// newTurn is the turn the finding came to, the next in number. Its
// after is the scene in hand when it did not apply.
func (session *Session) newTurn(request *model.Request, reply *model.Reply,
	found *finding) *Turn {
	before := session.document.Hash()
	after := before
	if found.report.Applied() {
		after = found.after.Hash()
	}
	return &Turn{
		number:     len(session.turns) + 1,
		at:         session.now().UTC(),
		words:      request.Words(),
		contract:   request.Contract().Name(),
		version:    request.Contract().Version(),
		checkpoint: reply.Checkpoint(),
		state:      request.State().Hash(),
		before:     before,
		after:      after,
		action:     found.action,
		line:       found.line,
		declined:   found.declined,
		report:     found.report,
		elapsed:    reply.Elapsed(),
	}
}

// commit writes what a finished turn leaves behind: the new scene, when
// the turn applies, and then the turn's line in the record. It changes
// nothing in the session.
func (session *Session) commit(turn *Turn, found *finding) error {
	if found.report.Applied() {
		if err := session.place(found.after); err != nil {
			return err
		}
	}
	return session.log(newTurnRecord(turn, found.raw))
}

// adopt makes the turn taken, and its scene the scene in hand when it
// applied. What redo could have brought back is gone.
func (session *Session) adopt(turn *Turn, found *finding) {
	if found.report.Applied() {
		session.document = found.after
	}
	session.turns = append(session.turns, turn)
	session.undone = nil
}

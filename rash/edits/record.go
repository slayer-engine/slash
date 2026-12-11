package edits

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
)

// The events the record holds. Keep and undo are also the words a
// person says about a turn.
const (
	startEvent = "start"
	turnEvent  = "turn"
	keepEvent  = "keep"
	undoEvent  = "undo"
	redoEvent  = "redo"
	handEvent  = "by-hand"
)

// nullJSON is what the record holds for an action there is none of.
const nullJSON = "null"

// startRecord is the event written once, when a session starts.
type startRecord struct {
	Event    string `json:"event"`
	At       string `json:"at"`
	Contract string `json:"contract"`
	Version  int    `json:"version"`
	Scene    string `json:"scene"`
}

// newStart is the start event at at, under agreement, on the scene with
// hash scene.
func newStart(at string, agreement contract.Contract,
	scene string) *startRecord {
	return &startRecord{Event: startEvent, At: at, Contract: agreement.Name(),
		Version: agreement.Version(), Scene: scene}
}

// markRecord is the event of a keep, an undo or a redo of one turn.
type markRecord struct {
	Event  string `json:"event"`
	Number int    `json:"number"`
	At     string `json:"at"`
}

// newMark is the event, which is keep, undo or redo, of turn at at.
func newMark(event string, turn *Turn, at string) *markRecord {
	return &markRecord{Event: event, Number: turn.number, At: at}
}

// handRecord is the event of a person changing the scene file.
type handRecord struct {
	Event  string `json:"event"`
	At     string `json:"at"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// newHand is the by-hand event at at, from the scene with hash before to
// the one with hash after.
func newHand(at, before, after string) *handRecord {
	return &handRecord{Event: handEvent, At: at, Before: before, After: after}
}

// verdictRecord is one verdict of a turn as it is written.
type verdictRecord struct {
	Name     string `json:"name"`
	Standing string `json:"standing"`
	Detail   string `json:"detail"`
}

// turnRecord is the event of one turn. Reply is the model's raw reply,
// written only when it did not parse.
type turnRecord struct {
	Event      string          `json:"event"`
	Number     int             `json:"number"`
	At         string          `json:"at"`
	Words      string          `json:"words"`
	Contract   string          `json:"contract"`
	Version    int             `json:"version"`
	Checkpoint string          `json:"checkpoint"`
	State      string          `json:"state"`
	Before     string          `json:"before"`
	After      string          `json:"after"`
	Action     jsontext.Value  `json:"action"`
	Reply      string          `json:"reply,omitempty"`
	Line       string          `json:"line"`
	Declined   bool            `json:"declined"`
	Applied    bool            `json:"applied"`
	Verdicts   []verdictRecord `json:"verdicts"`
	ElapsedMS  int64           `json:"elapsed_ms"`
}

// newTurnRecord is the event of turn. reply is the model's raw reply,
// or nil when it parsed.
func newTurnRecord(turn *Turn, reply []byte) *turnRecord {
	return &turnRecord{
		Event: turnEvent, Number: turn.number, At: stampOf(turn.at),
		Words: turn.words, Contract: turn.contract, Version: turn.version,
		Checkpoint: turn.checkpoint, State: turn.state,
		Before: turn.before, After: turn.after,
		Action: actionValue(turn.action), Reply: string(reply),
		Line: turn.line, Declined: turn.declined, Applied: turn.Applied(),
		Verdicts:  verdictRecords(turn.report),
		ElapsedMS: turn.elapsed.Milliseconds(),
	}
}

// actionValue is action as a JSON value, or null when there is none.
func actionValue(action []byte) jsontext.Value {
	if len(action) == 0 {
		return jsontext.Value(nullJSON)
	}
	return jsontext.Value(action)
}

// newVerdictRecord is verdict as it is written.
func newVerdictRecord(verdict check.Verdict) verdictRecord {
	return verdictRecord{Name: verdict.Name(),
		Standing: verdict.Standing().String(), Detail: verdict.Detail()}
}

// verdictRecords is the verdicts of report, in order.
func verdictRecords(report *check.Report) []verdictRecord {
	var written []verdictRecord
	for _, verdict := range report.Verdicts() {
		written = append(written, newVerdictRecord(verdict))
	}
	return written
}

// stampOf is at as the record writes it: RFC 3339, in UTC.
func stampOf(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}

// stamp is the time on the session's clock, as the record writes it.
func (session *Session) stamp() string {
	return stampOf(session.now())
}

// log writes value as the next line of the record. Invalid UTF-8 in a
// word or a reply is written as the replacement character, so that a
// turn is never lost to the bytes a person or a model gave.
func (session *Session) log(value any) error {
	line, err := json.Marshal(value, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return fmt.Errorf("rash/edits: a record line was not written as "+
			"JSON, which was needed: %w", err)
	}
	if err := session.store.Append(RecordFile, line); err != nil {
		return fmt.Errorf("rash/edits: the record could not be added to, "+
			"which was needed: %w", err)
	}
	return nil
}

// mark records event, which is keep, undo or redo, on turn.
func (session *Session) mark(event string, turn *Turn) error {
	return session.log(newMark(event, turn, session.stamp()))
}

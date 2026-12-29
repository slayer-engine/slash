// Package check gives the verdicts code can give on one turn, and holds
// them as a report. What code cannot know, whether the edit is what the
// person meant, is in the report as not verified and is never passed.
package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

const (
	// unknownStanding is what String says of a value that is none of the
	// four standings.
	unknownStanding = "unknown"

	// verdictSeparator joins the verdicts of a line.
	verdictSeparator = ", "

	// pathSeparator joins the paths a preserved verdict names.
	pathSeparator = ", "

	// detailOpen starts the detail of a failed verdict in a line.
	detailOpen = " ["

	// detailClose ends the detail of a failed verdict in a line.
	detailClose = "]"
)

// Standing is how one verdict came out.
type Standing int

// Standings, in the order they are worse.
const (
	Passed Standing = iota + 1
	NotVerified
	NotRun
	Failed
)

// String is the standing as it is printed and recorded: "ok", "not
// verified", "not run" or "failed".
func (standing Standing) String() string {
	switch standing {
	case Passed:
		return "ok"
	case NotVerified:
		return "not verified"
	case NotRun:
		return "not run"
	case Failed:
		return "failed"
	}
	return unknownStanding
}

// Verdict names, in the order a turn meets them.
const (
	Shape     = "shape"
	Bounds    = "bounds"
	Read      = "read"
	Assess    = "assess"
	Preserved = "preserved"
	Meaning   = "meaning"
)

// Verdict is one check's outcome: which check, how it stood, and what
// was wrong when it failed.
type Verdict struct {
	name     string
	standing Standing
	detail   string
}

// Name is which check this is.
func (verdict Verdict) Name() string {
	return verdict.name
}

// Standing is how it came out.
func (verdict Verdict) Standing() Standing {
	return verdict.standing
}

// Detail is what was wrong, and empty unless the verdict failed.
func (verdict Verdict) Detail() string {
	return verdict.detail
}

// verdictFor is the verdict on the check called name, with the standing
// and detail given.
func verdictFor(name string, standing Standing, detail string) Verdict {
	return Verdict{name: name, standing: standing, detail: detail}
}

// passed is the verdict that the check called name passed.
func passed(name string) Verdict {
	return verdictFor(name, Passed, "")
}

// failed is the verdict that the check called name failed, saying detail.
func failed(name string, detail string) Verdict {
	return verdictFor(name, Failed, detail)
}

// outcome is the verdict on the check called name that ended in result:
// passed when it is nil, failed with its text when it is not.
func outcome(name string, result error) Verdict {
	if result != nil {
		return failed(name, result.Error())
	}
	return passed(name)
}

// checked is the five checks code runs, in the order a turn meets them.
// Meaning comes after them and is never run.
func checked() []string {
	return []string{Shape, Bounds, Read, Assess, Preserved}
}

// Report is every verdict on one turn, always in this order: shape,
// bounds, read, assess, preserved and meaning. TargetMismatch adds a
// requested-target verdict before meaning, and ForWholeSet leaves out a
// preserved verdict that passed, so a report holds five, six or seven.
type Report struct {
	verdicts []Verdict
}

// NewShapeRefusal is the report of a turn whose reply was refused as not
// one action: shape failed with detail; bounds, read, assess and
// preserved were not run; meaning is not verified.
func NewShapeRefusal(detail string) *Report {
	return completed(failed(Shape, detail))
}

// NewBoundsRefusal is the report of a turn whose action was refused as
// out of bounds: shape passed; bounds failed with detail; read, assess
// and preserved were not run; meaning is not verified.
func NewBoundsRefusal(detail string) *Report {
	return completed(passed(Shape), failed(Bounds, detail))
}

// completed is the report whose first verdicts are done, in order. The
// checks after them are not run, and meaning is not verified.
func completed(done ...Verdict) *Report {
	verdicts := slices.Clone(done)
	for _, name := range checked()[len(done):] {
		verdicts = append(verdicts, verdictFor(name, NotRun, ""))
	}
	return &Report{verdicts: append(verdicts, unverifiedMeaning())}
}

// unverifiedMeaning is the meaning verdict every report ends with.
func unverifiedMeaning() Verdict {
	return verdictFor(Meaning, NotVerified, "")
}

// NewDeclined is the report of a turn whose action was empty: shape
// passed, nothing else was run, and there is nothing to apply.
func NewDeclined() *Report {
	return completed(passed(Shape))
}

// Verdicts is the report's verdicts, in order.
func (report *Report) Verdicts() []Verdict {
	return slices.Clone(report.verdicts)
}

// TargetMismatch records a contradiction with a literal requested value.
// The unresolved artistic meaning keeps its own verdict.
func (report *Report) TargetMismatch(detail string) *Report {
	last := len(report.verdicts) - 1
	verdicts := append(slices.Clone(report.verdicts[:last]), failed("requested target", detail), report.verdicts[last])
	return &Report{verdicts: verdicts}
}

// ForWholeSet reports the checks run for a whole-scene proposal. The human
// reviews all changed paths, so there is no preservation verdict to claim.
func (report *Report) ForWholeSet() *Report {
	return &Report{verdicts: slices.DeleteFunc(report.Verdicts(), func(verdict Verdict) bool {
		return verdict.name == Preserved && verdict.standing == Passed
	})}
}

// Applied says the turn may become the working scene: shape, bounds,
// read, assess and preserved all passed. Meaning has no say.
func (report *Report) Applied() bool {
	for _, verdict := range report.verdicts {
		if verdict.name != Meaning && verdict.standing != Passed {
			return false
		}
	}
	return true
}

// Line is the report in one line, as a turn prints it:
// "shape ok, bounds ok, read ok, assess ok, preserved ok, meaning not verified".
// A failed verdict is followed by its detail in brackets.
func (report *Report) Line() string {
	var parts []string
	for _, verdict := range report.verdicts {
		part := verdict.name + " " + verdict.standing.String()
		if verdict.standing == Failed {
			part += detailOpen + verdict.detail + detailClose
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, verdictSeparator)
}

// Reader is slayer's set reader, as far as a check needs it.
type Reader interface {
	// Read says whether source is a set slayer will read.
	Read(name string, source []byte) error
}

// Assessor is slayer's assessor, as far as a check needs it.
type Assessor interface {
	// Assess says whether document will draw: finite light, the subject
	// in frame, the camera not inside a thing.
	Assess(document *setdoc.Document) error
}

// NewSetReader is the Reader that is slayer's own set reader.
func NewSetReader() Reader {
	return NewSetReaderOver(nil)
}

// NewSetReaderOver is the Reader that asks reads, slayer's set reader,
// which is set.DefaultReader() when it is nil. It gives a test a reader
// that refuses on demand.
func NewSetReaderOver(reads set.Reader) Reader {
	if reads == nil {
		reads = set.DefaultReader()
	}
	return setReader{reads: reads}
}

// setReader is the Reader that asks slayer's own set package.
type setReader struct {
	reads set.Reader
}

// Read says whether source is a set slayer will read, by reading it as
// the set file called name and keeping only the refusal, if there is one.
func (reader setReader) Read(name string, source []byte) error {
	_, err := reader.reads.Read(name, source)
	return err
}

// Checker gives the verdicts that need a scene: read, assess and
// preserved.
type Checker struct {
	reader   Reader
	assessor Assessor
}

// NewChecker makes the checker. It refuses a nil reader and a nil
// assessor.
func NewChecker(reader Reader, assessor Assessor) (*Checker, error) {
	if reader == nil {
		return nil, fmt.Errorf(
			"rash/check: checker refused, a reader was needed")
	}
	if assessor == nil {
		return nil, fmt.Errorf(
			"rash/check: checker refused, an assessor was needed")
	}
	return &Checker{reader: reader, assessor: assessor}, nil
}

// Check reports on a turn that parsed and resolved: before is the scene
// the action was resolved against, after the scene it gave, and allowed
// the dotted set paths the contract said the action may change. Shape
// and bounds have passed by then.
//
// Read fails when slayer will not read
// after; assess is not run when read failed, and fails when the
// assessor refuses; preserved fails when a value differs between before
// and after at a path not in allowed, and names those paths.
//
// A path in
// allowed that did not change is not a failure: setting a value to what
// it already is changes nothing. Meaning is not verified. An error is
// returned only when a document cannot be compared at all.
func (checker *Checker) Check(before, after *setdoc.Document, allowed []string) (*Report, error) {
	changed, err := before.Changed(after)
	if err != nil {
		return nil, fmt.Errorf(
			"rash/check: the scenes could not be compared: %w", err)
	}
	read := outcome(Read, checker.reader.Read(after.Name(), after.Bytes()))
	assess := verdictFor(Assess, NotRun, "")
	if read.standing == Passed {
		assess = outcome(Assess, checker.assessor.Assess(after))
	}
	verdicts := []Verdict{
		passed(Shape), passed(Bounds), read, assess,
		preserved(changed, allowed), unverifiedMeaning(),
	}
	return &Report{verdicts: verdicts}, nil
}

// preserved is the verdict that nothing changed but what was allowed:
// passed when every path of changed is in allowed, otherwise failed,
// naming the paths that are not, sorted.
func preserved(changed, allowed []string) Verdict {
	var offending []string
	for _, path := range changed {
		if !slices.Contains(allowed, path) {
			offending = append(offending, path)
		}
	}
	if len(offending) == 0 {
		return passed(Preserved)
	}
	slices.Sort(offending)
	return failed(Preserved, strings.Join(offending, pathSeparator))
}

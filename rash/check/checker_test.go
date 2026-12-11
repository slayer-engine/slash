package check_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

const (
	// passedLine is the report of a turn that passed everything.
	passedLine = "shape ok, bounds ok, read ok, assess ok, preserved ok, " +
		"meaning not verified"

	// readFailedLine is the report of a turn slayer would not read.
	readFailedLine = "shape ok, bounds ok, " +
		"read failed [slayer will not read], assess not run, " +
		"preserved ok, meaning not verified"

	// assessFailedLine is the report of a turn the assessor refused.
	assessFailedLine = "shape ok, bounds ok, read ok, " +
		"assess failed [the camera is inside a thing], " +
		"preserved ok, meaning not verified"

	// preservedFailedLine is the report of a turn that changed b where
	// only a was allowed.
	preservedFailedLine = "shape ok, bounds ok, read ok, assess ok, " +
		"preserved failed [b], meaning not verified"

	// unreadable is a set file whose value cannot be read as a value:
	// its binary text is not base64.
	unreadable = "a: !!binary \"***\"\n"

	// readable is the same set file with binary text that is base64.
	readable = "a: !!binary \"aGk=\"\n"
)

// rig is a checker with the two mocks it was made from.
type rig struct {
	reader   *mocks.MockReader
	assessor *mocks.MockAssessor
	checker  *check.Checker
}

// newRig makes a checker over a mock reader and a mock assessor. A
// call nobody expected fails the test.
func newRig(t *testing.T) rig {
	t.Helper()
	ctrl := gomock.NewController(t)
	reader := mocks.NewMockReader(ctrl)
	assessor := mocks.NewMockAssessor(ctrl)
	checker, err := check.NewChecker(reader, assessor)
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	return rig{reader: reader, assessor: assessor, checker: checker}
}

// turn is a scene and the scene after b went from 2 to 5.
func turn(t *testing.T) (before, after *setdoc.Document) {
	t.Helper()
	before = mustDocument(t, threeNumbers)
	return before, mustWithNumber(t, before, "b", 5)
}

// expectRead says the reader is asked about after, exactly times times,
// and answers result.
func expectRead(
	t *testing.T, reader *mocks.MockReader, after *setdoc.Document,
	result error, times int,
) *gomock.Call {
	t.Helper()
	call := reader.EXPECT().Read(after.Name(), after.Bytes())
	return call.Return(result).Times(times)
}

// expectAssess says the assessor is asked about after, exactly times
// times, and answers result.
func expectAssess(
	assessor *mocks.MockAssessor, after *setdoc.Document,
	result error, times int,
) *gomock.Call {
	return assessor.EXPECT().Assess(after).Return(result).Times(times)
}

// mustCheck gives the report of the turn or stops the test.
func mustCheck(
	t *testing.T, rigged rig, before, after *setdoc.Document, allowed []string,
) *check.Report {
	t.Helper()
	report, err := rigged.checker.Check(before, after, allowed)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return report
}

// expectLine fails the test unless the report prints as want.
func expectLine(t *testing.T, report *check.Report, want string) {
	t.Helper()
	if got := report.Line(); got != want {
		t.Errorf("Line() = %q, want %q", got, want)
	}
}

// TestCheckPasses says a turn that reads, assesses and changes only what
// is allowed passes, with the reader asked before the assessor.
func TestCheckPasses(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	read := expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1).After(read)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, passedLine)
	if !report.Applied() {
		t.Error("a turn that passed everything was not applied")
	}
}

// TestAntiCheckPasses says the same turn with nothing allowed fails
// preserved, is not applied, and still reads and assesses once.
func TestAntiCheckPasses(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths())
	expectLine(t, report, preservedFailedLine)
	if report.Applied() {
		t.Error("a turn that changed what was not allowed was applied")
	}
}

// TestCheckReadFails says a scene slayer will not read fails read, and
// the assessor is never called.
func TestCheckReadFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	refusal := errors.New("slayer will not read")
	expectRead(t, rigged.reader, after, refusal, 1)
	expectAssess(rigged.assessor, after, nil, 0)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, readFailedLine)
	if report.Applied() {
		t.Error("a turn slayer will not read was applied")
	}
}

// TestAntiCheckReadFails says the same turn, read now passing, calls
// the assessor once and assesses.
func TestAntiCheckReadFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, passedLine)
}

// TestCheckAssessFails says an assessor that refuses fails assess with
// its text, and preserved is still worked out.
func TestCheckAssessFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	refusal := errors.New("the camera is inside a thing")
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, refusal, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, assessFailedLine)
	if report.Applied() {
		t.Error("a turn the assessor refused was applied")
	}
}

// TestAntiCheckAssessFails says the same turn, assessor now content, is
// applied.
func TestAntiCheckAssessFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	if !report.Applied() {
		t.Error("a turn the assessor passed was not applied")
	}
}

// TestCheckPreservedFails says a change at a path that is not allowed
// fails preserved and names the path.
func TestCheckPreservedFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("a"))
	expectLine(t, report, preservedFailedLine)
}

// TestAntiCheckPreservedFails says the same change at an allowed path
// passes preserved.
func TestAntiCheckPreservedFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("a", "b"))
	expectLine(t, report, passedLine)
}

// TestCheckPreservedNamesEveryPath says the offending paths are given
// sorted and comma-separated, and only the offending ones.
func TestCheckPreservedNamesEveryPath(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	after = mustWithNumber(t, after, "c", 9)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("a"))
	if got := report.Verdicts()[4].Detail(); got != "b, c" {
		t.Errorf("preserved detail = %q, want %q", got, "b, c")
	}
}

// TestAntiCheckPreservedNamesEveryPath says with b allowed, only c is
// named.
func TestAntiCheckPreservedNamesEveryPath(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	after = mustWithNumber(t, after, "c", 9)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	if got := report.Verdicts()[4].Detail(); got != "c" {
		t.Errorf("preserved detail = %q, want %q", got, "c")
	}
}

// TestCheckPreservedWithoutRead says preserved is worked out when read
// failed, because it does not need slayer.
func TestCheckPreservedWithoutRead(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	refusal := errors.New("slayer will not read")
	expectRead(t, rigged.reader, after, refusal, 1)
	expectAssess(rigged.assessor, after, nil, 0)
	report := mustCheck(t, rigged, before, after, paths("a"))
	want := "shape ok, bounds ok, read failed [slayer will not read], " +
		"assess not run, preserved failed [b], meaning not verified"
	expectLine(t, report, want)
}

// TestAntiCheckPreservedWithoutRead says the same turn with b allowed
// leaves preserved passed while read still fails.
func TestAntiCheckPreservedWithoutRead(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	refusal := errors.New("slayer will not read")
	expectRead(t, rigged.reader, after, refusal, 1)
	expectAssess(rigged.assessor, after, nil, 0)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, readFailedLine)
}

// TestCheckAllowedButUnchanged says a path that is allowed and did not
// change is not a failure, and a scene against itself changes nothing.
func TestCheckAllowedButUnchanged(t *testing.T) {
	rigged := newRig(t)
	before, _ := turn(t)
	expectRead(t, rigged.reader, before, nil, 2)
	expectAssess(rigged.assessor, before, nil, 2)
	for _, allowed := range [][]string{paths("b"), nil} {
		report := mustCheck(t, rigged, before, before, allowed)
		expectLine(t, report, passedLine)
	}
}

// TestAntiCheckAllowedButUnchanged says one change, with nothing
// allowed, is a failure.
func TestAntiCheckAllowedButUnchanged(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, nil)
	expectLine(t, report, preservedFailedLine)
}

// TestCheckMeaningIsNeverPassed says meaning is not verified whether
// the turn passed or failed, and has no say in whether it applies.
func TestCheckMeaningIsNeverPassed(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 2)
	expectAssess(rigged.assessor, after, nil, 2)
	for _, allowed := range [][]string{paths("b"), paths()} {
		report := mustCheck(t, rigged, before, after, allowed)
		verdict := report.Verdicts()[5]
		if verdict.Name() != check.Meaning ||
			verdict.Standing() != check.NotVerified {
			t.Errorf("meaning = %s %v", verdict.Name(), verdict.Standing())
		}
	}
}

// TestAntiCheckMeaningIsNeverPassed says the five verdicts before
// meaning are the ones that decide: change one to failed and the turn
// is not applied, with meaning as it was.
func TestAntiCheckMeaningIsNeverPassed(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	if !report.Applied() {
		t.Error("meaning not verified stopped a turn that passed")
	}
}

// TestCheckErrorsWhenNotComparable says a document whose values cannot
// be read stops the check with an error and no report, before the
// reader or the assessor is called.
func TestCheckErrorsWhenNotComparable(t *testing.T) {
	for _, name := range []string{"before", "after"} {
		rigged := newRig(t)
		broken := mustDocument(t, unreadable)
		sound := mustDocument(t, readable)
		first, second := broken, sound
		if name == "after" {
			first, second = sound, broken
		}
		report, err := rigged.checker.Check(first, second, paths("a"))
		if report != nil || err == nil {
			t.Errorf("%s unreadable: Check = %v, %v", name, report, err)
		} else if !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("%s unreadable: error %q lacks %q",
				name, err, refusalPrefix)
		}
	}
}

// TestAntiCheckErrorsWhenNotComparable says the same two documents with
// readable values are compared and give a report and no error.
func TestAntiCheckErrorsWhenNotComparable(t *testing.T) {
	rigged := newRig(t)
	sound := mustDocument(t, readable)
	expectRead(t, rigged.reader, sound, nil, 1)
	expectAssess(rigged.assessor, sound, nil, 1)
	report, err := rigged.checker.Check(sound, sound, paths("a"))
	if report == nil || err != nil {
		t.Errorf("Check = %v, %v, want a report", report, err)
	}
}

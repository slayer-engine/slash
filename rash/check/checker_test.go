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

	// targetName is the name of the verdict a target mismatch adds.
	targetName = "requested target"

	// targetDetail is what a target mismatch in these tests says.
	targetDetail = "asked for four, got five"

	// targetLine is the passed turn after a target mismatch.
	targetLine = "shape ok, bounds ok, read ok, assess ok, preserved ok, " +
		"requested target failed [asked for four, got five], " +
		"meaning not verified"

	// wholeSetLine is the passed turn as a whole-set report prints it.
	wholeSetLine = "shape ok, bounds ok, read ok, assess ok, " +
		"meaning not verified"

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

// TestCheckPasses
//
//	tests: Checker.Check, Report.Applied
//	behaviour: a turn that reads, assesses and changes only allowed paths passes
//	added: 2026-12-09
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

// TestAntiCheckPasses
//
//	tests: Checker.Check, Report.Applied
//	behaviour: the same turn with nothing allowed fails preserved, not applied
//	added: 2026-12-09
//	anti-test of: TestCheckPasses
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

// TestCheckReadFails
//
//	tests: Checker.Check
//	behaviour: a scene slayer will not read fails read and is never assessed
//	added: 2026-12-09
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

// TestAntiCheckReadFails
//
//	tests: Checker.Check
//	behaviour: the same turn with read passing calls the assessor once
//	added: 2026-12-09
//	anti-test of: TestCheckReadFails
func TestAntiCheckReadFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, passedLine)
}

// TestCheckAssessFails
//
//	tests: Checker.Check, Report.Applied
//	behaviour: an assessor that refuses fails assess with its text
//	added: 2026-12-09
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

// TestAntiCheckAssessFails
//
//	tests: Checker.Check, Report.Applied
//	behaviour: the same turn with the assessor content is applied
//	added: 2026-12-09
//	anti-test of: TestCheckAssessFails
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

// TestCheckPreservedFails
//
//	tests: Checker.Check
//	behaviour: a change at a path not allowed fails preserved and names it
//	added: 2026-12-09
func TestCheckPreservedFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("a"))
	expectLine(t, report, preservedFailedLine)
}

// TestAntiCheckPreservedFails
//
//	tests: Checker.Check
//	behaviour: the same change at an allowed path passes preserved
//	added: 2026-12-09
//	anti-test of: TestCheckPreservedFails
func TestAntiCheckPreservedFails(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("a", "b"))
	expectLine(t, report, passedLine)
}

// TestCheckPreservedNamesEveryPath
//
//	tests: Checker.Check, Verdict.Detail
//	behaviour: offending paths are named sorted and comma-separated
//	added: 2026-12-09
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

// TestAntiCheckPreservedNamesEveryPath
//
//	tests: Checker.Check, Verdict.Detail
//	behaviour: with b allowed, only c is named
//	added: 2026-12-09
//	anti-test of: TestCheckPreservedNamesEveryPath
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

// TestCheckPreservedWithoutRead
//
//	tests: Checker.Check
//	behaviour: preserved is still worked out when read failed
//	added: 2026-12-09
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

// TestAntiCheckPreservedWithoutRead
//
//	tests: Checker.Check
//	behaviour: with b allowed preserved passes while read still fails
//	added: 2026-12-09
//	anti-test of: TestCheckPreservedWithoutRead
func TestAntiCheckPreservedWithoutRead(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	refusal := errors.New("slayer will not read")
	expectRead(t, rigged.reader, after, refusal, 1)
	expectAssess(rigged.assessor, after, nil, 0)
	report := mustCheck(t, rigged, before, after, paths("b"))
	expectLine(t, report, readFailedLine)
}

// TestCheckAllowedButUnchanged
//
//	tests: Checker.Check
//	behaviour: an allowed path that did not change is no failure
//	added: 2026-12-09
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

// TestAntiCheckAllowedButUnchanged
//
//	tests: Checker.Check
//	behaviour: one change with nothing allowed is a failure
//	added: 2026-12-09
//	anti-test of: TestCheckAllowedButUnchanged
func TestAntiCheckAllowedButUnchanged(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, nil)
	expectLine(t, report, preservedFailedLine)
}

// TestCheckMeaningIsNeverPassed
//
//	tests: Checker.Check, Verdict.Standing
//	behaviour: meaning is not verified whether the turn passed or failed
//	added: 2026-12-09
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

// TestAntiCheckMeaningIsNeverPassed
//
//	tests: Checker.Check, Report.Applied
//	behaviour: only the first five verdicts decide, meaning never blocks
//	added: 2026-12-09
//	anti-test of: TestCheckMeaningIsNeverPassed
func TestAntiCheckMeaningIsNeverPassed(t *testing.T) {
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	report := mustCheck(t, rigged, before, after, paths("b"))
	if !report.Applied() {
		t.Error("meaning not verified stopped a turn that passed")
	}
	failing := newRig(t)
	expectRead(t, failing.reader, after, nil, 1)
	expectAssess(failing.assessor, after, nil, 1)
	blocked := mustCheck(t, failing, before, after, paths())
	if blocked.Applied() {
		t.Error("a failed preserved did not stop the turn")
	}
}

// TestCheckErrorsWhenNotComparable
//
//	tests: Checker.Check
//	behaviour: scenes that cannot be compared give an error and no report
//	added: 2026-12-09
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

// TestAntiCheckErrorsWhenNotComparable
//
//	tests: Checker.Check
//	behaviour: scenes with readable values are compared, a report and no error
//	added: 2026-12-09
//	anti-test of: TestCheckErrorsWhenNotComparable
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

// checkedReport is the report of the turn b went from 2 to 5 with the
// reader and assessor content, given allowed.
func checkedReport(t *testing.T, allowed []string) *check.Report {
	t.Helper()
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, nil, 1)
	expectAssess(rigged.assessor, after, nil, 1)
	return mustCheck(t, rigged, before, after, allowed)
}

// TestTargetMismatchFailsBeforeMeaning
//
//	tests: Report.TargetMismatch, Report.Applied, Report.Line
//	behaviour: a target mismatch adds a failed verdict before meaning
//	added: 2026-12-11
func TestTargetMismatchFailsBeforeMeaning(t *testing.T) {
	mismatch := checkedReport(t, paths("b")).TargetMismatch(targetDetail)
	verdicts := mismatch.Verdicts()
	if len(verdicts) != verdictCount+1 {
		t.Fatalf("verdicts = %d, want %d", len(verdicts), verdictCount+1)
	}
	added := verdicts[verdictCount-1]
	if added.Name() != targetName || added.Standing() != check.Failed ||
		added.Detail() != targetDetail {
		t.Errorf("added verdict = %s %v %q",
			added.Name(), added.Standing(), added.Detail())
	}
	last := verdicts[verdictCount]
	if last.Name() != check.Meaning || last.Standing() != check.NotVerified {
		t.Errorf("last verdict = %s %v", last.Name(), last.Standing())
	}
	if mismatch.Applied() {
		t.Error("a turn that contradicted its target was applied")
	}
	expectLine(t, mismatch, targetLine)
}

// TestAntiTargetMismatchLeavesTheReportAlone
//
//	tests: Report.TargetMismatch, Report.Applied, Report.Line
//	behaviour: the report mismatched is left as it was, and a detail is kept
//	added: 2026-12-11
//	anti-test of: TestTargetMismatchFailsBeforeMeaning
func TestAntiTargetMismatchLeavesTheReportAlone(t *testing.T) {
	report := checkedReport(t, paths("b"))
	first := report.TargetMismatch(targetDetail)
	second := report.TargetMismatch("another detail")
	if first.Line() == second.Line() {
		t.Errorf("two details gave one line, %q", first.Line())
	}
	expectLine(t, report, passedLine)
	if !report.Applied() || len(report.Verdicts()) != verdictCount {
		t.Error("TargetMismatch changed the report it was called on")
	}
}

// TestForWholeSetDropsAPassedPreservation
//
//	tests: Report.ForWholeSet, Report.Applied, Report.Line
//	behaviour: a whole-set report has no preserved verdict when it passed
//	added: 2026-12-11
func TestForWholeSetDropsAPassedPreservation(t *testing.T) {
	report := checkedReport(t, paths("b"))
	whole := report.ForWholeSet()
	expectLine(t, whole, wholeSetLine)
	if !whole.Applied() {
		t.Error("a whole-set report that passed was not applied")
	}
	if len(report.Verdicts()) != verdictCount {
		t.Error("ForWholeSet changed the report it was called on")
	}
}

// TestAntiForWholeSetKeepsOtherPreservations
//
//	tests: Report.ForWholeSet, Report.Applied, Report.Line
//	behaviour: a failed or not-run preserved verdict stays in a whole-set report
//	added: 2026-12-11
//	anti-test of: TestForWholeSetDropsAPassedPreservation
func TestAntiForWholeSetKeepsOtherPreservations(t *testing.T) {
	failedWhole := checkedReport(t, paths()).ForWholeSet()
	expectLine(t, failedWhole, preservedFailedLine)
	if failedWhole.Applied() {
		t.Error("a whole-set report with a failure was applied")
	}
	declined := check.NewDeclined()
	expectLine(t, declined.ForWholeSet(), declined.Line())
}

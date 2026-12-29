package check_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"
)

const (
	// keyPattern is the shape of the keys a drawn scene has.
	keyPattern = `[a-z]{1,6}`

	// valueBound bounds the numbers a drawn scene holds, so that adding
	// one always gives a different number.
	valueBound = 1000.0

	// maxKeys is the most keys a drawn scene has.
	maxKeys = 6

	// maxExtra is the most allowed paths drawn that may not be in the
	// scene at all.
	maxExtra = 3

	// preservedIndex is where preserved stands in a report of a checked
	// turn.
	preservedIndex = 4

	// floatFormat is the strconv format that never uses an exponent.
	floatFormat = 'f'

	// shortestPrecision asks strconv for the fewest digits that read back
	// to the same float64.
	shortestPrecision = -1

	// floatBits is the width of the float64 a drawn number is.
	floatBits = 64

	// kindChecked is a report from a checked turn, the first kind drawn.
	kindChecked = 0

	// kindShape is a report of a shape refusal.
	kindShape = 1

	// kindBounds is a report of a bounds refusal.
	kindBounds = 2

	// kindDeclined is a report of a declined turn.
	kindDeclined = 3

	// kindWholeSet is a checked turn's report made for a whole set.
	kindWholeSet = 4

	// kindMismatch is a checked turn's report with a target mismatch,
	// the last kind drawn.
	kindMismatch = 5

	// mismatchName is the name of the verdict a target mismatch adds.
	mismatchName = "requested target"
)

// drawnTurn is a drawn scene, the scene after some of its numbers
// changed, and what changed.
type drawnTurn struct {
	before  *setdoc.Document
	after   *setdoc.Document
	keys    []string
	changed []string
}

// same is key, for the generators that need a key of a value.
func same(key string) string {
	return key
}

// stubbed is a checker whose reader and assessor answer with whatever
// the two results hold when they are asked.
func stubbed(t *testing.T, readResult, assessResult *error) *check.Checker {
	t.Helper()
	ctrl := gomock.NewController(t)
	reader := mocks.NewMockReader(ctrl)
	assessor := mocks.NewMockAssessor(ctrl)
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).
		DoAndReturn(func(string, []byte) error { return *readResult }).
		AnyTimes()
	assessor.EXPECT().Assess(gomock.Any()).
		DoAndReturn(func(*setdoc.Document) error { return *assessResult }).
		AnyTimes()
	checker, err := check.NewChecker(reader, assessor)
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	return checker
}

// drawTurn draws a flat scene of numbers and a scene after at least
// fewest of its numbers went up by one.
func drawTurn(t *rapid.T, fewest int) drawnTurn {
	keyGenerator := rapid.StringMatching(keyPattern)
	valueGenerator := rapid.Float64Range(-valueBound, valueBound)
	numbers := rapid.MapOfN(keyGenerator, valueGenerator, 1, maxKeys)
	drawn := numbers.Draw(t, "numbers")
	keys := slices.Sorted(maps.Keys(drawn))
	var source strings.Builder
	for _, key := range keys {
		text := strconv.FormatFloat(
			drawn[key], floatFormat, shortestPrecision, floatBits)
		fmt.Fprintf(&source, "%s: %s\n", key, text)
	}
	picker := rapid.SampledFrom(keys)
	least := min(fewest, len(keys))
	chosen := rapid.SliceOfNDistinct(picker, least, len(keys), same)
	changed := slices.Sorted(slices.Values(chosen.Draw(t, "changed")))
	before := mustDocument(t, source.String())
	after := before
	for _, key := range changed {
		after = mustWithNumber(t, after, key, drawn[key]+1)
	}
	return drawnTurn{before: before, after: after, keys: keys, changed: changed}
}

// drawAllowed draws paths a contract might allow: some of the scene's
// keys and some that are not in it.
func drawAllowed(t *rapid.T, keys []string) []string {
	inside := rapid.SliceOf(rapid.SampledFrom(keys)).Draw(t, "inside")
	extra := rapid.StringMatching(keyPattern)
	more := rapid.SliceOfN(extra, 0, maxExtra).Draw(t, "extra")
	return slices.Concat(inside, more)
}

// outside is the paths of changed that allowed does not hold, in order.
func outside(changed, allowed []string) []string {
	var found []string
	for _, path := range changed {
		if !slices.Contains(allowed, path) {
			found = append(found, path)
		}
	}
	return found
}

// TestPropertyPreservedIffSubset
//
//	tests: Checker.Check, Verdict.Detail
//	behaviour: preserved passes exactly when every changed path is allowed
//	added: 2026-12-09
func TestPropertyPreservedIffSubset(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		drawn := drawTurn(t, 0)
		allowed := drawAllowed(t, drawn.keys)
		report, err := checker.Check(drawn.before, drawn.after, allowed)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		offenders := outside(drawn.changed, allowed)
		verdict := report.Verdicts()[preservedIndex]
		if (len(offenders) == 0) != (verdict.Standing() == check.Passed) {
			t.Fatalf("changed %v, allowed %v: preserved %v",
				drawn.changed, allowed, verdict.Standing())
		}
		want := strings.Join(offenders, ", ")
		if verdict.Detail() != want {
			t.Fatalf("detail = %q, want %q", verdict.Detail(), want)
		}
	})
}

// TestPropertyPreservedIsJudgedWhateverReadAndAssessSay
//
//	tests: Checker.Check, Verdict.Detail
//	behaviour: preserved passes exactly when every changed path is allowed, whatever read and assess say
//	added: 2026-12-11
//	anti-test of: TestPropertyPreservedIffSubset
func TestPropertyPreservedIsJudgedWhateverReadAndAssessSay(t *testing.T) {
	// A Check that leaves preserved not run when read failed passes the
	// positive, whose reader and assessor always pass, and fails here.
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		readResult = drawnError(t, "read")
		assessResult = drawnError(t, "assess")
		drawn := drawTurn(t, 0)
		allowed := drawAllowed(t, drawn.keys)
		report, err := checker.Check(drawn.before, drawn.after, allowed)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		offenders := outside(drawn.changed, allowed)
		verdict := report.Verdicts()[preservedIndex]
		if (len(offenders) == 0) != (verdict.Standing() == check.Passed) ||
			verdict.Detail() != strings.Join(offenders, ", ") {
			t.Fatalf("read %v, assess %v, changed %v, allowed %v: "+
				"preserved %v %q", readResult, assessResult, drawn.changed,
				allowed, verdict.Standing(), verdict.Detail())
		}
	})
}

// drawnReport is a drawn report, and the verdict names its kind says it
// must hold, in order.
type drawnReport struct {
	report *check.Report
	want   []string
}

// drawReport draws one of the six kinds of report: a checked turn with
// a drawn read, assess and allowed set, a shape refusal, a bounds
// refusal, a declined turn, a checked turn's report for a whole set, or
// a checked turn's report with a target mismatch.
func drawReport(
	t *rapid.T, checker *check.Checker, readResult, assessResult *error,
) drawnReport {
	cause := errors.New("a drawn cause")
	kind := rapid.IntRange(kindChecked, kindMismatch).Draw(t, "kind")
	switch kind {
	case kindShape:
		return drawnReport{mustRefusal(t, check.Shape, cause), fixedNames()}
	case kindBounds:
		return drawnReport{mustRefusal(t, check.Bounds, cause), fixedNames()}
	case kindDeclined:
		return drawnReport{check.NewDeclined(), fixedNames()}
	}
	*readResult = drawnError(t, "read")
	*assessResult = drawnError(t, "assess")
	drawn := drawTurn(t, 0)
	allowed := drawAllowed(t, drawn.keys)
	checked, err := checker.Check(drawn.before, drawn.after, allowed)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return derivedReport(kind, checked)
}

// derivedReport is the report of kind made from a checked turn's: the
// turn's own, its whole-set report, which has no preserved verdict that
// passed, or its report with a target mismatch before meaning.
func derivedReport(kind int, checked *check.Report) drawnReport {
	names := fixedNames()
	switch kind {
	case kindWholeSet:
		if checked.Verdicts()[preservedIndex].Standing() == check.Passed {
			names = slices.Delete(names, preservedIndex, preservedIndex+1)
		}
		return drawnReport{checked.ForWholeSet(), names}
	case kindMismatch:
		names = slices.Insert(names, len(names)-1, mismatchName)
		return drawnReport{checked.TargetMismatch("a drawn mismatch"), names}
	}
	return drawnReport{checked, names}
}

// drawnError is nil or an error, as drawn under label.
func drawnError(t *rapid.T, label string) error {
	if rapid.Bool().Draw(t, label) {
		return errors.New(label + " refused")
	}
	return nil
}

// TestPropertyReportHoldsFiveSixOrSevenVerdictsInOrder
//
//	tests: Checker.Check, Report.Verdicts, Report.ForWholeSet, Report.TargetMismatch
//	behaviour: every kind of report holds the verdicts its kind says, in order, meaning last and unverified
//	added: 2026-12-11
func TestPropertyReportHoldsFiveSixOrSevenVerdictsInOrder(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		drawn := drawReport(t, checker, &readResult, &assessResult)
		if got := names(drawn.report); !slices.Equal(got, drawn.want) {
			t.Fatalf("names = %v, want %v", got, drawn.want)
		}
		verdicts := drawn.report.Verdicts()
		meaning := verdicts[len(verdicts)-1].Standing()
		if meaning != check.NotVerified {
			t.Fatalf("meaning = %v", meaning)
		}
	})
}

// TestPropertyAReportMadeFromAnotherLeavesTheOtherAndKeepsItsVerdicts
//
//	tests: Report.ForWholeSet, Report.TargetMismatch, Report.Line
//	behaviour: a whole-set or mismatch report keeps the other verdicts, and the report it came from is unchanged
//	added: 2026-12-11
//	anti-test of: TestPropertyReportHoldsFiveSixOrSevenVerdictsInOrder
func TestPropertyAReportMadeFromAnotherLeavesTheOtherAndKeepsItsVerdicts(
	t *testing.T) {
	// A ForWholeSet or TargetMismatch that changes the report it is
	// called on, or that rewrites the verdicts it keeps, passes the
	// positive, which reads names only, and fails here.
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		kind := rapid.IntRange(kindWholeSet, kindMismatch).Draw(t, "kind")
		readResult = drawnError(t, "read")
		assessResult = drawnError(t, "assess")
		drawn := drawTurn(t, 0)
		checked, err := checker.Check(drawn.before, drawn.after,
			drawAllowed(t, drawn.keys))
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		line, verdicts := checked.Line(), checked.Verdicts()
		made := derivedReport(kind, checked).report
		if checked.Line() != line {
			t.Fatalf("the report changed: %q, was %q", checked.Line(), line)
		}
		for _, verdict := range made.Verdicts() {
			if verdict.Name() == mismatchName {
				continue
			}
			if !slices.Contains(verdicts, verdict) {
				t.Fatalf("verdict %+v is not one of the report's %v", verdict,
					verdicts)
			}
		}
	})
}

// TestPropertyAppliedNeedsEveryVerdictBeforeMeaningPassed
//
//	tests: Report.Applied, Checker.Check
//	behaviour: a report is applied exactly when every verdict before meaning passed
//	added: 2026-12-09
func TestPropertyAppliedNeedsEveryVerdictBeforeMeaningPassed(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		drawn := drawReport(t, checker, &readResult, &assessResult)
		all := standings(drawn.report)
		before := all[:len(all)-1]
		every := !slices.ContainsFunc(before, notPassed)
		if drawn.report.Applied() != every {
			t.Fatalf("Applied() = %v with standings %v",
				drawn.report.Applied(), before)
		}
	})
}

// notPassed says the standing is anything but Passed.
func notPassed(standing check.Standing) bool {
	return standing != check.Passed
}

// TestAntiPropertyAppliedNeedsEveryVerdictBeforeMeaningPassed
//
//	tests: Report.Applied, Checker.Check
//	behaviour: an accepted turn is applied, the same turn refused by read is not
//	added: 2026-12-09
//	anti-test of: TestPropertyAppliedNeedsEveryVerdictBeforeMeaningPassed
func TestAntiPropertyAppliedNeedsEveryVerdictBeforeMeaningPassed(
	t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		drawn := drawTurn(t, 0)
		readResult = nil
		report, err := checker.Check(drawn.before, drawn.after, drawn.keys)
		if err != nil || !report.Applied() {
			t.Fatalf("an accepted turn: %v, applied %v", err, report)
		}
		readResult = errors.New("read refused")
		report, err = checker.Check(drawn.before, drawn.after, drawn.keys)
		if err != nil || report.Applied() {
			t.Fatalf("a refused read: %v, applied %v", err, report)
		}
	})
}

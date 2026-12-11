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

	// preservedIndex is where preserved stands in a report.
	preservedIndex = 4

	// meaningIndex is where meaning stands in a report.
	meaningIndex = 5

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

	// kindDeclined is a report of a declined turn, the last kind drawn.
	kindDeclined = 3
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

// TestPropertyPreservedIffSubset says preserved passes exactly when
// every changed path is allowed, and names the others when it fails.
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

// TestAntiPropertyPreservedIffSubset says that when every key is
// allowed preserved passes, and withholding one changed key alone makes
// it fail and name that key.
func TestAntiPropertyPreservedIffSubset(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		drawn := drawTurn(t, 1)
		whole, err := checker.Check(drawn.before, drawn.after, drawn.keys)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if whole.Verdicts()[preservedIndex].Standing() != check.Passed {
			t.Fatalf("every key allowed, preserved did not pass")
		}
		withheld := rapid.SampledFrom(drawn.changed).Draw(t, "withheld")
		rest := slices.DeleteFunc(slices.Clone(drawn.keys),
			func(key string) bool { return key == withheld })
		part, err := checker.Check(drawn.before, drawn.after, rest)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		verdict := part.Verdicts()[preservedIndex]
		if verdict.Standing() != check.Failed || verdict.Detail() != withheld {
			t.Fatalf("withheld %q: preserved %v %q",
				withheld, verdict.Standing(), verdict.Detail())
		}
	})
}

// drawReport draws one of the four kinds of report: a checked turn with
// a drawn read, assess and allowed set, a shape refusal, a bounds
// refusal or a declined turn.
func drawReport(
	t *rapid.T, checker *check.Checker, readResult, assessResult *error,
) *check.Report {
	cause := errors.New("a drawn cause")
	kind := rapid.IntRange(kindChecked, kindDeclined).Draw(t, "kind")
	switch kind {
	case kindChecked:
		*readResult = drawnError(t, "read")
		*assessResult = drawnError(t, "assess")
		drawn := drawTurn(t, 0)
		allowed := drawAllowed(t, drawn.keys)
		report, err := checker.Check(drawn.before, drawn.after, allowed)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		return report
	case kindShape:
		return mustRefusal(t, check.Shape, cause)
	case kindBounds:
		return mustRefusal(t, check.Bounds, cause)
	}
	return check.NewDeclined()
}

// drawnError is nil or an error, as drawn under label.
func drawnError(t *rapid.T, label string) error {
	if rapid.Bool().Draw(t, label) {
		return errors.New(label + " refused")
	}
	return nil
}

// TestPropertyReportHasSixInOrder says every kind of report holds the
// six verdicts in the fixed order, and meaning is not verified.
func TestPropertyReportHasSixInOrder(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		report := drawReport(t, checker, &readResult, &assessResult)
		if got := names(report); !slices.Equal(got, fixedNames()) {
			t.Fatalf("names = %v", got)
		}
		meaning := report.Verdicts()[meaningIndex].Standing()
		if meaning != check.NotVerified {
			t.Fatalf("meaning = %v", meaning)
		}
	})
}

// TestAntiPropertyReportHasSixInOrder says a report is not six
// verdicts in some other order: no kind of report reads the same
// backwards.
func TestAntiPropertyReportHasSixInOrder(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		report := drawReport(t, checker, &readResult, &assessResult)
		backwards := slices.Clone(names(report))
		slices.Reverse(backwards)
		if slices.Equal(names(report), backwards) {
			t.Fatalf("names read the same backwards: %v", backwards)
		}
	})
}

// TestPropertyAppliedNeedsFirstFivePassed says a report is applied
// exactly when shape, bounds, read, assess and preserved all passed.
func TestPropertyAppliedNeedsFirstFivePassed(t *testing.T) {
	var readResult, assessResult error
	checker := stubbed(t, &readResult, &assessResult)
	rapid.Check(t, func(t *rapid.T) {
		report := drawReport(t, checker, &readResult, &assessResult)
		first := standings(report)[:meaningIndex]
		every := !slices.ContainsFunc(first, notPassed)
		if report.Applied() != every {
			t.Fatalf("Applied() = %v with standings %v",
				report.Applied(), first)
		}
	})
}

// notPassed says the standing is anything but Passed.
func notPassed(standing check.Standing) bool {
	return standing != check.Passed
}

// TestAntiPropertyAppliedNeedsFirstFivePassed says a turn the reader
// and assessor accept, with every changed path allowed, is applied,
// and the same turn with the reader refusing is not.
func TestAntiPropertyAppliedNeedsFirstFivePassed(t *testing.T) {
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

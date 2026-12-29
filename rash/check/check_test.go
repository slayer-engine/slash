package check_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	setmocks "github.com/slayer-engine/slayer/set/mocks"
	"go.uber.org/mock/gomock"
)

const (
	// sceneName is the file name every test document is read under.
	sceneName = "scene.yaml"

	// threeNumbers is a small flat set file the tests change.
	threeNumbers = "a: 1\nb: 2\nc: 3\n"

	// refusalPrefix opens every refusal this package makes.
	refusalPrefix = "rash/check:"

	// boundsLine is the report of a turn refused at its bounds.
	boundsLine = "shape ok, bounds failed [the range it names], " +
		"read not run, assess not run, preserved not run, " +
		"meaning not verified"

	// schemaLine names the schema version the small set is written in,
	// without which slayer's reader refuses a version 2 key.
	schemaLine = "$schema: https://github.com/janearc/slayer/" +
		"schemas/ecosystem-v2.json\n"

	// smallSet is a set slayer's own reader accepts: one clay ball.
	smallSet = schemaLine + `scene:
  name: clay ball
  setting: space
  light: none
  set:
    things: {}
  film:
    width: 160
    height: 120
    rays: 2
    wide: 44
    exposure: 1
  cameras:
    front:
      location: {at: [0, -4, 0]}
      orientation: {look_at: [0, 0, 0]}
  world:
    unit: 1
    materials:
      clay:
        colour: {srgb_linear: [0.46, 0.21, 0.13]}
        source: eye
    spheres:
      clay ball:
        material: clay
        middle: [0, 0, 0]
        radius: 1
        source: eye
    lamps:
      key:
        at: [-3, -4, 4]
        temperature: 5000
        strength: 45
        radius: 0.3
        source: eye
`

	// verdictCount is how many verdicts a report of a checked turn holds:
	// the five checks and meaning. TargetMismatch adds one and ForWholeSet
	// drops a passed preserved, so a report holds five, six or seven.
	verdictCount = 6

	// unknownKey is a line slayer's reader does not know, added to the
	// small set to make it one the reader refuses.
	unknownKey = "nobody_knows_this_key: 1\n"
)

// reporter is the part of testing.T the helpers need, so that a
// property can use them as well.
type reporter interface {
	Helper()
	Fatalf(format string, args ...any)
}

// fixedNames is the six verdict names in the order a report holds them.
func fixedNames() []string {
	return []string{
		check.Shape, check.Bounds, check.Read, check.Assess,
		check.Preserved, check.Meaning,
	}
}

// names is the verdict names of the report, in its order.
func names(report *check.Report) []string {
	var found []string
	for _, verdict := range report.Verdicts() {
		found = append(found, verdict.Name())
	}
	return found
}

// standings is how each verdict of the report stood, in its order.
func standings(report *check.Report) []check.Standing {
	var found []check.Standing
	for _, verdict := range report.Verdicts() {
		found = append(found, verdict.Standing())
	}
	return found
}

// mustDocument reads source as the scene or stops the test.
func mustDocument(t reporter, source string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument(sceneName, []byte(source))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	return document
}

// mustWithNumber is document with value at the one-key path key, or
// stops the test.
func mustWithNumber(
	t reporter, document *setdoc.Document, key string, value float64,
) *setdoc.Document {
	t.Helper()
	path, err := setdoc.NewPath(key)
	if err != nil {
		t.Fatalf("NewPath(%s): %v", key, err)
	}
	edited, err := document.WithNumber(path, value)
	if err != nil {
		t.Fatalf("WithNumber(%s, %v): %v", key, value, err)
	}
	return edited
}

// paths is the names as a list of dotted paths.
func paths(names ...string) []string {
	return names
}

// bytesOf is text as bytes.
func bytesOf(text string) []byte {
	return []byte(text)
}

// mustRefusal is the report of a refusal at step, Shape or Bounds, for
// cause: the refusal constructor for that step, given the cause's text.
func mustRefusal(t reporter, step string, cause error) *check.Report {
	t.Helper()
	if step == check.Bounds {
		return check.NewBoundsRefusal(cause.Error())
	}
	return check.NewShapeRefusal(cause.Error())
}

// expectStandings fails the test unless the report's six verdicts stood
// as given, in order.
func expectStandings(
	t *testing.T, report *check.Report, want ...check.Standing,
) {
	t.Helper()
	got := standings(report)
	if !slices.Equal(got, want) {
		t.Errorf("standings = %v, want %v", got, want)
	}
}

// TestStandingString
//
//	tests: Standing.String
//	behaviour: the four standings print as ok, not verified, not run, failed
//	added: 2026-12-09
func TestStandingString(t *testing.T) {
	cases := map[check.Standing]string{
		check.Passed:      "ok",
		check.NotVerified: "not verified",
		check.NotRun:      "not run",
		check.Failed:      "failed",
	}
	for standing, want := range cases {
		if got := standing.String(); got != want {
			t.Errorf("Standing(%d).String() = %q, want %q",
				int(standing), got, want)
		}
	}
}

// TestStandingStringUnknown
//
//	tests: Standing.String
//	behaviour: a value that is no standing, zero and the one after Failed included, prints unknown
//	added: 2026-12-11
//	anti-test of: TestStandingString
func TestStandingStringUnknown(t *testing.T) {
	// A String that gives the nearest standing's text to a value outside
	// the four passes the positive, which gives it only the four, and
	// gives a standing's text to these values.
	for _, value := range []int{-1, 0, 5, 99} {
		got := check.Standing(value).String()
		if got != "unknown" {
			t.Errorf("Standing(%d).String() = %q, want unknown", value, got)
		}
	}
	if got := (check.Failed + 1).String(); got != "unknown" {
		t.Errorf("the value after Failed prints as %q, want unknown", got)
	}
}

// TestNewRefusalShape
//
//	tests: NewShapeRefusal, Report.Applied, Verdict.Detail
//	behaviour: a shape refusal fails shape with the cause, runs nothing after
//	added: 2026-12-09
func TestNewRefusalShape(t *testing.T) {
	report := mustRefusal(t, check.Shape, errors.New("two actions"))
	expectStandings(t, report, check.Failed, check.NotRun, check.NotRun,
		check.NotRun, check.NotRun, check.NotVerified)
	if got := report.Verdicts()[0].Detail(); got != "two actions" {
		t.Errorf("shape detail = %q, want the cause's text", got)
	}
	if report.Applied() {
		t.Error("a refused turn was applied")
	}
}

// TestAntiNewRefusalShape
//
//	tests: NewBoundsRefusal, Verdict.Detail
//	behaviour: the same cause at bounds leaves shape passed and fails bounds
//	added: 2026-12-09
//	anti-test of: TestNewRefusalShape
func TestAntiNewRefusalShape(t *testing.T) {
	report := mustRefusal(t, check.Bounds, errors.New("two actions"))
	verdicts := report.Verdicts()
	if verdicts[0].Standing() != check.Passed || verdicts[0].Detail() != "" {
		t.Errorf("shape = %v %q, want passed with no detail",
			verdicts[0].Standing(), verdicts[0].Detail())
	}
	if verdicts[1].Standing() != check.Failed {
		t.Errorf("bounds = %v, want failed", verdicts[1].Standing())
	}
}

// TestNewRefusalBounds
//
//	tests: NewBoundsRefusal, Report.Line
//	behaviour: a bounds refusal passes shape, fails bounds, runs nothing after
//	added: 2026-12-09
func TestNewRefusalBounds(t *testing.T) {
	cause := errors.New("the range it names")
	report := mustRefusal(t, check.Bounds, cause)
	expectStandings(t, report, check.Passed, check.Failed, check.NotRun,
		check.NotRun, check.NotRun, check.NotVerified)
	if got := report.Line(); got != boundsLine {
		t.Errorf("Line() = %q, want %q", got, boundsLine)
	}
}

// TestAntiNewRefusalBounds
//
//	tests: NewShapeRefusal
//	behaviour: the same cause at shape fails shape and leaves bounds not run
//	added: 2026-12-09
//	anti-test of: TestNewRefusalBounds
func TestAntiNewRefusalBounds(t *testing.T) {
	report := mustRefusal(t, check.Shape, errors.New("the range it names"))
	got := standings(report)
	if got[0] != check.Failed || got[1] != check.NotRun {
		t.Errorf("shape and bounds = %v %v, want failed, not run",
			got[0], got[1])
	}
}

// TestNewRefusalDetailIsKeptAsGiven
//
//	tests: NewShapeRefusal, NewBoundsRefusal, Verdict.Detail
//	behaviour: the given detail lands on the failed verdict and on no other
//	added: 2026-12-09
func TestNewRefusalDetailIsKeptAsGiven(t *testing.T) {
	reports := map[string]*check.Report{
		check.Shape:  check.NewShapeRefusal("a detail"),
		check.Bounds: check.NewBoundsRefusal("a detail"),
	}
	for failedName, report := range reports {
		for _, verdict := range report.Verdicts() {
			want := ""
			if verdict.Name() == failedName {
				want = "a detail"
			}
			if verdict.Detail() != want {
				t.Errorf("%s refusal: %s detail = %q, want %q",
					failedName, verdict.Name(), verdict.Detail(), want)
			}
		}
	}
}

// TestAntiNewRefusalDetailIsKeptAsGiven
//
//	tests: NewShapeRefusal, Report.Line
//	behaviour: a different detail gives a different line, an empty one too
//	added: 2026-12-09
//	anti-test of: TestNewRefusalDetailIsKeptAsGiven
func TestAntiNewRefusalDetailIsKeptAsGiven(t *testing.T) {
	first := check.NewShapeRefusal("one").Line()
	second := check.NewShapeRefusal("two").Line()
	if first == second {
		t.Errorf("two details gave one line, %q", first)
	}
	if check.NewShapeRefusal("").Verdicts()[0].Standing() != check.Failed {
		t.Error("an empty detail must still fail the verdict")
	}
}

// TestNewDeclined
//
//	tests: NewDeclined, Report.Applied
//	behaviour: an empty action passes shape, runs nothing else, is not applied
//	added: 2026-12-09
func TestNewDeclined(t *testing.T) {
	report := check.NewDeclined()
	expectStandings(t, report, check.Passed, check.NotRun, check.NotRun,
		check.NotRun, check.NotRun, check.NotVerified)
	if report.Applied() {
		t.Error("a declined turn was applied")
	}
	for _, verdict := range report.Verdicts() {
		if verdict.Detail() != "" {
			t.Errorf("%s has detail %q", verdict.Name(), verdict.Detail())
		}
	}
}

// TestAntiNewDeclined
//
//	tests: NewDeclined, NewBoundsRefusal
//	behaviour: a bounds refusal holds a failed verdict a declined turn lacks
//	added: 2026-12-09
//	anti-test of: TestNewDeclined
func TestAntiNewDeclined(t *testing.T) {
	refused := mustRefusal(t, check.Bounds, errors.New("out of range"))
	if !slices.Contains(standings(refused), check.Failed) {
		t.Error("a refusal at bounds has no failed verdict")
	}
	if slices.Contains(standings(check.NewDeclined()), check.Failed) {
		t.Error("a declined turn has a failed verdict")
	}
}

// TestVerdictsOrder
//
//	tests: Report.Verdicts, NewDeclined, NewShapeRefusal, NewBoundsRefusal
//	behaviour: every refusal and declined report holds six names in one order
//	added: 2026-12-09
func TestVerdictsOrder(t *testing.T) {
	reports := []*check.Report{
		check.NewDeclined(),
		mustRefusal(t, check.Shape, errors.New("cause")),
		mustRefusal(t, check.Bounds, errors.New("cause")),
	}
	for _, report := range reports {
		if got := names(report); !slices.Equal(got, fixedNames()) {
			t.Errorf("names = %v, want %v", got, fixedNames())
		}
	}
}

// TestVerdictsOfAMismatchedAndAWholeSetReportKeepTheOrder
//
//	tests: Report.Verdicts, Report.TargetMismatch, Report.ForWholeSet
//	behaviour: a mismatch adds requested target before meaning, a whole-set report drops preserved
//	added: 2026-12-11
//	anti-test of: TestVerdictsOrder
func TestVerdictsOfAMismatchedAndAWholeSetReportKeepTheOrder(t *testing.T) {
	// A Verdicts that always gives the six fixed names passes the
	// positive, whose reports hold them, and gives six names here.
	report := checkedReport(t, paths("b"))
	mismatch := []string{check.Shape, check.Bounds, check.Read,
		check.Assess, check.Preserved, "requested target", check.Meaning}
	if got := names(report.TargetMismatch("x")); !slices.Equal(got,
		mismatch) {
		t.Errorf("mismatch names = %v, want %v", got, mismatch)
	}
	whole := []string{check.Shape, check.Bounds, check.Read, check.Assess,
		check.Meaning}
	if got := names(report.ForWholeSet()); !slices.Equal(got, whole) {
		t.Errorf("whole-set names = %v, want %v", got, whole)
	}
}

// TestVerdictsAreACopy
//
//	tests: Report.Verdicts
//	behaviour: changing the slice Verdicts gave leaves the report as it was
//	added: 2026-12-09
func TestVerdictsAreACopy(t *testing.T) {
	report := check.NewDeclined()
	slices.Reverse(report.Verdicts())
	if got := names(report); !slices.Equal(got, fixedNames()) {
		t.Errorf("names after a change to a copy = %v", got)
	}
}

// TestVerdictsCopyHoldsEveryStandingAndDetail
//
//	tests: Report.Verdicts, Verdict.Standing, Verdict.Detail
//	behaviour: the copy Verdicts gives has each verdict's standing and detail, and two copies agree
//	added: 2026-12-11
//	anti-test of: TestVerdictsAreACopy
func TestVerdictsCopyHoldsEveryStandingAndDetail(t *testing.T) {
	// A Verdicts that gives a copy of the names with the standings and
	// details dropped passes the positive, which reads only names, and
	// gives zero standings here.
	report := check.NewShapeRefusal("two actions")
	first := report.Verdicts()
	if len(first) != verdictCount {
		t.Fatalf("Verdicts holds %d verdicts, want %d",
			len(first), verdictCount)
	}
	expectStandings(t, report, check.Failed, check.NotRun, check.NotRun,
		check.NotRun, check.NotRun, check.NotVerified)
	if first[0].Detail() != "two actions" {
		t.Errorf("detail %q, want the refusal's", first[0].Detail())
	}
	first[0] = first[1]
	if !slices.Equal(report.Verdicts(), check.NewShapeRefusal("two actions").
		Verdicts()) {
		t.Error("a change to one copy reached the next")
	}
}

// TestLine
//
//	tests: Report.Line
//	behaviour: a failed verdict carries its detail in brackets, no other does
//	added: 2026-12-09
func TestLine(t *testing.T) {
	declined := "shape ok, bounds not run, read not run, assess not run, " +
		"preserved not run, meaning not verified"
	if got := check.NewDeclined().Line(); got != declined {
		t.Errorf("declined Line() = %q, want %q", got, declined)
	}
	report := mustRefusal(t, check.Shape, errors.New("two actions"))
	shape := "shape failed [two actions], bounds not run, read not run, " +
		"assess not run, preserved not run, meaning not verified"
	if got := report.Line(); got != shape {
		t.Errorf("shape refusal Line() = %q, want %q", got, shape)
	}
}

// TestLineBracketsEachFailedVerdictWithItsOwnDetail
//
//	tests: Report.Line
//	behaviour: two failed verdicts each carry their own detail, and the verdicts between do not
//	added: 2026-12-11
//	anti-test of: TestLine
func TestLineBracketsEachFailedVerdictWithItsOwnDetail(t *testing.T) {
	// A Line that brackets the detail of the first failed verdict only
	// passes the positive, which holds one failure, and leaves preserved
	// bare here.
	rigged := newRig(t)
	before, after := turn(t)
	expectRead(t, rigged.reader, after, errors.New("slayer will not read"), 1)
	report := mustCheck(t, rigged, before, after, paths("a"))
	expectLine(t, report, "shape ok, bounds ok, "+
		"read failed [slayer will not read], assess not run, "+
		"preserved failed [b], meaning not verified")
}

// TestNewChecker
//
//	tests: NewChecker
//	behaviour: a reader and an assessor make a checker with no error
//	added: 2026-12-09
func TestNewChecker(t *testing.T) {
	ctrl := gomock.NewController(t)
	checker, err := check.NewChecker(
		mocks.NewMockReader(ctrl), mocks.NewMockAssessor(ctrl))
	if checker == nil || err != nil {
		t.Errorf("NewChecker = %v, %v, want a checker", checker, err)
	}
}

// parts is what a checker is made from.
type parts struct {
	reader   check.Reader
	assessor check.Assessor
}

// TestAntiNewChecker
//
//	tests: NewChecker
//	behaviour: a nil reader, a nil assessor or both are refused, no checker
//	added: 2026-12-09
//	anti-test of: TestNewChecker
func TestAntiNewChecker(t *testing.T) {
	ctrl := gomock.NewController(t)
	reader := mocks.NewMockReader(ctrl)
	assessor := mocks.NewMockAssessor(ctrl)
	cases := map[string]parts{
		"nil reader":   {nil, assessor},
		"nil assessor": {reader, nil},
		"both nil":     {nil, nil},
	}
	for name, given := range cases {
		checker, err := check.NewChecker(given.reader, given.assessor)
		if checker != nil || err == nil {
			t.Errorf("%s: NewChecker = %v, %v, want nil and an error",
				name, checker, err)
		} else if !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("%s: error %q does not open with %q",
				name, err, refusalPrefix)
		}
	}
}

// TestNewSetReaderAccepts
//
//	tests: NewSetReader
//	behaviour: the set reader accepts a small real set with no error
//	added: 2026-12-09
func TestNewSetReaderAccepts(t *testing.T) {
	err := check.NewSetReader().Read("clay-ball.yaml", bytesOf(smallSet))
	if err != nil {
		t.Errorf("Read of a small real set: %v", err)
	}
}

// TestAntiNewSetReaderAccepts
//
//	tests: NewSetReader
//	behaviour: one added unknown key makes the same set refused
//	added: 2026-12-09
//	anti-test of: TestNewSetReaderAccepts
func TestAntiNewSetReaderAccepts(t *testing.T) {
	source := smallSet + unknownKey
	err := check.NewSetReader().Read("clay-ball.yaml", bytesOf(source))
	if err == nil {
		t.Error("Read of a set with a key nobody knows gave no error")
	}
}

// TestNewSetReaderRefuses
//
//	tests: NewSetReader
//	behaviour: the small set with one line broken, not YAML, is refused
//	added: 2026-12-09
func TestNewSetReaderRefuses(t *testing.T) {
	source := strings.Replace(smallSet, "rays: 2", "rays: [2", 1)
	err := check.NewSetReader().Read("bad.yaml", bytesOf(source))
	if err == nil {
		t.Error("Read of bytes that are not YAML gave no error")
	}
}

// TestAntiNewSetReaderRefuses
//
//	tests: NewSetReader
//	behaviour: the same line with another number in it is read
//	added: 2026-12-09
//	anti-test of: TestNewSetReaderRefuses
func TestAntiNewSetReaderRefuses(t *testing.T) {
	source := strings.Replace(smallSet, "rays: 2", "rays: 3", 1)
	err := check.NewSetReader().Read("other.yaml", bytesOf(source))
	if err != nil {
		t.Errorf("Read of the set with three rays: %v", err)
	}
}

// TestNewSetReaderOverAcceptsWhatItsReaderReads
//
//	tests: NewSetReaderOver
//	behaviour: a set the given reader reads is accepted, and the reader is asked with the name and bytes
//	added: 2026-12-11
func TestNewSetReaderOverAcceptsWhatItsReaderReads(t *testing.T) {
	reads := setmocks.NewMockReader(gomock.NewController(t))
	reads.EXPECT().Read("any.yaml", bytesOf("a: 1\n")).
		Return(set.Set{}, nil)
	if err := check.NewSetReaderOver(reads).Read("any.yaml",
		bytesOf("a: 1\n")); err != nil {
		t.Errorf("Read of a set its reader reads: %v", err)
	}
}

// TestNewSetReaderOverRefusesWhatItsReaderRefuses
//
//	tests: NewSetReaderOver
//	behaviour: the refusal of the given reader is the refusal of the set reader, unchanged
//	added: 2026-12-11
//	anti-test of: TestNewSetReaderOverAcceptsWhatItsReaderReads
func TestNewSetReaderOverRefusesWhatItsReaderRefuses(t *testing.T) {
	// A set reader that drops the reader's refusal passes the positive,
	// where there is none, and gives no error here.
	cause := errors.New("slayer will not read this")
	reads := setmocks.NewMockReader(gomock.NewController(t))
	reads.EXPECT().Read(gomock.Any(), gomock.Any()).Return(set.Set{}, cause)
	err := check.NewSetReaderOver(reads).Read("any.yaml", bytesOf("a: 1\n"))
	if !errors.Is(err, cause) {
		t.Errorf("Read = %v, want the reader's refusal", err)
	}
}

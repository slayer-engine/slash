package check_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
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

// TestStandingString says each of the four standings prints as the
// declaration says.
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

// TestAntiStandingString says a standing that is one of the four never
// prints as unknown, and no two print alike.
func TestAntiStandingString(t *testing.T) {
	seen := make(map[string]bool)
	known := []check.Standing{
		check.Passed, check.NotVerified, check.NotRun, check.Failed,
	}
	for _, standing := range known {
		text := standing.String()
		if text == "unknown" || seen[text] {
			t.Errorf("Standing(%d).String() = %q is unknown or repeated",
				int(standing), text)
		}
		seen[text] = true
	}
}

// TestStandingStringUnknown says a value that is none of the four, the
// zero value among them, prints as unknown.
func TestStandingStringUnknown(t *testing.T) {
	for _, value := range []int{-1, 0, 5, 99} {
		got := check.Standing(value).String()
		if got != "unknown" {
			t.Errorf("Standing(%d).String() = %q, want unknown", value, got)
		}
	}
}

// TestAntiStandingStringUnknown says the value next to the last known
// standing is unknown and the last known one is not.
func TestAntiStandingStringUnknown(t *testing.T) {
	last := check.Failed
	if got := last.String(); got == "unknown" {
		t.Errorf("Failed prints as %q", got)
	}
	if got := (last + 1).String(); got != "unknown" {
		t.Errorf("the value after Failed prints as %q, want unknown", got)
	}
}

// TestNewRefusalShape says a shape refusal fails shape with the cause's
// text and runs nothing after it.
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

// TestAntiNewRefusalShape says the same cause at the bounds step leaves
// shape passed and puts the failure on bounds.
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

// TestNewRefusalBounds says a bounds refusal passes shape, fails bounds
// with the cause's text and runs nothing after it.
func TestNewRefusalBounds(t *testing.T) {
	cause := errors.New("the range it names")
	report := mustRefusal(t, check.Bounds, cause)
	expectStandings(t, report, check.Passed, check.Failed, check.NotRun,
		check.NotRun, check.NotRun, check.NotVerified)
	if got := report.Line(); got != boundsLine {
		t.Errorf("Line() = %q, want %q", got, boundsLine)
	}
}

// TestAntiNewRefusalBounds says the same cause at the shape step fails
// shape and leaves bounds not run.
func TestAntiNewRefusalBounds(t *testing.T) {
	report := mustRefusal(t, check.Shape, errors.New("the range it names"))
	got := standings(report)
	if got[0] != check.Failed || got[1] != check.NotRun {
		t.Errorf("shape and bounds = %v %v, want failed, not run",
			got[0], got[1])
	}
}

// TestNewRefusalDetailIsKeptAsGiven says each constructor puts the
// detail it was given, empty or not, on the verdict that failed and on
// no other.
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

// TestAntiNewRefusalDetailIsKeptAsGiven says a different detail gives a
// different line: the detail is not a fixed text.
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

// TestNewDeclined says an empty action passes shape, runs nothing else
// and is not applied.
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

// TestAntiNewDeclined says a refusal at bounds differs from a declined
// turn: it has a failed verdict, which a declined turn never has.
func TestAntiNewDeclined(t *testing.T) {
	refused := mustRefusal(t, check.Bounds, errors.New("out of range"))
	if !slices.Contains(standings(refused), check.Failed) {
		t.Error("a refusal at bounds has no failed verdict")
	}
	if slices.Contains(standings(check.NewDeclined()), check.Failed) {
		t.Error("a declined turn has a failed verdict")
	}
}

// TestVerdictsOrder says every report built here holds the six names in
// the fixed order.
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

// TestAntiVerdictsOrder says the order is not the reverse of itself: the
// names of a report differ from the names read backwards.
func TestAntiVerdictsOrder(t *testing.T) {
	got := names(check.NewDeclined())
	backwards := slices.Clone(got)
	slices.Reverse(backwards)
	if slices.Equal(got, backwards) {
		t.Errorf("names %v read the same backwards", got)
	}
}

// TestVerdictsAreACopy says changing the slice Verdicts gave does not
// change the report.
func TestVerdictsAreACopy(t *testing.T) {
	report := check.NewDeclined()
	slices.Reverse(report.Verdicts())
	if got := names(report); !slices.Equal(got, fixedNames()) {
		t.Errorf("names after a change to a copy = %v", got)
	}
}

// TestAntiVerdictsAreACopy says two calls to Verdicts give equal lists
// when nobody changed either.
func TestAntiVerdictsAreACopy(t *testing.T) {
	report := check.NewDeclined()
	if !slices.Equal(report.Verdicts(), report.Verdicts()) {
		t.Error("two calls to Verdicts differ")
	}
}

// TestLine says a failed verdict carries its detail in square brackets
// and no other verdict does.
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

// TestAntiLine says a report with no failed verdict has no brackets.
func TestAntiLine(t *testing.T) {
	line := check.NewDeclined().Line()
	if strings.ContainsAny(line, "[]") {
		t.Errorf("Line() = %q holds brackets and nothing failed", line)
	}
}

// TestNewChecker says a checker is made from a reader and an assessor.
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

// TestAntiNewChecker says a nil reader, a nil assessor and both nil are
// each refused with no checker.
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

// TestNewSetReaderAccepts says slayer's own reader accepts a small real
// set and the checker's reader says so with no error.
func TestNewSetReaderAccepts(t *testing.T) {
	err := check.NewSetReader().Read("clay-ball.yaml", bytesOf(smallSet))
	if err != nil {
		t.Errorf("Read of a small real set: %v", err)
	}
}

// TestAntiNewSetReaderAccepts says one added line the reader does not
// know makes the same set refused.
func TestAntiNewSetReaderAccepts(t *testing.T) {
	source := smallSet + unknownKey
	err := check.NewSetReader().Read("clay-ball.yaml", bytesOf(source))
	if err == nil {
		t.Error("Read of a set with a key nobody knows gave no error")
	}
}

// TestNewSetReaderRefuses says the small set with one line broken, so
// that it is not YAML at all, is refused.
func TestNewSetReaderRefuses(t *testing.T) {
	source := strings.Replace(smallSet, "rays: 2", "rays: [2", 1)
	err := check.NewSetReader().Read("bad.yaml", bytesOf(source))
	if err == nil {
		t.Error("Read of bytes that are not YAML gave no error")
	}
}

// TestAntiNewSetReaderRefuses says the same line with another number in
// it is read.
func TestAntiNewSetReaderRefuses(t *testing.T) {
	source := strings.Replace(smallSet, "rays: 2", "rays: 3", 1)
	err := check.NewSetReader().Read("other.yaml", bytesOf(source))
	if err != nil {
		t.Errorf("Read of the set with three rays: %v", err)
	}
}

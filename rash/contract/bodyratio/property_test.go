package bodyratio

import (
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture/animals/vertebrates/mammals/primates"
	"github.com/slayer-engine/slash/rash/setdoc"
	"pgregory.net/rapid"
)

const (
	// margin is how far from a bound a plain float result must be for
	// the property to hold it to the bound: inside it, rounding to a
	// float64 may fall either side.
	margin = 1e-6

	// largestByte bounds the bytes drawn for a reply.
	largestByte = 255

	// replyLimit bounds the value drawn for a round trip.
	replyLimit = 1e6
)

// fileKey is the key a wire name has in the file.
func fileKey(field string) string {
	if field == hipWire {
		return "hip-breadth"
	}
	return "shoulder-breadth"
}

// rangeFor is the manufactory's range for the ratio the field names.
func rangeFor(t reporter, field string) (float64, float64) {
	t.Helper()
	for _, entry := range ratios {
		if entry.wire == field {
			low, high, _ := primates.ProportionRange(entry.rangeName)
			return low, high
		}
	}
	t.Fatalf("no ratio is called %q", field)
	return 0, 0
}

// drawEdit draws a field, an op and a value that is in the region where
// the result may or may not be inside the range.
func drawEdit(t *rapid.T) (string, string, float64) {
	field := rapid.SampledFrom(wireNames()).Draw(t, "field")
	operation := rapid.SampledFrom(operations()).Draw(t, "op")
	switch operation {
	case "set":
		return field, operation, rapid.Float64Range(.5, 1.5).Draw(t, "value")
	case "add":
		return field, operation, rapid.Float64Range(-.5, .5).Draw(t, "value")
	}
	return field, operation, rapid.Float64Range(.5, 1.5).Draw(t, "value")
}

// roughResult is the result in plain float arithmetic.
func roughResult(current float64, operation string, value float64) float64 {
	switch operation {
	case "set":
		return value
	case "add":
		return current + value
	}
	return current * value
}

// changedFrom is the paths that differ between two documents, or stops
// the test.
func changedFrom(t reporter, before, after *setdoc.Document) []string {
	t.Helper()
	paths, err := before.Changed(after)
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	return paths
}

// TestPropertyResolveIsDeterministic checks one document and one edit
// give equal bytes, or the same refusal, every time.
func TestPropertyResolveIsDeterministic(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		field, operation, value := drawEdit(t)
		reply := replyFor(field, operation, value)
		document := loadScene(t)
		state := mustCut(t, document)
		action := mustParse(t, state, reply)
		one, onePaths, oneErr := NewEditor().Resolve(document, action)
		two, twoPaths, twoErr := NewEditor().Resolve(document, action)
		if (oneErr == nil) != (twoErr == nil) ||
			!slices.Equal(onePaths, twoPaths) {
			t.Fatalf("two runs of %s disagreed", reply)
		}
		if oneErr == nil && mustBytes(t, one) != mustBytes(t, two) {
			t.Fatalf("two runs of %s gave different bytes", reply)
		}
	})
}

// TestPropertyResolveChangesOnlyItsPath checks a resolved document
// differs from its source at most at the one path returned.
func TestPropertyResolveChangesOnlyItsPath(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		field, operation, value := drawEdit(t)
		source := loadScene(t)
		got, paths, err := resolveReply(t, source,
			replyFor(field, operation, value))
		if err != nil {
			return
		}
		if len(paths) != 1 || !strings.HasSuffix(paths[0], fileKey(field)) {
			t.Fatalf("paths %v for %s", paths, field)
		}
		for _, changed := range changedFrom(t, source, got) {
			if changed != paths[0] {
				t.Fatalf("%s changed, only %s was allowed", changed, paths[0])
			}
		}
	})
}

// TestPropertySetInsideTheRangeReadsBack checks a set to any value in
// the range is written as that value.
func TestPropertySetInsideTheRangeReadsBack(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		field := rapid.SampledFrom(wireNames()).Draw(t, "field")
		low, high := rangeFor(t, field)
		value := rapid.Float64Range(low, high).Draw(t, "value")
		got, _ := mustResolve(t, loadScene(t), replyFor(field, "set", value))
		if read := ratioAt(t, got, fileKey(field)); read != value {
			t.Fatalf("set %v, read %v", value, read)
		}
	})
}

// TestPropertyOutsideTheRangeIsRefused checks a result outside the
// range is refused and nothing is written, and a result inside is not.
func TestPropertyOutsideTheRangeIsRefused(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		field, operation, value := drawEdit(t)
		source := loadScene(t)
		before := mustBytes(t, source)
		low, high := rangeFor(t, field)
		rough := roughResult(ratioAt(t, source, fileKey(field)), operation,
			value)
		got, paths, err := resolveReply(t, source,
			replyFor(field, operation, value))
		if rough < low-margin || rough > high+margin {
			if err == nil || got != nil || paths != nil {
				t.Fatalf("%v is outside %v to %v, got %v %v",
					rough, low, high, paths, err)
			}
		}
		if rough > low+margin && rough < high-margin && err != nil {
			t.Fatalf("%v is inside %v to %v, got %v", rough, low, high, err)
		}
		if mustBytes(t, source) != before {
			t.Fatalf("the source was written")
		}
	})
}

// TestPropertyParseRoundTrips checks an accepted edit's own JSON is
// accepted as the same edit.
func TestPropertyParseRoundTrips(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		field := rapid.SampledFrom(wireNames()).Draw(t, "field")
		operation := rapid.SampledFrom(operations()).Draw(t, "op")
		value := rapid.Float64Range(-replyLimit, replyLimit).Draw(t, "value")
		state := mustCut(t, loadScene(t))
		first := mustParse(t, state, replyFor(field, operation, value))
		second := mustParse(t, state, string(first.JSON()))
		if string(first.JSON()) != string(second.JSON()) ||
			first.Line() != second.Line() {
			t.Fatalf("%s came back as %s", first.JSON(), second.JSON())
		}
	})
}

// TestPropertyParseNeverGivesBoth checks any bytes give an action and
// no error, or no action and a refusal.
func TestPropertyParseNeverGivesBoth(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		reply := rapid.SliceOf(rapid.ByteRange(0, largestByte)).Draw(t, "reply")
		state := mustCut(t, loadScene(t))
		action, err := NewEditor().Parse(reply, state)
		if (action == nil) == (err == nil) {
			t.Fatalf("%q gave %v and %v", reply, action, err)
		}
	})
}

package setdoc

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// magnitude bounds the numbers the properties draw, well inside what a
// float64 holds.
const magnitude = 1e300

// randomDocument draws a flat set file of one to six lowercase keys
// with number values, and gives it with its keys in file order.
func randomDocument(t *rapid.T) (*Document, []string) {
	keyGenerator := rapid.StringMatching(`[a-z]{1,6}`)
	valueGenerator := rapid.Float64Range(-magnitude, magnitude)
	numbers := rapid.MapOfN(keyGenerator, valueGenerator, 1, 6)
	drawn := numbers.Draw(t, "numbers")
	keys := slices.Sorted(maps.Keys(drawn))
	var source strings.Builder
	for _, k := range keys {
		text := strconv.FormatFloat(drawn[k], 'f', -1, 64)
		fmt.Fprintf(&source, "%s: %s\n", k, text)
	}
	return mustDocument(t, source.String()), keys
}

// drawValue draws a number to write.
func drawValue(t *rapid.T) float64 {
	return rapid.Float64Range(-magnitude, magnitude).Draw(t, "value")
}

// valueSpan is where the value text of key sits in a source made by
// randomDocument: the offsets of its first byte and of the newline
// after it.
func valueSpan(source, key string) (int, int) {
	line := strings.Index("\n"+source, "\n"+key+": ")
	start := line + len(key) + len(": ")
	return start, start + strings.IndexByte(source[start:], '\n')
}

// TestPropertyBytesOutsideTheNumberAreUntouched
//
//	tests: Document.WithNumber, Document.Bytes
//	behaviour: an edit rewrites the number's own bytes and leaves every byte before and after it
//	added: 2026-12-09
func TestPropertyBytesOutsideTheNumberAreUntouched(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		before := mustBytes(t, document)
		key := rapid.SampledFrom(keys).Draw(t, "key")
		value := drawValue(t)
		edited := mustWith(t, document, mustPath(t, key), value)
		after := mustBytes(t, edited)
		start, end := valueSpan(before, key)
		text := strconv.FormatFloat(value, 'f', -1, 64)
		if after[:start] != before[:start] {
			t.Fatalf("bytes before the number changed:\n%s\n%s", before, after)
		}
		if after[start:len(after)-len(before)+end] != text {
			t.Fatalf("the number is not %s:\n%s", text, after)
		}
		if after[len(after)-len(before)+end:] != before[end:] {
			t.Fatalf("bytes after the number changed:\n%s\n%s", before, after)
		}
	})
}

// TestPropertyNumberReadsBackWhatWasWritten
//
//	tests: Document.WithNumber, Document.Number
//	behaviour: a number written at a key reads back as exactly the value written
//	added: 2026-12-09
func TestPropertyNumberReadsBackWhatWasWritten(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		path := mustPath(t, rapid.SampledFrom(keys).Draw(t, "key"))
		value := drawValue(t)
		edited := mustWith(t, document, path, value)
		if got := mustNumber(t, edited, path); got != value {
			t.Fatalf("wrote %v, read %v", value, got)
		}
	})
}

// TestPropertyNewKeyReadsBackAndIsTheOnlyChange
//
//	tests: Document.WithNumber, Document.Has, Document.Changed
//	behaviour: a new key is added at the start, reads back its value and is the only changed path
//	added: 2026-12-09
func TestPropertyNewKeyReadsBackAndIsTheOnlyChange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		name := rapid.StringMatching(`[A-Z]{1,6}`).Draw(t, "name")
		path := mustPath(t, name)
		value := drawValue(t)
		edited := mustWith(t, document, path, value)
		if document.Has(path) || !edited.Has(path) {
			t.Fatalf("%s is in the original or missing from the copy", name)
		}
		if got := mustNumber(t, edited, path); got != value {
			t.Fatalf("wrote %v, read %v", value, got)
		}
		got, err := document.Changed(edited)
		if err != nil || !reflect.DeepEqual(got, words(name)) {
			t.Fatalf("Changed = %q, %v; keys %q", got, err, keys)
		}
		if !strings.HasPrefix(mustBytes(t, edited), name+": ") {
			t.Fatalf("%s is not at the start:\n%s", name, mustBytes(t, edited))
		}
	})
}

// TestPropertyChangedNamesExactlyTheEditedPath
//
//	tests: Document.Changed, Document.WithNumber
//	behaviour: an edit to a value is named by Changed, and an edit to the same value is named nowhere
//	added: 2026-12-09
func TestPropertyChangedNamesExactlyTheEditedPath(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		path := mustPath(t, rapid.SampledFrom(keys).Draw(t, "key"))
		current := mustNumber(t, document, path)
		value := drawValue(t)
		if rapid.Bool().Draw(t, "same") {
			value = current
		}
		edited := mustWith(t, document, path, value)
		got, err := document.Changed(edited)
		if err != nil {
			t.Fatalf("Changed: %v", err)
		}
		if value == current && len(got) != 0 {
			t.Fatalf("an equal value changed %q", got)
		}
		if value != current && !reflect.DeepEqual(got, words(path.String())) {
			t.Fatalf("Changed = %q, want %q", got, path)
		}
	})
}

// TestPropertyAValueSurvivesBeingWrittenAndReadAgain
//
//	tests: NewDocument, Document.Bytes, Document.WithNumber, Document.Number
//	behaviour: a value written at a key is read back from a document made again of the written bytes
//	added: 2026-12-09
func TestPropertyAValueSurvivesBeingWrittenAndReadAgain(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		path := mustPath(t, rapid.SampledFrom(keys).Draw(t, "key"))
		value := drawValue(t)
		written := mustBytes(t, mustWith(t, document, path, value))
		if got := mustNumber(t, mustDocument(t, written), path); got != value {
			t.Fatalf("wrote %v, read %v from\n%s", value, got, written)
		}
	})
}

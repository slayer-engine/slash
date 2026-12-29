package setdoc

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// minimumKeys is how many keys a document needs for one to stay unedited.
const minimumKeys = 2

// TestPropertyAnEditLeavesTheOriginalDocumentAsItWas
//
//	tests: Document.WithNumber, Document.Bytes
//	behaviour: after an edit, the document it was made from still gives the bytes it was read from
//	added: 2026-12-11
//	anti-test of: TestPropertyBytesOutsideTheNumberAreUntouched
func TestPropertyAnEditLeavesTheOriginalDocumentAsItWas(t *testing.T) {
	// A WithNumber that splices into the document's own bytes and gives
	// that document back passes the positive, which compares the edit
	// with a copy taken before it, and changes the original here.
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		before := mustBytes(t, document)
		path := mustPath(t, rapid.SampledFrom(keys).Draw(t, "key"))
		mustWith(t, document, path, drawValue(t))
		if after := mustBytes(t, document); after != before {
			t.Fatalf("the original changed:\n%s\n%s", before, after)
		}
	})
}

// TestPropertyAnotherKeyKeepsItsValue
//
//	tests: Document.WithNumber, Document.Number
//	behaviour: editing one key leaves every other key reading back as it did
//	added: 2026-12-11
//	anti-test of: TestPropertyNumberReadsBackWhatWasWritten
func TestPropertyAnotherKeyKeepsItsValue(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		if len(keys) < minimumKeys {
			t.Skip()
		}
		edited := rapid.SampledFrom(keys).Draw(t, "key")
		after := mustWith(t, document, mustPath(t, edited), drawValue(t))
		for _, key := range keys {
			if key == edited {
				continue
			}
			path := mustPath(t, key)
			if mustNumber(t, after, path) != mustNumber(t, document, path) {
				t.Fatalf("editing %s moved %s", edited, key)
			}
		}
	})
}

// TestPropertyAnExistingKeyIsEditedNotAddedAgain
//
//	tests: Document.WithNumber, Document.Number
//	behaviour: writing at a key already there changes its number and does not add a second line for it
//	added: 2026-12-11
//	anti-test of: TestPropertyNewKeyReadsBackAndIsTheOnlyChange
func TestPropertyAnExistingKeyIsEditedNotAddedAgain(t *testing.T) {
	// A WithNumber that always puts a new pair at the start passes the
	// positive, whose key is new, and writes a second line for this key.
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		key := rapid.SampledFrom(keys).Draw(t, "key")
		value := drawValue(t)
		edited := mustWith(t, document, mustPath(t, key), value)
		lines := strings.Count("\n"+mustBytes(t, edited), "\n"+key+": ")
		if lines != 1 || mustNumber(t, edited, mustPath(t, key)) != value {
			t.Fatalf("%s is on %d lines:\n%s", key, lines, mustBytes(t, edited))
		}
	})
}

// TestPropertyAnUntouchedDocumentHasNoChange
//
//	tests: Document.Changed, Document.Bytes
//	behaviour: a document compared with one read again from its own bytes has no changed path
//	added: 2026-12-11
//	anti-test of: TestPropertyChangedNamesExactlyTheEditedPath
func TestPropertyAnUntouchedDocumentHasNoChange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		document, _ := randomDocument(t)
		got, err := document.Changed(mustDocument(t, mustBytes(t, document)))
		if err != nil || len(got) != 0 {
			t.Fatalf("Changed = %q, %v", got, err)
		}
	})
}

// TestPropertyWritingTheCurrentValueLeavesTheBytes
//
//	tests: Document.WithNumber, Document.Bytes
//	behaviour: writing the number already at a key gives the bytes the document was read from
//	added: 2026-12-11
//	anti-test of: TestPropertyAValueSurvivesBeingWrittenAndReadAgain
func TestPropertyWritingTheCurrentValueLeavesTheBytes(t *testing.T) {
	// A WithNumber that re-spells every number it writes, with a
	// trailing space say, passes the positive, which reads the value
	// back, and changes the bytes here.
	rapid.Check(t, func(t *rapid.T) {
		document, keys := randomDocument(t)
		path := mustPath(t, rapid.SampledFrom(keys).Draw(t, "key"))
		if mustNumber(t, document, path) == 0 {
			t.Skip() // -0 reads back as 0 and is written as 0
		}
		edited := mustWith(t, document, path, mustNumber(t, document, path))
		if mustBytes(t, edited) != mustBytes(t, document) {
			t.Fatalf("writing the current value moved bytes:\n%s\n%s",
				mustBytes(t, document), mustBytes(t, edited))
		}
	})
}

package setdoc

import (
	"math"
	"slices"
	"testing"
)

// sequenceSource holds two numeric sequences and a comment to keep.
const sequenceSource = "at: [1, 2, 3] # keep\nup: [0, 1, 0]\n"

// seq is the change of one slot of the sequence at key to value.
func seq(t reporter, key string, index int, value float64) SequenceNumberChange {
	t.Helper()
	return SequenceNumberChange{Path: mustPath(t, key), Index: index, Value: value}
}

// TestSequenceNumbersReadsFiniteNumbers
//
//	tests: Document.SequenceNumbers
//	behaviour: a sequence of whole, fractional and negative numbers is read in order, an empty one as empty
//	added: 2026-12-11
func TestSequenceNumbersReadsFiniteNumbers(t *testing.T) {
	document := mustDocument(t, "a: [1, 2.5, -3]\nb: []\n")
	got, err := document.SequenceNumbers(mustPath(t, "a"))
	if err != nil || !slices.Equal(got, []float64{1, 2.5, -3}) {
		t.Fatalf("got %v and %v", got, err)
	}
	empty, err := document.SequenceNumbers(mustPath(t, "b"))
	if err != nil || len(empty) != 0 {
		t.Fatalf("got %v and %v", empty, err)
	}
}

// TestSequenceNumbersRefusesWhatIsNotFiniteNumbers
//
//	tests: Document.SequenceNumbers
//	behaviour: a missing path, a mapping, text, a bad tag, infinity and NaN are each refused with nil
//	added: 2026-12-11
//	anti-test of: TestSequenceNumbersReadsFiniteNumbers
func TestSequenceNumbersRefusesWhatIsNotFiniteNumbers(t *testing.T) {
	document := mustDocument(t, "m: {x: 1}\ns: [1, a]\nbad: [!!int abc]\nbig: [.inf]\nnan: [.nan]\n")
	for _, key := range []string{"nope", "m", "s", "bad", "big", "nan"} {
		got, err := document.SequenceNumbers(mustPath(t, key))
		refused(t, err)
		if got != nil {
			t.Fatalf("%s: a refusal must give nil, got %v", key, got)
		}
	}
}

// TestWithSequenceNumbersReplacesOnlyTheSlots
//
//	tests: Document.WithSequenceNumbers
//	behaviour: edits given out of order replace only their slots, keeping comments and the rest
//	added: 2026-12-11
func TestWithSequenceNumbersReplacesOnlyTheSlots(t *testing.T) {
	document := mustDocument(t, sequenceSource)
	got, err := document.WithSequenceNumbers([]SequenceNumberChange{
		seq(t, "at", 2, 9), seq(t, "up", 1, 0.5), seq(t, "at", 0, 7),
	})
	const want = "at: [7, 2, 9] # keep\nup: [0, 0.5, 0]\n"
	if err != nil || mustBytes(t, got) != want {
		t.Fatalf("got %v and %v", got, err)
	}
	if mustBytes(t, document) != sequenceSource {
		t.Fatalf("the original changed")
	}
}

// TestWithSequenceNumbersRefusesWhatItCannotAddress
//
//	tests: Document.WithSequenceNumbers
//	behaviour: no path, non-finite values, bad slots and slots not written as plain numbers are refused
//	added: 2026-12-11
//	anti-test of: TestWithSequenceNumbersReplacesOnlyTheSlots
func TestWithSequenceNumbersRefusesWhatItCannotAddress(t *testing.T) {
	plain := mustDocument(t, "l: [1, a]\nm: {x: 1}\nt: [!!int 3]\n")
	crossed := mustDocument(t, "l: [1]\rm: [2]\r")
	for _, c := range []struct {
		document *Document
		change   SequenceNumberChange
	}{
		{plain, SequenceNumberChange{Index: 0, Value: 1}},
		{plain, seq(t, "l", 0, math.NaN())},
		{plain, seq(t, "l", 0, math.Inf(1))},
		{plain, seq(t, "nope", 0, 1)},
		{plain, seq(t, "m", 0, 1)},
		{plain, seq(t, "l", -1, 1)},
		{plain, seq(t, "l", 2, 1)},
		{plain, seq(t, "l", 1, 1)},
		{plain, seq(t, "t", 0, 1)},
		{crossed, seq(t, "m", 0, 1)},
	} {
		got, err := c.document.WithSequenceNumbers([]SequenceNumberChange{c.change})
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %v", got)
		}
	}
}

// TestWithSequenceNumbersWithNoChangesKeepsTheBytes
//
//	tests: Document.WithSequenceNumbers
//	behaviour: an empty list of edits gives a document with the same bytes
//	added: 2026-12-11
func TestWithSequenceNumbersWithNoChangesKeepsTheBytes(t *testing.T) {
	document := mustDocument(t, sequenceSource)
	got, err := document.WithSequenceNumbers(nil)
	if err != nil || mustBytes(t, got) != sequenceSource {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestWithSequenceNumbersChangesTheBytesOfAnEdit
//
//	tests: Document.WithSequenceNumbers
//	behaviour: one slot edit gives bytes unlike the source's and leaves the source's as they were
//	added: 2026-12-11
//	anti-test of: TestWithSequenceNumbersWithNoChangesKeepsTheBytes
func TestWithSequenceNumbersChangesTheBytesOfAnEdit(t *testing.T) {
	// A WithSequenceNumbers that gives the document back unchanged
	// passes the positive, which asks for no edit, and fails here.
	document := mustDocument(t, sequenceSource)
	got, err := document.WithSequenceNumbers([]SequenceNumberChange{seq(t, "at", 1, 5)})
	if err != nil || mustBytes(t, got) != "at: [1, 5, 3] # keep\nup: [0, 1, 0]\n" {
		t.Fatalf("got %v and %v", got, err)
	}
	if mustBytes(t, document) != sequenceSource {
		t.Fatalf("the original changed")
	}
}

// TestWithSequenceNumbersAppliesTwoSlotsOfOneSequence
//
//	tests: Document.WithSequenceNumbers
//	behaviour: edits of two different slots of one sequence are both applied
//	added: 2026-12-11
func TestWithSequenceNumbersAppliesTwoSlotsOfOneSequence(t *testing.T) {
	document := mustDocument(t, sequenceSource)
	got, err := document.WithSequenceNumbers([]SequenceNumberChange{
		seq(t, "at", 0, 8), seq(t, "at", 1, 9),
	})
	if err != nil || mustBytes(t, got) != "at: [8, 9, 3] # keep\nup: [0, 1, 0]\n" {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestWithSequenceNumbersRefusesTwoEditsOfOneSlot
//
//	tests: Document.WithSequenceNumbers
//	behaviour: two edits that address the same slot are refused, since neither could win
//	added: 2026-12-11
//	anti-test of: TestWithSequenceNumbersAppliesTwoSlotsOfOneSequence
func TestWithSequenceNumbersRefusesTwoEditsOfOneSlot(t *testing.T) {
	// A WithSequenceNumbers where the last of two edits of one slot
	// wins passes the positive, whose slots differ, and gives a document
	// here.
	document := mustDocument(t, sequenceSource)
	got, err := document.WithSequenceNumbers([]SequenceNumberChange{
		seq(t, "at", 1, 5), seq(t, "at", 1, 6),
	})
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %v", got)
	}
}

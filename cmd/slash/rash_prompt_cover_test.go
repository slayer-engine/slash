package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/sets"
)

// claySource is a request source: the clay ball set as a document.
func claySource(t *testing.T) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("clay.set.yaml", sets.ClayBall())
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestInstructionCarriesTheSchemaTheKindsAndTheExamples
//
//	tests: instructionFor
//	behaviour: the instruction ends with the kinds, the schema and the plinth reply, after the golden set
//	added: 2026-12-11
//	anti-test of: TestRenderInstructionSeparatesWorldAndManufacturedGeometry
func TestInstructionCarriesTheSchemaTheKindsAndTheExamples(t *testing.T) {
	// An instruction that is only the rules passes the positive and has
	// none of these.
	instruction := instructionFor([]byte("THE-SCHEMA"),
		[]string{"kind-a", "kind-b"}, "THE-GOLDEN")
	last := -1
	for _, piece := range []string{"THE-GOLDEN", thingExample, wakeExample,
		"kind-a, kind-b", "THE-SCHEMA", plinthExample} {
		at := strings.Index(instruction, piece)
		if at <= last {
			t.Fatalf("%q is missing or out of order", piece)
		}
		last = at
	}
}

// TestRequestTextBuildsAroundAGivenThing
//
//	tests: requestText
//	behaviour: a request with words and a given stanza says the words and the stanza unchanged
//	added: 2026-12-11
func TestRequestTextBuildsAroundAGivenThing(t *testing.T) {
	text := requestText(request{words: "at dusk",
		given: map[string]any{"alfa": map[string]any{"kind": "alfa-hero"}}})
	wants(t, text, "Request: at dusk", "Given thing.", "alfa-hero")
	if strings.Contains(text, "around the given thing.") {
		t.Errorf("the empty-words line was said: %s", text)
	}
}

// TestRequestTextWithNoWordsAsksForASceneAroundTheThing
//
//	tests: requestText
//	behaviour: a request of no words asks for a scene built around the given thing
//	added: 2026-12-11
//	anti-test of: TestRequestTextBuildsAroundAGivenThing
func TestRequestTextWithNoWordsAsksForASceneAroundTheThing(t *testing.T) {
	// A text that always repeats the words passes the positive and says
	// an empty request here.
	text := requestText(request{given: map[string]any{"alfa": 1}})
	wants(t, text, "Request: build a scene around the given thing.")
}

// TestRetryTextGivesTheLastSetAndTheExactError
//
//	tests: retryText
//	behaviour: a retry repeats the request, the last set and the exact error it was refused with
//	added: 2026-12-11
func TestRetryTextGivesTheLastSetAndTheExactError(t *testing.T) {
	text := retryText(request{words: "at dusk"}, "LAST-SET", "THE-ERROR")
	wants(t, text, "Request: at dusk", "Your last set was:\nLAST-SET",
		"exactly:\nTHE-ERROR", "Answer again with one corrected set.")
}

// TestRetryTextHoldsNoEarlierSet
//
//	tests: retryText
//	behaviour: a retry holds the set and error it is given and none from an earlier retry
//	added: 2026-12-11
//	anti-test of: TestRetryTextGivesTheLastSetAndTheExactError
func TestRetryTextHoldsNoEarlierSet(t *testing.T) {
	// A retry that accumulates every earlier set passes the positive and
	// holds the first here.
	first := retryText(request{words: "at dusk"}, "FIRST-SET", "FIRST-ERROR")
	second := retryText(request{words: "at dusk"}, "SECOND-SET", "SECOND-ERROR")
	if strings.Contains(second, "FIRST") || !strings.Contains(first, "FIRST-SET") {
		t.Errorf("first:\n%s\nsecond:\n%s", first, second)
	}
}

// TestRequestTextForACountedAdditionAsksForJustTheNewGeometry
//
//	tests: requestText
//	behaviour: a counted addition to a source asks for only the new geometry
//	added: 2026-12-11
func TestRequestTextForACountedAdditionAsksForJustTheNewGeometry(t *testing.T) {
	text := requestText(request{words: "add two balls",
		source: claySource(t)})
	wants(t, text, "Source scene set (YAML)", "Propose just the requested new geometry")
	if strings.Contains(text, "complete replacement set") {
		t.Errorf("asked for a replacement: %s", text)
	}
}

// TestRequestTextForAnyOtherChangeAsksForACompleteReplacement
//
//	tests: requestText
//	behaviour: a change that adds no counted geometry asks for a complete replacement set
//	added: 2026-12-11
//	anti-test of: TestRequestTextForACountedAdditionAsksForJustTheNewGeometry
func TestRequestTextForAnyOtherChangeAsksForACompleteReplacement(t *testing.T) {
	// A text that always asks for just new geometry passes the positive
	// and fails this.
	text := requestText(request{words: "make the light warmer",
		source: claySource(t)})
	wants(t, text, "Propose a complete replacement set")
	if strings.Contains(text, "just the requested new geometry") {
		t.Errorf("asked for new geometry only: %s", text)
	}
}

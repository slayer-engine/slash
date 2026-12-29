package main

import (
	"strings"
	"testing"
)

// orcaStanza is a stanza as a taxa verb might give it.
const orcaStanza = "orca:\n  kind: orca\n  pose: spyhop\n"

// TestStanzaOnStandardInputIsKept
//
//	tests: parseRequest, asStanza
//	behaviour: a stanza piped in is kept as given, and the arguments stay as the words
//	added: 2026-12-09
func TestStanzaOnStandardInputIsKept(t *testing.T) {
	asked, err := parseRequest([]string{"off", "svalbard", "at", "dawn"},
		orcaStanza)
	if err != nil {
		t.Fatal(err)
	}
	if asked.words != "off svalbard at dawn" || asked.given == nil {
		t.Errorf("got %+v", asked)
	}
	if !holds(asked.given["orca"].(map[string]any),
		map[string]any{"pose": "spyhop"}) {
		t.Errorf("the stanza was changed: %v", asked.given)
	}
}

// TestPipedTextThatIsNotAStanzaIsRefusedWithTheHint
//
//	tests: parseRequest
//	behaviour: piped text that is not one YAML mapping is refused with the quote-or-pipe hint
//	added: 2026-12-09
//	anti-test of: TestStanzaOnStandardInputIsKept
func TestPipedTextThatIsNotAStanzaIsRefusedWithTheHint(t *testing.T) {
	// A parser that keeps any piped text as the given stanza passes the
	// positive and fails here.
	_, err := parseRequest([]string{"dawn"}, "just some words\n")
	if err == nil || !strings.Contains(err.Error(), "quote it") {
		t.Errorf("got %v, want the hint", err)
	}
}

// TestStanzaInOneQuotedArgumentIsKept
//
//	tests: parseRequest
//	behaviour: one argument that is a whole stanza is kept as the given stanza with no words
//	added: 2026-12-09
func TestStanzaInOneQuotedArgumentIsKept(t *testing.T) {
	asked, err := parseRequest([]string{orcaStanza}, "")
	if err != nil {
		t.Fatal(err)
	}
	if asked.words != "" || asked.given["orca"] == nil {
		t.Errorf("got %+v", asked)
	}
}

// TestAWordSplitStanzaIsRefusedWithTheHint
//
//	tests: parseRequest, looksLikeStanza
//	behaviour: a stanza broken into separate words is refused with both halves of the hint
//	added: 2026-12-09
//	anti-test of: TestStanzaInOneQuotedArgumentIsKept
func TestAWordSplitStanzaIsRefusedWithTheHint(t *testing.T) {
	// A parser that joins the arguments and passes them on as words
	// passes the positive and fails here.
	split := strings.Fields(orcaStanza)
	_, err := parseRequest(split, "")
	if err == nil || !strings.Contains(err.Error(), "quote it") ||
		!strings.Contains(err.Error(), "pipe it") {
		t.Errorf("got %v, want the hint", err)
	}
}

// TestWordsAreWords
//
//	tests: parseRequest
//	behaviour: plain words with no stanza marks come back as the words and no given stanza
//	added: 2026-12-09
func TestWordsAreWords(t *testing.T) {
	asked, err := parseRequest([]string{"a", "submarine", "at", "8", "knots"},
		"")
	if err != nil || asked.given != nil ||
		asked.words != "a submarine at 8 knots" {
		t.Errorf("got %+v, %v", asked, err)
	}
}

// TestWordsOpeningWithABraceThatDoesNotParseAreRefusedWithTheHint
//
//	tests: parseRequest, looksLikeStanza
//	behaviour: words that open a brace but are not a mapping look like a stanza and get the hint
//	added: 2026-12-11
//	anti-test of: TestWordsAreWords
func TestWordsOpeningWithABraceThatDoesNotParseAreRefusedWithTheHint(t *testing.T) {
	// A parser that takes every unparsed text as words passes the
	// positive and fails here.
	_, err := parseRequest([]string{"{orca", "kind"}, "")
	if err == nil || !strings.Contains(err.Error(), "quote it") {
		t.Errorf("got %v, want the hint", err)
	}
}

// TestGivenStanzaComparesTheThingNotTheText
//
//	tests: holdsGiven, asStanza, holds, eachMapping
//	behaviour: a set that holds the given thing in other text, with other number spelling, is accepted
//	added: 2026-12-09
func TestGivenStanzaComparesTheThingNotTheText(t *testing.T) {
	given, ok := asStanza("orca: {pose: spyhop, kind: orca, size: 7.0}")
	if !ok {
		t.Fatal("not a stanza")
	}
	set := map[string]any{"scene": map[string]any{"set": map[string]any{
		"things": map[string]any{"orca": map[string]any{
			"kind": "orca", "pose": "spyhop", "size": 7.0}}}}}
	if err := holdsGiven(set, given); err != nil {
		t.Errorf("the same thing in other text was refused: %v", err)
	}
}

// TestGivenStanzaThatChangedIsRefusedWithTheDifference
//
//	tests: holdsGiven, differences, inline, rendered
//	behaviour: a set that changed a given key is refused, and the refusal says what changed
//	added: 2026-12-09
//	anti-test of: TestGivenStanzaComparesTheThingNotTheText
func TestGivenStanzaThatChangedIsRefusedWithTheDifference(t *testing.T) {
	// A check that passes any set which has the same keys passes the
	// positive and fails here.
	given, _ := asStanza(orcaStanza)
	set := map[string]any{"things": map[string]any{
		"orca": map[string]any{"kind": "orca", "pose": "breach"}}}
	err := holdsGiven(set, given)
	if err == nil || !strings.Contains(err.Error(), "orca was given as") ||
		!strings.Contains(err.Error(), "breach") {
		t.Errorf("got %v, want the difference", err)
	}
}

// TestAnEngineeringQuestionIsRedirectedBeforeAnythingIsRead
//
//	tests: parseRequest
//	behaviour: a leading question about slayer is refused with the guide to read, even after please
//	added: 2026-12-11
func TestAnEngineeringQuestionIsRedirectedBeforeAnythingIsRead(t *testing.T) {
	_, err := parseRequest([]string{"Please,", "how", "does", "slayer's",
		"render", "queue", "work"}, "")
	failWith(t, err, "doc/azazel.md")
}

// TestAnEngineeringQuestionInsideSceneWordsIsKept
//
//	tests: parseRequest
//	behaviour: the same question words later in a scene request are kept as the scene's words
//	added: 2026-12-11
//	anti-test of: TestAnEngineeringQuestionIsRedirectedBeforeAnythingIsRead
func TestAnEngineeringQuestionInsideSceneWordsIsKept(t *testing.T) {
	// A check that looks for the question anywhere in the words passes
	// the positive and fails here.
	asked, err := parseRequest([]string{"an", "orca", "asks", "how", "does",
		"slayer's", "render", "queue", "work"}, "")
	if err != nil || asked.given != nil || !strings.HasPrefix(asked.words,
		"an orca asks") {
		t.Errorf("got %+v, %v", asked, err)
	}
}

// TestAStanzaWithAnInfiniteNumberIsNotAStanza
//
//	tests: asStanza, plainly
//	behaviour: a mapping holding an infinite number is not a stanza, as JSON cannot say it
//	added: 2026-12-11
func TestAStanzaWithAnInfiniteNumberIsNotAStanza(t *testing.T) {
	got, ok := asStanza("outer:\n  speed: .inf\n")
	if ok || got != nil {
		t.Errorf("got %v, %v", got, ok)
	}
}

// TestAStanzaWithTextKeysAtEveryDepthIsAStanzaWithPlainNumbers
//
//	tests: asStanza, plainly
//	behaviour: a nested mapping with text keys is a stanza and its numbers read as JSON numbers
//	added: 2026-12-11
//	anti-test of: TestAStanzaWithAnInfiniteNumberIsNotAStanza
func TestAStanzaWithTextKeysAtEveryDepthIsAStanzaWithPlainNumbers(t *testing.T) {
	// A reader that refuses every nested mapping passes the positive and
	// fails here.
	got, ok := asStanza("outer:\n  inner: 1\n")
	inner, _ := got["outer"].(map[string]any)
	if !ok || inner["inner"] != 1.0 {
		t.Errorf("got %v, %v", got, ok)
	}
}

// TestAGivenThingInsideAListIsFound
//
//	tests: holdsGiven, eachMapping
//	behaviour: a given thing held by a mapping inside a list of the set is found
//	added: 2026-12-11
func TestAGivenThingInsideAListIsFound(t *testing.T) {
	given, _ := asStanza(orcaStanza)
	set := map[string]any{"scene": []any{
		"a plain word",
		map[string]any{"orca": map[string]any{
			"kind": "orca", "pose": "spyhop"}}}}
	if err := holdsGiven(set, given); err != nil {
		t.Errorf("the thing inside the list was not found: %v", err)
	}
}

// TestAGivenThingMissingFromEveryListedMappingIsRefused
//
//	tests: holdsGiven, eachMapping
//	behaviour: a list whose mappings change the given thing is refused with the difference
//	added: 2026-12-11
//	anti-test of: TestAGivenThingInsideAListIsFound
func TestAGivenThingMissingFromEveryListedMappingIsRefused(t *testing.T) {
	// A search that stops at the first list passes the positive and fails
	// here, since nothing in this list holds the thing.
	given, _ := asStanza(orcaStanza)
	set := map[string]any{"scene": []any{
		map[string]any{"orca": map[string]any{
			"kind": "orca", "pose": "breach"}}}}
	failWith(t, holdsGiven(set, given), "must come back unchanged")
}

// TestAnEmptyGivenStanzaAsksNothingOfTheSet
//
//	tests: holdsGiven
//	behaviour: with nothing given, any set is accepted, even one that holds no mappings
//	added: 2026-12-11
func TestAnEmptyGivenStanzaAsksNothingOfTheSet(t *testing.T) {
	if err := holdsGiven(map[string]any{}, nil); err != nil {
		t.Errorf("got %v, want nothing", err)
	}
}

// TestAGivenThingThatNoMappingHasIsRefusedWithoutADifference
//
//	tests: holdsGiven
//	behaviour: a given thing the set lacks entirely is refused, and the refusal shows the given stanza
//	added: 2026-12-11
//	anti-test of: TestAnEmptyGivenStanzaAsksNothingOfTheSet
func TestAGivenThingThatNoMappingHasIsRefusedWithoutADifference(t *testing.T) {
	// A check that accepts every set passes the positive and fails here.
	given, _ := asStanza("manta:\n  kind: manta\n")
	err := holdsGiven(map[string]any{"things": map[string]any{}}, given)
	failWith(t, err, "manta")
	if strings.Contains(err.Error(), "was given as") {
		t.Errorf("a difference was named for a thing not present: %v", err)
	}
}

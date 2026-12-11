package main

import (
	"strings"
	"testing"
)

// orcaStanza is a stanza as a taxa verb might give it.
const orcaStanza = "orca:\n  kind: orca\n  pose: spyhop\n"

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

func TestStanzaInOneQuotedArgumentIsKept(t *testing.T) {
	asked, err := parseRequest([]string{orcaStanza}, "")
	if err != nil {
		t.Fatal(err)
	}
	if asked.words != "" || asked.given["orca"] == nil {
		t.Errorf("got %+v", asked)
	}
}

func TestWordsAreWords(t *testing.T) {
	asked, err := parseRequest([]string{"a", "submarine", "at", "8", "knots"},
		"")
	if err != nil || asked.given != nil ||
		asked.words != "a submarine at 8 knots" {
		t.Errorf("got %+v, %v", asked, err)
	}
}

func TestAWordSplitStanzaIsRefusedWithTheHint(t *testing.T) {
	split := strings.Fields(orcaStanza)
	_, err := parseRequest(split, "")
	if err == nil || !strings.Contains(err.Error(), "quote it") ||
		!strings.Contains(err.Error(), "pipe it") {
		t.Errorf("got %v, want the hint", err)
	}
}

func TestPipedTextThatIsNotAStanzaIsRefusedWithTheHint(t *testing.T) {
	_, err := parseRequest([]string{"dawn"}, "just some words\n")
	if err == nil || !strings.Contains(err.Error(), "quote it") {
		t.Errorf("got %v, want the hint", err)
	}
}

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

func TestGivenStanzaThatChangedIsRefusedWithTheDifference(t *testing.T) {
	given, _ := asStanza(orcaStanza)
	set := map[string]any{"things": map[string]any{
		"orca": map[string]any{"kind": "orca", "pose": "breach"}}}
	err := holdsGiven(set, given)
	if err == nil || !strings.Contains(err.Error(), "orca was given as") ||
		!strings.Contains(err.Error(), "breach") {
		t.Errorf("got %v, want the difference", err)
	}
}

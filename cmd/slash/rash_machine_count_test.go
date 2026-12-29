package main

import "testing"

// TestSpelledAndSignedCountsParseToTheirNumbers
//
//	tests: parseMachineCount
//	behaviour: digits, words, tens with units, and signs parse to the number they say
//	added: 2026-12-11
func TestSpelledAndSignedCountsParseToTheirNumbers(t *testing.T) {
	for raw, want := range map[string]int{
		"12":           12,
		"−4":           -4, // a typographic minus sign
		"seven":        7,
		"ninety":       90,
		"twenty three": 23,
		"forty-two":    42,
		"minus five":   -5,
		"negative ten": -10,
		"plus six":     6,
	} {
		got, ok := parseMachineCount(raw)
		if !ok || got != want {
			t.Errorf("%q: got %d, %v; want %d", raw, got, ok, want)
		}
	}
}

// TestUnsupportedCountsAreRefused
//
//	tests: parseMachineCount
//	behaviour: empty text, a bare sign, unknown words and a tens word plus a non-digit are refused
//	added: 2026-12-11
//	anti-test of: TestSpelledAndSignedCountsParseToTheirNumbers
func TestUnsupportedCountsAreRefused(t *testing.T) {
	// A parser that took the first number word it saw and ignored the rest
	// passes the number test and fails here.
	for _, raw := range []string{
		"", "minus", "plus", "many", "twenty zero", "twenty ten",
		"seven three", "banana three", "one two three",
	} {
		if got, ok := parseMachineCount(raw); ok || got != 0 {
			t.Errorf("%q: got %d, %v; want a refusal", raw, got, ok)
		}
	}
}

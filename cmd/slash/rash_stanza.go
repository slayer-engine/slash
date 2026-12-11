package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
	yaml "gopkg.in/yaml.v3"
)

// splitHint is what rash says to a stanza that came in as loose words.
const splitHint = "rash: that looks like a stanza broken into words; " +
	"quote it (rash \"$(taxa ...)\") or pipe it (taxa ... | rash WORDS)"

// request is what a person asked, with an optional source set and a
// constructor stanza that must come back unchanged.
type request struct {
	words  string
	given  map[string]any
	source *setdoc.Document
}

// parseRequest redirects engineering questions before interpreting scene input. Piped text
// must be a stanza. Arguments are words, unless they are one stanza,
// which is a quoted argument. Anything that looks like a stanza and does
// not parse as one is refused with the hint.
func parseRequest(args []string, piped string) (request, error) {
	words := strings.TrimSpace(strings.Join(args, " "))
	if err := engineeringQuestion(words); err != nil {
		return request{}, err
	}
	piped = strings.TrimSpace(piped)
	if piped != "" {
		given, ok := asStanza(piped)
		if !ok {
			return request{}, errors.New(splitHint)
		}
		return request{words: words, given: given}, nil
	}
	if given, ok := asStanza(words); ok {
		return request{given: given}, nil
	}
	if looksLikeStanza(words) {
		return request{}, errors.New(splitHint)
	}
	return request{words: words}, nil
}

// looksLikeStanza is whether text has the marks of YAML that says
// something is something: a colon and a space, or a brace.
func looksLikeStanza(text string) bool {
	return strings.Contains(text, ": ") || strings.HasSuffix(text, ":") ||
		strings.HasPrefix(text, "{")
}

// asStanza is text read as one YAML mapping, with its numbers made
// plain so that it compares with what a model's JSON says.
func asStanza(text string) (map[string]any, bool) {
	var read any
	if yaml.Unmarshal([]byte(text), &read) != nil {
		return nil, false
	}
	if _, isMapping := read.(map[string]any); !isMapping {
		return nil, false
	}
	plain, err := plainly(read)
	if err != nil {
		return nil, false
	}
	table, ok := plain.(map[string]any)
	return table, ok && len(table) > nothing
}

// plainly is value as JSON would read it back.
func plainly(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var plain any
	return plain, json.Unmarshal(raw, &plain)
}

// holdsGiven is nil when the set holds the given stanza unchanged: some
// mapping in it has every key of the stanza with the same value. Else it
// is the difference, for the model.
func holdsGiven(set, given map[string]any) error {
	if len(given) == nothing {
		return nil
	}
	closest := ""
	var found bool
	eachMapping(set, func(table map[string]any) {
		if holds(table, given) {
			found = true
		}
		if closest == "" {
			closest = differences(table, given)
		}
	})
	if found {
		return nil
	}
	return fmt.Errorf("the given thing must come back unchanged, and the "+
		"set does not hold it. Given:\n%s\n%s", rendered(given), closest)
}

// eachMapping calls each for every mapping in value, outermost first.
func eachMapping(value any, each func(map[string]any)) {
	switch held := value.(type) {
	case map[string]any:
		each(held)
		for _, inner := range held {
			eachMapping(inner, each)
		}
	case []any:
		for _, inner := range held {
			eachMapping(inner, each)
		}
	}
}

// holds is whether table has every key of given, with equal values.
func holds(table, given map[string]any) bool {
	for key, want := range given {
		if have, found := table[key]; !found ||
			!reflect.DeepEqual(have, want) {
			return false
		}
	}
	return true
}

// differences says which given keys a table that shares one of them has
// changed, or nothing when it shares none.
func differences(table, given map[string]any) string {
	var said []string
	for key, want := range given {
		have, found := table[key]
		if found && !reflect.DeepEqual(have, want) {
			said = append(said, fmt.Sprintf("%s was given as %s and the "+
				"set has %s", key, inline(want), inline(have)))
		}
	}
	return strings.Join(said, "\n")
}

// inline is a value as one line of JSON.
func inline(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

// rendered is a stanza as YAML.
func rendered(given map[string]any) string {
	raw, _ := yaml.Marshal(given)
	return strings.TrimRight(string(raw), "\n")
}

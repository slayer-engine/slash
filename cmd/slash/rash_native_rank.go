package main

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	nativeMaxClauses = 8
	nativeSetLimit   = 6
	nativeAssetLimit = 10
)

type nativeLoad struct {
	Words, MatchedClauses, Domains int
	High                           bool
}

type nativeShortlist struct {
	Evidence    []nativeEvidence
	Load        nativeLoad
	Clauses     []string
	Environment nativeEnvironmentNeed
}

type nativeHit struct {
	card  nativeEvidence
	score int
}

var nativeClauses = regexp.MustCompile(`(?i)[,;\n]+|\b(?:and|with|alongside|beside|behind|near|over|on|under|at|in)\b`)
var nativeGreeting = regexp.MustCompile(`(?i)^(?:hey|hi|hello)[, !]+\b`)

var nativeStopWords = strings.Fields("a an and art as at be by for from i in is it make me of on or please scene set show sketch that the this to use want with would you")

// shortlistNative ranks the same catalogue for every brief. Domain load is
// based on distinct evidenced clauses, before any model is invoked.
func shortlistNative(brief string, evidence []nativeEvidence) nativeShortlist {
	query := nativeSubjectWords(brief)
	corpus := make(map[string]int)
	for _, card := range evidence {
		for word := range nativeWords(strings.Join(append([]string{card.Name, card.Domain, card.ID, card.Summary}, card.Terms...), " ")) {
			corpus[word]++
		}
	}
	result := nativeShortlist{Environment: nativeEnvironmentFor(brief)}
	result.Load.Words = len(strings.Fields(brief))
	domains := map[string]bool{}
	chosen := map[string]bool{}
	counts := map[string]int{}
	add := func(card nativeEvidence) {
		kind, limit := "asset", nativeAssetLimit
		if card.Kind == nativeSet {
			if !result.Environment.fits(card.Environment) {
				return
			}
			kind, limit = nativeSet, nativeSetLimit
		}
		if !chosen[card.ID] && counts[kind] < limit {
			chosen[card.ID] = true
			counts[kind]++
			result.Evidence = append(result.Evidence, card)
		}
	}
	for _, clause := range nativeClauses.Split(query, nativeMaxClauses) {
		clause = strings.TrimSpace(clause)
		if len(nativeWords(clause)) == 0 {
			continue
		}
		result.Clauses = append(result.Clauses, clause)
		hits := rankNative(clause, evidence, corpus)
		if len(hits) > 0 {
			result.Load.MatchedClauses++
			first := hits[0].card
			domains[first.Kind+"/"+first.Domain] = true
			add(first)
		}
	}
	result.Load.Domains = len(domains)
	result.Load.High = result.Load.Words >= 30 ||
		result.Load.MatchedClauses >= 3 || (result.Load.MatchedClauses >= 2 && result.Load.Domains >= 2)
	groundedQuery := strings.Join(append([]string{query}, result.Environment.requirements()...), " ")
	for _, hit := range rankNative(groundedQuery, evidence, corpus) {
		add(hit.card)
	}
	// Every plan needs an environment. This is a real shipped scene,
	// included only as a last-resort shell when the brief has no such hit.
	if counts[nativeSet] == 0 {
		for _, card := range evidence {
			if card.ID == "shipped/clay-ball" {
				add(card)
				break
			}
		}
	}
	return result
}

// A conversational prefix such as "hey can you create" carries no subject
// evidence. Keep an actual can in the artist's subject.
func nativeSubjectWords(brief string) string {
	query := nativeGreeting.ReplaceAllString(strings.TrimSpace(brief), "")
	if prefix := sceneryOpening.FindString(strings.ToLower(query)); prefix != "" {
		query = query[len(prefix):]
	}
	return query
}

// rankNative orders local evidence by relevance to the request.
func rankNative(query string, evidence []nativeEvidence, corpus map[string]int) []nativeHit {
	var hits []nativeHit
	queryWords := nativeWords(query)
	for _, card := range evidence {
		title := nativeWords(card.Name)
		identifier := nativeWords(card.ID)
		detail := nativeWords(strings.Join(append([]string{card.Domain, card.Summary}, card.Terms...), " "))
		score := 0
		for word := range queryWords {
			weight := 1 + min(8, len(evidence)/max(1, corpus[word]))
			switch {
			case title[word] || identifier[word]:
				score += 4 * weight
			case detail[word]:
				score += weight
			}
		}
		if score != 0 {
			hits = append(hits, nativeHit{card, score})
		}
	}
	slices.SortFunc(hits, func(a, b nativeHit) int {
		if order := cmp.Compare(b.score, a.score); order != 0 {
			return order
		}
		return strings.Compare(a.card.ID, b.card.ID)
	})
	return hits
}

// nativeWords tokenizes evidence and queries into distinct normalized words.
func nativeWords(text string) map[string]bool {
	words := strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
	out := map[string]bool{}
	for _, word := range words {
		if len(word) > 4 && !strings.HasSuffix(word, "ss") {
			word = strings.TrimSuffix(word, "s")
		}
		if !slices.Contains(nativeStopWords, word) {
			out[word] = true
		}
	}
	return out
}

// chosenNativeAssets resolves selected identifiers against the offered evidence.
func chosenNativeAssets(evidence []nativeEvidence, ids ...string) ([]nativeEvidence, error) {
	byID := make(map[string]nativeEvidence, len(evidence))
	for _, card := range evidence {
		byID[card.ID] = card
	}
	var result []nativeEvidence
	for _, id := range ids {
		if card, found := byID[id]; found {
			result = append(result, card)
		} else {
			return nil, fmt.Errorf("native evidence %q was not offered", safeRashText(id, false))
		}
	}
	return result, nil
}

// nativeEvidenceTypes supports simple route receipts and test assertions.
func nativeEvidenceTypes(evidence []nativeEvidence) []string {
	types := map[string]bool{}
	for _, row := range evidence {
		types[row.Kind] = true
	}
	return slices.Sorted(maps.Keys(types))
}

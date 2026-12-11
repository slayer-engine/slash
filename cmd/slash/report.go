package main

import (
	"fmt"
	"strings"
)

// section is one source's answer to a which- command: where it came from
// and what it holds.
type section struct {
	label string
	items []string
}

// render is the sections as the which- commands print them: each label
// and "has", then its items one to a line with "- ". A section with no
// items says so. With no sections at all it is the line given.
func render(sections []section, nothingFound string) string {
	if len(sections) == nothing {
		return nothingFound + "\n"
	}
	var text strings.Builder
	for _, each := range sections {
		if len(each.items) == nothing {
			fmt.Fprintf(&text, "%s: matches, and names no kinds\n",
				each.label)
			continue
		}
		fmt.Fprintf(&text, "%s: has\n", each.label)
		for _, item := range each.items {
			fmt.Fprintf(&text, "- %s\n", item)
		}
	}
	return text.String()
}

// contains is whether text holds term, ignoring case.
func contains(text, term string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(term))
}

// matching is the names that hold term, ignoring case, in their order.
func matching(names []string, term string) []string {
	var found []string
	for _, name := range names {
		if contains(name, term) {
			found = append(found, name)
		}
	}
	return found
}

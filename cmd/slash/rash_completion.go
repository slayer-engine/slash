package main

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reeflective/readline"
)

var rashCatalogPhrases = []string{
	"gadget catalog", "list gadget families", "list all gadget specimens",
	"list radial engines", "planetary gearbox", "San Onofre", "nuclear power station",
}

var rashRefinePhrases = []string{
	keepWord, undoWord, redoWord, showWord, logWord, acceptWord, discardWord, "status", previewCommand, "queue preview",
	"render it", "what's in the scene?", "new sketch", "list gadgets", "what parts", "prompt",
	"show only ", "return to the assembled view", "describe voxel grids",
}

var rashDesignPhrases = []string{
	"design a new engine", "design a new three-cylinder inline engine", "design a new two-stage turbine",
}

// rashCompleter only looks at prompt state and packaged metadata. The reader
// still returns to the command loop only after the artist submits the line.
type rashCompleter struct {
	loop            *rashLoop
	choices         []gadgetSpecimen
	standaloneCloud bool
}

// complete builds contextual suggestions at the current editor cursor.
func (rash *rashCompleter) complete(line []rune, cursor int) readline.Completions {
	left, right := string(line[:cursor]), string(line[cursor:])
	// Readline v1.3 measures its replacement prefix in bytes on a rune-indexed
	// buffer. Keep any earlier non-ASCII text outside the replacement span.
	replace := left
	if last := strings.LastIndexFunc(left, func(r rune) bool { return r > unicode.MaxASCII }); last >= 0 {
		_, width := utf8.DecodeRuneInString(left[last:])
		replace = left[last+width:]
		if replace == "" {
			return readline.Completions{}
		}
	}
	prefix := strings.Join(strings.Fields(strings.ReplaceAll(left, "’", "'")), " ")
	last, _ := utf8.DecodeLastRuneInString(left)
	if prefix != "" && unicode.IsSpace(last) {
		prefix += " "
	}
	words := rash.words(prefix)
	matches := make([]readline.Completion, 0, len(words))
	seen := make(map[string]bool, len(words))
	lowerPrefix := strings.ToLower(prefix)
	for _, phrase := range words {
		key := strings.ToLower(phrase)
		if seen[key] || len(phrase) <= len(prefix)+len(right) ||
			!strings.HasPrefix(key, lowerPrefix) ||
			!strings.EqualFold(phrase[len(phrase)-len(right):], right) ||
			strings.IndexFunc(phrase, unicode.IsControl) >= 0 {
			continue
		}
		seen[key] = true
		middle := phrase[len(prefix) : len(phrase)-len(right)]
		if !utf8.ValidString(middle) {
			continue
		}
		matches = append(matches, readline.Completion{Value: replace + middle, Display: phrase})
	}
	result := readline.CompleteRaw(matches)
	result.PREFIX = replace
	return result
}

// words selects completion words for the active shell mode and input prefix.
func (rash *rashCompleter) words(prefix string) []string {
	if rash.standaloneCloud {
		return []string{"help", "what can I do here?", "tools", "tool", exitWord}
	}
	choices := rash.choices
	if loop := rash.loop; loop != nil {
		if loop.chooseEngine {
			return []string{"inline", "turbine"}
		}
		if loop.gadgetChoice != nil {
			var names []string
			for _, placement := range loop.gadgetChoice.options {
				names = append(names, placement.name)
			}
			return names
		}
		choices = loop.completionChoices
	}
	if prefix == "" {
		if len(choices) > 0 {
			ids := make([]string, 0, len(choices))
			for _, item := range choices {
				ids = append(ids, item.ID)
			}
			return ids
		}
		if rash.loop != nil {
			return []string{"help", "new sketch", "gadget catalog", "list turbines", "cameras", "show", "status", "render it", "undo", exitWord}
		}
		return []string{"help", "gadget catalog", "list turbines", "planetary gearbox", exitWord}
	}

	words := []string{"help", "what can I do here?", "tools", "tool", exitWord}
	words = append(words, rashCatalogPhrases...)
	words = append(words, rashDesignPhrases...)
	for _, phrase := range gadgetFamilyCommands {
		words = append(words, phrase)
	}
	if loop := rash.loop; loop != nil {
		words = append(words, rashRefinePhrases...)
		words = append(words, "cameras")
		if strings.HasPrefix(strings.ToLower(prefix), "cam") {
			names, _ := cameraNames(loop.session.Document().Bytes())
			for _, name := range names {
				words = append(words, "camera "+name)
			}
		}
		if !loop.awaitSketchSubject {
			loop.eachRefineExample(func(_ string, phrases ...string) {
				for _, phrase := range phrases {
					words = append(words, strings.TrimSuffix(phrase, "."))
				}
			})
		}
	}
	// Specimen names may follow an ordinary gadget opening or an explicit
	// request for a new sketch. Keep the exact spelling of the artist's prefix.
	const newSketchPrefix = "new sketch "
	stem := ""
	lower := strings.ToLower(prefix)
	if after, ok := strings.CutPrefix(lower, newSketchPrefix); ok && rash.loop != nil {
		stem = prefix[:len(newSketchPrefix)]
		lower = after
	}
	stem += prefix[len(stem) : len(stem)+len(gadgetSketchOpening.FindString(lower))]
	for _, subject := range []string{"planetary gearbox", "radial engine", "rotary engine",
		"reciprocating engine", "turbine", "San Onofre", "turbine generator"} {
		words = append(words, stem+subject)
	}
	if len(choices) == 0 {
		choices, _ = gadgetInventory.Specimens()
	}
	for _, item := range choices {
		words = append(words, stem+item.ID, stem+item.Title)
	}
	for alias, id := range gadgetModelNames {
		if slices.ContainsFunc(choices, func(item gadgetSpecimen) bool {
			return item.ID == id
		}) {
			words = append(words, stem+alias)
		}
	}
	return words
}

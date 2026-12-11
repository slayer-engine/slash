package main

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// The words slash reads in a PACKAGE.md: its name, the line of search
// terms and the opening of the summary paragraph.
const (
	packageFile   = "PACKAGE.md"
	termsMarker   = "rg search terms:"
	summaryMarker = "**What it is.**"
	titleMarker   = "# "
)

// The lines slash says about a directory's docs.
const (
	commentPrefix = "# "
	gapLine       = "# no PACKAGE.md here"
	noSummaryLine = "# PACKAGE.md has no What it is. paragraph"
)

// wrapWidth is the columns a note is wrapped to, its "# " included.
const wrapWidth = 76

// document is what slash reads of a PACKAGE.md: its title, its line of
// search terms and its What it is paragraph, each as one line of text.
type document struct{ title, terms, summary string }

// readDocument is the PACKAGE.md in dir, or why it cannot be read.
func readDocument(root, dir string) (document, error) {
	raw, err := readPackage(root, dir)
	if err != nil {
		return document{}, err
	}
	return parseDocument(string(raw)), nil
}

// parseDocument reads the title, the search terms and the summary out of
// the text of a PACKAGE.md. A part the text lacks is empty.
func parseDocument(text string) document {
	lines := strings.Split(text, "\n")
	made := document{terms: paragraph(lines, termsMarker),
		summary: paragraph(lines, summaryMarker)}
	for _, line := range lines {
		if title, found := strings.CutPrefix(line, titleMarker); found {
			made.title = strings.TrimSpace(title)
			break
		}
	}
	return made
}

// paragraph is the words after marker on the first line that begins with
// it, and on the lines that follow it up to a blank one, as one line of
// text. It is empty when no line begins with the marker.
func paragraph(lines []string, marker string) string {
	for place, line := range lines {
		rest, found := strings.CutPrefix(strings.TrimSpace(line), marker)
		if !found {
			continue
		}
		words := strings.Fields(rest)
		for _, next := range lines[place+1:] {
			if strings.TrimSpace(next) == "" {
				break
			}
			words = append(words, strings.Fields(next)...)
		}
		return strings.Join(words, " ")
	}
	return ""
}

// comment is text wrapped as "# " lines, none past wrapWidth columns
// unless a single word is longer.
func comment(text string) string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		wide := utf8.RuneCountInString(commentPrefix + line + " " + word)
		if line != "" && wide > wrapWidth {
			lines = append(lines, commentPrefix+line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return strings.Join(append(lines, commentPrefix+line), "\n")
}

// notice is what slash says on entering dir: its What it is paragraph as
// "# " lines; "# no PACKAGE.md here" when it holds Go files and no
// PACKAGE.md; and nothing for a directory with neither.
func notice(root, dir string) string {
	doc, err := readDocument(root, dir)
	switch {
	case err == nil && doc.summary == "":
		return noSummaryLine
	case err == nil:
		return comment(doc.summary)
	case hasGoFiles(dir):
		return gapLine
	}
	return ""
}

// hasGoFiles is whether dir itself holds a file whose name ends in .go.
func hasGoFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			return true
		}
	}
	return false
}

// readPackage reads the package file in a directory, if it is in the checkout.
func readPackage(root, dir string) ([]byte, error) {
	path := filepath.Join(dir, packageFile)
	if !withinCheckout(root, path) {
		return nil, os.ErrPermission
	}
	return os.ReadFile(path)
}

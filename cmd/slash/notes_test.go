package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// sampleDocument is a PACKAGE.md whose terms and summary run over lines.
const sampleDocument = `# set

rg search terms: set file, scene yaml,
read a set, schema v1

**What it is.** The scene language. It reads a set file
and hands each part to the package responsible.

**Where it sits.** Elsewhere.
`

// TestParseDocument
//
//	tests: parseDocument
//	behaviour: the title is read, and the terms and summary whole across lines
//	added: 2026-12-09
func TestParseDocument(t *testing.T) {
	got := parseDocument(sampleDocument)
	want := document{title: "set",
		terms: "set file, scene yaml, read a set, schema v1",
		summary: "The scene language. It reads a set file and hands " +
			"each part to the package responsible."}
	if got != want {
		t.Fatalf("parseDocument = %+v; want %+v", got, want)
	}
}

// TestParseDocumentLacking
//
//	tests: parseDocument
//	behaviour: a text with no title, terms or summary gives an empty document
//	added: 2026-12-09
//	anti-test of: TestParseDocument
func TestParseDocumentLacking(t *testing.T) {
	if got := parseDocument("just words\n"); got != (document{}) {
		t.Fatalf("parseDocument = %+v; want none", got)
	}
}

// TestCommentWraps
//
//	tests: comment
//	behaviour: wrapped text is all comment lines, none over the width, with no word lost
//	added: 2026-12-09
func TestCommentWraps(t *testing.T) {
	text := strings.Repeat("manufacture makes objects from constructors ", 9)
	made := comment(text)
	for _, line := range strings.Split(made, "\n") {
		if !strings.HasPrefix(line, commentPrefix) {
			t.Errorf("line %q is not a comment", line)
		}
		if utf8.RuneCountInString(line) > wrapWidth {
			t.Errorf("line %q is over %d columns", line, wrapWidth)
		}
	}
	got := strings.Fields(strings.ReplaceAll(made, commentPrefix, ""))
	if len(got) != len(strings.Fields(text)) {
		t.Errorf("wrapping changed the words: %d, want %d", len(got),
			len(strings.Fields(text)))
	}
}

// TestNotice
//
//	tests: notice
//	behaviour: a folder says its paragraph, or the no-summary line, or the gap, or nothing
//	added: 2026-12-09
func TestNotice(t *testing.T) {
	root := t.TempDir()
	put(t, root, "docs/PACKAGE.md", "# docs\n\n**What it is.** Words.\n")
	put(t, root, "bare/PACKAGE.md", "# bare\n\nrg search terms: x\n")
	put(t, root, "gap/gap.go", "package gap\n")
	put(t, root, "empty/notes.txt", "not code\n")
	for dir, want := range map[string]string{
		"docs":  "# Words.",
		"bare":  noSummaryLine,
		"gap":   gapLine,
		"empty": "",
	} {
		if got := notice(root, root+"/"+dir); got != want {
			t.Errorf("notice(%s) = %q; want %q", dir, got, want)
		}
	}
}

// TestNoticeGapIsOnlyGoFiles
//
//	tests: notice, hasGoFiles
//	behaviour: a folder that holds only folders is not a gap
//	added: 2026-12-09
//	anti-test of: TestNotice
func TestNoticeGapIsOnlyGoFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, "parent/child/child.go", "package child\n")
	if got := notice(root, root+"/parent"); got != "" {
		t.Fatalf("notice(parent) = %q; want nothing", got)
	}
}

// TestCommentDoesNotSplitAnOverwideWord
//
//	tests: comment
//	behaviour: a single word wider than the wrap stays whole on a line of its own
//	added: 2026-12-09
//	anti-test of: TestCommentWraps
func TestCommentDoesNotSplitAnOverwideWord(t *testing.T) {
	word := strings.Repeat("字", wrapWidth)
	want := "# first\n# " + word + "\n# last"
	if got := comment("first " + word + " last"); got != want {
		t.Fatalf("comment = %q, want %q", got, want)
	}
}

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

// TestParseDocument reads the title, and the terms and summary whole.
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

// TestParseDocumentLacking: a text with no such parts gives none.
func TestParseDocumentLacking(t *testing.T) {
	if got := parseDocument("just words\n"); got != (document{}) {
		t.Fatalf("parseDocument = %+v; want none", got)
	}
}

// TestCommentWraps: every line is a comment, none is over the width, and
// no word is lost.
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

// TestNotice says the paragraph, the gap and nothing.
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

// TestNoticeGapIsOnlyGoFiles: a folder of folders is not a gap.
func TestNoticeGapIsOnlyGoFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, "parent/child/child.go", "package child\n")
	if got := notice(root, root+"/parent"); got != "" {
		t.Fatalf("notice(parent) = %q; want nothing", got)
	}
}

func TestCommentDoesNotSplitAnOverwideWord(t *testing.T) {
	word := strings.Repeat("字", wrapWidth)
	want := "# first\n# " + word + "\n# last"
	if got := comment("first " + word + " last"); got != want {
		t.Fatalf("comment = %q, want %q", got, want)
	}
}

package setdoc

import (
	"slices"
	"strings"
	"testing"
)

// TestWithTextKeepsOtherAuthoredBytes
//
//	tests: Document.WithText, Document.Changed
//	behaviour: plain, quoted and absent text is set with every other authored byte kept
//	added: 2026-12-09
func TestWithTextKeepsOtherAuthoredBytes(t *testing.T) {
	for _, form := range []struct{ label, source, changed string }{
		{"plain", "gadget: {file: parts.yaml, component: assembled} # keep\n", "gadget: {file: parts.yaml, component: \"exploded\"} # keep\n"},
		{"quoted", "gadget:\n  file: parts.yaml\n  component: 'assembled' # keep\n", "gadget:\n  file: parts.yaml\n  component: \"exploded\" # keep\n"},
		{"implicit", "gadget: {file: parts.yaml} # keep\n", "gadget: {component: \"exploded\", file: parts.yaml} # keep\n"},
	} {
		t.Run(form.label, func(t *testing.T) {
			before, err := NewDocument("source.set.yaml", []byte(form.source))
			if err != nil {
				t.Fatal(err)
			}
			path, err := NewPath("gadget", "component")
			if err != nil {
				t.Fatal(err)
			}
			after, err := before.WithText(path, "exploded")
			if err != nil {
				t.Fatal(err)
			}
			changed, err := before.Changed(after)
			if err != nil || string(after.Bytes()) != form.changed || string(before.Bytes()) != form.source ||
				!slices.Equal(changed, []string{"gadget.component"}) {
				t.Fatalf("wrong edit %q, %v: %v", after.Bytes(), changed, err)
			}
		})
	}
}

// TestWithTextRefusesWhatItCannotPlace
//
//	tests: Document.WithText
//	behaviour: anchored, multi-line, folded and uncountable-line text is refused, with nil given back
//	added: 2026-12-11
//	anti-test of: TestWithTextKeepsOtherAuthoredBytes
func TestWithTextRefusesWhatItCannotPlace(t *testing.T) {
	for _, source := range []string{
		"a: &x old\n",
		"a: \"one\\ntwo\"\n",
		"a: >-\n  old\n",
		"z: 1\rb: old\r",
	} {
		keys := words("a")
		if strings.HasPrefix(source, "z:") {
			keys = words("b")
		}
		got, err := mustDocument(t, source).WithText(mustPath(t, keys...), "new")
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %v", got)
		}
	}
}

// TestTextReadsAStringScalar
//
//	tests: Document.Text
//	behaviour: a string scalar is read as its text, with true beside it
//	added: 2026-12-11
func TestTextReadsAStringScalar(t *testing.T) {
	got, ok := mustDocument(t, blockSource).Text(mustPath(t, "name"))
	if !ok || got != "ember" {
		t.Fatalf("got %q and %v", got, ok)
	}
}

// TestTextRefusesWhatIsNotAString
//
//	tests: Document.Text
//	behaviour: a number, a mapping and a missing key give no text and false
//	added: 2026-12-11
//	anti-test of: TestTextReadsAStringScalar
func TestTextRefusesWhatIsNotAString(t *testing.T) {
	document := mustDocument(t, blockSource)
	for _, keys := range [][]string{words("zeta"), words("body"), words("nope")} {
		got, ok := document.Text(mustPath(t, keys...))
		if ok || got != "" {
			t.Fatalf("%v gave %q and %v", keys, got, ok)
		}
	}
}

// TestWithTextReplacesADoubleQuotedValue
//
//	tests: Document.WithText
//	behaviour: a double-quoted string is replaced in its own quotes, and the rest of the line stays
//	added: 2026-12-11
func TestWithTextReplacesADoubleQuotedValue(t *testing.T) {
	document := mustDocument(t, "a: \"old\" # keep\n")
	got, err := document.WithText(mustPath(t, "a"), "new")
	if err != nil || string(got.Bytes()) != "a: \"new\" # keep\n" {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestWithTextRefusesAValueThatIsNotText
//
//	tests: Document.WithText
//	behaviour: a number is not direct text, so setting text over it is refused
//	added: 2026-12-11
//	anti-test of: TestWithTextReplacesADoubleQuotedValue
func TestWithTextRefusesAValueThatIsNotText(t *testing.T) {
	got, err := mustDocument(t, "a: 1\n").WithText(mustPath(t, "a"), "new")
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %v", got)
	}
}

// TestWithTextOfTheSameTextIsTheSameDocument
//
//	tests: Document.WithText
//	behaviour: setting the text a key already holds gives back the very same document
//	added: 2026-12-11
func TestWithTextOfTheSameTextIsTheSameDocument(t *testing.T) {
	document := mustDocument(t, blockSource)
	got, err := document.WithText(mustPath(t, "name"), "ember")
	if err != nil || got != document {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestWithTextOfOtherTextIsAnotherDocument
//
//	tests: Document.WithText
//	behaviour: setting other text gives a new document and leaves the first as it was
//	added: 2026-12-11
//	anti-test of: TestWithTextOfTheSameTextIsTheSameDocument
func TestWithTextOfOtherTextIsAnotherDocument(t *testing.T) {
	document := mustDocument(t, blockSource)
	got, err := document.WithText(mustPath(t, "name"), "other")
	if err != nil || got == document || mustBytes(t, document) != blockSource {
		t.Fatalf("got %v and %v", got, err)
	}
}

// TestWithTextRefusesAParentThatIsNotAMapping
//
//	tests: Document.WithText
//	behaviour: text cannot be set below a scalar or below a key the file lacks
//	added: 2026-12-11
func TestWithTextRefusesAParentThatIsNotAMapping(t *testing.T) {
	document := mustDocument(t, blockSource)
	for _, keys := range [][]string{words("name", "deep"), words("nope", "x")} {
		got, err := document.WithText(mustPath(t, keys...), "new")
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %v", got)
		}
	}
}

// TestWithTextAddsToAMappingThatIsThere
//
//	tests: Document.WithText
//	behaviour: text set under an existing mapping is added at its start and reads back
//	added: 2026-12-11
//	anti-test of: TestWithTextRefusesAParentThatIsNotAMapping
func TestWithTextAddsToAMappingThatIsThere(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "body", "label")
	got, err := document.WithText(path, "tall")
	if err != nil {
		t.Fatalf("WithText: %v", err)
	}
	text, ok := got.Text(path)
	if !ok || text != "tall" || !strings.Contains(mustBytes(t, got), "label: \"tall\"\n  mass: 70") {
		t.Fatalf("got %q, %v:\n%s", text, ok, mustBytes(t, got))
	}
}

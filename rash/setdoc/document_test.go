package setdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"math"
	"reflect"
	"strings"
	"testing"
)

// flowSource is a set file written JSON-style, in flow form.
const flowSource = `{"name": "ember", ` +
	`"body": {"height": 1.7, "mass": 70}}` + "\n"

// blockSource is a block-style set file with comments and a key order
// that is not alphabetical, at both levels.
const blockSource = `# set for the ember scene
name: ember # the scene name
zeta: 3
body:
  # mass in kilograms
  mass: 70
  height: 1.7 # metres
alpha: 1
`

// jsonSource is pretty-printed JSON, the shape of a real scene, with an
// empty object.
const jsonSource = `{
    "name": "ember",
    "body": {
        "mass": 70,
        "height": 1.7
    },
    "scales": {}
}
`

// aliasSource shares one mapping between two keys by an anchor, and
// has a number nothing shares.
const aliasSource = "base: &b\n  x: 1\ncopy: *b\nother: 3\n"

// taller is the edit used on the block document's height.
const taller = 1.85

// longSourceFill is how many characters of comment make a source longer
// than any prefix of a kilobyte or two that a lazy hash might read.
const longSourceFill = 4096

// tinyNumber is a number so near zero that a general float format
// writes it with an exponent.
const tinyNumber = 1e-7

// sources is the documents whose bytes must come back as they were
// read, one of each layout.
func sources() []string {
	return []string{flowSource, blockSource, jsonSource, "a: 1\r\nb: 2\r\n"}
}

// addedPaths is the paths of keys the pretty JSON document does not
// have: at the top, in a full object and in an empty one.
func addedPaths() [][]string {
	return [][]string{words("omega"), words("body", "depth"),
		words("scales", "depth")}
}

// reporter is what the helpers need of a test; a testing.T and a
// rapid.T both have it.
type reporter interface {
	Helper()
	Fatalf(format string, args ...any)
}

// words gives its arguments as a slice, so a test can name a list of
// keys without a literal inside a call.
func words(x ...string) []string {
	return x
}

// nonFinite is the three values that are not finite numbers.
func nonFinite() []float64 {
	return []float64{math.NaN(), math.Inf(1), math.Inf(-1)}
}

// mustPath makes a path or stops the test.
func mustPath(t reporter, keys ...string) *Path {
	t.Helper()
	path, err := NewPath(keys...)
	if err != nil {
		t.Fatalf("NewPath(%v): %v", keys, err)
	}
	return path
}

// mustDocument reads source as a set file or stops the test.
func mustDocument(t reporter, source string) *Document {
	t.Helper()
	document, err := NewDocument("test.yaml", []byte(source))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	return document
}

// mustBytes is the document's bytes as a string.
func mustBytes(t reporter, document *Document) string {
	t.Helper()
	return string(document.Bytes())
}

// mustWith edits a number or stops the test.
func mustWith(
	t reporter, document *Document, path *Path, value float64,
) *Document {
	t.Helper()
	edited, err := document.WithNumber(path, value)
	if err != nil {
		t.Fatalf("WithNumber(%s, %v): %v", path, value, err)
	}
	return edited
}

// mustNumber reads a number or stops the test.
func mustNumber(t reporter, document *Document, path *Path) float64 {
	t.Helper()
	got, err := document.Number(path)
	if err != nil {
		t.Fatalf("Number(%s): %v", path, err)
	}
	return got
}

// refused stops the test unless err is a refusal from this package.
func refused(t reporter, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("a refusal was expected")
	}
	if !strings.HasPrefix(err.Error(), "rash/setdoc: ") {
		t.Fatalf("refusal %q lacks the package prefix", err)
	}
}

// refuseSource stops the test unless NewDocument refuses source and
// gives back nil.
func refuseSource(t *testing.T, source string) {
	t.Helper()
	document, err := NewDocument("bad.yaml", []byte(source))
	refused(t, err)
	if document != nil {
		t.Fatalf("a refusal must give nil, got %v", document)
	}
	if !strings.Contains(err.Error(), "bad.yaml") {
		t.Fatalf("refusal %q does not name the file", err)
	}
}

// changedBetween is Changed between two sources, or stops the test.
func changedBetween(t *testing.T, before, after string) []string {
	t.Helper()
	got, err := mustDocument(t, before).Changed(mustDocument(t, after))
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	return got
}

// expectPaths stops the test unless got is exactly want.
func expectPaths(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changed paths %q, want %q", got, want)
	}
}

// expectEdit stops the test unless writing value at keys in source
// gives the bytes want.
func expectEdit(
	t *testing.T, source string, value float64, want string, keys ...string,
) {
	t.Helper()
	edited := mustWith(t, mustDocument(t, source), mustPath(t, keys...), value)
	if got := mustBytes(t, edited); got != want {
		t.Fatalf("Bytes =\n%s\nwant\n%s", got, want)
	}
}

// expectOnly stops the test unless after is before with old, found
// inside marker, replaced by replacement and nothing else changed.
func expectOnly(t *testing.T, before, after, marker, old, replacement string) {
	t.Helper()
	start := strings.Index(before, marker) + strings.Index(marker, old)
	want := before[:start] + replacement + before[start+len(old):]
	if after != want {
		t.Fatalf("after =\n%s\nwant\n%s", after, want)
	}
}

// validJSON says whether source is one JSON value.
func validJSON(source string) bool {
	var value any
	return json.Unmarshal([]byte(source), &value) == nil
}

// refuseEdit stops the test unless writing value at keys in source is
// refused, with nil given back and the placement named.
func refuseEdit(t *testing.T, source string, value float64, keys ...string) {
	t.Helper()
	document := mustDocument(t, source)
	got, err := document.WithNumber(mustPath(t, keys...), value)
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %v", got)
	}
	if !strings.Contains(err.Error(), "without disturbing it") {
		t.Fatalf("refusal %q does not say it could not be placed", err)
	}
}

// TestNewPathStringIsDotted
//
//	tests: NewPath, Path.String
//	behaviour: a path of two keys prints with a dot between them
//	added: 2026-12-09
func TestNewPathStringIsDotted(t *testing.T) {
	path := mustPath(t, "body", "height")
	if path.String() != "body.height" {
		t.Fatalf("String = %q", path.String())
	}
}

// TestNewPathStringDiffersByKey
//
//	tests: NewPath, Path.String
//	behaviour: a path with another last key prints differently
//	added: 2026-12-09
//	anti-test of: TestNewPathStringIsDotted
func TestNewPathStringDiffersByKey(t *testing.T) {
	if mustPath(t, "body", "mass").String() == "body.height" {
		t.Fatalf("different keys gave the same string")
	}
}

// TestNewPathRefusesNoKeys
//
//	tests: NewPath
//	behaviour: a path with no key is refused and nil is given back
//	added: 2026-12-09
func TestNewPathRefusesNoKeys(t *testing.T) {
	path, err := NewPath()
	refused(t, err)
	if path != nil {
		t.Fatalf("a refusal must give nil, got %v", path)
	}
}

// TestNewPathAcceptsOneKey
//
//	tests: NewPath, Path.String
//	behaviour: one key is enough to make a path
//	added: 2026-12-09
//	anti-test of: TestNewPathRefusesNoKeys
func TestNewPathAcceptsOneKey(t *testing.T) {
	if mustPath(t, "a").String() != "a" {
		t.Fatalf("one key is a path")
	}
}

// TestNewPathRefusesEmptyKey
//
//	tests: NewPath
//	behaviour: a path with an empty key among others is refused and nil is given back
//	added: 2026-12-09
func TestNewPathRefusesEmptyKey(t *testing.T) {
	path, err := NewPath("body", "")
	refused(t, err)
	if path != nil {
		t.Fatalf("a refusal must give nil, got %v", path)
	}
}

// TestNewPathAcceptsSeveralKeys
//
//	tests: NewPath, Path.String
//	behaviour: three keys that are all text make a path that prints all three
//	added: 2026-12-11
//	anti-test of: TestNewPathRefusesEmptyKey
func TestNewPathAcceptsSeveralKeys(t *testing.T) {
	if mustPath(t, "a", "b", "c").String() != "a.b.c" {
		t.Fatalf("three keys are a path")
	}
}

// TestNewDocumentReadsFlowAndBlock
//
//	tests: NewDocument, Document.Has
//	behaviour: a flow-style and a block-style mapping are both read and hold their nested key
//	added: 2026-12-09
func TestNewDocumentReadsFlowAndBlock(t *testing.T) {
	flow := mustDocument(t, flowSource)
	block := mustDocument(t, blockSource)
	if !flow.Has(mustPath(t, "body", "mass")) {
		t.Fatalf("flow document lost body.mass")
	}
	if !block.Has(mustPath(t, "body", "mass")) {
		t.Fatalf("block document lost body.mass")
	}
}

// TestNewDocumentRefusesWhatIsNotOneMapping
//
//	tests: NewDocument
//	behaviour: text that is not YAML, empty, only a comment, a list or a bare word is refused
//	added: 2026-12-11
//	anti-test of: TestNewDocumentReadsFlowAndBlock
func TestNewDocumentRefusesWhatIsNotOneMapping(t *testing.T) {
	for _, source := range []string{"a: [1, 2\n", "", "# only a comment\n",
		"- a\n- b\n", "just words\n"} {
		refuseSource(t, source)
	}
}

// TestNewDocumentAcceptsLeadingMarker
//
//	tests: NewDocument, Document.Has
//	behaviour: a leading document marker still makes one document
//	added: 2026-12-09
func TestNewDocumentAcceptsLeadingMarker(t *testing.T) {
	document := mustDocument(t, "---\na: 1\n")
	if !document.Has(mustPath(t, "a")) {
		t.Fatalf("a leading marker is still one document")
	}
}

// TestNewDocumentRefusesTwoDocuments
//
//	tests: NewDocument
//	behaviour: a second document after a marker is refused, naming the file
//	added: 2026-12-09
//	anti-test of: TestNewDocumentAcceptsLeadingMarker
func TestNewDocumentRefusesTwoDocuments(t *testing.T) {
	refuseSource(t, "a: 1\n---\nb: 2\n")
}

// TestNameIsTheNameGiven
//
//	tests: NewDocument, Document.Name
//	behaviour: the document's name is the name it was read under
//	added: 2026-12-09
func TestNameIsTheNameGiven(t *testing.T) {
	document, err := NewDocument("one.yaml", []byte(flowSource))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	if document.Name() != "one.yaml" {
		t.Fatalf("Name = %q", document.Name())
	}
}

// TestNameDiffersWithGivenName
//
//	tests: NewDocument, Document.Name
//	behaviour: a document read under another name does not report the first name
//	added: 2026-12-09
//	anti-test of: TestNameIsTheNameGiven
func TestNameDiffersWithGivenName(t *testing.T) {
	document, err := NewDocument("two.yaml", []byte(flowSource))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	if document.Name() == "one.yaml" {
		t.Fatalf("Name ignored the name given")
	}
}

// TestBytesAreTheBytesItWasReadFrom
//
//	tests: NewDocument, Document.Bytes
//	behaviour: flow, block, JSON and carriage-return sources come back byte for byte
//	added: 2026-12-09
func TestBytesAreTheBytesItWasReadFrom(t *testing.T) {
	for _, source := range sources() {
		got := mustBytes(t, mustDocument(t, source))
		if got != source {
			t.Fatalf("Bytes = %q, want %q", got, source)
		}
	}
}

// TestBytesDiffersAfterEdit
//
//	tests: Document.Bytes, Document.WithNumber
//	behaviour: an edited document gives bytes unlike the ones it was read from, with the edit in them
//	added: 2026-12-09
//	anti-test of: TestBytesAreTheBytesItWasReadFrom
func TestBytesDiffersAfterEdit(t *testing.T) {
	// A Bytes that always gives the bytes a chain of edits began with
	// passes the positive, which reads documents and edits none, and
	// gives the flow source back here.
	edited := mustWith(t, mustDocument(t, flowSource), mustPath(t, "body", "mass"), 71)
	if got := mustBytes(t, edited); got == flowSource || !strings.Contains(got, `"mass": 71`) {
		t.Fatalf("Bytes = %q after an edit", got)
	}
}

// TestBytesGiveACopy
//
//	tests: Document.Bytes
//	behaviour: changing the bytes given leaves the document's own bytes as they were
//	added: 2026-12-09
func TestBytesGiveACopy(t *testing.T) {
	document := mustDocument(t, blockSource)
	first := document.Bytes()
	first[0] = '!'
	if mustBytes(t, document) != blockSource {
		t.Fatalf("changing the bytes given changed the document")
	}
}

// TestNewDocumentKeepsItsOwnCopyOfSource
//
//	tests: NewDocument, Document.Bytes
//	behaviour: changing the source slice after reading leaves the document's bytes as they were
//	added: 2026-12-09
//	anti-test of: TestBytesGiveACopy
func TestNewDocumentKeepsItsOwnCopyOfSource(t *testing.T) {
	// A NewDocument that keeps the caller's slice, with a Bytes that
	// still gives a copy, passes the positive and changes here.
	source := []byte(blockSource)
	document, err := NewDocument("test.yaml", source)
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	source[0] = '!'
	if mustBytes(t, document) != blockSource {
		t.Fatalf("changing the source changed the document")
	}
}

// TestHashIsSHA256OfBytes
//
//	tests: Document.Hash
//	behaviour: the hash is the SHA-256 of the bytes, written as sixty-four hex digits
//	added: 2026-12-09
func TestHashIsSHA256OfBytes(t *testing.T) {
	document := mustDocument(t, blockSource)
	sum := sha256.Sum256([]byte(mustBytes(t, document)))
	got := document.Hash()
	if got != hex.EncodeToString(sum[:]) || len(got) != 2*len(sum) {
		t.Fatalf("Hash = %q", got)
	}
}

// TestHashSeesTheEndOfALongSource
//
//	tests: Document.Hash
//	behaviour: two long sources that differ only in their last byte hash differently
//	added: 2026-12-09
//	anti-test of: TestHashIsSHA256OfBytes
func TestHashSeesTheEndOfALongSource(t *testing.T) {
	// A Hash of only the first kilobyte of the bytes passes the
	// positive, whose source is shorter than that, and gives these two
	// sources one hash.
	long := "a: 1\n# " + strings.Repeat("x", longSourceFill) + "\n"
	first, second := mustDocument(t, long+"b: 1\n"), mustDocument(t, long+"b: 2\n")
	if first.Hash() == second.Hash() {
		t.Fatalf("two sources that differ at their end gave one hash")
	}
}

// TestHasFindsNestedKey
//
//	tests: Document.Has
//	behaviour: a nested key that is in the file is found
//	added: 2026-12-09
func TestHasFindsNestedKey(t *testing.T) {
	document := mustDocument(t, blockSource)
	if !document.Has(mustPath(t, "body", "height")) {
		t.Fatalf("body.height is there")
	}
}

// TestHasIsFalseForMissingKey
//
//	tests: Document.Has
//	behaviour: a nested key that is not in the file is not found
//	added: 2026-12-09
//	anti-test of: TestHasFindsNestedKey
func TestHasIsFalseForMissingKey(t *testing.T) {
	document := mustDocument(t, blockSource)
	if document.Has(mustPath(t, "body", "depth")) {
		t.Fatalf("body.depth is not there")
	}
}

// TestHasIsFalseBelowScalar
//
//	tests: Document.Has
//	behaviour: no key is found below a number
//	added: 2026-12-09
func TestHasIsFalseBelowScalar(t *testing.T) {
	document := mustDocument(t, blockSource)
	if document.Has(mustPath(t, "body", "height", "deep")) {
		t.Fatalf("nothing is below a number")
	}
}

// TestHasIsTrueAtTheScalarItself
//
//	tests: Document.Has
//	behaviour: the number a path stops at is found, though nothing is below it
//	added: 2026-12-11
//	anti-test of: TestHasIsFalseBelowScalar
func TestHasIsTrueAtTheScalarItself(t *testing.T) {
	document := mustDocument(t, blockSource)
	if !document.Has(mustPath(t, "zeta")) {
		t.Fatalf("zeta is there")
	}
}

// TestHasIsFalseThroughAlias
//
//	tests: Document.Has
//	behaviour: a path does not run through an alias, though the anchored path is found
//	added: 2026-12-09
func TestHasIsFalseThroughAlias(t *testing.T) {
	document := mustDocument(t, aliasSource)
	if document.Has(mustPath(t, "copy", "x")) {
		t.Fatalf("a path does not run through an alias")
	}
	if !document.Has(mustPath(t, "base", "x")) {
		t.Fatalf("base.x is there")
	}
}

// TestHasFindsTheAliasKeyItself
//
//	tests: Document.Has
//	behaviour: the key that holds an alias is found, though the path below it is not
//	added: 2026-12-11
//	anti-test of: TestHasIsFalseThroughAlias
func TestHasFindsTheAliasKeyItself(t *testing.T) {
	document := mustDocument(t, aliasSource)
	if !document.Has(mustPath(t, "copy")) {
		t.Fatalf("copy is there")
	}
}

// TestNumberReadsIntegerAndFloat
//
//	tests: Document.Number
//	behaviour: a whole number and a fraction are both read as their values
//	added: 2026-12-09
func TestNumberReadsIntegerAndFloat(t *testing.T) {
	document := mustDocument(t, blockSource)
	if mustNumber(t, document, mustPath(t, "body", "height")) != 1.7 {
		t.Fatalf("height is 1.7")
	}
	if mustNumber(t, document, mustPath(t, "body", "mass")) != 70 {
		t.Fatalf("mass is 70")
	}
}

// TestNumberRefusesWhatIsNotANumber
//
//	tests: Document.Number
//	behaviour: text, a quoted number, a missing key, a mapping, a bool, null and a bad tag are refused
//	added: 2026-12-11
//	anti-test of: TestNumberReadsIntegerAndFloat
func TestNumberRefusesWhatIsNotANumber(t *testing.T) {
	for _, c := range []struct {
		source string
		keys   []string
	}{
		{blockSource, words("name")},
		{"a: \"1.5\"\n", words("a")},
		{blockSource, words("nope")},
		{blockSource, words("body")},
		{"a: true\nb: null\n", words("a")},
		{"a: true\nb: null\n", words("b")},
		{"a: !!int abc\n", words("a")},
	} {
		got, err := mustDocument(t, c.source).Number(mustPath(t, c.keys...))
		refused(t, err)
		if got != 0 {
			t.Fatalf("a refusal must give 0, got %v", got)
		}
	}
}

// TestKeysKeepFileOrder
//
//	tests: Document.Keys
//	behaviour: the keys of a mapping come back in the order the file wrote them
//	added: 2026-12-09
func TestKeysKeepFileOrder(t *testing.T) {
	document := mustDocument(t, blockSource)
	got, err := document.Keys(mustPath(t, "body"))
	if err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if !reflect.DeepEqual(got, words("mass", "height")) {
		t.Fatalf("Keys = %q", got)
	}
}

// TestKeysRefuseWhatIsNotAMapping
//
//	tests: Document.Keys
//	behaviour: the keys of a number and of a missing path are refused, with nil given back
//	added: 2026-12-11
//	anti-test of: TestKeysKeepFileOrder
func TestKeysRefuseWhatIsNotAMapping(t *testing.T) {
	document := mustDocument(t, blockSource)
	for _, keys := range [][]string{words("body", "height"), words("nope")} {
		got, err := document.Keys(mustPath(t, keys...))
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %q", got)
		}
	}
}

// TestWithNumberLeavesOriginal
//
//	tests: Document.WithNumber
//	behaviour: an edit gives a copy that holds the new value and leaves the original as it was
//	added: 2026-12-09
func TestWithNumberLeavesOriginal(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "body", "height")
	edited := mustWith(t, document, path, taller)
	if mustNumber(t, document, path) != 1.7 {
		t.Fatalf("the original changed")
	}
	if mustNumber(t, edited, path) != taller {
		t.Fatalf("the copy did not take the value")
	}
}

// TestWithNumberRefusesAPathItCannotReach
//
//	tests: Document.WithNumber
//	behaviour: a scalar parent, a missing parent, a text value and a mapping are refused with nil
//	added: 2026-12-11
//	anti-test of: TestWithNumberLeavesOriginal
func TestWithNumberRefusesAPathItCannotReach(t *testing.T) {
	document := mustDocument(t, blockSource)
	for _, keys := range [][]string{words("name", "deep"), words("nope", "x"),
		words("name"), words("body")} {
		got, err := document.WithNumber(mustPath(t, keys...), 1)
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %v", got)
		}
	}
}

// TestWithNumberKeepsCommentsAndOrder
//
//	tests: Document.WithNumber
//	behaviour: changing one number changes only its digits, so comments and key order stay
//	added: 2026-12-09
func TestWithNumberKeepsCommentsAndOrder(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	want := strings.Replace(blockSource, "1.7", "1.85", 1)
	if got := mustBytes(t, edited); got != want {
		t.Fatalf("Bytes =\n%s\nwant\n%s", got, want)
	}
}

// TestWithNumberDifferentValuesDifferentBytes
//
//	tests: Document.WithNumber
//	behaviour: two different values written at one path give two different byte strings
//	added: 2026-12-09
//	anti-test of: TestWithNumberKeepsCommentsAndOrder
func TestWithNumberDifferentValuesDifferentBytes(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "body", "height")
	first := mustBytes(t, mustWith(t, document, path, taller))
	second := mustBytes(t, mustWith(t, document, path, taller+0.01))
	if first == second {
		t.Fatalf("two values gave the same bytes")
	}
}

// TestWithNumberAddsKeyAtStart
//
//	tests: Document.WithNumber, Document.Keys
//	behaviour: a key that is absent is added at the start of its mapping
//	added: 2026-12-09
func TestWithNumberAddsKeyAtStart(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "depth"), 5)
	got, _ := edited.Keys(mustPath(t, "body"))
	if !reflect.DeepEqual(got, words("depth", "mass", "height")) {
		t.Fatalf("Keys = %q", got)
	}
}

// TestWithNumberDoesNotAddAKeyThatIsThere
//
//	tests: Document.WithNumber, Document.Keys
//	behaviour: editing a key that is present adds no key and keeps the order
//	added: 2026-12-11
//	anti-test of: TestWithNumberAddsKeyAtStart
func TestWithNumberDoesNotAddAKeyThatIsThere(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	got, _ := edited.Keys(mustPath(t, "body"))
	if !reflect.DeepEqual(got, words("mass", "height")) {
		t.Fatalf("Keys = %q", got)
	}
}

// TestWithNumberAddsKeyInTheStyleOfItsMapping
//
//	tests: Document.WithNumber
//	behaviour: a new key is written as its mapping is written: block, flow or pretty JSON
//	added: 2026-12-11
func TestWithNumberAddsKeyInTheStyleOfItsMapping(t *testing.T) {
	expectEdit(t, blockSource, 5, strings.Replace(blockSource,
		"  mass: 70\n", "  depth: 5\n  mass: 70\n", 1), "body", "depth")
	expectEdit(t, blockSource, 4, strings.Replace(blockSource,
		"name: ember", "omega: 4\nname: ember", 1), "omega")
	expectEdit(t, flowSource, 5, strings.Replace(flowSource,
		`"height"`, `"depth": 5, "height"`, 1), "body", "depth")
	expectEdit(t, flowSource, 4, strings.Replace(flowSource,
		`{"name"`, `{"omega": 4, "name"`, 1), "omega")
	expectEdit(t, jsonSource, 5, strings.Replace(jsonSource,
		`"mass": 70`, `"depth": 5, "mass": 70`, 1), "body", "depth")
}

// TestWithNumberRefusesAKeyAddedToAMappingAnAliasShares
//
//	tests: Document.WithNumber
//	behaviour: a key added to an anchored mapping would also appear in its alias, so it is refused
//	added: 2026-12-11
//	anti-test of: TestWithNumberAddsKeyInTheStyleOfItsMapping
func TestWithNumberRefusesAKeyAddedToAMappingAnAliasShares(t *testing.T) {
	refuseEdit(t, aliasSource, 2, "base", "y")
}

// TestWithNumberAddsKeyToAnEmptyMapping
//
//	tests: Document.WithNumber
//	behaviour: a key added to an empty flow mapping or empty JSON object goes just inside the braces
//	added: 2026-12-11
func TestWithNumberAddsKeyToAnEmptyMapping(t *testing.T) {
	expectEdit(t, "body: {}\n", 5, "body: {\"depth\": 5}\n", "body", "depth")
	expectEdit(t, jsonSource, 5, strings.Replace(jsonSource,
		`"scales": {}`, `"scales": {"depth": 5}`, 1), "scales", "depth")
}

// TestWithNumberRefusesAnEmptyMappingItCannotFind
//
//	tests: Document.WithNumber
//	behaviour: an anchored empty mapping has no brace where the node starts, so no key is added
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsKeyToAnEmptyMapping
func TestWithNumberRefusesAnEmptyMappingItCannotFind(t *testing.T) {
	refuseEdit(t, "b: &b {}\n", 5, "b", "depth")
}

// TestWithNumberAddsKeyAfterWideAndBeforeThem
//
//	tests: Document.WithNumber
//	behaviour: columns are counted in characters, so keys are added and edited after wide characters
//	added: 2026-12-11
func TestWithNumberAddsKeyAfterWideAndBeforeThem(t *testing.T) {
	expectEdit(t, "{\"é\": 1}\n", 5, "{\"c\": 5, \"é\": 1}\n", "c")
	expectEdit(t, "{\"é\": 1, \"ü\": 2}\n", 3, "{\"é\": 1, \"ü\": 3}\n", "ü")
}

// TestWithNumberRefusesAColumnPastTheLine
//
//	tests: Document.WithNumber
//	behaviour: a node whose column is not on its line is refused rather than guessed at
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsKeyAfterWideAndBeforeThem
func TestWithNumberRefusesAColumnPastTheLine(t *testing.T) {
	refuseEdit(t, "a: 1 b:    22\nc: 3\n", 3, "b")
}

// TestWithNumberCountsLinesItCanCount
//
//	tests: Document.WithNumber
//	behaviour: lines ended by newline or by carriage return and newline are counted, and edited in place
//	added: 2026-12-09
func TestWithNumberCountsLinesItCanCount(t *testing.T) {
	expectEdit(t, "a: 1\nb:    22\nc: 3\n", 3, "a: 1\nb:    3\nc: 3\n", "b")
	expectEdit(t, "a: 1\r\nb: 2\r\n", 3, "a: 1\r\nb: 3\r\n", "b")
}

// TestWithNumberRefusesLinesItCannotCount
//
//	tests: Document.WithNumber
//	behaviour: lines ended by a lone carriage return are not counted, so the edit is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberCountsLinesItCanCount
func TestWithNumberRefusesLinesItCannotCount(t *testing.T) {
	refuseEdit(t, "a: 1\rb: 2\r", 3, "b")
}

// TestWithNumberSameValueKeepsBytes
//
//	tests: Document.WithNumber
//	behaviour: the value a key holds leaves the bytes alone, and an equal one is respelled
//	added: 2026-12-09
func TestWithNumberSameValueKeepsBytes(t *testing.T) {
	expectEdit(t, blockSource, 70, blockSource, "body", "mass")
	expectEdit(t, "a: 1.50\n", 1.5, "a: 1.5\n", "a")
}

// TestWithNumberSameValueDiffersFromOtherValue
//
//	tests: Document.WithNumber
//	behaviour: writing a different value changes the bytes
//	added: 2026-12-09
//	anti-test of: TestWithNumberSameValueKeepsBytes
func TestWithNumberSameValueDiffersFromOtherValue(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	if mustBytes(t, edited) == blockSource {
		t.Fatalf("a different value left the bytes as they were")
	}
}

// TestWithNumberChangesOnlyThatNumber
//
//	tests: Document.WithNumber
//	behaviour: an edit in pretty JSON or in a block file changes the digits of that number and nothing else
//	added: 2026-12-09
func TestWithNumberChangesOnlyThatNumber(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	expectOnly(t, jsonSource, mustBytes(t, edited),
		`"height": 1.7`, "1.7", "1.85")
	block := mustDocument(t, blockSource)
	changed := mustWith(t, block, mustPath(t, "zeta"), 4)
	expectOnly(t, blockSource, mustBytes(t, changed), "zeta: 3", "3", "4")
}

// TestWithNumberChangesAnotherNumberElsewhere
//
//	tests: Document.WithNumber
//	behaviour: editing the mass changes the mass digits, and not the place the height edit changes
//	added: 2026-12-09
//	anti-test of: TestWithNumberChangesOnlyThatNumber
func TestWithNumberChangesAnotherNumberElsewhere(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	expectOnly(t, jsonSource, mustBytes(t, edited), `"mass": 70`, "70", "71")
	if mustBytes(t, edited) == mustBytes(t, mustWith(t, document,
		mustPath(t, "body", "height"), 71)) {
		t.Fatalf("two paths were edited in the same place")
	}
}

// TestJSONStaysValidAfterEdit
//
//	tests: Document.WithNumber
//	behaviour: editing a number, or adding a key at three depths, leaves pretty JSON valid JSON
//	added: 2026-12-09
func TestJSONStaysValidAfterEdit(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	if !validJSON(jsonSource) || !validJSON(mustBytes(t, edited)) {
		t.Fatalf("the edit left JSON:\n%s", mustBytes(t, edited))
	}
	for _, keys := range addedPaths() {
		added := mustWith(t, document, mustPath(t, keys...), 5)
		if !validJSON(mustBytes(t, added)) {
			t.Fatalf("adding %v left JSON:\n%s", keys, mustBytes(t, added))
		}
	}
}

// TestBlockDocumentStaysBlockAfterEdit
//
//	tests: Document.WithNumber
//	behaviour: editing a block document leaves it block YAML with its comments, not JSON
//	added: 2026-12-11
//	anti-test of: TestJSONStaysValidAfterEdit
func TestBlockDocumentStaysBlockAfterEdit(t *testing.T) {
	document := mustDocument(t, blockSource)
	got := mustBytes(t, mustWith(t, document, mustPath(t, "zeta"), 4))
	if validJSON(got) || !strings.Contains(got, "# mass in kilograms") {
		t.Fatalf("the edit changed the style:\n%s", got)
	}
}

// TestWithNumberRefusesWhatTheEditWouldDisturb
//
//	tests: Document.WithNumber
//	behaviour: a number that an alias shares cannot change without changing the other, so it is refused
//	added: 2026-12-09
func TestWithNumberRefusesWhatTheEditWouldDisturb(t *testing.T) {
	refuseEdit(t, aliasSource, 2, "base", "x")
}

// TestWithNumberEditsWhatNothingElseShares
//
//	tests: Document.WithNumber
//	behaviour: a number no alias shares is edited in the same file that holds an alias
//	added: 2026-12-09
//	anti-test of: TestWithNumberRefusesWhatTheEditWouldDisturb
func TestWithNumberEditsWhatNothingElseShares(t *testing.T) {
	document := mustDocument(t, aliasSource)
	edited := mustWith(t, document, mustPath(t, "other"), 9)
	want := strings.Replace(aliasSource, "other: 3", "other: 9", 1)
	if mustBytes(t, edited) != want {
		t.Fatalf("Bytes =\n%s", mustBytes(t, edited))
	}
}

// TestWithNumberRefusesWhatItCannotFind
//
//	tests: Document.WithNumber
//	behaviour: a number written with a tag is not where its node says, so the edit is refused
//	added: 2026-12-09
func TestWithNumberRefusesWhatItCannotFind(t *testing.T) {
	refuseEdit(t, "a: !!int 3\n", 2.5, "a")
}

// TestWithNumberFindsWhatIsPlain
//
//	tests: Document.WithNumber
//	behaviour: the same number written plainly is found and replaced
//	added: 2026-12-09
//	anti-test of: TestWithNumberRefusesWhatItCannotFind
func TestWithNumberFindsWhatIsPlain(t *testing.T) {
	expectEdit(t, "a: 3\n", 2.5, "a: 2.5\n", "a")
}

// TestWithNumberAddsKeyThatCanBeRead
//
//	tests: Document.WithNumber
//	behaviour: a new key that reads back as itself is added
//	added: 2026-12-09
func TestWithNumberAddsKeyThatCanBeRead(t *testing.T) {
	expectEdit(t, "a: 1\n", 5, "ab: 5\na: 1\n", "ab")
}

// TestWithNumberRefusesWhatCannotBeRead
//
//	tests: Document.WithNumber
//	behaviour: a new key that reads back as a different key is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsKeyThatCanBeRead
func TestWithNumberRefusesWhatCannotBeRead(t *testing.T) {
	refuseEdit(t, "a: 1\n", 5, "a: b")
}

// TestWithNumberEditsAFileWhoseValuesAllRead
//
//	tests: Document.WithNumber
//	behaviour: a file whose every value can be compared is edited at its number
//	added: 2026-12-11
func TestWithNumberEditsAFileWhoseValuesAllRead(t *testing.T) {
	expectEdit(t, "z: 2\na: 1\n", 2, "z: 2\na: 2\n", "a")
}

// TestWithNumberRefusesWhenTheOldFileCannotBeCompared
//
//	tests: Document.WithNumber
//	behaviour: a file with a value that cannot be read cannot be compared, so the edit is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberEditsAFileWhoseValuesAllRead
func TestWithNumberRefusesWhenTheOldFileCannotBeCompared(t *testing.T) {
	refuseEdit(t, "z: !!int abc\na: 1\n", 2, "a")
}

// TestWithNumberAddsKeyToAnEmptyMappingOnItsOwnLine
//
//	tests: Document.WithNumber
//	behaviour: a key added to an empty mapping on the second line is counted to that line and added
//	added: 2026-12-11
func TestWithNumberAddsKeyToAnEmptyMappingOnItsOwnLine(t *testing.T) {
	expectEdit(t, "a: 1\nb: {}\n", 5, "a: 1\nb: {\"depth\": 5}\n", "b", "depth")
}

// TestWithNumberRefusesAnEmptyMappingItCannotCount
//
//	tests: Document.WithNumber
//	behaviour: an empty mapping on a line ended by carriage return cannot be counted to, so it is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsKeyToAnEmptyMappingOnItsOwnLine
func TestWithNumberRefusesAnEmptyMappingItCannotCount(t *testing.T) {
	refuseEdit(t, "a: 1\rb: {}\r", 5, "b", "depth")
}

// TestWithNumberAddsAKeyToAnEmptyMappingAtTheTop
//
//	tests: Document.WithNumber
//	behaviour: a text key added to an empty top-level mapping is written in double quotes
//	added: 2026-12-11
func TestWithNumberAddsAKeyToAnEmptyMappingAtTheTop(t *testing.T) {
	expectEdit(t, "{}\n", 5, "{\"x\": 5}\n", "x")
}

// TestWithNumberRefusesAnEmptyMappingWithAKeyThatIsNotText
//
//	tests: Document.WithNumber
//	behaviour: a key that is not valid text cannot be written into an empty mapping
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsAKeyToAnEmptyMappingAtTheTop
func TestWithNumberRefusesAnEmptyMappingWithAKeyThatIsNotText(t *testing.T) {
	refuseEdit(t, "body: {}\n", 5, "body", "bad\xff")
}

// TestWithNumberAddsKeyBeforeAFirstKeyOnAnotherLine
//
//	tests: Document.WithNumber
//	behaviour: a key added to a nested mapping is put under the first key's indent
//	added: 2026-12-11
func TestWithNumberAddsKeyBeforeAFirstKeyOnAnotherLine(t *testing.T) {
	expectEdit(t, "x:\n  a: 1\n", 5, "x:\n  depth: 5\n  a: 1\n", "x", "depth")
}

// TestWithNumberRefusesAFirstKeyItCannotCount
//
//	tests: Document.WithNumber
//	behaviour: a first key on a line ended by carriage return cannot be counted to, so no key is added
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsKeyBeforeAFirstKeyOnAnotherLine
func TestWithNumberRefusesAFirstKeyItCannotCount(t *testing.T) {
	refuseEdit(t, "x:\r  a: 1\r", 5, "x", "depth")
}

// TestWithNumberAddsAKeyThatReadsAsItself
//
//	tests: Document.WithNumber
//	behaviour: a plain key that reads back as that key is added at the top
//	added: 2026-12-09
func TestWithNumberAddsAKeyThatReadsAsItself(t *testing.T) {
	want := strings.Replace(blockSource, "name: ember", "x: 5\nname: ember", 1)
	expectEdit(t, blockSource, 5, want, "x")
}

// TestWithNumberRefusesAKeyThatReadsAsAnotherKey
//
//	tests: Document.WithNumber
//	behaviour: a key holding a newline and a comment would read as another key, so it is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsAKeyThatReadsAsItself
func TestWithNumberRefusesAKeyThatReadsAsAnotherKey(t *testing.T) {
	refuseEdit(t, blockSource, 5, "x: 5\n#")
}

// TestWithNumberAddsAKeyThatIsText
//
//	tests: Document.WithNumber
//	behaviour: a key that is valid text is added in double quotes to a quoted flow mapping
//	added: 2026-12-09
func TestWithNumberAddsAKeyThatIsText(t *testing.T) {
	want := strings.Replace(flowSource, `{"name"`, `{"good": 5, "name"`, 1)
	expectEdit(t, flowSource, 5, want, "good")
}

// TestWithNumberRefusesAKeyThatIsNotText
//
//	tests: Document.WithNumber
//	behaviour: a key that is not valid text cannot be written in double quotes and is refused
//	added: 2026-12-09
//	anti-test of: TestWithNumberAddsAKeyThatIsText
func TestWithNumberRefusesAKeyThatIsNotText(t *testing.T) {
	refuseEdit(t, flowSource, 5, "bad\xff")
}

// TestWithNumberWritesPlainShortestDecimals
//
//	tests: Document.WithNumber
//	behaviour: numbers are written as the shortest plain decimal, with no exponent and no tag
//	added: 2026-12-09
func TestWithNumberWritesPlainShortestDecimals(t *testing.T) {
	sum := 0.1
	sum += 0.2
	for _, c := range []struct {
		keys  []string
		value float64
		want  string
	}{
		{words("body", "height"), sum, "height: 0.30000000000000004"},
		{words("body", "height"), 0.3, "height: 0.3 #"},
		{words("zeta"), 1e21, "zeta: 1000000000000000000000\n"},
		{words("body", "mass"), 2, "mass: 2\n"},
		{words("body", "mass"), 2.5, "mass: 2.5\n"},
	} {
		document := mustDocument(t, blockSource)
		got := mustBytes(t, mustWith(t, document, mustPath(t, c.keys...), c.value))
		if !strings.Contains(got, c.want) || strings.Contains(got, "!!") {
			t.Fatalf("%v is not written as %q:\n%s", c.value, c.want, got)
		}
	}
}

// TestWithNumberWritesATinyNumberWithoutAnExponent
//
//	tests: Document.WithNumber, Document.Number
//	behaviour: a number near zero is written as a plain decimal with no exponent and reads back as itself
//	added: 2026-12-11
//	anti-test of: TestWithNumberWritesPlainShortestDecimals
func TestWithNumberWritesATinyNumberWithoutAnExponent(t *testing.T) {
	// A writer that uses an exponent only for numbers below one in ten
	// thousand passes the positive, whose numbers are all larger, and
	// writes 1e-07 here.
	document := mustDocument(t, blockSource)
	path := mustPath(t, "body", "mass")
	got := mustWith(t, document, path, tinyNumber)
	if !strings.Contains(mustBytes(t, got), "mass: 0.0000001\n") || mustNumber(t, got, path) != tinyNumber {
		t.Fatalf("a tiny number was written as:\n%s", mustBytes(t, got))
	}
}

// TestWithNumberAcceptsLargestFinite
//
//	tests: Document.WithNumber, Document.Number
//	behaviour: the largest finite number is written and reads back as itself
//	added: 2026-12-09
func TestWithNumberAcceptsLargestFinite(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "zeta")
	edited := mustWith(t, document, path, math.MaxFloat64)
	if mustNumber(t, edited, path) != math.MaxFloat64 {
		t.Fatalf("the largest finite number did not read back")
	}
}

// TestWithNumberRefusesNonFinite
//
//	tests: Document.WithNumber
//	behaviour: NaN and both infinities are refused with nil given back
//	added: 2026-12-09
//	anti-test of: TestWithNumberAcceptsLargestFinite
func TestWithNumberRefusesNonFinite(t *testing.T) {
	document := mustDocument(t, blockSource)
	for _, value := range nonFinite() {
		got, err := document.WithNumber(mustPath(t, "zeta"), value)
		refused(t, err)
		if got != nil {
			t.Fatalf("a refusal must give nil, got %v", got)
		}
	}
}

// TestChangedIdenticalIsNothing
//
//	tests: Document.Changed
//	behaviour: a document compared with itself has no changed path
//	added: 2026-12-09
func TestChangedIdenticalIsNothing(t *testing.T) {
	expectPaths(t, changedBetween(t, blockSource, blockSource))
}

// TestChangedNamesEditedPath
//
//	tests: Document.Changed, Document.WithNumber
//	behaviour: a document and its edit differ at exactly the edited path
//	added: 2026-12-09
//	anti-test of: TestChangedIdenticalIsNothing
func TestChangedNamesEditedPath(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	got, err := document.Changed(edited)
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	expectPaths(t, got, "body.height")
}

// TestChangedIgnoresNumberSpelling
//
//	tests: Document.Changed
//	behaviour: 1 and 1.0 are the same value, so spelling is not a change
//	added: 2026-12-09
func TestChangedIgnoresNumberSpelling(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 1.0\n"))
}

// TestChangedSeesDifferentNumbers
//
//	tests: Document.Changed
//	behaviour: 1 and 2 are different values and the path is named
//	added: 2026-12-09
//	anti-test of: TestChangedIgnoresNumberSpelling
func TestChangedSeesDifferentNumbers(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 2\n"), "a")
}

// TestChangedIgnoresOrderAndComments
//
//	tests: Document.Changed
//	behaviour: reordered keys and added comments are not changes
//	added: 2026-12-09
func TestChangedIgnoresOrderAndComments(t *testing.T) {
	before := "a: 1\nb: 2\n"
	after := "# note\nb: 2 # two\na: 1\n"
	expectPaths(t, changedBetween(t, before, after))
}

// TestChangedSeesKeyInOnlyOne
//
//	tests: Document.Changed
//	behaviour: a key held by only one of the two documents is a change, whichever one holds it
//	added: 2026-12-09
//	anti-test of: TestChangedIgnoresOrderAndComments
func TestChangedSeesKeyInOnlyOne(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 1\nb: 2\n"), "b")
	expectPaths(t, changedBetween(t, "a: 1\nb: 2\n", "a: 1\n"), "b")
}

// TestChangedIgnoresSpellingInsideList
//
//	tests: Document.Changed
//	behaviour: number spelling inside a list, or inside a mapping in a list, is not a change
//	added: 2026-12-09
func TestChangedIgnoresSpellingInsideList(t *testing.T) {
	expectPaths(t, changedBetween(t, "l: [1, 2]\n", "l: [1.0, 2.0]\n"))
	before := "l:\n  - {a: 1}\n"
	after := "l:\n  - {a: 1.0}\n"
	expectPaths(t, changedBetween(t, before, after))
}

// TestChangedReportsListAtListPath
//
//	tests: Document.Changed
//	behaviour: a changed list element names the list's own path
//	added: 2026-12-09
//	anti-test of: TestChangedIgnoresSpellingInsideList
func TestChangedReportsListAtListPath(t *testing.T) {
	expectPaths(t, changedBetween(t, "l: [1, 2]\n", "l: [1, 3]\n"), "l")
}

// TestChangedSortsDottedPaths
//
//	tests: Document.Changed
//	behaviour: changed paths come back sorted as dotted strings, whatever the file order
//	added: 2026-12-09
func TestChangedSortsDottedPaths(t *testing.T) {
	before := "z: 1\na:\n  c: 1\n  b: 1\n"
	after := "z: 2\na:\n  c: 2\n  b: 2\n"
	got := changedBetween(t, before, after)
	expectPaths(t, got, "a.b", "a.c", "z")
}

// TestChangedNamesOnlyThePathsThatDiffer
//
//	tests: Document.Changed
//	behaviour: when one of three nested numbers differs only that path is named
//	added: 2026-12-11
//	anti-test of: TestChangedSortsDottedPaths
func TestChangedNamesOnlyThePathsThatDiffer(t *testing.T) {
	before := "z: 1\na:\n  c: 1\n  b: 1\n"
	after := "z: 1\na:\n  c: 2\n  b: 1\n"
	expectPaths(t, changedBetween(t, before, after), "a.c")
}

// TestChangedSeesAnAliasedValueAtBothPaths
//
//	tests: Document.Changed
//	behaviour: a value shared by an alias that changes is named at both of its paths
//	added: 2026-12-09
func TestChangedSeesAnAliasedValueAtBothPaths(t *testing.T) {
	before := aliasSource
	after := strings.Replace(aliasSource, "x: 1", "x: 2", 1)
	expectPaths(t, changedBetween(t, before, after), "base.x", "copy.x")
}

// TestChangedLeavesAnAliasAloneWhenAnotherValueMoves
//
//	tests: Document.Changed
//	behaviour: a change to a number the alias does not share names only that number
//	added: 2026-12-11
//	anti-test of: TestChangedSeesAnAliasedValueAtBothPaths
func TestChangedLeavesAnAliasAloneWhenAnotherValueMoves(t *testing.T) {
	before := aliasSource
	after := strings.Replace(aliasSource, "other: 3", "other: 4", 1)
	expectPaths(t, changedBetween(t, before, after), "other")
}

// TestChangedEmptyRootNamesNoPathOfItsOwn
//
//	tests: Document.Changed
//	behaviour: an empty top mapping gaining a key names that key and no path for the root
//	added: 2026-12-09
func TestChangedEmptyRootNamesNoPathOfItsOwn(t *testing.T) {
	expectPaths(t, changedBetween(t, "{}\n", "a: 1\n"), "a")
}

// TestChangedSeesEmptyAndFilledMapping
//
//	tests: Document.Changed
//	behaviour: an empty nested mapping that gains a key names the mapping and the key
//	added: 2026-12-09
//	anti-test of: TestChangedEmptyRootNamesNoPathOfItsOwn
func TestChangedSeesEmptyAndFilledMapping(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: {}\n", "a: {}\n"))
	got := changedBetween(t, "a: {}\n", "a: {b: 1}\n")
	expectPaths(t, got, "a", "a.b")
}

// TestChangedNotANumberEqualsItself
//
//	tests: Document.Changed
//	behaviour: two documents that both hold a NaN have not changed
//	added: 2026-12-09
func TestChangedNotANumberEqualsItself(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: .nan\n", "a: .nan\n"))
}

// TestChangedNotANumberDiffersFromOne
//
//	tests: Document.Changed
//	behaviour: a NaN against a one is a change
//	added: 2026-12-09
//	anti-test of: TestChangedNotANumberEqualsItself
func TestChangedNotANumberDiffersFromOne(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: .nan\n", "a: 1\n"), "a")
}

// TestChangedBigUnsignedReadsAsNumber
//
//	tests: Document.Changed
//	behaviour: the largest unsigned integer and its float spelling are one value
//	added: 2026-12-09
func TestChangedBigUnsignedReadsAsNumber(t *testing.T) {
	before := "a: 18446744073709551615\n"
	after := "a: 18446744073709551615.0\n"
	expectPaths(t, changedBetween(t, before, after))
}

// TestChangedBigUnsignedDiffersFromOne
//
//	tests: Document.Changed
//	behaviour: the largest unsigned integer against one is a change
//	added: 2026-12-09
//	anti-test of: TestChangedBigUnsignedReadsAsNumber
func TestChangedBigUnsignedDiffersFromOne(t *testing.T) {
	before := "a: 18446744073709551615\n"
	expectPaths(t, changedBetween(t, before, "a: 1\n"), "a")
}

// TestChangedNullAndNullAreEqual
//
//	tests: Document.Changed
//	behaviour: null and its tilde spelling are one value, and an empty mapping is another
//	added: 2026-12-09
func TestChangedNullAndNullAreEqual(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: null\n", "a: ~\n"))
	expectPaths(t, changedBetween(t, "a: null\n", "a: {}\n"), "a")
}

// TestChangedNullIsNotZeroOrEmptyText
//
//	tests: Document.Changed
//	behaviour: null against zero, against empty text and against false is a change each time
//	added: 2026-12-11
//	anti-test of: TestChangedNullAndNullAreEqual
func TestChangedNullIsNotZeroOrEmptyText(t *testing.T) {
	// A Changed that reads a null as the zero value of the other side
	// passes the positive, whose other side is a mapping, and finds no
	// change here.
	for _, other := range []string{"0", `""`, "false"} {
		expectPaths(t, changedBetween(t, "a: null\n", "a: "+other+"\n"), "a")
	}
}

// TestChangedBoolIsNotANumber
//
//	tests: Document.Changed
//	behaviour: true against 1 is a change, so a bool is not read as a number
//	added: 2026-12-09
func TestChangedBoolIsNotANumber(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: true\n", "a: 1\n"), "a")
}

// TestChangedSeesTrueAgainstFalse
//
//	tests: Document.Changed
//	behaviour: true against false is a change, and true against true is none
//	added: 2026-12-11
//	anti-test of: TestChangedBoolIsNotANumber
func TestChangedSeesTrueAgainstFalse(t *testing.T) {
	// A Changed that compares two bools by their type alone passes the
	// positive, whose other side is a number, and finds no change here.
	expectPaths(t, changedBetween(t, "a: true\n", "a: false\n"), "a")
	expectPaths(t, changedBetween(t, "a: true\n", "a: true\n"))
}

// TestChangedRefusesUndecodable
//
//	tests: Document.Changed
//	behaviour: a document holding a value that cannot be decoded is refused on either side, with nil
//	added: 2026-12-09
func TestChangedRefusesUndecodable(t *testing.T) {
	bad := mustDocument(t, "a: !!int abc\n")
	good := mustDocument(t, "a: 1\n")
	got, err := bad.Changed(good)
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %q", got)
	}
	_, err = good.Changed(bad)
	refused(t, err)
}

// TestChangedComparesDocumentsThatDecode
//
//	tests: Document.Changed
//	behaviour: two documents whose values all decode are compared and give no error
//	added: 2026-12-11
//	anti-test of: TestChangedRefusesUndecodable
func TestChangedComparesDocumentsThatDecode(t *testing.T) {
	good := mustDocument(t, "a: 1\n")
	if _, err := good.Changed(mustDocument(t, "a: 2\n")); err != nil {
		t.Fatalf("Changed: %v", err)
	}
}

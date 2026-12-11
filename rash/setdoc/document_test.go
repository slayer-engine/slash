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

func TestNewPathStringIsDotted(t *testing.T) {
	path := mustPath(t, "body", "height")
	if path.String() != "body.height" {
		t.Fatalf("String = %q", path.String())
	}
}

func TestNewPathStringDiffersByKey(t *testing.T) {
	if mustPath(t, "body", "mass").String() == "body.height" {
		t.Fatalf("different keys gave the same string")
	}
}

func TestNewPathRefusesNoKeys(t *testing.T) {
	path, err := NewPath()
	refused(t, err)
	if path != nil {
		t.Fatalf("a refusal must give nil, got %v", path)
	}
}

func TestNewPathAcceptsOneKey(t *testing.T) {
	if mustPath(t, "a").String() != "a" {
		t.Fatalf("one key is a path")
	}
}

func TestNewPathRefusesEmptyKey(t *testing.T) {
	path, err := NewPath("body", "")
	refused(t, err)
	if path != nil {
		t.Fatalf("a refusal must give nil, got %v", path)
	}
}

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

func TestNewDocumentAcceptsLeadingMarker(t *testing.T) {
	document := mustDocument(t, "---\na: 1\n")
	if !document.Has(mustPath(t, "a")) {
		t.Fatalf("a leading marker is still one document")
	}
}

func TestNewDocumentRefusesNotYAML(t *testing.T) {
	refuseSource(t, "a: [1, 2\n")
}

func TestNewDocumentRefusesEmpty(t *testing.T) {
	refuseSource(t, "")
}

func TestNewDocumentRefusesCommentOnly(t *testing.T) {
	refuseSource(t, "# only a comment\n")
}

func TestNewDocumentRefusesTwoDocuments(t *testing.T) {
	refuseSource(t, "a: 1\n---\nb: 2\n")
}

func TestNewDocumentRefusesSequenceTop(t *testing.T) {
	refuseSource(t, "- a\n- b\n")
}

func TestNewDocumentRefusesScalarTop(t *testing.T) {
	refuseSource(t, "just words\n")
}

func TestNameIsTheNameGiven(t *testing.T) {
	document, err := NewDocument("one.yaml", []byte(flowSource))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	if document.Name() != "one.yaml" {
		t.Fatalf("Name = %q", document.Name())
	}
}

func TestNameDiffersWithGivenName(t *testing.T) {
	document, err := NewDocument("two.yaml", []byte(flowSource))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	if document.Name() == "one.yaml" {
		t.Fatalf("Name ignored the name given")
	}
}

func TestBytesAreTheBytesItWasReadFrom(t *testing.T) {
	for _, source := range sources() {
		got := mustBytes(t, mustDocument(t, source))
		if got != source {
			t.Fatalf("Bytes = %q, want %q", got, source)
		}
	}
}

func TestBytesAreNotTheBytesOfAnotherSource(t *testing.T) {
	got := mustBytes(t, mustDocument(t, blockSource))
	if got == flowSource {
		t.Fatalf("two sources gave the same bytes")
	}
}

func TestBytesGiveACopy(t *testing.T) {
	document := mustDocument(t, blockSource)
	first := document.Bytes()
	first[0] = '!'
	if mustBytes(t, document) != blockSource {
		t.Fatalf("changing the bytes given changed the document")
	}
}

func TestNewDocumentKeepsItsOwnCopyOfSource(t *testing.T) {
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

func TestBytesDiffersAfterEdit(t *testing.T) {
	document := mustDocument(t, flowSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	if mustBytes(t, edited) == flowSource {
		t.Fatalf("an edit left the bytes as they were")
	}
}

func TestBytesIsDeterministic(t *testing.T) {
	document := mustDocument(t, blockSource)
	first := mustBytes(t, document)
	if second := mustBytes(t, document); second != first {
		t.Fatalf("one tree gave two byte strings")
	}
}

func TestHashIsSHA256OfBytes(t *testing.T) {
	document := mustDocument(t, blockSource)
	sum := sha256.Sum256([]byte(mustBytes(t, document)))
	got := document.Hash()
	if got != hex.EncodeToString(sum[:]) || len(got) != 2*len(sum) {
		t.Fatalf("Hash = %q", got)
	}
}

func TestHashDiffersAfterEdit(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	if document.Hash() == edited.Hash() {
		t.Fatalf("different trees gave one hash")
	}
}

func TestHasFindsNestedKey(t *testing.T) {
	document := mustDocument(t, blockSource)
	if !document.Has(mustPath(t, "body", "height")) {
		t.Fatalf("body.height is there")
	}
}

func TestHasIsFalseForMissingKey(t *testing.T) {
	document := mustDocument(t, blockSource)
	if document.Has(mustPath(t, "body", "depth")) {
		t.Fatalf("body.depth is not there")
	}
}

func TestHasIsFalseBelowScalar(t *testing.T) {
	document := mustDocument(t, blockSource)
	if document.Has(mustPath(t, "body", "height", "deep")) {
		t.Fatalf("nothing is below a number")
	}
}

func TestNumberReadsIntegerAndFloat(t *testing.T) {
	document := mustDocument(t, blockSource)
	if mustNumber(t, document, mustPath(t, "body", "height")) != 1.7 {
		t.Fatalf("height is 1.7")
	}
	if mustNumber(t, document, mustPath(t, "body", "mass")) != 70 {
		t.Fatalf("mass is 70")
	}
}

func TestNumberRefusesString(t *testing.T) {
	_, err := mustDocument(t, blockSource).Number(mustPath(t, "name"))
	refused(t, err)
}

func TestNumberRefusesQuotedNumber(t *testing.T) {
	_, err := mustDocument(t, "a: \"1.5\"\n").Number(mustPath(t, "a"))
	refused(t, err)
}

func TestNumberRefusesMissing(t *testing.T) {
	_, err := mustDocument(t, blockSource).Number(mustPath(t, "nope"))
	refused(t, err)
}

func TestNumberRefusesMapping(t *testing.T) {
	_, err := mustDocument(t, blockSource).Number(mustPath(t, "body"))
	refused(t, err)
}

func TestNumberRefusesBoolAndNull(t *testing.T) {
	document := mustDocument(t, "a: true\nb: null\n")
	_, err := document.Number(mustPath(t, "a"))
	refused(t, err)
	_, err = document.Number(mustPath(t, "b"))
	refused(t, err)
}

func TestNumberRefusesUndecodable(t *testing.T) {
	document := mustDocument(t, "a: !!int abc\n")
	_, err := document.Number(mustPath(t, "a"))
	refused(t, err)
}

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

func TestKeysRefusesNumber(t *testing.T) {
	document := mustDocument(t, blockSource)
	got, err := document.Keys(mustPath(t, "body", "height"))
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %q", got)
	}
}

func TestKeysRefusesMissing(t *testing.T) {
	_, err := mustDocument(t, blockSource).Keys(mustPath(t, "nope"))
	refused(t, err)
}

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

func TestWithNumberRefusesParentScalar(t *testing.T) {
	document := mustDocument(t, blockSource)
	got, err := document.WithNumber(mustPath(t, "name", "deep"), 1)
	refused(t, err)
	if got != nil {
		t.Fatalf("a refusal must give nil, got %v", got)
	}
}

func TestWithNumberKeepsCommentsAndOrder(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	want := strings.Replace(blockSource, "1.7", "1.85", 1)
	if got := mustBytes(t, edited); got != want {
		t.Fatalf("Bytes =\n%s\nwant\n%s", got, want)
	}
}

func TestWithNumberDifferentValuesDifferentBytes(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "body", "height")
	first := mustBytes(t, mustWith(t, document, path, taller))
	second := mustBytes(t, mustWith(t, document, path, taller+0.01))
	if first == second {
		t.Fatalf("two values gave the same bytes")
	}
}

func TestWithNumberAddsKeyAtStart(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "depth"), 5)
	got, _ := edited.Keys(mustPath(t, "body"))
	if !reflect.DeepEqual(got, words("depth", "mass", "height")) {
		t.Fatalf("Keys = %q", got)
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

func TestWithNumberAddsKeyToNestedBlockMapping(t *testing.T) {
	want := strings.Replace(blockSource,
		"  mass: 70\n", "  depth: 5\n  mass: 70\n", 1)
	expectEdit(t, blockSource, 5, want, "body", "depth")
}

func TestWithNumberAddsKeyToTopBlockMapping(t *testing.T) {
	want := strings.Replace(blockSource,
		"name: ember", "omega: 4\nname: ember", 1)
	expectEdit(t, blockSource, 4, want, "omega")
}

func TestWithNumberAddsKeyToFlowMapping(t *testing.T) {
	want := strings.Replace(flowSource,
		`"height"`, `"depth": 5, "height"`, 1)
	expectEdit(t, flowSource, 5, want, "body", "depth")
}

func TestWithNumberAddsKeyToTopFlowMapping(t *testing.T) {
	want := strings.Replace(flowSource, `{"name"`, `{"omega": 4, "name"`, 1)
	expectEdit(t, flowSource, 4, want, "omega")
}

func TestWithNumberAddsKeyToEmptyFlowMapping(t *testing.T) {
	want := "body: {\"depth\": 5}\n"
	expectEdit(t, "body: {}\n", 5, want, "body", "depth")
}

func TestWithNumberAddsKeyToPrettyJSON(t *testing.T) {
	want := strings.Replace(jsonSource,
		`"mass": 70`, `"depth": 5, "mass": 70`, 1)
	expectEdit(t, jsonSource, 5, want, "body", "depth")
}

func TestWithNumberAddsKeyToEmptyObjectInPrettyJSON(t *testing.T) {
	want := strings.Replace(jsonSource,
		`"scales": {}`, `"scales": {"depth": 5}`, 1)
	expectEdit(t, jsonSource, 5, want, "scales", "depth")
}

func TestWithNumberAddsKeyAfterWideCharacters(t *testing.T) {
	want := "{\"c\": 5, \"é\": 1}\n"
	expectEdit(t, "{\"é\": 1}\n", 5, want, "c")
}

func TestWithNumberEditsAfterWideCharacters(t *testing.T) {
	want := "{\"é\": 1, \"ü\": 3}\n"
	expectEdit(t, "{\"é\": 1, \"ü\": 2}\n", 3, want, "ü")
}

func TestWithNumberKeepsCarriageReturns(t *testing.T) {
	want := "a: 1\r\nb: 3\r\n"
	expectEdit(t, "a: 1\r\nb: 2\r\n", 3, want, "b")
}

func TestWithNumberSameValueKeepsBytes(t *testing.T) {
	expectEdit(t, blockSource, 70, blockSource, "body", "mass")
}

func TestWithNumberRespellsAnEqualValue(t *testing.T) {
	want := "a: 1.5\n"
	expectEdit(t, "a: 1.50\n", 1.5, want, "a")
}

func TestWithNumberSameValueDiffersFromOtherValue(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	if mustBytes(t, edited) == blockSource {
		t.Fatalf("a different value left the bytes as they were")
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

func TestWithNumberChangesOnlyThatNumberInPrettyJSON(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	expectOnly(t, jsonSource, mustBytes(t, edited),
		`"height": 1.7`, "1.7", "1.85")
}

func TestWithNumberChangesOnlyThatNumberInBlock(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "zeta"), 4)
	expectOnly(t, blockSource, mustBytes(t, edited), "zeta: 3", "3", "4")
}

func TestWithNumberChangesAnotherNumberElsewhere(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 71)
	expectOnly(t, jsonSource, mustBytes(t, edited), `"mass": 70`, "70", "71")
	if mustBytes(t, edited) == mustBytes(t, mustWith(t, document,
		mustPath(t, "body", "height"), 71)) {
		t.Fatalf("two paths were edited in the same place")
	}
}

// validJSON says whether source is one JSON value.
func validJSON(source string) bool {
	var value any
	return json.Unmarshal([]byte(source), &value) == nil
}

func TestJSONStaysValidAfterEdit(t *testing.T) {
	document := mustDocument(t, jsonSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	if !validJSON(jsonSource) || !validJSON(mustBytes(t, edited)) {
		t.Fatalf("the edit left JSON:\n%s", mustBytes(t, edited))
	}
}

func TestJSONStaysValidAfterAddedKey(t *testing.T) {
	document := mustDocument(t, jsonSource)
	for _, keys := range addedPaths() {
		edited := mustWith(t, document, mustPath(t, keys...), 5)
		if !validJSON(mustBytes(t, edited)) {
			t.Fatalf("adding %v left JSON:\n%s", keys, mustBytes(t, edited))
		}
	}
}

func TestBlockDocumentIsNotJSON(t *testing.T) {
	if validJSON(blockSource) {
		t.Fatalf("a block document is not JSON")
	}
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

func TestWithNumberRefusesWhatTheEditWouldDisturb(t *testing.T) {
	refuseEdit(t, aliasSource, 2, "base", "x")
}

func TestWithNumberEditsWhatNothingElseShares(t *testing.T) {
	document := mustDocument(t, aliasSource)
	edited := mustWith(t, document, mustPath(t, "other"), 9)
	want := strings.Replace(aliasSource, "other: 3", "other: 9", 1)
	if mustBytes(t, edited) != want {
		t.Fatalf("Bytes =\n%s", mustBytes(t, edited))
	}
}

func TestWithNumberRefusesWhatItCannotFind(t *testing.T) {
	refuseEdit(t, "a: !!int 3\n", 2.5, "a")
}

func TestWithNumberFindsWhatIsPlain(t *testing.T) {
	expectEdit(t, "a: 3\n", 2.5, "a: 2.5\n", "a")
}

func TestWithNumberRefusesLinesItCannotCount(t *testing.T) {
	refuseEdit(t, "a: 1\rb: 2\r", 3, "b")
}

func TestWithNumberRefusesAColumnPastTheLine(t *testing.T) {
	refuseEdit(t, "a: 1 b:    22\nc: 3\n", 3, "b")
}

func TestWithNumberCountsLinesItCanCount(t *testing.T) {
	expectEdit(t, "a: 1\nb:    22\nc: 3\n", 3, "a: 1\nb:    3\nc: 3\n", "b")
}

func TestWithNumberRefusesWhatCannotBeRead(t *testing.T) {
	refuseEdit(t, "a: 1\n", 5, "a: b")
}

func TestWithNumberAddsKeyThatCanBeRead(t *testing.T) {
	expectEdit(t, "a: 1\n", 5, "ab: 5\na: 1\n", "ab")
}

func TestWithNumberRefusesWhenTheOldFileCannotBeCompared(t *testing.T) {
	refuseEdit(t, "z: !!int abc\na: 1\n", 2, "a")
}

func TestWithNumberRefusesAnEmptyMappingItCannotFind(t *testing.T) {
	refuseEdit(t, "b: &b {}\n", 5, "b", "depth")
}

func TestWithNumberRefusesAKeyThatIsNotText(t *testing.T) {
	refuseEdit(t, flowSource, 5, "bad\xff")
}

func TestWithNumberRefusesAnEmptyMappingWithAKeyThatIsNotText(t *testing.T) {
	refuseEdit(t, "body: {}\n", 5, "body", "bad\xff")
}

func TestWithNumberRefusesAFirstKeyItCannotCount(t *testing.T) {
	refuseEdit(t, "x:\r  a: 1\r", 5, "x", "depth")
}

func TestWithNumberRefusesAnEmptyMappingItCannotCount(t *testing.T) {
	refuseEdit(t, "a: 1\rb: {}\r", 5, "b", "depth")
}

func TestWithNumberRefusesAKeyThatReadsAsAnotherKey(t *testing.T) {
	refuseEdit(t, blockSource, 5, "x: 5\n#")
}

func TestWithNumberAddsAKeyThatReadsAsItself(t *testing.T) {
	want := strings.Replace(blockSource, "name: ember", "x: 5\nname: ember", 1)
	expectEdit(t, blockSource, 5, want, "x")
}

func TestWithNumberAddsAKeyThatIsText(t *testing.T) {
	want := strings.Replace(flowSource, `{"name"`, `{"good": 5, "name"`, 1)
	expectEdit(t, flowSource, 5, want, "good")
}

func TestWithNumberRefusesMissingParent(t *testing.T) {
	document := mustDocument(t, blockSource)
	_, err := document.WithNumber(mustPath(t, "nope", "x"), 1)
	refused(t, err)
}

func TestWithNumberWritesShortestDecimal(t *testing.T) {
	sum := 0.1
	sum += 0.2
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), sum)
	if !strings.Contains(mustBytes(t, edited), "height: 0.30000000000000004") {
		t.Fatalf("not the shortest form:\n%s", mustBytes(t, edited))
	}
}

func TestWithNumberWritesShortDecimalShort(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), 0.3)
	if !strings.Contains(mustBytes(t, edited), "height: 0.3 #") {
		t.Fatalf("not the shortest form:\n%s", mustBytes(t, edited))
	}
}

func TestWithNumberWritesLargeAsPlainDecimal(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "zeta"), 1e21)
	got := mustBytes(t, edited)
	if !strings.Contains(got, "zeta: 1000000000000000000000\n") {
		t.Fatalf("not a plain decimal:\n%s", got)
	}
}

func TestWithNumberKeepsWholeNumberPlain(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 2)
	got := mustBytes(t, edited)
	if !strings.Contains(got, "mass: 2\n") || strings.Contains(got, "!!") {
		t.Fatalf("a whole number is not plain:\n%s", got)
	}
}

func TestWithNumberKeepsFractionPlain(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "mass"), 2.5)
	got := mustBytes(t, edited)
	if !strings.Contains(got, "mass: 2.5\n") || strings.Contains(got, "!!") {
		t.Fatalf("a fraction is not plain:\n%s", got)
	}
}

func TestWithNumberRefusesString(t *testing.T) {
	_, err := mustDocument(t, blockSource).WithNumber(mustPath(t, "name"), 1)
	refused(t, err)
}

func TestWithNumberRefusesMapping(t *testing.T) {
	_, err := mustDocument(t, blockSource).WithNumber(mustPath(t, "body"), 1)
	refused(t, err)
}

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

func TestWithNumberAcceptsLargestFinite(t *testing.T) {
	document := mustDocument(t, blockSource)
	path := mustPath(t, "zeta")
	edited := mustWith(t, document, path, math.MaxFloat64)
	if mustNumber(t, edited, path) != math.MaxFloat64 {
		t.Fatalf("the largest finite number did not read back")
	}
}

func TestHasIsFalseThroughAlias(t *testing.T) {
	document := mustDocument(t, aliasSource)
	if document.Has(mustPath(t, "copy", "x")) {
		t.Fatalf("a path does not run through an alias")
	}
	if !document.Has(mustPath(t, "base", "x")) {
		t.Fatalf("base.x is there")
	}
}

func TestChangedSeesAnAliasedValueAtBothPaths(t *testing.T) {
	before := aliasSource
	after := strings.Replace(aliasSource, "x: 1", "x: 2", 1)
	expectPaths(t, changedBetween(t, before, after), "base.x", "copy.x")
}

func TestChangedIdenticalIsNothing(t *testing.T) {
	expectPaths(t, changedBetween(t, blockSource, blockSource))
}

func TestChangedNamesEditedPath(t *testing.T) {
	document := mustDocument(t, blockSource)
	edited := mustWith(t, document, mustPath(t, "body", "height"), taller)
	got, err := document.Changed(edited)
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	expectPaths(t, got, "body.height")
}

func TestChangedIgnoresNumberSpelling(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 1.0\n"))
}

func TestChangedSeesDifferentNumbers(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 2\n"), "a")
}

func TestChangedIgnoresOrderAndComments(t *testing.T) {
	before := "a: 1\nb: 2\n"
	after := "# note\nb: 2 # two\na: 1\n"
	expectPaths(t, changedBetween(t, before, after))
}

func TestChangedSeesKeyInOnlyOne(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: 1\n", "a: 1\nb: 2\n"), "b")
	expectPaths(t, changedBetween(t, "a: 1\nb: 2\n", "a: 1\n"), "b")
}

func TestChangedReportsListAtListPath(t *testing.T) {
	expectPaths(t, changedBetween(t, "l: [1, 2]\n", "l: [1, 3]\n"), "l")
}

func TestChangedIgnoresSpellingInsideList(t *testing.T) {
	expectPaths(t, changedBetween(t, "l: [1, 2]\n", "l: [1.0, 2.0]\n"))
}

func TestChangedIgnoresSpellingInsideMappingInList(t *testing.T) {
	before := "l:\n  - {a: 1}\n"
	after := "l:\n  - {a: 1.0}\n"
	expectPaths(t, changedBetween(t, before, after))
}

func TestChangedSortsDottedPaths(t *testing.T) {
	before := "z: 1\na:\n  c: 1\n  b: 1\n"
	after := "z: 2\na:\n  c: 2\n  b: 2\n"
	got := changedBetween(t, before, after)
	expectPaths(t, got, "a.b", "a.c", "z")
}

func TestChangedSeesEmptyAndFilledMapping(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: {}\n", "a: {}\n"))
	got := changedBetween(t, "a: {}\n", "a: {b: 1}\n")
	expectPaths(t, got, "a", "a.b")
}

func TestChangedEmptyRootNamesNoPathOfItsOwn(t *testing.T) {
	expectPaths(t, changedBetween(t, "{}\n", "a: 1\n"), "a")
}

func TestChangedNotANumberEqualsItself(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: .nan\n", "a: .nan\n"))
}

func TestChangedNotANumberDiffersFromOne(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: .nan\n", "a: 1\n"), "a")
}

func TestChangedBigUnsignedReadsAsNumber(t *testing.T) {
	before := "a: 18446744073709551615\n"
	after := "a: 18446744073709551615.0\n"
	expectPaths(t, changedBetween(t, before, after))
}

func TestChangedBigUnsignedDiffersFromOne(t *testing.T) {
	before := "a: 18446744073709551615\n"
	expectPaths(t, changedBetween(t, before, "a: 1\n"), "a")
}

func TestChangedBoolIsNotANumber(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: true\n", "a: 1\n"), "a")
}

func TestChangedNullAndNullAreEqual(t *testing.T) {
	expectPaths(t, changedBetween(t, "a: null\n", "a: ~\n"))
	expectPaths(t, changedBetween(t, "a: null\n", "a: {}\n"), "a")
}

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

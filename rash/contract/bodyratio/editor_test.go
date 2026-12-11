package bodyratio

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture/animals/vertebrates/mammals/primates"
	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// The contract and its action must satisfy the interfaces they stand
// for.
var (
	_ contract.Contract = (*Editor)(nil)
	_ contract.Action   = (*Edit)(nil)
)

const (
	// refusalPrefix opens every refusal this package makes.
	refusalPrefix = "rash/contract/bodyratio: "

	// scenePath is the real scene the tests edit.
	scenePath = "testdata/human.set.yaml"

	// recipeName is the recipe that makes the human in that scene.
	recipeName = "specimen"

	// hipPath is where the hip ratio sits in that scene.
	hipPath = "scene.recipes.specimen.human.proportions.hip-breadth"

	// shoulderPath is where the shoulder ratio sits in that scene.
	shoulderPath = "scene.recipes.specimen.human.proportions." +
		"shoulder-breadth"

	// realState is what the model is shown for that scene.
	realState = `{"hip_breadth_ratio":0.98,"shoulder_breadth_ratio":1.03}`

	// goodReply is one well-formed edit, the base of the refusals.
	goodReply = `{"field":"hip_breadth_ratio","op":"set","value":1.04}`

	// hipWire is the model's name for the hip ratio.
	hipWire = "hip_breadth_ratio"

	// shoulderWire is the model's name for the shoulder ratio.
	shoulderWire = "shoulder_breadth_ratio"

	// firstLines is how many lines of a written scene the log shows.
	firstLines = 10
)

// Scenes in YAML, built from a recipe's proportions block.
const (
	sceneHead = "scene:\n  recipes:\n    specimen:\n      human:\n"

	bothRatios = "        proportions:\n" +
		"          hip-breadth: 0.98\n" +
		"          shoulder-breadth: 1.03\n"

	hipOnly = "        proportions:\n          hip-breadth: 0.98\n"

	wordRatio = "        proportions:\n          hip-breadth: wide\n"

	infiniteRatio = "        proportions:\n          hip-breadth: .inf\n"

	scalarProportions = "        proportions: 3\n"

	noProportions = "        stature: 1.95\n"

	noHuman = "scene:\n  recipes:\n    specimen:\n      kind: other\n"

	noScene = "name: nothing here\n"

	emptyName = "scene:\n  recipes:\n    \"\":\n      human: {}\n"

	twoHumans = "scene:\n  recipes:\n" +
		"    first:\n      human: {}\n    second:\n      human: {}\n"

	oneOfTwo = "scene:\n  recipes:\n" +
		"    first:\n      kind: other\n    second:\n      human: {}\n"
)

// reporter is what the helpers need of a test; a testing.T and a
// rapid.T both have it.
type reporter interface {
	Helper()
	Fatalf(format string, args ...any)
}

// foreignAction is an action that this contract did not make.
type foreignAction struct{}

// Empty is false.
func (foreignAction) Empty() bool { return false }

// Line is a word.
func (foreignAction) Line() string { return "foreign" }

// JSON is an empty object.
func (foreignAction) JSON() []byte { return []byte("{}") }

// mustDocument reads source as a set file or stops the test.
func mustDocument(t reporter, source string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("test.yaml", []byte(source))
	if err != nil {
		t.Fatalf("NewDocument: %v", err)
	}
	return document
}

// loadScene reads the real scene or stops the test.
func loadScene(t reporter) *setdoc.Document {
	t.Helper()
	source, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	return mustDocument(t, string(source))
}

// mustPath makes a path or stops the test.
func mustPath(t reporter, keys ...string) *setdoc.Path {
	t.Helper()
	path, err := setdoc.NewPath(keys...)
	if err != nil {
		t.Fatalf("NewPath(%v): %v", keys, err)
	}
	return path
}

// ratioAt reads a ratio of the specimen recipe by its file key.
func ratioAt(t reporter, document *setdoc.Document, key string) float64 {
	t.Helper()
	path := mustPath(t, "scene", "recipes", recipeName, "human",
		"proportions", key)
	value, err := document.Number(path)
	if err != nil {
		t.Fatalf("Number(%s): %v", path, err)
	}
	return value
}

// mustCut cuts the document or stops the test.
func mustCut(t reporter, document *setdoc.Document) *contract.State {
	t.Helper()
	state, err := NewEditor().Cut(document)
	if err != nil {
		t.Fatalf("Cut: %v", err)
	}
	return state
}

// mustParse parses reply against state or stops the test.
func mustParse(
	t reporter, state *contract.State, reply string,
) contract.Action {
	t.Helper()
	action, err := NewEditor().Parse([]byte(reply), state)
	if err != nil {
		t.Fatalf("Parse(%s): %v", reply, err)
	}
	return action
}

// replyFor is the reply that asks for field, operation and value.
func replyFor(field, operation string, value float64) string {
	return fmt.Sprintf(`{"field":%q,"op":%q,"value":%v}`,
		field, operation, value)
}

// resolveReply cuts document, parses reply and resolves it.
func resolveReply(
	t reporter, document *setdoc.Document, reply string,
) (*setdoc.Document, []string, error) {
	t.Helper()
	action := mustParse(t, mustCut(t, document), reply)
	return NewEditor().Resolve(document, action)
}

// mustResolve is resolveReply, stopping the test on a refusal.
func mustResolve(
	t reporter, document *setdoc.Document, reply string,
) (*setdoc.Document, []string) {
	t.Helper()
	got, paths, err := resolveReply(t, document, reply)
	if err != nil {
		t.Fatalf("Resolve(%s): %v", reply, err)
	}
	return got, paths
}

// mustBytes is the document's bytes as a string.
func mustBytes(t reporter, document *setdoc.Document) string {
	t.Helper()
	return string(document.Bytes())
}

// refusedWith stops the test unless err is a refusal from this package
// that holds every part.
func refusedWith(t reporter, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("a refusal was expected")
	}
	if !strings.HasPrefix(err.Error(), refusalPrefix) {
		t.Fatalf("refusal %q lacks the package prefix", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("refusal %q lacks %q", err, part)
		}
	}
}

// wireNames is the two fields, in the order the contract holds them.
func wireNames() []string {
	return []string{shoulderWire, hipWire}
}

// operations is the three ops.
func operations() []string {
	return []string{"set", "add", "multiply"}
}

// only is a list of the one path.
func only(path string) []string {
	return []string{path}
}

// percentageWords is what the instruction says of a percentage.
func percentageWords() []string {
	return []string{"percentage", "1 + percent/100", "1 - percent/100", "{}"}
}

// otherWords is what the instruction must not say.
func otherWords() []string {
	return []string{"cranial", "nasal", "stature", "divide"}
}

// emptySpellings is two ways to write the empty object.
func emptySpellings() []string {
	return []string{`{}`, " {\n} \n"}
}

// foreigners is two actions that are not this contract's edit.
func foreigners() []contract.Action {
	return []contract.Action{foreignAction{}, (*Edit)(nil)}
}

// swap is goodReply with the first old made new.
func swap(old, replacement string) string {
	return strings.Replace(goodReply, old, replacement, 1)
}

// namedReply is one reply of a table of refusals.
type namedReply struct {
	name  string
	reply string
}

// namedScene is one scene of a table of refusals, with the edit and
// the part of the message the refusal must hold.
type namedScene struct {
	name   string
	source string
	edit   *Edit
	part   string
}

// badReplies is goodReply with exactly one thing wrong, a case at a
// time.
func badReplies() []namedReply {
	return []namedReply{
		{"an array", `[1]`},
		{"null", `null`},
		{"nothing", ``},
		{"cut off", `{"field":`},
		{"a second object", goodReply + ` {}`},
		{"a word after", goodReply + ` x`},
		{"a repeated field", `{"field":"a","field":"b","op":"set"}`},
		{"a repeated value", swap(`1.04}`, `1.04,"value":2}`)},
		{"no value", `{"field":"hip_breadth_ratio","op":"set"}`},
		{"an extra key", swap(`}`, `,"note":"x"}`)},
		{"another key", swap("value", "amount")},
		{"a field not held", swap("hip_", "head_")},
		{"a field in capitals", swap("hip_", "Hip_")},
		{"a field that is 1", swap(`"hip_breadth_ratio"`, `1`)},
		{"a null field", swap(`"hip_breadth_ratio"`, `null`)},
		{"an unknown op", swap("set", "divide")},
		{"an op in capitals", swap("set", "Set")},
		{"an op that is 1", swap(`"set"`, `1`)},
		{"a value in quotes", swap(`1.04`, `"1.04"`)},
		{"a null value", swap(`1.04`, `null`)},
		{"a true value", swap(`1.04`, `true`)},
		{"a list value", swap(`1.04`, `[1.04]`)},
	}
}

// badCuts is scenes with one thing wrong, and what the refusal says.
func badCuts() []namedScene {
	return []namedScene{
		{"no scene", noScene, nil, "no recipes"},
		{"no human", noHuman, nil, "found 0"},
		{"two humans", twoHumans, nil, `"first" "second"`},
		{"empty recipe name", emptyName, nil, "empty"},
		{"ratio is a word", sceneHead + wordRatio, nil, "hip-breadth"},
	}
}

// badResolves is documents and edits Resolve cannot work.
func badResolves() []namedScene {
	valid := validEdit()
	return []namedScene{
		{"no human", noHuman, valid, "recipe"},
		{"a ratio is a word", sceneHead + wordRatio, valid, "hip-breadth"},
		{"a ratio is infinite", sceneHead + infiniteRatio, valid, "decimal"},
		{"no parent mapping", sceneHead + noProportions, valid, "parent"},
		{"proportions is 3", sceneHead + scalarProportions, valid, "parent"},
		{"a field not held", sceneHead + bothRatios,
			&Edit{field: "head", operation: "set", value: 1}, "head"},
		{"an op not known", sceneHead + bothRatios,
			&Edit{field: hipWire, operation: "divide", value: 1}, "divide"},
		{"a value not a number", sceneHead + bothRatios,
			&Edit{field: hipWire, operation: "set", value: math.NaN()},
			"decimal"},
	}
}

// TestNameAndVersion pins the two constants the record keeps.
func TestNameAndVersion(t *testing.T) {
	editor := NewEditor()
	if editor.Name() != "body-ratio" || editor.Version() != 1 {
		t.Fatalf("got %q %d", editor.Name(), editor.Version())
	}
}

// TestNameAndVersionAreTheConstants is the anti-test: the methods give
// the constants, so changing the constant changes the method.
func TestNameAndVersionAreTheConstants(t *testing.T) {
	editor := NewEditor()
	if editor.Name() != Name || editor.Version() != Version {
		t.Fatalf("the methods give %q %d", editor.Name(), editor.Version())
	}
	if editor.Name() == "hand-length" || editor.Version() == 2 {
		t.Fatalf("a different contract answered")
	}
}

// TestInstructionNamesWhatTheModelNeeds checks the instruction says the
// fields, the ops, the percentage rule and the empty answer.
func TestInstructionNamesWhatTheModelNeeds(t *testing.T) {
	text := NewEditor().Instruction()
	wanted := slices.Concat(wireNames(), operations(), percentageWords())
	for _, part := range wanted {
		if !strings.Contains(text, part) {
			t.Fatalf("the instruction lacks %q", part)
		}
	}
}

// TestInstructionNamesNoOtherField is the anti-test: a ratio the
// contract does not edit is not offered.
func TestInstructionNamesNoOtherField(t *testing.T) {
	text := NewEditor().Instruction()
	for _, other := range otherWords() {
		if strings.Contains(text, other) {
			t.Fatalf("the instruction names %q", other)
		}
	}
}

// TestRecipesPathIsBuilt holds the one path built from constants.
func TestRecipesPathIsBuilt(t *testing.T) {
	path, err := recipesPath()
	if err != nil || path.String() != "scene.recipes" {
		t.Fatalf("got %v, %v", path, err)
	}
}

// TestRealReaderReadsTheRealScene says slayer's own reader, and not a
// mock that accepts anything, reads the real human scene, and reads it
// again after a ratio is edited.
func TestRealReaderReadsTheRealScene(t *testing.T) {
	source, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	reader := check.NewSetReader()
	if err := reader.Read("human.set.yaml", source); err != nil {
		t.Fatalf("the real scene was refused: %v", err)
	}
	edited := strings.Replace(string(source), `"hip-breadth": 0.98`,
		`"hip-breadth": 1.05`, 1)
	if edited == string(source) {
		t.Fatalf("the edit changed nothing")
	}
	if err := reader.Read("human.set.yaml", []byte(edited)); err != nil {
		t.Fatalf("the edited scene was refused: %v", err)
	}
}

// TestAntiRealReaderRefusesABrokenScene says the same reader does refuse
// a scene with a line it does not know.
func TestAntiRealReaderRefusesABrokenScene(t *testing.T) {
	source, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	broken := strings.Replace(string(source), `"scene": {`,
		`"scene": {"no_such_key_at_all": 1,`, 1)
	if err := check.NewSetReader().Read("human.set.yaml",
		[]byte(broken)); err == nil {
		t.Fatalf("a scene with an unknown key was read")
	}
}

// TestEveryRatioHasARange holds the table to the manufactory's names.
func TestEveryRatioHasARange(t *testing.T) {
	for _, entry := range ratios {
		low, high, found := primates.ProportionRange(entry.rangeName)
		if !found || low >= high {
			t.Fatalf("%q has no range: %v %v %v",
				entry.rangeName, low, high, found)
		}
	}
}

// TestUnknownRangeIsNotFound is the anti-test: a name the manufactory
// does not hold is not found.
func TestUnknownRangeIsNotFound(t *testing.T) {
	if _, _, found := primates.ProportionRange(hipWire); found {
		t.Fatalf("a wire name was found as a range")
	}
}

// TestCutRealScene reads the two ratios of the real scene.
func TestCutRealScene(t *testing.T) {
	state := mustCut(t, loadScene(t))
	if string(state.JSON()) != realState {
		t.Fatalf("got %s, want %s", state.JSON(), realState)
	}
}

// TestCutFollowsTheScene is the anti-test: a scene with the hip set to
// another number gives another state.
func TestCutFollowsTheScene(t *testing.T) {
	edited, _ := mustResolve(t, loadScene(t), goodReply)
	state := mustCut(t, edited)
	const want = `{"hip_breadth_ratio":1.04,"shoulder_breadth_ratio":1.03}`
	if string(state.JSON()) != want {
		t.Fatalf("got %s, want %s", state.JSON(), want)
	}
}

// TestCutReadsAnAbsentRatioAsOne checks the reference value.
func TestCutReadsAnAbsentRatioAsOne(t *testing.T) {
	state := mustCut(t, mustDocument(t, sceneHead+hipOnly))
	const want = `{"hip_breadth_ratio":0.98,"shoulder_breadth_ratio":1}`
	if string(state.JSON()) != want {
		t.Fatalf("got %s, want %s", state.JSON(), want)
	}
	bare := mustCut(t, mustDocument(t, sceneHead+noProportions))
	const wantBare = `{"hip_breadth_ratio":1,"shoulder_breadth_ratio":1}`
	if string(bare.JSON()) != wantBare {
		t.Fatalf("got %s, want %s", bare.JSON(), wantBare)
	}
}

// TestCutFindsTheHumanAmongRecipes is the anti-test of the refusal of
// two: with one human and one other recipe, the cut is made.
func TestCutFindsTheHumanAmongRecipes(t *testing.T) {
	state := mustCut(t, mustDocument(t, oneOfTwo))
	if string(state.JSON()) !=
		`{"hip_breadth_ratio":1,"shoulder_breadth_ratio":1}` {
		t.Fatalf("got %s", state.JSON())
	}
}

// TestCutRefusals puts one thing wrong in a scene at a time. Each
// refusal gives no state and names what was wrong.
func TestCutRefusals(t *testing.T) {
	for _, c := range badCuts() {
		t.Run(c.name, func(t *testing.T) {
			state, err := NewEditor().Cut(mustDocument(t, c.source))
			refusedWith(t, err, c.part)
			if state != nil {
				t.Fatalf("a refusal gave a state: %s", state.JSON())
			}
		})
	}
}

// TestCutRefusesAnInfiniteRatio checks a number the state cannot hold.
func TestCutRefusesAnInfiniteRatio(t *testing.T) {
	state, err := NewEditor().Cut(mustDocument(t, sceneHead+infiniteRatio))
	if err == nil || state != nil {
		t.Fatalf("got %v and %v", state, err)
	}
}

// TestSchemaBytes pins the schema for the real scene's state.
func TestSchemaBytes(t *testing.T) {
	editor := NewEditor()
	state := mustCut(t, loadScene(t))
	got, err := editor.Schema(state)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	const want = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
		`"oneOf":[{"additionalProperties":false,"properties":{},` +
		`"type":"object"},{"additionalProperties":false,"properties":` +
		`{"field":{"enum":["hip_breadth_ratio","shoulder_breadth_ratio"],` +
		`"type":"string"},"op":{"enum":["set","add","multiply"],` +
		`"type":"string"},"value":{"type":"number"}},` +
		`"required":["field","op","value"],"type":"object"}]}`
	if string(got) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	again, _ := editor.Schema(state)
	if string(again) != string(got) {
		t.Fatalf("the schema bytes changed between two calls")
	}
}

// stateOf makes a state from a map or stops the test.
func stateOf(t reporter, value any) *contract.State {
	t.Helper()
	state, err := contract.NewState(value)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	return state
}

// TestSchemaIsCutToState is the anti-test: another state, another
// enum.
func TestSchemaIsCutToState(t *testing.T) {
	state := stateOf(t, map[string]float64{"zeta": 1, "alpha": 2})
	got, err := NewEditor().Schema(state)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	if !strings.Contains(string(got), `"enum":["alpha","zeta"]`) ||
		strings.Contains(string(got), hipWire) {
		t.Fatalf("the enum does not follow the state: %s", got)
	}
}

// TestSchemaRefusals gives states a schema cannot be cut to.
func TestSchemaRefusals(t *testing.T) {
	empty := stateOf(t, map[string]float64{})
	words := stateOf(t, map[string]string{"a": "b"})
	for _, state := range []*contract.State{empty, words} {
		t.Run(state.Hash(), func(t *testing.T) {
			got, err := NewEditor().Schema(state)
			refusedWith(t, err)
			if got != nil {
				t.Fatalf("a refusal gave bytes: %s", got)
			}
		})
	}
}

// TestParseOneEdit reads a good reply in each op.
func TestParseOneEdit(t *testing.T) {
	state := mustCut(t, loadScene(t))
	for _, operation := range operations() {
		reply := replyFor(shoulderWire, operation, 1.5)
		action := mustParse(t, state, reply)
		want := shoulderWire + " " + operation + " 1.5"
		if action.Empty() || action.Line() != want {
			t.Fatalf("got empty %v line %q, want %q",
				action.Empty(), action.Line(), want)
		}
		if string(action.JSON()) != reply {
			t.Fatalf("got %s, want %s", action.JSON(), reply)
		}
	}
}

// TestParseRefusals changes exactly one thing in a good reply at a
// time. Each is the anti-test of TestParseOneEdit.
func TestParseRefusals(t *testing.T) {
	state := mustCut(t, loadScene(t))
	for _, c := range badReplies() {
		t.Run(c.name, func(t *testing.T) {
			action, err := NewEditor().Parse([]byte(c.reply), state)
			refusedWith(t, err)
			if action != nil {
				t.Fatalf("a refusal gave an action: %s", action.Line())
			}
		})
	}
}

// TestParseRefusesAStateWithoutNumbers gives a state Parse cannot read
// the fields of.
func TestParseRefusesAStateWithoutNumbers(t *testing.T) {
	state := stateOf(t, map[string]string{hipWire: "wide"})
	action, err := NewEditor().Parse([]byte(goodReply), state)
	refusedWith(t, err)
	if action != nil {
		t.Fatalf("a refusal gave an action")
	}
}

// TestParseEmptyEdit reads the empty object, in two spellings.
func TestParseEmptyEdit(t *testing.T) {
	state := mustCut(t, loadScene(t))
	for _, reply := range emptySpellings() {
		action := mustParse(t, state, reply)
		if !action.Empty() || string(action.JSON()) != `{}` {
			t.Fatalf("%q gave empty %v json %s",
				reply, action.Empty(), action.JSON())
		}
		if action.Line() == "" {
			t.Fatalf("the empty edit has no line")
		}
	}
}

// TestParseNonEmptyIsNotEmpty is the anti-test: one key added to the
// empty object and it is an edit, or a refusal, never empty.
func TestParseNonEmptyIsNotEmpty(t *testing.T) {
	state := mustCut(t, loadScene(t))
	if mustParse(t, state, goodReply).Empty() {
		t.Fatalf("an edit said it was empty")
	}
	action, err := NewEditor().Parse([]byte(`{"field":"x"}`), state)
	if err == nil || action != nil {
		t.Fatalf("one key gave %v and %v", action, err)
	}
}

// TestParseWritesCanonicalJSON checks key order and number spelling.
func TestParseWritesCanonicalJSON(t *testing.T) {
	state := mustCut(t, loadScene(t))
	shuffled := `{ "value": 1.040, "op": "set", "field": "hip_breadth_ratio" }`
	action := mustParse(t, state, shuffled)
	if string(action.JSON()) != goodReply {
		t.Fatalf("got %s, want %s", action.JSON(), goodReply)
	}
	other := mustParse(t, state, strings.Replace(shuffled, "1.040", "1.05", 1))
	if string(other.JSON()) == goodReply {
		t.Fatalf("two different edits gave the same JSON")
	}
}

// TestParseDropsTheSignOfZero checks minus zero is read as zero, as
// its canonical JSON is.
func TestParseDropsTheSignOfZero(t *testing.T) {
	state := mustCut(t, loadScene(t))
	got := mustParse(t, state, swap("1.04", "-0"))
	if got.Line() != hipWire+" set 0" || !strings.HasSuffix(
		string(got.JSON()), `"value":0}`) {
		t.Fatalf("got %q and %s", got.Line(), got.JSON())
	}
}

// TestParseKeepsTheSignOfOne is the anti-test: minus one stays minus.
func TestParseKeepsTheSignOfOne(t *testing.T) {
	state := mustCut(t, loadScene(t))
	got := mustParse(t, state, swap("1.04", "-1"))
	if got.Line() != hipWire+" set -1" {
		t.Fatalf("got %q", got.Line())
	}
}

// TestEditJSONIsACopy checks a caller cannot change the record.
func TestEditJSONIsACopy(t *testing.T) {
	action := mustParse(t, mustCut(t, loadScene(t)), goodReply)
	first := action.JSON()
	first[0] = 'x'
	if string(action.JSON()) != goodReply {
		t.Fatalf("the edit's bytes changed to %s", action.JSON())
	}
}

// TestTooLargeAValueIsRefused gives a number no float64 holds. It is
// refused at Parse or at Resolve, and nothing is written.
func TestTooLargeAValueIsRefused(t *testing.T) {
	document := loadScene(t)
	state := mustCut(t, document)
	reply := strings.Replace(goodReply, "1.04", "1e999", 1)
	action, err := NewEditor().Parse([]byte(reply), state)
	if err != nil {
		return
	}
	got, paths, err := NewEditor().Resolve(document, action)
	refusedWith(t, err)
	if got != nil || paths != nil {
		t.Fatalf("a refusal gave %v and %v", got, paths)
	}
}

// TestThreeTurnSession reproduces a real session: a set, an empty
// edit, and a multiply that only decimal arithmetic gets exactly.
func TestThreeTurnSession(t *testing.T) {
	source := loadScene(t)
	first, paths := mustResolve(t, source, replyFor(hipWire, "set", 1.04))
	if !slices.Equal(paths, only(hipPath)) {
		t.Fatalf("turn 1 paths: %v", paths)
	}
	if ratioAt(t, first, "hip-breadth") != 1.04 ||
		ratioAt(t, source, "hip-breadth") != .98 {
		t.Fatalf("turn 1 did not move the hip from 0.98 to 1.04 only")
	}
	same, none := mustResolve(t, first, `{}`)
	if same != first || len(none) != 0 {
		t.Fatalf("turn 2 changed something: %v", none)
	}
	reply := replyFor(shoulderWire, "multiply", 1.02)
	third, paths := mustResolve(t, same, reply)
	if !slices.Equal(paths, only(shoulderPath)) {
		t.Fatalf("turn 3 paths: %v", paths)
	}
	if got := ratioAt(t, third, "shoulder-breadth"); got != 1.0506 {
		t.Fatalf("1.03 times 1.02 gave %v, want 1.0506", got)
	}
	if ratioAt(t, third, "hip-breadth") != 1.04 {
		t.Fatalf("turn 3 lost turn 1")
	}
}

// TestADifferentFactorGivesADifferentRatio is the anti-test of turn 3:
// one other input, one other output.
func TestADifferentFactorGivesADifferentRatio(t *testing.T) {
	reply := replyFor(shoulderWire, "multiply", 1.03)
	got, _ := mustResolve(t, loadScene(t), reply)
	if ratioAt(t, got, "shoulder-breadth") != 1.0609 {
		t.Fatalf("1.03 times 1.03 gave %v", ratioAt(t, got, "shoulder-breadth"))
	}
}

// TestAddIsDecimal adds up to a bound that binary arithmetic misses.
func TestAddIsDecimal(t *testing.T) {
	got, _ := mustResolve(t, loadScene(t), replyFor(hipWire, "add", .14))
	if ratioAt(t, got, "hip-breadth") != 1.12 {
		t.Fatalf("0.98 plus 0.14 gave %v", ratioAt(t, got, "hip-breadth"))
	}
	down, _ := mustResolve(t, loadScene(t), replyFor(hipWire, "add", -.02))
	if ratioAt(t, down, "hip-breadth") != .96 {
		t.Fatalf("0.98 minus 0.02 gave %v", ratioAt(t, down, "hip-breadth"))
	}
}

// TestRangeEdges tries each side of each bound. A pair of cases differ
// by the one step that crosses it, so each is the anti-test of the
// other.
func TestRangeEdges(t *testing.T) {
	cases := []struct {
		field    string
		value    float64
		accepted bool
	}{
		{shoulderWire, .91, true}, {shoulderWire, .90, false},
		{shoulderWire, 1.10, true}, {shoulderWire, 1.11, false},
		{hipWire, .94, true}, {hipWire, .93, false},
		{hipWire, 1.12, true}, {hipWire, 1.13, false},
	}
	for _, c := range cases {
		reply := replyFor(c.field, "set", c.value)
		got, paths, err := resolveReply(t, loadScene(t), reply)
		if c.accepted && (err != nil || len(paths) != 1) {
			t.Fatalf("%s was refused: %v", reply, err)
		}
		if !c.accepted && (err == nil || got != nil || paths != nil) {
			t.Fatalf("%s was accepted: %v %v", reply, got, paths)
		}
	}
}

// TestRefusalNamesTheRange checks the message holds the range.
func TestRefusalNamesTheRange(t *testing.T) {
	_, _, err := resolveReply(t, loadScene(t), replyFor(hipWire, "set", 1.13))
	refusedWith(t, err, "hip breadth", "0.94", "1.12", "1.13")
	_, _, err = resolveReply(t, loadScene(t), replyFor(shoulderWire, "set", 1.13))
	refusedWith(t, err, "shoulder breadth", "0.91", "1.10")
}

// TestRangesDifferByField is the anti-test of the above: 1.11 is out of
// range for the shoulder and in range for the hip.
func TestRangesDifferByField(t *testing.T) {
	_, _, err := resolveReply(t, loadScene(t), replyFor(shoulderWire, "set", 1.11))
	refusedWith(t, err)
	_, _, err = resolveReply(t, loadScene(t), replyFor(hipWire, "set", 1.11))
	if err != nil {
		t.Fatalf("the hip refused 1.11: %v", err)
	}
}

// TestAbsentRatioStartsFromOne edits a ratio the scene does not hold.
func TestAbsentRatioStartsFromOne(t *testing.T) {
	document := mustDocument(t, sceneHead+hipOnly)
	reply := replyFor(shoulderWire, "multiply", 1.05)
	got, paths := mustResolve(t, document, reply)
	if ratioAt(t, got, "shoulder-breadth") != 1.05 || len(paths) != 1 {
		t.Fatalf("got %v %v", paths, got)
	}
	if document.Has(mustPath(t, strings.Split(shoulderPath, ".")...)) {
		t.Fatalf("the source gained a key")
	}
}

// TestResolveRefusals gives Resolve one thing it cannot do at a time.
func TestResolveRefusals(t *testing.T) {
	for _, c := range badResolves() {
		t.Run(c.name, func(t *testing.T) {
			got, paths, err := NewEditor().Resolve(
				mustDocument(t, c.source), c.edit)
			refusedWith(t, err, c.part)
			if got != nil || paths != nil {
				t.Fatalf("a refusal gave %v and %v", got, paths)
			}
		})
	}
}

// validEdit is a well-formed edit, set hip to 1.
func validEdit() *Edit {
	return &Edit{field: hipWire, operation: "set", value: 1}
}

// TestResolveRefusesAForeignAction checks the type assertion, and that
// the contract's own edit, the one thing changed, is accepted.
func TestResolveRefusesAForeignAction(t *testing.T) {
	document := loadScene(t)
	for _, action := range foreigners() {
		got, paths, err := NewEditor().Resolve(document, action)
		refusedWith(t, err)
		if got != nil || paths != nil {
			t.Fatalf("a refusal gave %v and %v", got, paths)
		}
	}
	_, _, err := NewEditor().Resolve(document, validEdit())
	if err != nil {
		t.Fatalf("the contract's own edit was refused: %v", err)
	}
}

// differingBytes is how many bytes of two equal-length texts differ.
func differingBytes(before, after string) int {
	count := 0
	for i := range min(len(before), len(after)) {
		if before[i] != after[i] {
			count++
		}
	}
	return count
}

// TestResolveChangesOnlyTheNumberInTheBytes writes the real scene
// after one edit, 0.98 to 1.04, and checks that nothing but those
// digits differs, whatever layout the writer gives. The first lines go
// to the log.
func TestResolveChangesOnlyTheNumberInTheBytes(t *testing.T) {
	source := loadScene(t)
	edited, _ := mustResolve(t, source, goodReply)
	before := mustBytes(t, source)
	after := mustBytes(t, edited)
	lines := strings.Split(after, "\n")
	t.Logf("%d bytes, %d lines; first lines:\n%s", len(after), len(lines),
		strings.Join(lines[:min(firstLines, len(lines))], "\n"))
	if len(before) != len(after) || differingBytes(before, after) != 3 {
		t.Fatalf("%d bytes differ, lengths %d and %d",
			differingBytes(before, after), len(before), len(after))
	}
}

// TestDifferingBytesCounts is the anti-test: equal texts differ in no
// byte, and one changed byte is one.
func TestDifferingBytesCounts(t *testing.T) {
	if differingBytes("abc", "abc") != 0 || differingBytes("abc", "abd") != 1 {
		t.Fatalf("the count is wrong")
	}
}

// TestResolveIsDeterministic gives the same bytes twice, and other
// bytes for another edit.
func TestResolveIsDeterministic(t *testing.T) {
	source := loadScene(t)
	one, _ := mustResolve(t, source, goodReply)
	two, _ := mustResolve(t, source, goodReply)
	other, _ := mustResolve(t, source, replyFor(hipWire, "set", 1.05))
	if mustBytes(t, one) != mustBytes(t, two) ||
		mustBytes(t, one) == mustBytes(t, other) {
		t.Fatalf("the bytes are not a function of document and edit")
	}
}

// TestLineOfTheEmptyEdit is a word a person can read.
func TestLineOfTheEmptyEdit(t *testing.T) {
	line := (&Edit{empty: true}).Line()
	if line != "no edit" || (&Edit{field: "a", operation: "b"}).Line() ==
		line {
		t.Fatalf("got %q", line)
	}
}

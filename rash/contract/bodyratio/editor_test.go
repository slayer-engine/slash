package bodyratio

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/manufactory/manufacture/animals/vertebrates/mammals/primates"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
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

// foreigners is two actions that are not this contract's edit: the
// generated mock of the Action interface, and a nil edit.
func foreigners(t *testing.T) []contract.Action {
	return []contract.Action{
		mocks.NewMockAction(gomock.NewController(t)), (*Edit)(nil)}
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

// TestNameAndVersion
//
//	tests: Editor.Name, Editor.Version
//	behaviour: the contract is called body-ratio and is at version 1
//	added: 2026-12-09
func TestNameAndVersion(t *testing.T) {
	editor := NewEditor()
	if editor.Name() != "body-ratio" || editor.Version() != 1 {
		t.Fatalf("got %q %d", editor.Name(), editor.Version())
	}
}

// TestNameAndVersionAreTheConstants
//
//	tests: Editor.Name, Editor.Version
//	behaviour: the name and version stay the same over repeated calls, on a made and a zero editor
//	added: 2026-12-09
//	anti-test of: TestNameAndVersion
func TestNameAndVersionAreTheConstants(t *testing.T) {
	// A Version that counts its calls passes the positive, which calls
	// it once, and fails on the second call here.
	for _, editor := range []*Editor{NewEditor(), {}} {
		for range 3 {
			if editor.Name() != Name || editor.Version() != Version {
				t.Fatalf("the methods give %q %d", editor.Name(), editor.Version())
			}
		}
	}
}

// TestInstructionNamesWhatTheModelNeeds
//
//	tests: Editor.Instruction
//	behaviour: the instruction names both fields, the three ops, the percentage rule and the empty answer
//	added: 2026-12-09
func TestInstructionNamesWhatTheModelNeeds(t *testing.T) {
	text := NewEditor().Instruction()
	wanted := slices.Concat(wireNames(), operations(), percentageWords())
	for _, part := range wanted {
		if !strings.Contains(text, part) {
			t.Fatalf("the instruction lacks %q", part)
		}
	}
}

// TestInstructionNamesNoOtherField
//
//	tests: Editor.Instruction
//	behaviour: the instruction offers no ratio, operation or word beyond the contract's own
//	added: 2026-12-09
//	anti-test of: TestInstructionNamesWhatTheModelNeeds
func TestInstructionNamesNoOtherField(t *testing.T) {
	text := NewEditor().Instruction()
	for _, other := range otherWords() {
		if strings.Contains(text, other) {
			t.Fatalf("the instruction names %q", other)
		}
	}
}

// humanOf reads the document with slayer's own set reader and gives the
// human its one recipe makes, or stops the test.
func humanOf(t reporter, document *setdoc.Document) primates.HumanSpec {
	t.Helper()
	parsed, err := set.DefaultReader().Read("human.set.yaml", document.Bytes())
	if err != nil {
		t.Fatalf("the reader refused the scene: %v", err)
	}
	recipe, found := parsed.Recipe(recipeName)
	if !found {
		t.Fatalf("the reader found no recipe called %s", recipeName)
	}
	row, err := recipe.Construction()
	if err != nil {
		t.Fatalf("Construction: %v", err)
	}
	spec, err := manufacture.HumanReference(*row)
	if err != nil {
		t.Fatalf("HumanReference: %v", err)
	}
	return spec
}

// TestResolveWritesWhatSlayersReaderReads
//
//	tests: Editor.Resolve
//	behaviour: after a hip edit, slayer's own set reader reads the human with the hip ratio asked for
//	added: 2026-12-09
func TestResolveWritesWhatSlayersReaderReads(t *testing.T) {
	got, _ := mustResolve(t, loadScene(t), goodReply)
	if hip := humanOf(t, got).Proportions.HipBreadth; hip != 1.04 {
		t.Fatalf("slayer's reader reads a hip ratio of %v, not 1.04", hip)
	}
}

// TestResolveLeavesTheOtherRatioAsSlayersReaderReadsIt
//
//	tests: Editor.Resolve
//	behaviour: after a hip edit, slayer's own set reader still reads the shoulder ratio as authored
//	added: 2026-12-09
//	anti-test of: TestResolveWritesWhatSlayersReaderReads
func TestResolveLeavesTheOtherRatioAsSlayersReaderReadsIt(t *testing.T) {
	// A Resolve that writes the value to both ratios passes the
	// positive, which reads only the hip, and moves the shoulder here.
	got, _ := mustResolve(t, loadScene(t), goodReply)
	if shoulder := humanOf(t, got).Proportions.ShoulderBreadth; shoulder != 1.03 {
		t.Fatalf("slayer's reader reads a shoulder ratio of %v, not 1.03", shoulder)
	}
}

// TestCutRealScene
//
//	tests: Editor.Cut
//	behaviour: the cut of the real scene holds its two authored ratios under their wire names
//	added: 2026-12-09
func TestCutRealScene(t *testing.T) {
	state := mustCut(t, loadScene(t))
	if string(state.JSON()) != realState {
		t.Fatalf("got %s, want %s", state.JSON(), realState)
	}
}

// TestCutFollowsTheScene
//
//	tests: Editor.Cut
//	behaviour: a scene whose hip ratio was edited gives a cut with the new hip ratio
//	added: 2026-12-09
//	anti-test of: TestCutRealScene
func TestCutFollowsTheScene(t *testing.T) {
	edited, _ := mustResolve(t, loadScene(t), goodReply)
	state := mustCut(t, edited)
	const want = `{"hip_breadth_ratio":1.04,"shoulder_breadth_ratio":1.03}`
	if string(state.JSON()) != want {
		t.Fatalf("got %s, want %s", state.JSON(), want)
	}
}

// TestCutReadsAnAbsentRatioAsOne
//
//	tests: Editor.Cut
//	behaviour: a ratio the scene does not hold is cut as 1, the reference value
//	added: 2026-12-09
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

// TestCutFindsTheHumanAmongRecipes
//
//	tests: Editor.Cut
//	behaviour: with one human recipe beside one that is not, the cut is made from the human
//	added: 2026-12-09
//	anti-test of: TestCutRefusals
func TestCutFindsTheHumanAmongRecipes(t *testing.T) {
	state := mustCut(t, mustDocument(t, oneOfTwo))
	if string(state.JSON()) !=
		`{"hip_breadth_ratio":1,"shoulder_breadth_ratio":1}` {
		t.Fatalf("got %s", state.JSON())
	}
}

// TestCutRefusals
//
//	tests: Editor.Cut
//	behaviour: a scene with no recipes, no human, two humans or a bad ratio gives no state and a named refusal
//	added: 2026-12-09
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

// TestCutRefusesAnInfiniteRatio
//
//	tests: Editor.Cut
//	behaviour: a ratio that is present but infinite is refused, and is not read as the absent value 1
//	added: 2026-12-09
//	anti-test of: TestCutReadsAnAbsentRatioAsOne
func TestCutRefusesAnInfiniteRatio(t *testing.T) {
	state, err := NewEditor().Cut(mustDocument(t, sceneHead+infiniteRatio))
	if err == nil || state != nil {
		t.Fatalf("got %v and %v", state, err)
	}
}

// TestSchemaBytes
//
//	tests: Editor.Schema
//	behaviour: the schema for the real scene's state is these exact bytes, the same on every call
//	added: 2026-12-09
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

// TestSchemaIsCutToState
//
//	tests: Editor.Schema
//	behaviour: another state gives another enum, so a model can name only what the state holds
//	added: 2026-12-09
//	anti-test of: TestSchemaBytes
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

// TestSchemaRefusals
//
//	tests: Editor.Schema
//	behaviour: a state with no field, or with a field that is not a number, gets no schema
//	added: 2026-12-09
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

// TestParseOneEdit
//
//	tests: Editor.Parse, Edit.Empty, Edit.Line, Edit.JSON
//	behaviour: a well-formed reply in each of the three ops is read as one edit that says what it holds
//	added: 2026-12-09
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

// TestParseRefusals
//
//	tests: Editor.Parse
//	behaviour: a good reply with exactly one thing wrong, a case at a time, gives no action and a refusal
//	added: 2026-12-09
//	anti-test of: TestParseOneEdit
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

// TestParseRefusesAStateWithoutNumbers
//
//	tests: Editor.Parse
//	behaviour: a good reply is refused when the state it is read against holds a field that is not a number
//	added: 2026-12-09
func TestParseRefusesAStateWithoutNumbers(t *testing.T) {
	state := stateOf(t, map[string]string{hipWire: "wide"})
	action, err := NewEditor().Parse([]byte(goodReply), state)
	refusedWith(t, err)
	if action != nil {
		t.Fatalf("a refusal gave an action")
	}
}

// TestParseEmptyEdit
//
//	tests: Editor.Parse, Edit.Empty, Edit.Line, Edit.JSON
//	behaviour: the empty object, in two spellings, is read as the empty edit with a line and JSON {}
//	added: 2026-12-09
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

// TestParseNonEmptyIsNotEmpty
//
//	tests: Editor.Parse, Edit.Empty
//	behaviour: an object with a key is an edit or a refusal and is never read as the empty edit
//	added: 2026-12-09
//	anti-test of: TestParseEmptyEdit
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

// TestParseWritesCanonicalJSON
//
//	tests: Editor.Parse, Edit.JSON
//	behaviour: a reply with shuffled keys and a long number is recorded with sorted keys and a short one
//	added: 2026-12-09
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

// TestParseDropsTheSignOfZero
//
//	tests: Editor.Parse, Edit.Line
//	behaviour: a value of minus zero is read as zero, as its canonical JSON is
//	added: 2026-12-09
func TestParseDropsTheSignOfZero(t *testing.T) {
	state := mustCut(t, loadScene(t))
	got := mustParse(t, state, swap("1.04", "-0"))
	if got.Line() != hipWire+" set 0" || !strings.HasSuffix(
		string(got.JSON()), `"value":0}`) {
		t.Fatalf("got %q and %s", got.Line(), got.JSON())
	}
}

// TestParseKeepsTheSignOfOne
//
//	tests: Editor.Parse, Edit.Line
//	behaviour: a value of minus one keeps its sign, so only zero loses it
//	added: 2026-12-09
//	anti-test of: TestParseDropsTheSignOfZero
func TestParseKeepsTheSignOfOne(t *testing.T) {
	state := mustCut(t, loadScene(t))
	got := mustParse(t, state, swap("1.04", "-1"))
	if got.Line() != hipWire+" set -1" {
		t.Fatalf("got %q", got.Line())
	}
}

// TestEditJSONIsACopy
//
//	tests: Edit.JSON
//	behaviour: changing the bytes an edit gave leaves the edit's own record as it was
//	added: 2026-12-09
func TestEditJSONIsACopy(t *testing.T) {
	action := mustParse(t, mustCut(t, loadScene(t)), goodReply)
	first := action.JSON()
	first[0] = 'x'
	if string(action.JSON()) != goodReply {
		t.Fatalf("the edit's bytes changed to %s", action.JSON())
	}
}

// TestTooLargeAValueIsRefused
//
//	tests: Editor.Parse
//	behaviour: a number no float64 holds, 1e999, is refused by Parse with the package's refusal, no action
//	added: 2026-12-09
func TestTooLargeAValueIsRefused(t *testing.T) {
	state := mustCut(t, loadScene(t))
	reply := strings.Replace(goodReply, "1.04", "1e999", 1)
	action, err := NewEditor().Parse([]byte(reply), state)
	refusedWith(t, err)
	if action != nil {
		t.Fatalf("a refusal gave %v", action)
	}
}

// TestThreeTurnSession
//
//	tests: Editor.Resolve
//	behaviour: a set, an empty edit and a multiply in turn give the exact decimal results of each
//	added: 2026-12-09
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

// TestADifferentFactorGivesADifferentRatio
//
//	tests: Editor.Resolve
//	behaviour: another factor on the same ratio gives another exact result
//	added: 2026-12-09
//	anti-test of: TestThreeTurnSession
func TestADifferentFactorGivesADifferentRatio(t *testing.T) {
	reply := replyFor(shoulderWire, "multiply", 1.03)
	got, _ := mustResolve(t, loadScene(t), reply)
	if ratioAt(t, got, "shoulder-breadth") != 1.0609 {
		t.Fatalf("1.03 times 1.03 gave %v", ratioAt(t, got, "shoulder-breadth"))
	}
}

// TestAddIsDecimal
//
//	tests: Editor.Resolve
//	behaviour: adding a signed amount gives the exact decimal sum that binary arithmetic misses
//	added: 2026-12-09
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

// TestRangeEdges
//
//	tests: Editor.Resolve
//	behaviour: each bound of each range accepts its own value and refuses the step that crosses it
//	added: 2026-12-09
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

// TestRefusalNamesTheRange
//
//	tests: Editor.Resolve
//	behaviour: the refusal of a result outside the range names the ratio, its range and the result
//	added: 2026-12-09
func TestRefusalNamesTheRange(t *testing.T) {
	_, _, err := resolveReply(t, loadScene(t), replyFor(hipWire, "set", 1.13))
	refusedWith(t, err, "hip breadth", "0.94", "1.12", "1.13")
	_, _, err = resolveReply(t, loadScene(t), replyFor(shoulderWire, "set", 1.13))
	refusedWith(t, err, "shoulder breadth", "0.91", "1.10")
}

// TestRangesDifferByField
//
//	tests: Editor.Resolve
//	behaviour: 1.11 is outside the shoulder's range and inside the hip's, so each field has its own
//	added: 2026-12-09
//	anti-test of: TestRangeEdges
func TestRangesDifferByField(t *testing.T) {
	_, _, err := resolveReply(t, loadScene(t), replyFor(shoulderWire, "set", 1.11))
	refusedWith(t, err)
	_, _, err = resolveReply(t, loadScene(t), replyFor(hipWire, "set", 1.11))
	if err != nil {
		t.Fatalf("the hip refused 1.11: %v", err)
	}
}

// TestAbsentRatioStartsFromOne
//
//	tests: Editor.Resolve
//	behaviour: a multiply on a ratio the scene lacks starts from 1 and adds the key to the copy only
//	added: 2026-12-09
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

// TestResolveRefusals
//
//	tests: Editor.Resolve
//	behaviour: a scene or an edit Resolve cannot work gives no document, no paths and a named refusal
//	added: 2026-12-09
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

// TestResolveRefusesAForeignAction
//
//	tests: Editor.Resolve
//	behaviour: an action this contract did not parse, mock or nil, is refused with nothing given back
//	added: 2026-12-09
func TestResolveRefusesAForeignAction(t *testing.T) {
	document := loadScene(t)
	for _, action := range foreigners(t) {
		got, paths, err := NewEditor().Resolve(document, action)
		refusedWith(t, err)
		if got != nil || paths != nil {
			t.Fatalf("a refusal gave %v and %v", got, paths)
		}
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

// TestResolveChangesOnlyTheNumberInTheBytes
//
//	tests: Editor.Resolve
//	behaviour: one edit of the real scene, 0.98 to 1.04, changes those three digits and no other byte
//	added: 2026-12-09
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

// TestResolveIsDeterministic
//
//	tests: Editor.Resolve
//	behaviour: one document and one edit give the same bytes and the same path twice
//	added: 2026-12-09
func TestResolveIsDeterministic(t *testing.T) {
	source := loadScene(t)
	one, onePaths := mustResolve(t, source, goodReply)
	two, twoPaths := mustResolve(t, source, goodReply)
	if mustBytes(t, one) != mustBytes(t, two) ||
		!slices.Equal(onePaths, twoPaths) {
		t.Fatalf("the bytes are not a function of document and edit")
	}
}

// TestLineOfTheEmptyEdit
//
//	tests: Edit.Line
//	behaviour: the empty edit reads no edit, a line unlike that of an edit with a field
//	added: 2026-12-09
func TestLineOfTheEmptyEdit(t *testing.T) {
	line := (&Edit{empty: true}).Line()
	if line != "no edit" || (&Edit{field: "a", operation: "b"}).Line() ==
		line {
		t.Fatalf("got %q", line)
	}
}

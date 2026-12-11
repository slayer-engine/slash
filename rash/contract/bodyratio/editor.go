// Package bodyratio is the contract for one edit to one of two body
// ratios of an adult human in a scene: shoulder breadth or hip breadth.
// An answer is a field, an op and a value. The ops are set, add and
// multiply, worked in decimal arithmetic so a result does not depend on
// binary rounding along the way.
package bodyratio

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math/big"
	"slices"

	"github.com/slayer-engine/manufactory/manufacture/animals/vertebrates/mammals/primates"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// Name is the contract's name.
const Name = "body-ratio"

// Version is the version of the action's shape: an object with exactly
// field, op and value, or the empty object.
const Version = 1

const (
	// operationSet replaces the ratio with the value.
	operationSet = "set"

	// operationAdd adds the value, which may be negative, to the ratio.
	operationAdd = "add"

	// operationMultiply multiplies the ratio by the value.
	operationMultiply = "multiply"

	// fieldKey, operationKey and valueKey are the three keys of an edit.
	fieldKey     = "field"
	operationKey = "op"
	valueKey     = "value"

	// editKeyCount is how many keys an edit has: field, op and value.
	editKeyCount = 3

	// absentRatio is what a ratio the scene does not hold reads as: the
	// reference dimension, as the manufactory reads it.
	absentRatio = 1.0

	// objectKind is the kind of a JSON value that is an object.
	objectKind jsontext.Kind = '{'

	// numberKind is the kind of a JSON value that is a number.
	numberKind jsontext.Kind = '0'

	// humanKey and proportionsKey lead from a recipe to its ratios.
	humanKey       = "human"
	proportionsKey = "proportions"

	// schemaDialect names the JSON Schema draft the schema is written in.
	schemaDialect = "https://json-schema.org/draft/2020-12/schema"

	// emptyLine is the line of the empty edit.
	emptyLine = "no edit"
)

// actionInstruction is the text a model is given before the state.
const actionInstruction = "Return one JSON Slayer human edit with field, " +
	"op and value. Allowed fields are shoulder_breadth_ratio and " +
	"hip_breadth_ratio. Operations: set replaces the current ratio; add " +
	"adds a signed amount; multiply uses a factor. For a percentage " +
	"increase use multiply and value 1 + percent/100. For a percentage " +
	"decrease use multiply and value 1 - percent/100. Emit only the " +
	"requested edit. Preserve the other controls and all other scene " +
	"state. If the request is not an edit to these controls, answer " +
	"with the empty object {}. The current controls follow."

// ratio is one of the two ratios: the model's name for it, its key in a
// set file, and the name the manufactory declares its range under.
type ratio struct {
	wire      string
	key       string
	rangeName string
}

// ratios is the two ratios, in the order paths are held.
var ratios = []ratio{
	{"shoulder_breadth_ratio", "shoulder-breadth", "shoulder breadth"},
	{"hip_breadth_ratio", "hip-breadth", "hip breadth"},
}

// recipesKeys lead to the mapping of recipes in a set file.
var recipesKeys = []string{"scene", "recipes"}

// recipesPath is the path of the recipes, or the refusal of setdoc.
func recipesPath() (*setdoc.Path, error) {
	return setdoc.NewPath(recipesKeys...)
}

// Editor is the body-ratio contract. It edits the proportions of the one
// recipe in a scene that makes a human
// (scene.recipes.NAME.human.proportions). A ratio absent from the scene
// reads as 1, the reference, as the manufactory reads it.
type Editor struct{}

// NewEditor makes the contract.
func NewEditor() *Editor {
	return &Editor{}
}

// Name is Name.
func (editor *Editor) Name() string {
	return Name
}

// Version is Version.
func (editor *Editor) Version() int {
	return Version
}

// Instruction is the fixed text a model is given: the two fields, the
// three ops, how a percentage becomes a multiply, and that an unrelated
// question is answered with the empty object.
func (editor *Editor) Instruction() string {
	return actionInstruction
}

// Cut is the two ratios of the scene's human, under the wire names
// shoulder_breadth_ratio and hip_breadth_ratio. It refuses a scene with
// no human recipe and a scene with more than one.
func (editor *Editor) Cut(document *setdoc.Document) (*contract.State, error) {
	paths, err := locate(document)
	if err != nil {
		return nil, err
	}
	values := make(map[string]float64, len(ratios))
	for i, entry := range ratios {
		values[entry.wire], err = readRatio(document, paths[i])
		if err != nil {
			return nil, err
		}
	}
	return contract.NewState(values)
}

// Schema is the JSON schema of an answer: the empty object, or an
// object with exactly field (one of state's fields), op (set, add or
// multiply) and value (a number).
func (editor *Editor) Schema(state *contract.State) ([]byte, error) {
	fields, err := stateFields(state)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("rash/contract/bodyratio: the state holds " +
			"no field, and an answer needs one to name")
	}
	schema := map[string]any{
		"$schema": schemaDialect,
		"oneOf":   []any{emptySchema(), editSchema(fields)},
	}
	return json.Marshal(schema, json.Deterministic(true))
}

// Parse reads reply as one edit. It refuses a reply that is not one JSON
// object, a repeated key, anything after the object, a key other than
// field, op and value, a field state does not hold, an op that is not
// set, add or multiply, and a value that is not a number.
func (editor *Editor) Parse(
	reply []byte, state *contract.State,
) (contract.Action, error) {
	var members map[string]jsontext.Value
	err := json.Unmarshal(reply, &members)
	if err != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: the reply was "+
			"not exactly one object with no repeated key and nothing "+
			"after it: %w", err)
	}
	wire := jsontext.Value(bytes.Clone(bytes.TrimSpace(reply)))
	if wire.Kind() != objectKind || wire.Canonicalize() != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: the reply was " +
			"not a JSON object, and exactly one was needed")
	}
	if len(members) == 0 {
		return &Edit{empty: true, wire: wire}, nil
	}
	edit, err := parseEdit(members, state, wire)
	if err != nil {
		return nil, err
	}
	return edit, nil
}

// Resolve applies an edit made by Parse to document, and gives the new
// document and the one set path the edit was allowed to change. It
// refuses an action that is not this contract's, and a result outside
// the manufactory's range for that ratio, naming the range. An empty
// edit gives document back and no paths.
func (editor *Editor) Resolve(
	document *setdoc.Document, action contract.Action,
) (*setdoc.Document, []string, error) {
	edit, ok := action.(*Edit)
	if !ok || edit == nil {
		return nil, nil, fmt.Errorf("rash/contract/bodyratio: the action " +
			"was not one this contract parsed, and a body-ratio edit " +
			"was needed")
	}
	if edit.empty {
		return document, nil, nil
	}
	index := slices.IndexFunc(ratios, func(entry ratio) bool {
		return entry.wire == edit.field
	})
	if index < 0 {
		return nil, nil, fmt.Errorf("rash/contract/bodyratio: the field "+
			"%q is not one of the two ratios", edit.field)
	}
	paths, err := locate(document)
	if err != nil {
		return nil, nil, err
	}
	return resolveRatio(document, edit, ratios[index], paths[index])
}

// Edit is one parsed body-ratio action. The zero Edit is not usable;
// Parse makes them.
type Edit struct {
	field     string
	operation string
	value     float64
	empty     bool
	wire      []byte
}

// Empty says the model declined.
func (edit *Edit) Empty() bool {
	return edit.empty
}

// Line is the edit in one line: the field, the op and the value.
func (edit *Edit) Line() string {
	if edit.empty {
		return emptyLine
	}
	return fmt.Sprintf("%s %s %v", edit.field, edit.operation, edit.value)
}

// JSON is the edit as the model gave it, in canonical form.
func (edit *Edit) JSON() []byte {
	return slices.Clone(edit.wire)
}

// recipeTails is the keys that follow a recipe's name: first the way to
// its human, then the way to each ratio, in the order of ratios.
func recipeTails() [][]string {
	human := []string{humanKey}
	tails := [][]string{human}
	for _, entry := range ratios {
		tail := []string{humanKey, proportionsKey, entry.key}
		tails = append(tails, tail)
	}
	return tails
}

// recipePaths is the path to the human of the recipe called name, then
// the path to each ratio of it. It refuses a name that cannot be a key.
func recipePaths(name string) ([]*setdoc.Path, error) {
	tails := recipeTails()
	paths := make([]*setdoc.Path, 0, len(tails))
	for _, tail := range tails {
		keys := append(slices.Clone(recipesKeys), name)
		path, err := setdoc.NewPath(append(keys, tail...)...)
		if err != nil {
			return nil, fmt.Errorf("rash/contract/bodyratio: the recipe "+
				"%q cannot be addressed: %w", name, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// locate is the path of each ratio, in the order of ratios, in the one
// recipe of document that makes a human. It refuses a scene with no
// recipes, and one with no human or more than one.
func locate(document *setdoc.Document) ([]*setdoc.Path, error) {
	recipes, err := recipesPath()
	if err != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: the recipes "+
			"cannot be addressed: %w", err)
	}
	names, err := document.Keys(recipes)
	if err != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: the scene has "+
			"no recipes to read: %w", err)
	}
	var humans []string
	var chosen []*setdoc.Path
	for _, name := range names {
		paths, err := recipePaths(name)
		if err != nil {
			return nil, err
		}
		if document.Has(paths[0]) {
			humans = append(humans, name)
			chosen = paths[1:]
		}
	}
	if len(humans) != 1 {
		return nil, fmt.Errorf("rash/contract/bodyratio: exactly one "+
			"recipe must make a human, found %d: %q", len(humans), humans)
	}
	return chosen, nil
}

// readRatio is the number at path, or the reference where the scene
// holds none. It refuses a value that is not a number.
func readRatio(document *setdoc.Document, path *setdoc.Path) (float64, error) {
	if !document.Has(path) {
		return absentRatio, nil
	}
	value, err := document.Number(path)
	if err != nil {
		return 0, fmt.Errorf("rash/contract/bodyratio: a ratio could not "+
			"be read: %w", err)
	}
	return value, nil
}

// resolveRatio works edit on the ratio at path, checks the result
// against the manufactory's range for it and writes it. A range the
// manufactory does not hold reads as 0 to 0, which refuses every
// result; a test holds both names found.
func resolveRatio(
	document *setdoc.Document, edit *Edit, entry ratio, path *setdoc.Path,
) (*setdoc.Document, []string, error) {
	current, err := readRatio(document, path)
	if err != nil {
		return nil, nil, err
	}
	result, err := applyDecimal(current, edit.value, edit.operation)
	if err != nil {
		return nil, nil, err
	}
	low, high, _ := primates.ProportionRange(entry.rangeName)
	if result < low || result > high {
		return nil, nil, fmt.Errorf("rash/contract/bodyratio: %s %s %v "+
			"gives %v, outside the manufactory's range %.2f to %.2f "+
			"for %s", edit.field, edit.operation, edit.value, result,
			low, high, entry.rangeName)
	}
	written, err := document.WithNumber(path, result)
	if err != nil {
		return nil, nil, fmt.Errorf("rash/contract/bodyratio: the result "+
			"could not be written: %w", err)
	}
	return written, []string{path.String()}, nil
}

// applyDecimal works operation on current and value as exact decimals,
// so the result does not depend on binary rounding along the way, and
// gives the nearest float64. It refuses an operand that is not a finite
// number and an operation that is not set, add or multiply.
func applyDecimal(current, value float64, operation string) (float64, error) {
	left, leftOK := new(big.Rat).SetString(fmt.Sprint(current))
	right, rightOK := new(big.Rat).SetString(fmt.Sprint(value))
	if !leftOK || !rightOK {
		return 0, fmt.Errorf("rash/contract/bodyratio: %v and %v could "+
			"not be read as decimals, and finite numbers were needed",
			current, value)
	}
	switch operation {
	case operationSet:
		left = right
	case operationAdd:
		left.Add(left, right)
	case operationMultiply:
		left.Mul(left, right)
	default:
		return 0, fmt.Errorf("rash/contract/bodyratio: the operation %q "+
			"is not set, add or multiply", operation)
	}
	result, _ := left.Float64()
	return result, nil
}

// stateFields is the keys of state, sorted. It refuses a state that
// holds something other than numbers.
func stateFields(state *contract.State) ([]string, error) {
	var values map[string]float64
	err := json.Unmarshal(state.JSON(), &values)
	if err != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: the state holds "+
			"something other than numbers: %w", err)
	}
	return slices.Sorted(maps.Keys(values)), nil
}

// emptySchema is the schema of the empty object.
func emptySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           map[string]any{},
		"additionalProperties": false,
	}
}

// editSchema is the schema of an object with exactly field, op and
// value, field being one of fields.
func editSchema(fields []string) map[string]any {
	operations := allowedOperations()
	properties := map[string]any{
		fieldKey:     map[string]any{"type": "string", "enum": fields},
		operationKey: map[string]any{"type": "string", "enum": operations},
		valueKey:     map[string]any{"type": "number"},
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             editKeys(),
		"additionalProperties": false,
	}
}

// parseEdit reads the members of a non-empty reply as an edit. It
// refuses members other than exactly field, op and value, and a member
// that is not what that key takes.
func parseEdit(
	members map[string]jsontext.Value, state *contract.State,
	wire jsontext.Value,
) (*Edit, error) {
	absent := slices.ContainsFunc(editKeys(), func(key string) bool {
		_, present := members[key]
		return !present
	})
	if len(members) != editKeyCount || absent {
		return nil, fmt.Errorf("rash/contract/bodyratio: the reply must "+
			"have exactly field, op and value, and it had %d keys, "+
			"%v", len(members), slices.Sorted(maps.Keys(members)))
	}
	fields, err := stateFields(state)
	if err != nil {
		return nil, err
	}
	field, err := parseWord(members[fieldKey], fieldKey, fields)
	if err != nil {
		return nil, err
	}
	operation, err := parseWord(members[operationKey], operationKey,
		allowedOperations())
	if err != nil {
		return nil, err
	}
	var value float64
	raw := members[valueKey]
	if raw.Kind() != numberKind || json.Unmarshal(raw, &value) != nil {
		return nil, fmt.Errorf("rash/contract/bodyratio: value must be a "+
			"number, and it was %s", raw)
	}
	if value == 0 {
		value = 0 // canonical JSON has no negative zero; neither does Line
	}
	return &Edit{field: field, operation: operation, value: value,
		wire: wire}, nil
}

// editKeys is the three keys an edit has.
func editKeys() []string {
	return []string{fieldKey, operationKey, valueKey}
}

// allowedOperations is the three ops.
func allowedOperations() []string {
	return []string{operationSet, operationAdd, operationMultiply}
}

// parseWord reads raw as text that must be one of allowed. It refuses
// a value that is not text and text that is not in allowed.
func parseWord(
	raw jsontext.Value, key string, allowed []string,
) (string, error) {
	var word string
	if json.Unmarshal(raw, &word) != nil || !slices.Contains(allowed, word) {
		return "", fmt.Errorf("rash/contract/bodyratio: %s must be one of "+
			"%q, and it was %s", key, allowed, raw)
	}
	return word, nil
}

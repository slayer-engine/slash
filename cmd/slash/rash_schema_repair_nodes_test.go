package main

import (
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// schemaFailure is what the schema says of the instance, both as JSON.
func schemaFailure(t *testing.T, schema, instance string) error {
	t.Helper()
	document, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", document); err != nil {
		t.Fatal(err)
	}
	compiled, err := compiler.Compile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	value, err := jsonschema.UnmarshalJSON(strings.NewReader(instance))
	if err != nil {
		t.Fatal(err)
	}
	return compiled.Validate(value)
}

// TestARefusedFieldIsRepairedWithTheSchemaBlockOfItsOwnRule
//
//	tests: repairSchemaGuidance
//	behaviour: two refused fields of a small schema each get a block naming where they failed
//	added: 2026-12-11
func TestARefusedFieldIsRepairedWithTheSchemaBlockOfItsOwnRule(t *testing.T) {
	const schema = `{"properties":{"a":{"maximum":1},"b":{"maximum":2}}}`
	problem := schemaFailure(t, schema, `{"a":5,"b":7}`)
	hint := repairSchemaGuidance([]byte(schema), problem)
	wants(t, hint, `at ["a"]`, `at ["b"]`, `"maximum":1`, `"maximum":2`)
}

// TestARuleThatIsNoObjectOrBeyondTheThirdFailureGivesNoBlock
//
//	tests: repairSchemaGuidance
//	behaviour: a field barred by a false schema has no block, and a fourth failing field gets none
//	added: 2026-12-11
//	anti-test of: TestARefusedFieldIsRepairedWithTheSchemaBlockOfItsOwnRule
func TestARuleThatIsNoObjectOrBeyondTheThirdFailureGivesNoBlock(t *testing.T) {
	// A repair that gave a block for every failure passes the positive test
	// and fails here.
	const barred = `{"properties":{"a":false}}`
	if hint := repairSchemaGuidance([]byte(barred), schemaFailure(t, barred, `{"a":1}`)); hint != "" {
		t.Errorf("a false schema gave %q", hint)
	}
	const many = `{"properties":{"a":{"maximum":1},"b":{"maximum":1},"c":{"maximum":1},"d":{"maximum":1}}}`
	hint := repairSchemaGuidance([]byte(many), schemaFailure(t, many, `{"a":5,"b":5,"c":5,"d":5}`))
	if count := strings.Count(hint, "Checked schema for the failing field"); count != 3 {
		t.Errorf("%d blocks for four failures: %q", count, hint)
	}
}

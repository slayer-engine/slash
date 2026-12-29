package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// TestTheCheckoutSchemaIsCompactedIntoTheModelsAnswerShape
//
//	tests: loadSchema, readSchemaSource, compactSchema
//	behaviour: the checkout's schema becomes an object of a set and a cannot_express list, with no edits
//	added: 2026-12-11
func TestTheCheckoutSchemaIsCompactedIntoTheModelsAnswerShape(t *testing.T) {
	root := t.TempDir()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	raw, err := loadSchema(root)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Properties["set"] == nil ||
		answer.Properties["cannot_express"] == nil || len(answer.Required) != 2 {
		t.Fatalf("got %s: %v", raw, err)
	}
}

// TestAMissingOrUnreadableSchemaIsRefusedWithTheReason
//
//	tests: loadSchema, readSchemaSource, compactSchema
//	behaviour: a checkout with no schema, and schema text that is not JSON, are refused
//	added: 2026-12-11
//	anti-test of: TestTheCheckoutSchemaIsCompactedIntoTheModelsAnswerShape
func TestAMissingOrUnreadableSchemaIsRefusedWithTheReason(t *testing.T) {
	// A loader that compacted an empty schema passes the compacting test and
	// fails here.
	if _, err := loadSchema(t.TempDir()); err == nil || !strings.Contains(err.Error(), "rash: no set schema") {
		t.Errorf("a missing schema gave %v", err)
	}
	if _, err := compactSchema([]byte("not json")); err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("unreadable text gave %v", err)
	}
}

// TestAReferenceWithEscapedSlashesAndTildesFindsItsDefinition
//
//	tests: shrinker.definition
//	behaviour: a reference spelling a slash as ~1 and a tilde as ~0 resolves to that definition
//	added: 2026-12-11
func TestAReferenceWithEscapedSlashesAndTildesFindsItsDefinition(t *testing.T) {
	cut := shrinker{definitions: map[string]any{
		"a/b": map[string]any{"type": "slash"},
		"c~d": map[string]any{"type": "tilde"},
	}}
	if cut.definition(definitionPrefix + "a~1b")["type"] != "slash" || cut.definition(definitionPrefix + "c~0d")["type"] != "tilde" {
		t.Fatal("an escaped reference was not found")
	}
}

// TestAReferenceThatSpellsNoEscapeIsLookedUpAsWritten
//
//	tests: shrinker.definition
//	behaviour: a plain reference finds its definition and an unknown one finds nothing
//	added: 2026-12-11
//	anti-test of: TestAReferenceWithEscapedSlashesAndTildesFindsItsDefinition
func TestAReferenceThatSpellsNoEscapeIsLookedUpAsWritten(t *testing.T) {
	// A lookup that unescaped every name passes the escape test and fails here.
	cut := shrinker{definitions: map[string]any{"plain": map[string]any{"type": "plain"}}}
	if cut.definition(definitionPrefix + "plain")["type"] != "plain" || len(cut.definition(definitionPrefix+"a~1b")) != 0 {
		t.Fatal("a plain reference was mis-resolved")
	}
}

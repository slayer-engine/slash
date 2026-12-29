package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// TestRepairGivesNothingForUnreadableSchemaTextOrNoText
//
//	tests: repairSchemaGuidance
//	behaviour: empty text and text that is not JSON give no repair context for a real schema failure
//	added: 2026-12-11
//	anti-test of: TestLocalRepairUsesTheReadersActualField
func TestRepairGivesNothingForUnreadableSchemaTextOrNoText(t *testing.T) {
	// A repair that invented context without the schema passes the field test
	// and fails here.
	_, _, problem := (rashSession{}).check(strings.Replace(plinthExample, `"wide": 44`, `"wide": -8`, 1), request{})
	for _, raw := range [][]byte{nil, []byte("not json")} {
		if hint := repairSchemaGuidance(raw, problem); hint != "" {
			t.Errorf("%q gave %q", raw, hint)
		}
	}
}

// TestLocalRepairUsesTheReadersActualField
//
//	tests: repairSchemaGuidance
//	behaviour: a bad film width is repaired with its real schema field and limits, within the byte cap
//	added: 2026-12-11
func TestLocalRepairUsesTheReadersActualField(t *testing.T) {
	raw := set.EcosystemV2Schema()
	// An unfamiliar camera name must locate the native field and its real limits.
	reply := strings.Replace(plinthExample, `"wide": 44`, `"wide": -8`, 1)
	if reply == plinthExample {
		t.Fatal("reference camera changed")
	}
	_, _, problem := (rashSession{}).check(reply, request{})
	hint := repairSchemaGuidance(raw, problem)
	wants(t, hint, `"scene","film","wide"`, `"maximum"`)
	if len(hint) > 3600 || repairSchemaGuidance(raw, errors.New("no schema failure")) != "" {
		t.Fatal("unexpected schema repair context")
	}
}

// TestAPointerIntoAPlainValueFindsNothing
//
//	tests: schemaPointer
//	behaviour: a pointer that goes below a number or text finds nothing
//	added: 2026-12-11
//	anti-test of: TestLocalRepairPointerHandlesEscapesAndChoices
func TestAPointerIntoAPlainValueFindsNothing(t *testing.T) {
	// A lookup that returned the last value it met passes the pointer test
	// and fails here.
	document := map[string]any{"a": 3, "b": "text"}
	if schemaPointer(document, "/a/b") != nil || schemaPointer(document, "/b/0") != nil {
		t.Fatal("a pointer went below a plain value")
	}
}

// TestLocalRepairPointerHandlesEscapesAndChoices
//
//	tests: schemaPointer
//	behaviour: escaped slashes and tildes and list positions resolve, and bad positions find nothing
//	added: 2026-12-11
func TestLocalRepairPointerHandlesEscapesAndChoices(t *testing.T) {
	document := map[string]any{"a/b": []any{map[string]any{"x~y": 3}}}
	if schemaPointer(document, "/a~1b/0/x~0y") != 3 ||
		schemaPointer(document, "/a~1b/-1") != nil || schemaPointer(document, "/a~1b/1") != nil {
		t.Fatal("bad local schema pointer lookup")
	}
}

// TestALocalRetryWithNoSchemaSourceCarriesNoSchemaBlock
//
//	tests: rashSession.ask
//	behaviour: with no schema text the retry prompt names the refusal but has no checked schema block
//	added: 2026-12-11
//	anti-test of: TestLocalAuthorRetriesWithNativeReaderSchema
func TestALocalRetryWithNoSchemaSourceCarriesNoSchemaBlock(t *testing.T) {
	// A retry that always carried a schema block passes the schema retry test
	// and fails here.
	chat, model, _, _ := opened(t)
	invalid := strings.Replace(plinthExample, `"wide": 44`, `"wide": -8`, 1)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(invalid, nil)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Cond(func(words string) bool {
		return !strings.Contains(words, "Checked schema for the failing field")
	})).Return(plinthExample, nil)
	if _, _, err := chat.ask(t.Context(), request{words: "Compose a quiet scene of amber light on limestone"}); err != nil {
		t.Fatal(err)
	}
}

// TestLocalAuthorRetriesWithNativeReaderSchema
//
//	tests: rashSession.ask, repairSchemaGuidance
//	behaviour: a refused width is retried with the reader's own schema block for that field
//	added: 2026-12-11
func TestLocalAuthorRetriesWithNativeReaderSchema(t *testing.T) {
	chat, model, _, _ := opened(t)
	chat.schemaSource = set.EcosystemV2Schema()
	invalid := strings.Replace(plinthExample, `"wide": 44`, `"wide": -8`, 1)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(invalid, nil)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Cond(func(words string) bool {
		return strings.Contains(words, `Checked schema for the failing field at ["scene","film","wide"]`) &&
			strings.Contains(words, `"maximum":179`)
	})).Return(plinthExample, nil)
	if _, _, err := chat.ask(t.Context(), request{words: "Compose a quiet scene of amber light on limestone"}); err != nil {
		t.Fatal(err)
	}
}

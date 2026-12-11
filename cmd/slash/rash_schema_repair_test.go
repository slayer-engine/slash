package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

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

func TestLocalRepairPointerHandlesEscapesAndChoices(t *testing.T) {
	document := map[string]any{"a/b": []any{map[string]any{"x~y": 3}}}
	if schemaPointer(document, "/a~1b/0/x~0y") != 3 ||
		schemaPointer(document, "/a~1b/-1") != nil || schemaPointer(document, "/a~1b/1") != nil {
		t.Fatal("bad local schema pointer lookup")
	}
}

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

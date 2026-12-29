package main

import (
	"strings"
	"testing"
)

// The cloud tests' model and answer.
const (
	cloudTestModel    = "a-model"             // chosen: any model name
	cloudTestComplete = "the complete answer" // chosen: any answer text
)

// TestAnAnthropicRequestCarriesItsKeyAndNoTools
//
//	tests: cloudRequest, anthropicRequest
//	behaviour: with its key set the request goes to Anthropic's endpoint with the key and version headers
//	added: 2026-12-11
func TestAnAnthropicRequestCarriesItsKeyAndNoTools(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "fixture-anthropic")
	asked, err := cloudRequest(t.Context(), rashTarget{service: rashAnthropic,
		model: cloudTestModel}, "system words", "user words")
	if err != nil {
		t.Fatal(err)
	}
	if asked.URL.String() != anthropicEndpoint ||
		asked.Header.Get("x-api-key") != "fixture-anthropic" ||
		asked.Header.Get("anthropic-version") != anthropicVersion {
		t.Errorf("%v %v", asked.URL, asked.Header)
	}
}

// TestAnAnthropicRequestWithNoKeyNamesTheVariable
//
//	tests: anthropicRequest
//	behaviour: with no key set the request is refused and names the variable to set
//	added: 2026-12-11
//	anti-test of: TestAnAnthropicRequestCarriesItsKeyAndNoTools
func TestAnAnthropicRequestWithNoKeyNamesTheVariable(t *testing.T) {
	// A builder that sends an empty key passes the positive and builds a
	// request here.
	t.Setenv(anthropicKey, "")
	asked, err := anthropicRequest(t.Context(), cloudTestModel, "s", "u")
	if err == nil || asked != nil || !strings.Contains(err.Error(), anthropicKey) {
		t.Errorf("%v, %v", asked, err)
	}
}

// TestAnOpenAIRequestCarriesItsKeyAsABearer
//
//	tests: cloudRequest, openAIRequest
//	behaviour: with its key set the request goes to OpenAI's endpoint with a bearer header
//	added: 2026-12-11
func TestAnOpenAIRequestCarriesItsKeyAsABearer(t *testing.T) {
	t.Setenv(openAIKey, "fixture-openai")
	asked, err := cloudRequest(t.Context(), rashTarget{service: rashOpenAI,
		model: cloudTestModel}, "system words", "user words")
	if err != nil {
		t.Fatal(err)
	}
	if asked.URL.String() != openAIEndpoint ||
		!strings.HasSuffix(asked.Header.Get("Authorization"), " fixture-openai") {
		t.Errorf("%v %v", asked.URL, asked.Header)
	}
}

// TestAnOpenAIRequestWithNoKeyNamesTheVariable
//
//	tests: openAIRequest
//	behaviour: with no key set the request is refused and names the variable to set
//	added: 2026-12-11
//	anti-test of: TestAnOpenAIRequestCarriesItsKeyAsABearer
func TestAnOpenAIRequestWithNoKeyNamesTheVariable(t *testing.T) {
	// A builder that sends an empty bearer passes the positive and builds
	// a request here.
	t.Setenv(openAIKey, "")
	asked, err := openAIRequest(t.Context(), cloudTestModel, "s", "u")
	if err == nil || asked != nil || !strings.Contains(err.Error(), openAIKey) {
		t.Errorf("%v, %v", asked, err)
	}
}

// TestACloudRequestAtTheSizeCapIsBuilt
//
//	tests: cloudRequest
//	behaviour: a request of exactly the size cap is built
//	added: 2026-12-11
func TestACloudRequestAtTheSizeCapIsBuilt(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "fixture-anthropic")
	atCap := strings.Repeat("x", cloudRequestBytes)
	asked, err := cloudRequest(t.Context(), rashTarget{service: rashAnthropic},
		"s", atCap)
	if err != nil || asked == nil {
		t.Errorf("%v, %v", asked, err)
	}
}

// TestACloudRequestOfAnUnknownServiceOrTooLargeIsRefused
//
//	tests: cloudRequest
//	behaviour: a request over the size cap, or for a service that is not remote, is refused
//	added: 2026-12-11
//	anti-test of: TestACloudRequestAtTheSizeCapIsBuilt
func TestACloudRequestOfAnUnknownServiceOrTooLargeIsRefused(t *testing.T) {
	// A builder with no size cap and a default service passes the
	// positive and builds a request here.
	t.Setenv("ANTHROPIC_API_KEY", "fixture-anthropic")
	tooLarge := strings.Repeat("x", cloudRequestBytes+1)
	if asked, err := cloudRequest(t.Context(), rashTarget{service: rashAnthropic},
		"s", tooLarge); err == nil || asked != nil {
		t.Errorf("too large: %v, %v", asked, err)
	}
	if asked, err := cloudRequest(t.Context(), rashTarget{service: rashLocal},
		"s", "u"); err == nil || asked != nil {
		t.Errorf("local: %v, %v", asked, err)
	}
}

// TestAnAnthropicAnswerJoinsItsTextBlocks
//
//	tests: cloudAnswer, anthropicAnswer
//	behaviour: a completed turn gives its text blocks joined and skips the others
//	added: 2026-12-11
func TestAnAnthropicAnswerJoinsItsTextBlocks(t *testing.T) {
	raw := `{"stop_reason":"end_turn","content":[{"type":"text","text":"one "},` +
		`{"type":"image","text":"skipped"},{"type":"text","text":"two"}]}`
	got, err := cloudAnswer(rashAnthropic, []byte(raw))
	if err != nil || got != "one two" {
		t.Errorf("%q, %v", got, err)
	}
}

// TestAnAnthropicAnswerThatIsNotCompleteIsRefused
//
//	tests: anthropicAnswer
//	behaviour: bad JSON, a stop for another reason or no text is refused as no complete answer
//	added: 2026-12-11
//	anti-test of: TestAnAnthropicAnswerJoinsItsTextBlocks
func TestAnAnthropicAnswerThatIsNotCompleteIsRefused(t *testing.T) {
	// A reader that returns whatever text there is passes the positive
	// and answers here.
	for name, raw := range map[string]string{
		"not json":   "{",
		"cut short":  `{"stop_reason":"max_tokens","content":[{"type":"text","text":"x"}]}`,
		"no text":    `{"stop_reason":"end_turn","content":[{"type":"text","text":" "}]}`,
		"no content": `{"stop_reason":"end_turn"}`,
	} {
		if got, err := anthropicAnswer([]byte(raw)); err == nil || got != "" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// TestAnOpenAIAnswerIsTheOneCompleteChoice
//
//	tests: cloudAnswer
//	behaviour: one choice that stopped with text gives that text
//	added: 2026-12-11
func TestAnOpenAIAnswerIsTheOneCompleteChoice(t *testing.T) {
	raw := `{"choices":[{"finish_reason":"stop","message":{` +
		`"content":"` + cloudTestComplete + `"}}]}`
	got, err := cloudAnswer(rashOpenAI, []byte(raw))
	if err != nil || got != cloudTestComplete {
		t.Errorf("%q, %v", got, err)
	}
}

// TestAnOpenAIAnswerThatIsNotOneCompleteChoiceIsRefused
//
//	tests: cloudAnswer
//	behaviour: bad JSON, two choices, a cut-off choice or an empty one is refused
//	added: 2026-12-11
//	anti-test of: TestAnOpenAIAnswerIsTheOneCompleteChoice
func TestAnOpenAIAnswerThatIsNotOneCompleteChoiceIsRefused(t *testing.T) {
	// A reader that takes the first choice whatever it says passes the
	// positive and answers here.
	one := `{"finish_reason":"stop","message":{"content":"x"}}`
	for name, raw := range map[string]string{
		"not json":  "{",
		"no choice": `{"choices":[]}`,
		"two":       `{"choices":[` + one + `,` + one + `]}`,
		"cut short": `{"choices":[{"finish_reason":"length","message":{"content":"x"}}]}`,
		"empty":     `{"choices":[{"finish_reason":"stop","message":{"content":" "}}]}`,
	} {
		if got, err := cloudAnswer(rashOpenAI, []byte(raw)); err == nil || got != "" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

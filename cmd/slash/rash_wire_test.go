package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// decoded is a request body as a mapping.
func decoded(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var table map[string]any
	if err := json.Unmarshal(body, &table); err != nil {
		t.Fatal(err)
	}
	return table
}

// schemaFields are the request fields that would hold the answer to a
// schema; none is ever sent.
var schemaFields = []string{"response_format", "format", "json_schema",
	"schema", "grammar", "json_schema_strict"}

// noSchemaSent fails when the body holds any field that constrains the
// answer, at any depth.
func noSchemaSent(t *testing.T, body []byte) {
	t.Helper()
	text := string(body)
	for _, field := range schemaFields {
		if strings.Contains(text, `"`+field+`"`) {
			t.Errorf("the request holds a %q field: %s", field, body)
		}
	}
}

// TestLlamaServerIsAskedForTheReplySchemaWhenOneIsSet
//
//	tests: chatRequest
//	behaviour: a llama server target with a reply schema is sent it as a strict json schema
//	added: 2026-12-11
//	anti-test of: TestLlamaServerIsAskedForPlainChatWithNoSchema
func TestLlamaServerIsAskedForTheReplySchemaWhenOneIsSet(t *testing.T) {
	// A request that never sent a schema passes the plain chat test, whose
	// target has none, and sends none here.
	target := rashTarget{endpoint: "http://127.0.0.1:8080", model: "m",
		replySchema: map[string]any{"type": "object"}}
	_, body, err := chatRequest(target, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	format, _ := decoded(t, body)["response_format"].(map[string]any)
	schema, _ := format["json_schema"].(map[string]any)
	if format["type"] != "json_schema" || schema["strict"] != true || schema["schema"] == nil {
		t.Errorf("the schema was not sent: %s", body)
	}
}

// TestLlamaServerIsAskedForPlainChatWithNoSchema
//
//	tests: chatRequest
//	behaviour: a llama server target with no reply schema gets its chat address and a plain body
//	added: 2026-12-09
func TestLlamaServerIsAskedForPlainChatWithNoSchema(t *testing.T) {
	target := rashTarget{endpoint: "http://127.0.0.1:8080", model: "m"}
	address, body, err := chatRequest(target, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	if address != "http://127.0.0.1:8080/v1/chat/completions" {
		t.Errorf("address %q", address)
	}
	noSchemaSent(t, body)
	table := decoded(t, body)
	if table["model"] != "m" || table["stream"] != false {
		t.Errorf("request is %s", body)
	}
	turns, _ := table["messages"].([]any)
	if len(turns) != 2 {
		t.Errorf("want a system and a user turn: %s", body)
	}
}

// TestOllamaIsAskedForTheReplySchemaWhenOneIsSet
//
//	tests: chatRequest
//	behaviour: an Ollama target with a reply schema is sent it as the request's format
//	added: 2026-12-11
//	anti-test of: TestOllamaIsAskedForPlainChatWithNoSchema
func TestOllamaIsAskedForTheReplySchemaWhenOneIsSet(t *testing.T) {
	// A request that never sent a schema passes the plain chat test, whose
	// target has none, and sends none here.
	target := rashTarget{endpoint: "http://localhost:11434/v1", model: "qwen",
		ollama: true, replySchema: map[string]any{"type": "object"}}
	_, body, err := chatRequest(target, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	format, _ := decoded(t, body)["format"].(map[string]any)
	if format["type"] != "object" {
		t.Errorf("the schema was not sent: %s", body)
	}
}

// TestOllamaIsAskedForPlainChatWithNoSchema
//
//	tests: chatRequest
//	behaviour: an Ollama target with no reply schema gets its native chat address and no stream
//	added: 2026-12-09
func TestOllamaIsAskedForPlainChatWithNoSchema(t *testing.T) {
	target := rashTarget{endpoint: "http://localhost:11434/v1",
		model: "qwen", ollama: true}
	address, body, err := chatRequest(target, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	if address != "http://localhost:11434/api/chat" {
		t.Errorf("address %q", address)
	}
	noSchemaSent(t, body)
	if decoded(t, body)["stream"] != false {
		t.Errorf("stream was not turned off: %s", body)
	}
}

// TestOllamaContextIsNotSentToAnOpenAIServer
//
//	tests: chatRequest
//	behaviour: a llama server target given a context size sends no options and no num_ctx
//	added: 2026-12-11
//	anti-test of: TestConfiguredOllamaContextReachesTheLocalChatRequest
func TestOllamaContextIsNotSentToAnOpenAIServer(t *testing.T) {
	// A request that put the context in every body passes the positive,
	// which asks an Ollama target, and sends num_ctx here.
	const tokens = 65536 // chosen: one of the sizes the positive sends
	target := rashTarget{endpoint: "http://127.0.0.1:8080", model: "m",
		contextTokens: tokens}
	_, body, err := chatRequest(target, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "num_ctx") || decoded(t, body)["options"] != nil {
		t.Errorf("a context size reached a llama server: %s", body)
	}
}

// TestConfiguredOllamaContextReachesTheLocalChatRequest
//
//	tests: chatRequest, authorTarget
//	behaviour: the configured context size is sent as num_ctx, and none is sent when it is zero
//	added: 2026-12-09
func TestConfiguredOllamaContextReachesTheLocalChatRequest(t *testing.T) {
	for _, tokens := range []int{0, 65536, 262144} {
		target, err := authorTarget(t.TempDir(), rashLocal, slayerconfig.Settings{
			RashLocalEndpoint: defaultLocalEndpoint, RashOllamaContext: tokens,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, body, err := chatRequest(target, "instruction", "request")
		if err != nil {
			t.Fatal(err)
		}
		options := decoded(t, body)["options"].(map[string]any)
		seen, present := options["num_ctx"]
		if (tokens == 0 && present) || (tokens != 0 && seen != float64(tokens)) {
			t.Fatalf("context %d gave options %v", tokens, options)
		}
	}
}

// TestAnAnswerFollowedByAnotherObjectIsStillRead
//
//	tests: answerOf
//	behaviour: an answer followed by words with braces of their own is read as the answer
//	added: 2026-12-11
//	anti-test of: TestAnAnswerMayBeWrappedInWordsAndAFence
func TestAnAnswerFollowedByAnotherObjectIsStillRead(t *testing.T) {
	// A reader that took the text from the first brace to the last passes
	// the positive and cannot decode this.
	text := `{"set": {"a": 1}, "cannot_express": []} and also {"note": 1}`
	answer, found := answerOf(text)
	if !found || answer.Set["a"] != 1.0 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

// TestAnAnswerMayBeWrappedInWordsAndAFence
//
//	tests: answerOf
//	behaviour: an answer inside words and a code fence is found with what it left out
//	added: 2026-12-09
func TestAnAnswerMayBeWrappedInWordsAndAFence(t *testing.T) {
	text := "Here is the set:\n```json\n{\"set\": {\"a\": 1}, " +
		"\"cannot_express\": [\"speed\"]}\n```\nDone."
	answer, found := answerOf(text)
	if !found || answer.Set["a"] != 1.0 || len(answer.Cannot) != 1 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

// TestAnEmptySetIsStillAnAnswer
//
//	tests: answerOf
//	behaviour: an object whose set is empty is an answer, with nothing left out
//	added: 2026-12-11
//	anti-test of: TestAnObjectWithNoSetIsNotAnAnswer
func TestAnEmptySetIsStillAnAnswer(t *testing.T) {
	// A reader that wanted a set with something in it passes the positive
	// and refuses this.
	answer, found := answerOf(`{"set": {}, "cannot_express": []}`)
	if !found || answer.Set == nil || len(answer.Cannot) != 0 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

// TestAnObjectWithNoSetIsNotAnAnswer
//
//	tests: answerOf
//	behaviour: an object with no set, and text with no object, are not taken for an answer
//	added: 2026-12-09
func TestAnObjectWithNoSetIsNotAnAnswer(t *testing.T) {
	if _, found := answerOf(`thinking {"x": 1} and no more`); found {
		t.Error("an object with no set was taken for the answer")
	}
	if _, found := answerOf("no braces at all"); found {
		t.Error("text with no object was taken for the answer")
	}
}

// TestTheFirstObjectThatHoldsASetIsTheAnswer
//
//	tests: answerOf
//	behaviour: when two objects hold a set the first is the answer
//	added: 2026-12-11
//	anti-test of: TestAFirstObjectThatIsNotTheSetIsSkipped
func TestTheFirstObjectThatHoldsASetIsTheAnswer(t *testing.T) {
	// A reader that took the last object with a set passes the positive,
	// which has one, and takes the second here.
	text := `{"set": {"a": 1}, "cannot_express": []} {"set": {"b": 2}, "cannot_express": []}`
	answer, found := answerOf(text)
	if !found || answer.Set["a"] != 1.0 || answer.Set["b"] != nil {
		t.Errorf("got %+v, %v", answer, found)
	}
}

// TestAFirstObjectThatIsNotTheSetIsSkipped
//
//	tests: answerOf
//	behaviour: an object with no set before the answer is passed over and the answer is found
//	added: 2026-12-09
func TestAFirstObjectThatIsNotTheSetIsSkipped(t *testing.T) {
	text := `{"note": "x"} then {"set": {"b": 2}, "cannot_express": []}`
	if answer, found := answerOf(text); !found || answer.Set["b"] != 2.0 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

// TestModellerSaysAReplyThatHoldsNoAnswer
//
//	tests: httpModeller.Complete
//	behaviour: a reply that is not JSON, or holds no message, is an error and gives no text
//	added: 2026-12-11
//	anti-test of: TestModellerReadsEachServersReply
func TestModellerSaysAReplyThatHoldsNoAnswer(t *testing.T) {
	// A modeller that gave back an empty text for such a reply passes the
	// positive, whose replies hold messages, and gives no error here.
	for _, reply := range []string{"not json at all", `{"unrelated":true}`} {
		server := httptest.NewServer(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, reply)
			}))
		got, err := newModeller(rashTarget{endpoint: server.URL, model: "m"}).
			Complete(t.Context(), "sys", "user")
		server.Close()
		if err == nil || got != "" {
			t.Errorf("%q gave %q, %v", reply, got, err)
		}
	}
}

// TestModellerReadsEachServersReply
//
//	tests: httpModeller.Complete
//	behaviour: the message text is read from an OpenAI style reply and from an Ollama one
//	added: 2026-12-09
func TestModellerReadsEachServersReply(t *testing.T) {
	for name, reply := range map[string]string{
		"openai": `{"choices":[{"message":{"role":"assistant",` +
			`"content":"{\"set\":{}}"}}]}`,
		"ollama": `{"message":{"role":"assistant","content":"{\"set\":{}}"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			var path string
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					path = r.URL.Path
					_, _ = io.WriteString(w, reply)
				}))
			defer server.Close()
			target := rashTarget{endpoint: server.URL, model: "m",
				ollama: name == "ollama"}
			got, err := newModeller(target).
				Complete(t.Context(), "sys", "user")
			if err != nil || got != `{"set":{}}` {
				t.Fatalf("got %q, %v", got, err)
			}
			if name == "ollama" && path != "/api/chat" ||
				name == "openai" && !strings.HasSuffix(path, "/chat/completions") {
				t.Errorf("asked %q", path)
			}
		})
	}
}

// TestModellerRefusesAReplyTooLargeToRead
//
//	tests: httpModeller.Complete
//	behaviour: a reply larger than the limit is an error saying it is too large
//	added: 2026-12-11
//	anti-test of: TestModellerSaysAServerRefusal
func TestModellerRefusesAReplyTooLargeToRead(t *testing.T) {
	// A modeller that read any size of reply passes the refusal test, which
	// has a small body, and reads this one.
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("x", maxReplyBytes+1))
		}))
	defer server.Close()
	_, err := newModeller(rashTarget{endpoint: server.URL, model: "m"}).
		Complete(t.Context(), "sys", "user")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("got %v, want too large", err)
	}
}

// TestModellerSaysAServerRefusal
//
//	tests: httpModeller.Complete
//	behaviour: a server that answers with an error status gives an error that holds the status
//	added: 2026-12-09
func TestModellerSaysAServerRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "no model loaded", http.StatusServiceUnavailable)
		}))
	defer server.Close()
	_, err := newModeller(rashTarget{endpoint: server.URL, model: "m"}).
		Complete(t.Context(), "sys", "user")
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("got %v, want the status", err)
	}
}

// TestCompactSchemaDropsTheEditAndTimelineParts
//
//	tests: compactSchema
//	behaviour: the edit and timeline properties are cut from the set schema and the scene is kept
//	added: 2026-12-11
//	anti-test of: TestCompactSchemaKeepsTheWakeAndDropsWhatServersCannotTake
func TestCompactSchemaDropsTheEditAndTimelineParts(t *testing.T) {
	// A compaction that only resolved references passes the positive and
	// keeps the two parts here.
	raw := `{"type":"object","properties":{"scene":{"type":"object"},
	"edit":{"type":"object"},"timeline":{"type":"object"}}}`
	small, err := compactSchema([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	text := string(small)
	if strings.Contains(text, `"edit"`) || strings.Contains(text, `"timeline"`) ||
		!strings.Contains(text, `"scene"`) {
		t.Errorf("compact schema is %s", text)
	}
}

// TestCompactSchemaKeepsTheWakeAndDropsWhatServersCannotTake
//
//	tests: compactSchema
//	behaviour: references and unsupported keys go, the answer wrapper and a deep wake stay
//	added: 2026-12-09
func TestCompactSchemaKeepsTheWakeAndDropsWhatServersCannotTake(t *testing.T) {
	raw := `{"type":"object","oneOf":[{"required":["a"]}],
	"properties":{"scene":{"$ref":"#/$defs/scene"}},
	"$defs":{"scene":{"type":"object","properties":{"deep":{"type":"object",
	"properties":{"deeper":{"type":"object","properties":{"deepest":
	{"type":"object","properties":{"gone":{"type":"string"}}}}}}}}}}}`
	small, err := compactSchema([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	text := string(small)
	for _, gone := range []string{"oneOf", "$ref", "$defs", "gone"} {
		if strings.Contains(text, gone) {
			t.Errorf("compact schema still holds %q: %s", gone, text)
		}
	}
	for _, kept := range []string{"cannot_express", "deepest"} {
		if !strings.Contains(text, kept) {
			t.Errorf("compact schema lacks %q: %s", kept, text)
		}
	}
}

// longestCompact is the most characters the compact schema of the real
// set schema may be, to stay within what a local server can be held to.
const longestCompact = 120000

// TestCompactSchemaOfTheRealSetSchemaIsTheWrappedAnswer
//
//	tests: loadSchema
//	behaviour: the real schema is wrapped so a reply must hold a set and what it left out
//	added: 2026-12-11
//	anti-test of: TestCompactSchemaOfTheRealSetSchemaHasTheWakeSpeed
func TestCompactSchemaOfTheRealSetSchemaIsTheWrappedAnswer(t *testing.T) {
	// A loader that returned the set schema bare passes the positive, which
	// looks for the wake, and has no wrapper here.
	small, err := loadSchema(realRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	var wrapper struct {
		Required   []string       `json:"required"`
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(small, &wrapper); err != nil {
		t.Fatal(err)
	}
	if len(wrapper.Required) != 2 || wrapper.Properties["set"] == nil ||
		wrapper.Properties["cannot_express"] == nil {
		t.Errorf("the schema is not the wrapped answer: %v", wrapper.Required)
	}
}

// TestCompactSchemaOfTheRealSetSchemaHasTheWakeSpeed
//
//	tests: loadSchema
//	behaviour: the real set schema is compact enough to send and still holds the wake and its speed
//	added: 2026-12-09
func TestCompactSchemaOfTheRealSetSchemaHasTheWakeSpeed(t *testing.T) {
	small, err := loadSchema(realRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(small) > longestCompact {
		t.Errorf("compact schema is %d characters", len(small))
	}
	for _, want := range []string{`"surface-wake"`, `"speed"`, `"m/s"`,
		`"foam"`} {
		if !strings.Contains(string(small), want) {
			t.Errorf("compact schema lacks %s", want)
		}
	}
}

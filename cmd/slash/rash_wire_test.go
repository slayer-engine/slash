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

func TestAnAnswerMayBeWrappedInWordsAndAFence(t *testing.T) {
	text := "Here is the set:\n```json\n{\"set\": {\"a\": 1}, " +
		"\"cannot_express\": [\"speed\"]}\n```\nDone."
	answer, found := answerOf(text)
	if !found || answer.Set["a"] != 1.0 || len(answer.Cannot) != 1 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

func TestAnObjectWithNoSetIsNotAnAnswer(t *testing.T) {
	if _, found := answerOf(`thinking {"x": 1} and no more`); found {
		t.Error("an object with no set was taken for the answer")
	}
	if _, found := answerOf("no braces at all"); found {
		t.Error("text with no object was taken for the answer")
	}
}

func TestAFirstObjectThatIsNotTheSetIsSkipped(t *testing.T) {
	text := `{"note": "x"} then {"set": {"b": 2}, "cannot_express": []}`
	if answer, found := answerOf(text); !found || answer.Set["b"] != 2.0 {
		t.Errorf("got %+v, %v", answer, found)
	}
}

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

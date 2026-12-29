package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// fixtureSketchFollowup uses a loopback model and a queue acknowledgement.
// It is the rash tests' own: they reach models the session does not open
// through the server book, so they still need a server. The shell half's
// tests use mockedFollowup.
func fixtureSketchFollowup(t *testing.T, root, reply string) <-chan string {
	t.Helper()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	prompts := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			return
		}
		var incoming struct{ Messages []message }
		if req.Method != http.MethodPost || req.URL.Path != "/v1/chat/completions" ||
			json.NewDecoder(req.Body).Decode(&incoming) != nil || len(incoming.Messages) != 2 {
			t.Error("unexpected model request")
			out.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case prompts <- incoming.Messages[1].Content:
		default:
			t.Error("unexpected extra model request")
			out.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(out).Encode(map[string]any{"choices": []any{
			map[string]any{"message": message{Role: "assistant", Content: reply}},
		}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	put(t, root, "crush.json", `{"providers":{"fixture":{"base_url":"`+server.URL+`","models":[{"id":"fixture"}]}}}`)
	put(t, root, "slayer.config", "rash-crush-config "+filepath.Join(root, "crush.json")+"\n")
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 99\n")
	put(t, root, "azazel", `#!/bin/sh
case "$1" in
submit) echo '{"sequence":12,"state":"queued"}';;
status) echo '{"jobs":[{"sequence":12,"state":"running"}]}';;
*) exit 99;;
esac
`)
	for _, tool := range []string{"bin/slayer", "azazel"} {
		if err := os.Chmod(filepath.Join(root, tool), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "slayer.config"))
	t.Setenv(renderHomeVariable, filepath.Join(root, "renders"))
	// The deployed client accepts submissions only to an initialized queue.
	queue := filepath.Join(root, "queue")
	if err := os.Mkdir(queue, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(queueVariable, queue)
	t.Setenv(azazelVariable, filepath.Join(root, "azazel"))
	return prompts
}

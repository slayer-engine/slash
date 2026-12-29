package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// nativeServer is a model server that gives the first request that asks
// for a structured reply the status, and every other request the plan. It
// counts the requests that asked for a structure.
func nativeServer(t *testing.T, status int, plan string) (*httptest.Server, *int, *sync.Mutex) {
	t.Helper()
	var structured int
	var lock sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, req *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, asked := body["format"]; asked {
			lock.Lock()
			structured++
			lock.Unlock()
			out.WriteHeader(status)
			return
		}
		if err := json.NewEncoder(out).Encode(map[string]any{"done_reason": "stop",
			"message": message{Role: "assistant", Content: plan}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server, &structured, &lock
}

// TestAServerThatDeclinesStructuredOutputIsAskedAgainForPlainText
//
//	tests: rashSession.arrangeStudio
//	behaviour: a server that declines a structured reply is asked again without one and its plan is built
//	added: 2026-12-11
func TestAServerThatDeclinesStructuredOutputIsAskedAgainForPlainText(t *testing.T) {
	server, structured, lock := nativeServer(t, http.StatusNotImplemented, studioPlanFixture)
	chat, _, _, _ := opened(t)
	chat.model = newModeller(rashTarget{endpoint: server.URL, model: "fixture", ollama: true})
	scene, _, err := chat.arrangeStudio(t.Context(), request{words: "three red dice"})
	lock.Lock()
	defer lock.Unlock()
	if err != nil || scene == "" || *structured != 1 {
		t.Fatalf("scene %d bytes after %d structured requests: %v", len(scene), *structured, err)
	}
}

// TestAServerThatFailsAStructuredRequestOutrightIsNotAskedAgain
//
//	tests: rashSession.arrangeStudio
//	behaviour: a server that fails a structured request with a server error ends the plan at once
//	added: 2026-12-11
//	anti-test of: TestAServerThatDeclinesStructuredOutputIsAskedAgainForPlainText
func TestAServerThatFailsAStructuredRequestOutrightIsNotAskedAgain(t *testing.T) {
	// An arranger that fell back after any failure passes the positive test
	// and fails here.
	server, structured, lock := nativeServer(t, http.StatusInternalServerError, studioPlanFixture)
	chat, _, _, _ := opened(t)
	chat.model = newModeller(rashTarget{endpoint: server.URL, model: "fixture", ollama: true})
	_, _, err := chat.arrangeStudio(t.Context(), request{words: "three red dice"})
	lock.Lock()
	defer lock.Unlock()
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") || *structured != 1 {
		t.Fatalf("got %v after %d structured requests", err, *structured)
	}
}

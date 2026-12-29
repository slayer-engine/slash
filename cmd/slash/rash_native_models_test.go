package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// TestNativeModelTargetsRefuseMissingOrReservedConfiguration
//
//	tests: nativePlannerTarget, nativeLayoutTarget, nativeModelTarget
//	behaviour: a planner with no endpoint or model, and the reserved qwen3:0.6b model, are refused
//	added: 2026-12-11
func TestNativeModelTargetsRefuseMissingOrReservedConfiguration(t *testing.T) {
	for _, settings := range []slayerconfig.Settings{
		{},
		{RashPlannerEndpoint: "http://127.0.0.1:1"},
		{RashPlannerModel: "planner"},
		{RashPlannerEndpoint: "http://127.0.0.1:1", RashPlannerModel: "QWEN3:0.6b "},
	} {
		if _, err := nativePlannerTarget(settings); err == nil {
			t.Errorf("planner settings %+v were accepted", settings)
		}
	}
	if _, err := nativeLayoutTarget(slayerconfig.Settings{RashLayoutEndpoint: "http://127.0.0.1:1", RashLayoutModel: "qwen3:0.6b"}); err == nil ||
		!strings.Contains(err.Error(), "reserved") {
		t.Errorf("the reserved layout model was accepted: %v", err)
	}
}

// TestNativeModelTargetsUseConfiguredAndDefaultedValues
//
//	tests: nativePlannerTarget, nativeLayoutTarget, nativePlannerMode
//	behaviour: a complete configuration gives its targets, and a layout target falls back to the defaults
//	added: 2026-12-11
//	anti-test of: TestNativeModelTargetsRefuseMissingOrReservedConfiguration
func TestNativeModelTargetsUseConfiguredAndDefaultedValues(t *testing.T) {
	// A broken implementation that refuses incomplete layout settings
	// passes the positive test and fails on the defaults here.
	planner, err := nativePlannerTarget(slayerconfig.Settings{RashPlannerEndpoint: "http://127.0.0.1:1", RashPlannerModel: "planner"})
	if err != nil || planner.model != "planner" || planner.outputTokens != nativePlannerMaxTokens {
		t.Fatalf("planner %+v, %v", planner, err)
	}
	layout, err := nativeLayoutTarget(slayerconfig.Settings{})
	if err != nil || layout.model != defaultLocalModel || layout.outputTokens != nativeLayoutMaxTokens {
		t.Fatalf("layout %+v, %v", layout, err)
	}
	for want, settings := range map[string]slayerconfig.Settings{
		"always": {RashPlannerMode: "always"},
		"auto":   {RashPlannerEndpoint: "http://127.0.0.1:1"},
		"off":    {},
	} {
		if got := nativePlannerMode(settings); got != want {
			t.Errorf("mode for %+v is %q, want %q", settings, got, want)
		}
	}
	if got := nativePlannerMode(slayerconfig.Settings{RashPlannerModel: "planner"}); got != "auto" {
		t.Errorf("a model alone gave mode %q", got)
	}
}

// TestNativeModelInventoryRefusesWhatItCannotTrust
//
//	tests: checkNativeModel
//	behaviour: a bad address, an HTTP error, unreadable JSON and an unadvertised model each refuse
//	added: 2026-12-11
func TestNativeModelInventoryRefusesWhatItCannotTrust(t *testing.T) {
	serve := func(status int, body string) string {
		server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, _ *http.Request) {
			out.WriteHeader(status)
			_, _ = out.Write([]byte(body))
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	for name, target := range map[string]rashTarget{
		"bad address":  {endpoint: "http://[::1", model: "fixture"},
		"http error":   {endpoint: serve(http.StatusInternalServerError, ""), model: "fixture"},
		"bad json":     {endpoint: serve(http.StatusOK, "{"), model: "fixture"},
		"not offered":  {endpoint: serve(http.StatusOK, `{"data":[{"id":"other"}]}`), model: "fixture"},
		"nothing here": {endpoint: "http://127.0.0.1:1", model: "fixture"},
	} {
		if err := checkNativeModel(t.Context(), target); err == nil {
			t.Errorf("%s: the inventory was trusted", name)
		}
	}
}

// TestNativeModelInventoryAcceptsAnAdvertisedModel
//
//	tests: checkNativeModel
//	behaviour: a model the server advertises is accepted, and an Ollama target is left for its own check
//	added: 2026-12-11
//	anti-test of: TestNativeModelInventoryRefusesWhatItCannotTrust
func TestNativeModelInventoryAcceptsAnAdvertisedModel(t *testing.T) {
	// A broken implementation that refuses every inventory passes the
	// positive test and fails here.
	server := modelServer(t, "")
	if err := checkNativeModel(t.Context(), rashTarget{endpoint: server.URL, model: "fixture"}); err != nil {
		t.Fatalf("an advertised model was refused: %v", err)
	}
	if err := checkNativeModel(t.Context(), rashTarget{ollama: true}); err != nil {
		t.Fatalf("an Ollama target was checked here: %v", err)
	}
}

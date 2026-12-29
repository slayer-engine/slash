package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"go.uber.org/mock/gomock"
)

// ollamaOver is a modeller for the endpoint and model that asks through the
// transport.
func ollamaOver(endpoint, model string, transport http.RoundTripper) httpModeller {
	return httpModeller{client: &http.Client{Transport: transport},
		target: rashTarget{endpoint: endpoint, model: model, ollama: true}}
}

// TestStandaloneTargetNamesTheServerAndModelItWillAsk
//
//	tests: standaloneTarget
//	behaviour: the defaults, a trimmed endpoint and one model id make a standalone target
//	added: 2026-12-11
func TestStandaloneTargetNamesTheServerAndModelItWillAsk(t *testing.T) {
	for _, item := range []struct {
		settings slayerconfig.Settings
		endpoint string
		model    string
		ollama   bool
	}{
		{slayerconfig.Settings{}, defaultLocalEndpoint, defaultLocalModel, true},
		{slayerconfig.Settings{RashLocalEndpoint: "http://localhost:8080/api/",
			RashLocalModel: []string{"mine"}}, "http://localhost:8080/api", "mine", true},
		{slayerconfig.Settings{RashLocalEndpoint: "http://127.0.0.1:8080/v1"},
			"http://127.0.0.1:8080/v1", defaultLocalModel, false},
	} {
		got, err := standaloneTarget(item.settings)
		if err != nil || !got.standalone || got.provider != "local" ||
			got.endpoint != item.endpoint || got.model != item.model ||
			got.ollama != item.ollama {
			t.Errorf("for %+v got %+v, %v", item.settings, got, err)
		}
	}
}

// TestStandaloneTargetRefusesWhatIsNotOneLoopbackServerAndModel
//
//	tests: standaloneTarget
//	behaviour: a remote or credentialed endpoint, or two model ids, gives no target
//	added: 2026-12-11
//	anti-test of: TestStandaloneTargetNamesTheServerAndModelItWillAsk
func TestStandaloneTargetRefusesWhatIsNotOneLoopbackServerAndModel(t *testing.T) {
	// A target that took every setting as given passes the positive and
	// builds one for each of these.
	for _, settings := range []slayerconfig.Settings{
		{RashLocalEndpoint: "https://remote.invalid"},
		{RashLocalEndpoint: "http://user@127.0.0.1:11434"},
		{RashLocalModel: []string{"one", "two"}},
	} {
		if got, err := standaloneTarget(settings); err == nil {
			t.Errorf("built %+v for %+v", got, settings)
		}
	}
}

// TestNotListeningTellsHowToStartOllama
//
//	tests: rashTarget.notListening
//	behaviour: an Ollama target is told to run ollama serve and shown its endpoint
//	added: 2026-12-11
func TestNotListeningTellsHowToStartOllama(t *testing.T) {
	err := rashTarget{ollama: true, endpoint: "http://127.0.0.1:11434"}.notListening()
	if err == nil || !strings.Contains(err.Error(), "ollama serve") ||
		!strings.Contains(err.Error(), "http://127.0.0.1:11434") {
		t.Errorf("got %v", err)
	}
}

// TestNotListeningNamesTheModelOfAnotherServer
//
//	tests: rashTarget.notListening
//	behaviour: another local server is told to start for its model and not told to run ollama
//	added: 2026-12-11
//	anti-test of: TestNotListeningTellsHowToStartOllama
func TestNotListeningNamesTheModelOfAnotherServer(t *testing.T) {
	// A message that always said ollama serve passes the positive and
	// says it here too.
	err := rashTarget{endpoint: "http://127.0.0.1:8080", model: "mine"}.notListening()
	if err == nil || strings.Contains(err.Error(), "ollama serve") ||
		!strings.Contains(err.Error(), `"mine"`) {
		t.Errorf("got %v", err)
	}
}

// TestInstalledOllamaAsksTheCatalogueAndAcceptsAnInstalledModel
//
//	tests: httpModeller.installedOllama
//	behaviour: the model list is fetched with a GET from the server's own address and the model found
//	added: 2026-12-11
func TestInstalledOllamaAsksTheCatalogueAndAcceptsAnInstalledModel(t *testing.T) {
	transport := NewMockModelTransport(gomock.NewController(t))
	transport.EXPECT().RoundTrip(gomock.Any()).DoAndReturn(
		func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet || r.URL.String() != "http://127.0.0.1:11434/api/tags" {
				t.Errorf("wrong request %s %s", r.Method, r.URL)
			}
			return replyOf(http.StatusOK,
				`{"models":[{"name":"qwen3.5:4b","model":"qwen3.5:4b","size":3200000000}]}`), nil
		})
	chat := ollamaOver("http://127.0.0.1:11434/v1", defaultLocalModel, transport)
	if err := chat.installedOllama(t.Context()); err != nil {
		t.Error(err)
	}
}

// TestInstalledOllamaRefusesWhatItCannotConfirm
//
//	tests: httpModeller.installedOllama
//	behaviour: no address, no answer, a bad status or list, or a missing model is an error
//	added: 2026-12-11
//	anti-test of: TestInstalledOllamaAsksTheCatalogueAndAcceptsAnInstalledModel
func TestInstalledOllamaRefusesWhatItCannotConfirm(t *testing.T) {
	// A check that returned nil for any server passes the positive and
	// permits every prompt here.
	control := gomock.NewController(t)
	dead := NewMockModelTransport(control)
	dead.EXPECT().RoundTrip(gomock.Any()).Return(nil, errors.New("connection refused"))
	for _, item := range []struct {
		label string
		chat  httpModeller
		want  string
	}{
		{"no address", ollamaOver("%zz", defaultLocalModel, nil), "invalid"},
		{"no request", ollamaOver("//127.0.0.1:1", defaultLocalModel, nil), "protocol scheme"},
		{"no answer", ollamaOver("http://127.0.0.1:11434", defaultLocalModel, dead),
			"could not check"},
		{"bad status", ollamaOver("http://127.0.0.1:11434", defaultLocalModel,
			answeredBy(t, http.StatusServiceUnavailable, "")), "HTTP 503"},
		{"bad list", ollamaOver("http://127.0.0.1:11434", defaultLocalModel,
			answeredBy(t, http.StatusOK, "plain")), "could not read"},
		{"not installed", ollamaOver("http://127.0.0.1:11434", defaultLocalModel,
			answeredBy(t, http.StatusOK, `{"models":[]}`)), "ollama pull qwen3.5:4b"},
	} {
		err := item.chat.installedOllama(t.Context())
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("%s: want %q, got %v", item.label, item.want, err)
		}
	}
}

// TestOllamaHasModelAcceptsAnInstalledLocalModelByNameOrLatestTag
//
//	tests: ollamaHasModel, ollamaModelID
//	behaviour: a local model with weights is found by its model, its name or its latest tag
//	added: 2026-12-11
func TestOllamaHasModelAcceptsAnInstalledLocalModelByNameOrLatestTag(t *testing.T) {
	for _, listing := range []string{
		`{"models":[{"model":"mine","size":5}]}`,
		`{"models":[{"name":"mine","size":5}]}`,
		`{"models":[{"name":"mine:latest","size":5}]}`,
	} {
		if err := ollamaHasModel(strings.NewReader(listing), "mine"); err != nil {
			t.Errorf("for %s got %v", listing, err)
		}
	}
}

// TestOllamaHasModelRefusesRemoteEmptyAndUnlistedModels
//
//	tests: ollamaHasModel, ollamaModelID
//	behaviour: a remote, weightless or unlisted model, or an unreadable list, is refused by name
//	added: 2026-12-11
//	anti-test of: TestOllamaHasModelAcceptsAnInstalledLocalModelByNameOrLatestTag
func TestOllamaHasModelRefusesRemoteEmptyAndUnlistedModels(t *testing.T) {
	// A check that matched on the name alone passes the positive and
	// accepts the first three listings here.
	for _, item := range []struct{ listing, id, want string }{
		{`{"models":[{"name":"mine","size":5,"remote_host":"https://elsewhere.invalid"}]}`,
			"mine", `"mine" is missing`},
		{`{"models":[{"name":"mine","size":5,"remote_model":"far"}]}`,
			"mine", `"mine" is missing`},
		{`{"models":[{"name":"mine","size":0}]}`, "mine", `"mine" is missing`},
		{`{"models":[{"name":"other","size":5}]}`, defaultLocalModel,
			"ollama pull qwen3.5:4b"},
		{"plain", "mine", "could not read"},
	} {
		err := ollamaHasModel(strings.NewReader(item.listing), item.id)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("for %s want %q, got %v", item.listing, item.want, err)
		}
	}
}

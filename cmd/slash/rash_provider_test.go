package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"go.uber.org/mock/gomock"
	"gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/interp"
)

// TestAuthorOptionsChooseLocalOrOneExplicitProvider
//
//	tests: parseAuthorOptions, explicitAuthorOptions, authorProse, spellsProvider
//	behaviour: prose stays local and an explicit provider flag is read, keeping the words after it
//	added: 2026-12-09
func TestAuthorOptionsChooseLocalOrOneExplicitProvider(t *testing.T) {
	for _, item := range []struct {
		args  []string
		model rashProvider
		words []string
	}{
		{nil, rashLocal, nil},
		{[]string{"a", "--open-vista"}, rashLocal, []string{"a", "--open-vista"}},
		{[]string{"--", "--provider"}, rashLocal, []string{"--provider"}},
		{[]string{"--provider", "local"}, rashLocal, nil},
		{[]string{"--provider=openai", "a ship"}, rashOpenAI, []string{"a ship"}},
		{[]string{"--provider=openai", "dawn", "-20"}, rashOpenAI, []string{"dawn", "-20"}},
		{[]string{"--provider", "anthropic", "--", "a lamp"}, rashAnthropic,
			[]string{"a lamp"}},
	} {
		var written bytes.Buffer
		options, err := parseAuthorOptions(item.args, &written)
		if err != nil || options.provider != item.model ||
			!slices.Equal(options.words, item.words) {
			t.Errorf("for %q got %+v, %v (%s)", item.args, options, err, &written)
		}
	}
}

// TestAuthorOptionsRejectMissingUnknownAndRepeatedProviders
//
//	tests: parseAuthorOptions, readAuthorProvider
//	behaviour: a missing, unknown or repeated provider, or a stray flag, is refused
//	added: 2026-12-09
//	anti-test of: TestAuthorOptionsChooseLocalOrOneExplicitProvider
func TestAuthorOptionsRejectMissingUnknownAndRepeatedProviders(t *testing.T) {
	// A parser that took the word after the flag as the provider whatever
	// it is passes the positive and accepts every row here.
	for _, args := range [][]string{
		{"--provider"}, {"--provider="}, {"--provider", "other"},
		{"--provider", "openai", "--provider", "local"},
		{"--provider", "openai", "--scene", "a set.yaml"},
	} {
		var written bytes.Buffer
		_, err := parseAuthorOptions(args, &written)
		if err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

// TestAuthorTargetUsesCrushForLocalEvenWithCloudConfigured
//
//	tests: authorTarget
//	behaviour: the local provider reads its Crush file though cloud models are configured
//	added: 2026-12-09
func TestAuthorTargetUsesCrushForLocalEvenWithCloudConfigured(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "crush.unused")
	found, err := authorTarget(t.TempDir(), rashLocal, slayerconfig.Settings{
		RashCrushConfig: absent,
		RashOpenAIModel: "cloud-model", RashAnthropicModel: "another-cloud",
	})
	if found.service != "" || err == nil || !strings.Contains(err.Error(), "unused") {
		t.Fatalf("local selection should access its configured Crush file, got %+v, %v", found, err)
	}
	crush, err := filepath.Abs("testdata/crush-local.json")
	if err != nil {
		t.Fatal(err)
	}
	found, err = authorTarget(t.TempDir(), rashLocal, slayerconfig.Settings{
		RashCrushConfig: crush, RashLocalModel: []string{"ollama", "explicit-qwen"},
		RashOpenAIModel: "cloud-model",
	})
	if err != nil || !found.ollama || found.model != "explicit-qwen" {
		t.Fatalf("got %+v, %v", found, err)
	}
}

// TestCloudRequestBoundsItsInputWithoutMakingARequest
//
//	tests: httpModeller.Complete, cloudRequest
//	behaviour: a cloud request over the byte limit is refused before anything is sent
//	added: 2026-12-09
func TestCloudRequestBoundsItsInputWithoutMakingARequest(t *testing.T) {
	t.Setenv(openAIKey, "fixture-openai")
	target := rashTarget{service: rashOpenAI, model: "fixture"}
	chat := newModeller(target)
	chat.client.Transport = captureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("sent an oversized request")
		return nil, nil
	})
	_, err := chat.Complete(t.Context(), "instructions", strings.Repeat("x", cloudRequestBytes+1))
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("got %v", err)
	}
}

// TestCloudStatusOmitsTheProvidersResponseBody
//
//	tests: httpModeller.readReply
//	behaviour: a cloud failure says its HTTP status and never the response body
//	added: 2026-12-09
func TestCloudStatusOmitsTheProvidersResponseBody(t *testing.T) {
	chat := newModeller(rashTarget{service: rashOpenAI})
	reply := &http.Response{StatusCode: 429,
		Body: io.NopCloser(strings.NewReader("private request content"))}
	_, err := chat.readReply(reply)
	if err == nil || !strings.Contains(err.Error(), "429") ||
		strings.Contains(err.Error(), "private request content") {
		t.Errorf("got %v", err)
	}
}

// TestAuthorTargetRefusesCloudWithoutConfigAndCredential
//
//	tests: authorTarget, cloudTarget
//	behaviour: a cloud provider is refused without its model setting and then without its key
//	added: 2026-12-09
//	anti-test of: TestAuthorTargetUsesCrushForLocalEvenWithCloudConfigured
func TestAuthorTargetRefusesCloudWithoutConfigAndCredential(t *testing.T) {
	// An authorTarget that ignored the provider and always built the local
	// target passes the positive and does not refuse here.
	t.Setenv("OPENAI_API_KEY", "")
	for _, item := range []struct {
		settings slayerconfig.Settings
		message  string
	}{
		{slayerconfig.Settings{}, "rash-openai-model"},
		{slayerconfig.Settings{RashOpenAIModel: "m"}, "OPENAI_API_KEY"},
	} {
		_, err := authorTarget(t.TempDir(), rashOpenAI, item.settings)
		if err == nil || !strings.Contains(err.Error(), item.message) {
			t.Errorf("want %q, got %v", item.message, err)
		}
	}
}

// TestStandaloneAuthoringUsesOllamaWithoutCrush
//
//	tests: selectLocalModel, authorTarget
//	behaviour: with no Crush file the local target is Ollama's default or the configured model
//	added: 2026-12-09
func TestStandaloneAuthoringUsesOllamaWithoutCrush(t *testing.T) {
	target, err := selectLocalModel(crushFile{}, slayerconfig.Settings{}, "fixture")
	if err != nil || !target.standalone || !target.ollama ||
		target.endpoint != "http://127.0.0.1:11434" || target.model != "qwen3.5:4b" {
		t.Fatalf("got %+v, %v", target, err)
	}
	target, err = authorTarget(t.TempDir(), rashLocal, slayerconfig.Settings{
		RashCrushConfig:   "/fixture/unneeded-crush.json",
		RashLocalModel:    []string{"my-local-model"},
		RashLocalEndpoint: "http://127.0.0.1:8080/v1",
	})
	if err != nil || !target.standalone || target.ollama ||
		target.model != "my-local-model" || target.endpoint != "http://127.0.0.1:8080/v1" {
		t.Fatalf("got %+v, %v", target, err)
	}
}

// TestStandaloneSettingsRefuseRemoteEndpointsAndConflictingModes
//
//	tests: authorTarget, standaloneTarget
//	behaviour: a remote endpoint, or a local endpoint with a provider and model pair, is refused
//	added: 2026-12-09
//	anti-test of: TestStandaloneAuthoringUsesOllamaWithoutCrush
func TestStandaloneSettingsRefuseRemoteEndpointsAndConflictingModes(t *testing.T) {
	// A standalone target that took any endpoint and any model list passes
	// the positive and accepts both settings here.
	for _, settings := range []slayerconfig.Settings{
		{RashLocalEndpoint: "https://remote.invalid"},
		{RashLocalEndpoint: "http://localhost:8888/api", RashLocalModel: []string{"provider", "model"}},
	} {
		if _, err := authorTarget(t.TempDir(), rashLocal, settings); err == nil {
			t.Errorf("accepted %+v", settings)
		}
	}
}

// TestStandaloneOllamaSendsThePromptOnlyToAnInstalledLocalModel
//
//	tests: httpModeller.installedOllama, httpModeller.Complete
//	behaviour: the prompt is sent only once Ollama lists the model as installed and local
//	added: 2026-12-09
func TestStandaloneOllamaSendsThePromptOnlyToAnInstalledLocalModel(t *testing.T) {
	for _, item := range []struct {
		label   string
		models  string
		allowed bool
	}{
		{"installed", `{"models":[{"model":"qwen3.5:4b","size":3200000000}]}`, true},
		{"missing", `{"models":[]}`, false},
		{"remote", `{"models":[{"model":"qwen3.5:4b","size":100,"remote_host":"https://ollama.com"}]}`, false},
	} {
		t.Run(item.label, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/tags":
					_, _ = io.WriteString(out, item.models)
				case "/api/chat":
					if !item.allowed {
						t.Error("sent the prompt to a missing or remote model")
					}
					_, _ = io.WriteString(out, `{"message":{"content":"local answer"}}`)
				default:
					t.Errorf("unexpected request to %s", r.URL.Path)
				}
			}))
			defer server.Close()
			target := rashTarget{standalone: true, ollama: true, endpoint: server.URL,
				model: "qwen3.5:4b"}
			got, err := newModeller(target).Complete(t.Context(), "instruction", "request")
			if item.allowed && (err != nil || got != "local answer") {
				t.Errorf("got %q, %v", got, err)
			}
			if !item.allowed && (err == nil || !strings.Contains(err.Error(), "ollama pull qwen3.5:4b")) {
				t.Errorf("missing setup instructions, got %q, %v", got, err)
			}
		})
	}
}

// TestRashCommandUsesItsExplicitProviderBeforeReadingLocalCrush
//
//	tests: shell.rash
//	behaviour: an explicit cloud provider is judged before the local Crush file is read
//	added: 2026-12-09
func TestRashCommandUsesItsExplicitProviderBeforeReadingLocalCrush(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "config")
	absent := filepath.Join(dir, "missing-crush.json")
	put(t, dir, "config", "rash-crush-config "+absent+"\nrash-openai-model fixture\n")
	t.Setenv("SLAYER_CONFIG", settings)
	t.Setenv(openAIKey, "")
	var output bytes.Buffer
	here := interp.HandlerContext{Dir: dir, Stderr: &output, Stdout: &output}
	inside := &shell{root: dir}
	for _, item := range []struct {
		args []string
		want string
	}{
		{[]string{"a ball"}, "missing-crush.json"},
		{[]string{"--provider", "openai", "a ball"}, openAIKey},
		{[]string{"--scene", "set.yaml", "--provider=openai"}, "whole-set"},
	} {
		output.Reset()
		err := inside.rash(t.Context(), here, item.args)
		if err == nil || !strings.Contains(output.String(), item.want) {
			t.Errorf("for %q got %q, %v", item.args, &output, err)
		}
	}
}

// captureTransport answers the provider contract without opening a connection.
type captureTransport func(*http.Request) (*http.Response, error)

func (send captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return send(r)
}

// TestCloudAuthoringUsesOneOfficialEndpointAndProviderCredential
//
//	tests: authorTarget, cloudRequest, httpModeller.Complete
//	behaviour: each cloud provider posts to its official endpoint with only its own credential
//	added: 2026-12-09
func TestCloudAuthoringUsesOneOfficialEndpointAndProviderCredential(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "fixture-openai")
	t.Setenv("ANTHROPIC_API_KEY", "fixture-anthropic")
	settings := slayerconfig.Settings{RashOpenAIModel: "test-openai",
		RashAnthropicModel: "test-anthropic"}
	for _, item := range []struct {
		provider     rashProvider
		endpoint     string
		authHeader   string
		auth         string
		forbidHeader string
		tokensField  string
		response     string
	}{
		{rashOpenAI, "https://api.openai.com/v1/chat/completions", "Authorization",
			"Bearer fixture-openai", "x-api-key", "max_completion_tokens",
			`{"choices":[{"finish_reason":"stop","message":{"content":"answer"}}]}`},
		{rashAnthropic, "https://api.anthropic.com/v1/messages", "x-api-key",
			"fixture-anthropic", "Authorization", "max_tokens",
			`{"stop_reason":"end_turn","content":[{"type":"text","text":"answer"}]}`},
	} {
		t.Run(string(item.provider), func(t *testing.T) {
			target, err := authorTarget(t.TempDir(), item.provider, settings)
			if err != nil {
				t.Fatal(err)
			}
			model := newModeller(target)
			model.client.Transport = captureTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.String() != item.endpoint ||
					r.Header.Get(item.authHeader) != item.auth || r.Header.Get(item.forbidHeader) != "" {
					t.Errorf("wrong provider request to %s", r.URL)
				}
				raw, _ := io.ReadAll(r.Body)
				table := decoded(t, raw)
				if table[item.tokensField] != 4096.0 || table["model"] != target.model ||
					!strings.Contains(string(raw), "request") ||
					!strings.Contains(string(raw), "instruction") || table["tools"] != nil {
					t.Errorf("wrong provider body %s", raw)
				}
				if item.provider == rashAnthropic && r.Header.Get("anthropic-version") != "2023-06-01" {
					t.Error("Anthropic version header missing")
				}
				if item.provider == rashOpenAI && table["store"] != false {
					t.Error("OpenAI storage was not disabled")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(
					strings.NewReader(item.response))}, nil
			})
			got, err := model.Complete(t.Context(), "instruction", "request")
			if err != nil || got != "answer" {
				t.Errorf("got %q, %v", got, err)
			}
		})
	}
}

// TestLocalAuthoringDoesNotFollowRedirectsOrSendCredentials
//
//	tests: isLocal, httpModeller.Complete
//	behaviour: a local server gets no cloud credential and its redirect is not followed
//	added: 2026-12-09
//	anti-test of: TestCloudAuthoringUsesOneOfficialEndpointAndProviderCredential
func TestLocalAuthoringDoesNotFollowRedirectsOrSendCredentials(t *testing.T) {
	// A modeller that attached the provider credentials to every request
	// passes the positive and sends them to the local server here.
	t.Setenv("OPENAI_API_KEY", "fixture-openai")
	t.Setenv("ANTHROPIC_API_KEY", "fixture-anthropic")
	for _, base := range []string{"ftp://localhost", "http://localhost@remote.invalid",
		"http://secret@localhost", "http://localhost?q=secret", "https://remote.invalid"} {
		if isLocal(base) {
			t.Errorf("accepted %q as a local provider", base)
		}
	}
	unsafe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("redirect was followed")
	}))
	defer unsafe.Close()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != "" {
			t.Error("local request contained cloud credentials")
		}
		http.Redirect(w, r, unsafe.URL, http.StatusTemporaryRedirect)
	}))
	defer local.Close()
	model := newModeller(rashTarget{endpoint: local.URL, model: "fixture"})
	if _, err := model.Complete(t.Context(), "instruction", "request"); err == nil {
		t.Error("redirect was accepted as a response")
	}
}

// TestCloudAuthoringDoesNotRetryOrDrawRefusals
//
//	tests: rashSession.handle
//	behaviour: a malformed cloud envelope is refused once, with the provider and budget said
//	added: 2026-12-09
func TestCloudAuthoringDoesNotRetryOrDrawRefusals(t *testing.T) {
	chat, model, _, written := opened(t)
	chat.target.service = rashOpenAI
	chat.target.model = "fixture-model"
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(`{"set":{}, "cannot_express":[], "tool":"read"}`, nil)
	if err := chat.handle(t.Context(), request{words: "a ship"}); err == nil {
		t.Fatal("accepted a malformed cloud envelope")
	}
	if !strings.Contains(written.String(), "openai/fixture-model") ||
		!strings.Contains(written.String(), "4096") {
		t.Errorf("no provider or budget disclosure in %q", written)
	}
}

// TestCloudAuthoringPassesAnAcceptedSetToTheExistingDrawer
//
//	tests: rashSession.handle
//	behaviour: a cloud answer the reader accepts is saved and drawn by the ordinary drawer
//	added: 2026-12-09
//	anti-test of: TestCloudAuthoringDoesNotRetryOrDrawRefusals
func TestCloudAuthoringPassesAnAcceptedSetToTheExistingDrawer(t *testing.T) {
	// A handle that refused every cloud answer passes the positive and
	// never draws here.
	chat, model, drawer, _ := opened(t)
	chat.target.service = rashAnthropic
	model.EXPECT().Complete(gomock.Any(), "instruction", gomock.Any()).
		Return(goodAnswer(t, []string{}), nil)
	var path string
	paints(t, drawer, &path)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != setFileName {
		t.Errorf("the preview drew from %q", path)
	}
}

// TestCloudReplyMustContainEachOfItsTwoFieldsExactlyOnce
//
//	tests: exactAuthorAnswer
//	behaviour: a cloud reply is found only when it holds set and cannot_express once and no more
//	added: 2026-12-09
func TestCloudReplyMustContainEachOfItsTwoFieldsExactlyOnce(t *testing.T) {
	for _, text := range []string{
		`{"set":{},"cannot_express":[]}`,
		`{"cannot_express":["sound"],"set":{"scene":{}}}`,
	} {
		if _, found := exactAuthorAnswer(text); !found {
			t.Errorf("refused %q", text)
		}
	}
	for _, text := range []string{
		`{"set":{},"cannot_express":[],"set":{}}`,
		`{"set":{},"cannot_express":[],"commands":[]}`,
		`{"set":{},"cannot_express":null}`,
		`{"set":{},"cannot_express":[null]}`,
		`{"set":{},"cannot_express":[1]}`,
		`{"set":{},"cannot_express":[]} {}`,
		`{"set":{}}`,
	} {
		if _, found := exactAuthorAnswer(text); found {
			t.Errorf("accepted %q", text)
		}
	}
}

// TestAuthoringRefusesAssetFilesBeforeReadingOrDrawing
//
//	tests: rashSession.check
//	behaviour: a terrain or import file reference is refused as an external asset
//	added: 2026-12-09
func TestAuthoringRefusesAssetFilesBeforeReadingOrDrawing(t *testing.T) {
	chat, _, _, _ := opened(t)
	for _, branch := range []string{
		`"terrain":{"file":"/arbitrary/user/file"}`,
		`"world":{"imports":{"object":{"file":"/arbitrary/user/file"}}}`,
	} {
		answer := `{"set":{"scene":{` + branch + `}},"cannot_express":[]}`
		_, _, err := chat.check(answer, request{})
		if err == nil || !strings.Contains(err.Error(), "external asset") {
			t.Errorf("wanted an external asset refusal for %s, got %v", branch, err)
		}
	}
}

// TestAuthoringRefusesAnExternalFontBeforeDrawing
//
//	tests: rashSession.check
//	behaviour: a text font that names a file is refused as an external asset
//	added: 2026-12-09
//	anti-test of: TestAuthoringRefusesAssetFilesBeforeReadingOrDrawing
func TestAuthoringRefusesAnExternalFontBeforeDrawing(t *testing.T) {
	// A check that looked only at terrain and imports passes the positive
	// and lets this font through.
	chat, _, _, _ := opened(t)
	scene := clayBall(t)
	parts := scene["scene"].(map[string]any)["set"].(map[string]any)
	parts["texts"] = map[string]any{"title": map[string]any{
		"words": "Title", "font": "/arbitrary/user/file.ttf",
		"size": 0.2, "depth": 0.04,
	}}
	_, _, err := chat.check(answerJSON(t, scene, nil), request{})
	if err == nil || !strings.Contains(err.Error(), "external asset reference in a text font") {
		t.Errorf("wanted a font refusal, got %v", err)
	}
}

// TestRenderInstructionUsesActualCameraAndWakeTerms
//
//	tests: instructionFor
//	behaviour: the instruction teaches the set's camera and wake terms and the given kinds and golden
//	added: 2026-12-09
func TestRenderInstructionUsesActualCameraAndWakeTerms(t *testing.T) {
	instruction := instructionFor([]byte("schema"), []string{"some-kind"}, "golden")
	for _, phrase := range []string{"world-space", "look_at", "film.wide",
		"[east, north, up]", "scene.world.unit", "horizontal field of view in degrees",
		"brightest", "scene.world.ocean.surface-wake", "cannot_express", "some-kind", "golden"} {
		if !strings.Contains(instruction, phrase) {
			t.Errorf("prompt lacks %q", phrase)
		}
	}
	if strings.Contains(instruction, "[east, up, south]") {
		t.Error("instruction used the renderer's axes for set coordinates")
	}
}

// TestWakeExamplePassesTheSetReaderWithItsMaterial
//
//	tests: rashSession.check
//	behaviour: the wake example is accepted with its material and refused without its two fields
//	added: 2026-12-09
func TestWakeExamplePassesTheSetReaderWithItsMaterial(t *testing.T) {
	var piece map[string]any
	if err := yaml.Unmarshal([]byte(wakeExample), &piece); err != nil {
		t.Fatal(err)
	}
	raw := clayBall(t)
	world := raw["scene"].(map[string]any)["world"].(map[string]any)
	materials := world["materials"].(map[string]any)
	materials["seawater"] = piece["materials"].(map[string]any)["seawater"]
	ocean := piece["ocean"].(map[string]any)
	world["ocean"] = ocean
	chat, _, _, _ := opened(t)
	if _, _, err := chat.check(answerJSON(t, raw, nil), request{}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"shading-normal", "source"} {
		value := ocean[field]
		delete(ocean, field)
		if _, _, err := chat.check(answerJSON(t, raw, nil), request{}); err == nil {
			t.Errorf("spectral wake was accepted without %s", field)
		}
		ocean[field] = value
	}
}

// answeredBy is a transport mock that answers one request with the status
// and body.
func answeredBy(t *testing.T, status int, body string) *MockModelTransport {
	t.Helper()
	transport := NewMockModelTransport(gomock.NewController(t))
	transport.EXPECT().RoundTrip(gomock.Any()).Return(&http.Response{
		StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil)
	return transport
}

// TestACloudRequestAtTheByteLimitIsSent
//
//	tests: httpModeller.Complete, cloudRequest
//	behaviour: a cloud request of exactly the byte limit is sent and its answer returned
//	added: 2026-12-11
//	anti-test of: TestCloudRequestBoundsItsInputWithoutMakingARequest
func TestACloudRequestAtTheByteLimitIsSent(t *testing.T) {
	// A limit that refused at the limit itself passes the positive, which
	// is one byte over, and refuses here.
	t.Setenv(openAIKey, "fixture-openai")
	chat := newModeller(rashTarget{service: rashOpenAI, model: "fixture"})
	chat.client.Transport = answeredBy(t, http.StatusOK,
		`{"choices":[{"finish_reason":"stop","message":{"content":"answer"}}]}`)
	got, err := chat.Complete(t.Context(), "instructions",
		strings.Repeat("x", cloudRequestBytes))
	if err != nil || got != "answer" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestALocalServerFailureSaysItsStatusAndBody
//
//	tests: httpModeller.readReply
//	behaviour: a local server's failure says its HTTP status and what the server said
//	added: 2026-12-11
//	anti-test of: TestCloudStatusOmitsTheProvidersResponseBody
func TestALocalServerFailureSaysItsStatusAndBody(t *testing.T) {
	// A readReply that left every response body out passes the positive,
	// where the body is private, and says nothing of the server here.
	chat := newModeller(rashTarget{endpoint: "http://127.0.0.1:1"})
	reply := &http.Response{StatusCode: http.StatusInternalServerError,
		Body: io.NopCloser(strings.NewReader("the model is loading"))}
	_, err := chat.readReply(reply)
	if err == nil || !strings.Contains(err.Error(), "500") ||
		!strings.Contains(err.Error(), "the model is loading") {
		t.Errorf("got %v", err)
	}
}

// TestACrushOllamaModelIsNotCheckedAgainstTheCatalogue
//
//	tests: httpModeller.request, httpModeller.Complete
//	behaviour: an Ollama target that is not standalone is asked without listing installed models
//	added: 2026-12-11
//	anti-test of: TestStandaloneOllamaSendsThePromptOnlyToAnInstalledLocalModel
func TestACrushOllamaModelIsNotCheckedAgainstTheCatalogue(t *testing.T) {
	// A modeller that listed models before every Ollama prompt passes the
	// positive and asks for the list here, which the mock refuses.
	transport := NewMockModelTransport(gomock.NewController(t))
	transport.EXPECT().RoundTrip(gomock.Any()).DoAndReturn(
		func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/api/chat" {
				t.Errorf("asked %s before the chat", r.URL.Path)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(
				strings.NewReader(`{"message":{"content":"crush answer"}}`))}, nil
		})
	chat := newModeller(rashTarget{ollama: true, endpoint: "http://127.0.0.1:11434",
		model: "fixture"})
	chat.client.Transport = transport
	got, err := chat.Complete(t.Context(), "instruction", "request")
	if err != nil || got != "crush answer" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestRashCommandReadsLocalCrushForTheLocalProvider
//
//	tests: shell.rash
//	behaviour: the local provider, named or not, reads the Crush file the settings point at
//	added: 2026-12-11
//	anti-test of: TestRashCommandUsesItsExplicitProviderBeforeReadingLocalCrush
func TestRashCommandReadsLocalCrushForTheLocalProvider(t *testing.T) {
	// A command that skipped the Crush file whenever a provider was named
	// passes the positive and never names the missing file here.
	dir := t.TempDir()
	absent := filepath.Join(dir, "missing-crush.json")
	put(t, dir, "config", "rash-crush-config "+absent+"\nrash-openai-model fixture\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(dir, "config"))
	var output bytes.Buffer
	here := interp.HandlerContext{Dir: dir, Stderr: &output, Stdout: &output}
	err := (&shell{root: dir}).rash(t.Context(), here,
		[]string{"--provider", "local", "a ball"})
	if err == nil || !strings.Contains(output.String(), "missing-crush.json") {
		t.Errorf("got %q, %v", &output, err)
	}
}

// TestAnAcceptedCloudReplyKeepsItsSetAndOmissions
//
//	tests: exactAuthorAnswer, authorOmissions
//	behaviour: an accepted cloud reply returns its set mapping and its list of omissions
//	added: 2026-12-11
//	anti-test of: TestCloudReplyMustContainEachOfItsTwoFieldsExactlyOnce
func TestAnAcceptedCloudReplyKeepsItsSetAndOmissions(t *testing.T) {
	// A reader that said found for a good reply and returned an empty
	// answer passes the positive, which only asks whether it was found.
	got, found := exactAuthorAnswer(
		`{"cannot_express":["sound","smell"],"set":{"scene":{}}}`)
	if !found || !slices.Equal(got.Cannot, []string{"sound", "smell"}) ||
		got.Set["scene"] == nil {
		t.Errorf("got %+v, %t", got, found)
	}
}

// TestTheInstructionNamesOnlyTheKindsAndGoldenItIsGiven
//
//	tests: instructionFor
//	behaviour: the instruction carries the schema, kinds and golden it is given and no others
//	added: 2026-12-11
//	anti-test of: TestRenderInstructionUsesActualCameraAndWakeTerms
func TestTheInstructionNamesOnlyTheKindsAndGoldenItIsGiven(t *testing.T) {
	// An instruction with a fixed kind list passes the positive, which
	// gives that list, and names it here whatever it is given.
	instruction := instructionFor([]byte("schema-text"),
		[]string{"alpha-kind"}, "golden-text")
	for _, want := range []string{"The manufactory's kinds: alpha-kind",
		"schema-text", "golden-text"} {
		if !strings.Contains(instruction, want) {
			t.Errorf("instruction lacks %q", want)
		}
	}
	if strings.Contains(instruction, "some-kind") {
		t.Error("instruction named a kind it was not given")
	}
}

// TestTheWakeExampleNeedsItsSeawaterMaterial
//
//	tests: rashSession.check
//	behaviour: a world with the wake ocean and no seawater material is refused
//	added: 2026-12-11
//	anti-test of: TestWakeExamplePassesTheSetReaderWithItsMaterial
func TestTheWakeExampleNeedsItsSeawaterMaterial(t *testing.T) {
	// A reader that took the ocean without its material passes the
	// positive, which supplies it, and accepts the world here.
	var piece map[string]any
	if err := yaml.Unmarshal([]byte(wakeExample), &piece); err != nil {
		t.Fatal(err)
	}
	raw := clayBall(t)
	world := raw["scene"].(map[string]any)["world"].(map[string]any)
	world["ocean"] = piece["ocean"]
	chat, _, _, _ := opened(t)
	if _, _, err := chat.check(answerJSON(t, raw, nil), request{}); err == nil {
		t.Error("the wake ocean was accepted without its material")
	}
}

// TestAnUnknownProviderIsNamedAndRefused
//
//	tests: authorTarget
//	behaviour: a provider the shell does not know is refused by name
//	added: 2026-12-11
func TestAnUnknownProviderIsNamedAndRefused(t *testing.T) {
	_, err := authorTarget(t.TempDir(), rashProvider("bogus"),
		slayerconfig.Settings{})
	if err == nil || !strings.Contains(err.Error(), `unknown provider "bogus"`) {
		t.Errorf("got %v", err)
	}
}

// TestACloudTargetKeepsNoCredential
//
//	tests: cloudTarget, rashTarget.remote
//	behaviour: a configured cloud provider gives a remote target that holds no key
//	added: 2026-12-11
//	anti-test of: TestAnUnknownProviderIsNamedAndRefused
func TestACloudTargetKeepsNoCredential(t *testing.T) {
	// An authorTarget that refused every provider passes the positive and
	// gives no target here.
	t.Setenv(openAIKey, "fixture-openai")
	t.Setenv(anthropicKey, "fixture-anthropic")
	settings := slayerconfig.Settings{RashOpenAIModel: "open-model",
		RashAnthropicModel: "other-model"}
	for _, provider := range []rashProvider{rashOpenAI, rashAnthropic} {
		target, err := authorTarget(t.TempDir(), provider, settings)
		shown := fmt.Sprintf("%+v", target)
		if err != nil || !target.remote() || target.service != provider ||
			strings.Contains(shown, "fixture-") {
			t.Errorf("for %s got %s, %v", provider, shown, err)
		}
	}
}

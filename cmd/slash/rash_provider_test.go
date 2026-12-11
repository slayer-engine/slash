package main

import (
	"bytes"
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

func TestAuthorOptionsRejectMissingUnknownAndRepeatedProviders(t *testing.T) {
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

func TestAuthorTargetRefusesCloudWithoutConfigAndCredential(t *testing.T) {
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

func TestStandaloneSettingsRefuseRemoteEndpointsAndConflictingModes(t *testing.T) {
	for _, settings := range []slayerconfig.Settings{
		{RashLocalEndpoint: "https://remote.invalid"},
		{RashLocalEndpoint: "http://localhost:8888/api", RashLocalModel: []string{"provider", "model"}},
	} {
		if _, err := authorTarget(t.TempDir(), rashLocal, settings); err == nil {
			t.Errorf("accepted %+v", settings)
		}
	}
}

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

func TestLocalAuthoringDoesNotFollowRedirectsOrSendCredentials(t *testing.T) {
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

func TestCloudAuthoringPassesAnAcceptedSetToTheExistingDrawer(t *testing.T) {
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

func TestAuthoringRefusesAnExternalFontBeforeDrawing(t *testing.T) {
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

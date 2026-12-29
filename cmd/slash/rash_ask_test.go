package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// replyOf is a response with a status and a body.
func replyOf(status int, body string) *http.Response {
	return &http.Response{StatusCode: status,
		Body: io.NopCloser(strings.NewReader(body))}
}

// closedPort is a loopback port that nothing listens on.
func closedPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// TestALocalModelClientIsBoundedAndNeverFollowsARedirect
//
//	tests: modelClient
//	behaviour: a local client dials through the loopback gate, waits the ask time, follows no redirect
//	added: 2026-12-11
func TestALocalModelClientIsBoundedAndNeverFollowsARedirect(t *testing.T) {
	client := modelClient(true)
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.DialContext == nil {
		t.Fatalf("a local client has no dial gate: %T", client.Transport)
	}
	if client.Timeout != askTimeout {
		t.Errorf("timeout %v, want %v", client.Timeout, askTimeout)
	}
	if err := client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("a redirect was followed: %v", err)
	}
}

// TestACloudModelClientDoesNotGateItsDialing
//
//	tests: modelClient
//	behaviour: a cloud client has no loopback gate and waits only the cloud time
//	added: 2026-12-11
//	anti-test of: TestALocalModelClientIsBoundedAndNeverFollowsARedirect
func TestACloudModelClientDoesNotGateItsDialing(t *testing.T) {
	// A client that gated every kind to loopback passes the positive and
	// could never reach a cloud provider, which this refuses.
	client := modelClient(false)
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.DialContext != nil {
		t.Fatalf("a cloud client has a dial gate: %T", client.Transport)
	}
	if client.Timeout != cloudTimeout {
		t.Errorf("timeout %v, want %v", client.Timeout, cloudTimeout)
	}
}

// TestDialLoopbackReachesLocalhostAndLoopbackAddresses
//
//	tests: dialLoopback
//	behaviour: a loopback address and the name localhost both reach a local listener
//	added: 2026-12-11
func TestDialLoopbackReachesLocalhostAndLoopbackAddresses(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{listener.Addr().String(), "localhost:" + port} {
		conn, err := dialLoopback(t.Context(), "tcp", address)
		if err != nil {
			t.Errorf("did not reach %s: %v", address, err)
			continue
		}
		_ = conn.Close()
	}
}

// TestDialLoopbackRefusesWhatIsNotLoopback
//
//	tests: dialLoopback
//	behaviour: a foreign address or name, a missing port and a closed port are refused
//	added: 2026-12-11
//	anti-test of: TestDialLoopbackReachesLocalhostAndLoopbackAddresses
func TestDialLoopbackRefusesWhatIsNotLoopback(t *testing.T) {
	// A dialer that dialled any address it was given passes the positive
	// and would reach the first two addresses here.
	for _, item := range []struct{ address, want string }{
		{"10.1.2.3:80", "outside loopback"},
		{"model.invalid:80", "outside loopback"},
		{"127.0.0.1", "missing port"},
		{"localhost:" + closedPort(t), "refused"},
	} {
		conn, err := dialLoopback(t.Context(), "tcp", item.address)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("for %s want %q, got %v", item.address, item.want, err)
		}
		if conn != nil {
			_ = conn.Close()
		}
	}
}

// TestOllamaAddressIsTheServersOwnAddressWhateverItsBasePath
//
//	tests: ollamaAddress
//	behaviour: the route is put at the scheme and host of the endpoint and its base path is dropped
//	added: 2026-12-11
func TestOllamaAddressIsTheServersOwnAddressWhateverItsBasePath(t *testing.T) {
	got, err := ollamaAddress("http://127.0.0.1:8080/v1/", ollamaPath)
	if err != nil || got != "http://127.0.0.1:8080/api/chat" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestOllamaAddressAndChatRequestRefuseAnUnparsableEndpoint
//
//	tests: ollamaAddress, chatRequest
//	behaviour: an endpoint that is not a URL gives no address and no chat request
//	added: 2026-12-11
//	anti-test of: TestOllamaAddressIsTheServersOwnAddressWhateverItsBasePath
func TestOllamaAddressAndChatRequestRefuseAnUnparsableEndpoint(t *testing.T) {
	// An address built by joining strings passes the positive and gives
	// an address for this endpoint.
	if got, err := ollamaAddress("%zz", ollamaPath); err == nil {
		t.Errorf("addressed %q", got)
	}
	_, _, err := chatRequest(rashTarget{ollama: true, endpoint: "%zz"}, "i", "r")
	if err == nil {
		t.Error("an Ollama chat request was made for no address")
	}
}

// TestChatRequestForOllamaIsItsNativeChatWithItsOptions
//
//	tests: chatRequest
//	behaviour: an Ollama request goes to the native chat and sets options and format only when given
//	added: 2026-12-11
func TestChatRequestForOllamaIsItsNativeChatWithItsOptions(t *testing.T) {
	schema := map[string]any{"type": "object"}
	address, body, err := chatRequest(rashTarget{ollama: true, model: "fixture",
		endpoint: "http://127.0.0.1:11434/v1", contextTokens: 4096,
		outputTokens: 720, replySchema: schema}, "instruction", "request")
	if err != nil || address != "http://127.0.0.1:11434/api/chat" {
		t.Fatalf("got %q, %v", address, err)
	}
	table := decoded(t, body)
	options := table["options"].(map[string]any)
	turns := table["messages"].([]any)
	if table["model"] != "fixture" || table["stream"] != false ||
		table["think"] != false || options["temperature"] != askTemperature ||
		options["num_ctx"] != 4096.0 || options["num_predict"] != 720.0 ||
		table["format"] == nil || len(turns) != 2 ||
		turns[0].(map[string]any)["content"] != "instruction" ||
		turns[1].(map[string]any)["role"] != "user" {
		t.Errorf("wrong body %s", body)
	}
	_, body, err = chatRequest(rashTarget{ollama: true, model: "fixture",
		endpoint: "http://127.0.0.1:11434"}, "instruction", "request")
	table = decoded(t, body)
	options = table["options"].(map[string]any)
	if err != nil || table["format"] != nil || options["num_ctx"] != nil ||
		options["num_predict"] != nil {
		t.Errorf("optional fields were sent: %s, %v", body, err)
	}
}

// TestChatRequestForACompletionsServerIsItsOpenAIEndpoint
//
//	tests: chatRequest
//	behaviour: other servers get the completions endpoint once and no Ollama fields
//	added: 2026-12-11
//	anti-test of: TestChatRequestForOllamaIsItsNativeChatWithItsOptions
func TestChatRequestForACompletionsServerIsItsOpenAIEndpoint(t *testing.T) {
	// A request that sent the Ollama body to every server passes the
	// positive and carries options and think here.
	for _, endpoint := range []string{"http://127.0.0.1:8080/", "http://127.0.0.1:8080/v1"} {
		address, body, err := chatRequest(rashTarget{model: "fixture",
			endpoint: endpoint}, "instruction", "request")
		table := decoded(t, body)
		if err != nil || address != "http://127.0.0.1:8080/v1/chat/completions" ||
			table["options"] != nil || table["think"] != nil ||
			table["max_tokens"] != nil || table["response_format"] != nil ||
			table["temperature"] != askTemperature {
			t.Errorf("for %s got %q, %s, %v", endpoint, address, body, err)
		}
	}
	_, body, err := chatRequest(rashTarget{model: "fixture",
		endpoint: "http://127.0.0.1:8080", outputTokens: 100,
		replySchema: map[string]any{"type": "object"}}, "instruction", "request")
	table := decoded(t, body)
	format, _ := table["response_format"].(map[string]any)
	if err != nil || table["max_tokens"] != 100.0 ||
		table["chat_template_kwargs"] == nil || format["type"] != "json_schema" {
		t.Errorf("a native request lacks its limits or format: %s, %v", body, err)
	}
}

// TestCompleteAsksTheLocalServerAndReturnsItsAnswer
//
//	tests: httpModeller.Complete, httpModeller.request, modelPost
//	behaviour: one JSON post goes to the local server, is remembered, and its answer is returned
//	added: 2026-12-11
func TestCompleteAsksTheLocalServerAndReturnsItsAnswer(t *testing.T) {
	var remembered []byte
	transport := NewMockModelTransport(gomock.NewController(t))
	transport.EXPECT().RoundTrip(gomock.Any()).DoAndReturn(
		func(r *http.Request) (*http.Response, error) {
			sent, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") !=
				"application/json" || string(sent) != string(remembered) ||
				r.URL.String() != "http://127.0.0.1:8080/v1/chat/completions" {
				t.Errorf("wrong request %s %s", r.Method, r.URL)
			}
			return replyOf(http.StatusOK,
				`{"choices":[{"message":{"content":"hello"}}]}`), nil
		})
	chat := newModeller(rashTarget{endpoint: "http://127.0.0.1:8080", model: "fixture",
		rememberLocalRequest: func(body []byte) { remembered = body }})
	chat.client.Transport = transport
	got, err := chat.Complete(t.Context(), "instruction", "request")
	if err != nil || got != "hello" || len(remembered) == 0 {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestCompleteRefusesWhatCannotBeAskedOrAnswered
//
//	tests: httpModeller.Complete, httpModeller.request, modelPost
//	behaviour: a foreign endpoint, an unlisted model, an unencodable format or a dead server is an error
//	added: 2026-12-11
//	anti-test of: TestCompleteAsksTheLocalServerAndReturnsItsAnswer
func TestCompleteRefusesWhatCannotBeAskedOrAnswered(t *testing.T) {
	// A modeller that posted whatever it was given passes the positive
	// and sends all four of these.
	control := gomock.NewController(t)
	silent := NewMockModelTransport(control)
	ask := func(target rashTarget, transport http.RoundTripper) error {
		chat := newModeller(target)
		chat.client.Transport = transport
		_, err := chat.Complete(t.Context(), "instruction", "request")
		return err
	}
	if err := ask(rashTarget{endpoint: "https://remote.invalid"}, silent); err == nil ||
		!strings.Contains(err.Error(), "outside loopback") {
		t.Errorf("a foreign endpoint was asked: %v", err)
	}
	if err := ask(rashTarget{endpoint: "http://127.0.0.1:8080",
		replySchema: map[string]any{"bad": make(chan int)}}, silent); err == nil {
		t.Error("a format that cannot be encoded was sent")
	}
	if err := ask(rashTarget{standalone: true, ollama: true,
		endpoint: "http://127.0.0.1:11434", model: "fixture"},
		answeredBy(t, http.StatusServiceUnavailable, "")); err == nil ||
		!strings.Contains(err.Error(), "HTTP 503") {
		t.Errorf("an unlisted model was asked: %v", err)
	}
	dead := NewMockModelTransport(control)
	dead.EXPECT().RoundTrip(gomock.Any()).Return(nil, errors.New("connection refused"))
	if err := ask(rashTarget{endpoint: "http://127.0.0.1:8080"}, dead); err == nil ||
		!strings.Contains(err.Error(), "did not answer") {
		t.Errorf("a dead server gave %v", err)
	}
	if _, err := modelPost(t.Context(), "http://127.0.0.1:1/\x7f", nil); err == nil {
		t.Error("a post was built for an address with a control character")
	}
}

// TestReadReplyGivesTheAnswerOfEachProtocol
//
//	tests: httpModeller.readReply, answerText, nativeFinalText
//	behaviour: the answer is read from an OpenAI, Ollama, native or cloud reply
//	added: 2026-12-11
func TestReadReplyGivesTheAnswerOfEachProtocol(t *testing.T) {
	for _, item := range []struct {
		label  string
		target rashTarget
		body   string
		want   string
	}{
		{"openai", rashTarget{}, `{"choices":[{"message":{"content":"one"}}]}`, "one"},
		{"ollama", rashTarget{ollama: true}, `{"message":{"content":"two"}}`, "two"},
		{"native", rashTarget{outputTokens: 5},
			`{"message":{"content":"three"},"done_reason":"stop"}`, "three"},
		{"native choices", rashTarget{outputTokens: 5},
			`{"choices":[{"finish_reason":"eos","message":{"content":"four"}}]}`, "four"},
		{"cloud", rashTarget{service: rashOpenAI},
			`{"choices":[{"finish_reason":"stop","message":{"content":"five"}}]}`, "five"},
	} {
		got, err := newModeller(item.target).readReply(replyOf(http.StatusOK, item.body))
		if err != nil || got != item.want {
			t.Errorf("%s: got %q, %v", item.label, got, err)
		}
	}
}

// TestReadReplyRefusesWhatIsNotACompleteAnswer
//
//	tests: httpModeller.readReply, answerText, nativeFinalText
//	behaviour: a failed status, a huge or broken body or an unfinished answer is an error
//	added: 2026-12-11
//	anti-test of: TestReadReplyGivesTheAnswerOfEachProtocol
func TestReadReplyRefusesWhatIsNotACompleteAnswer(t *testing.T) {
	// A reader that returned the first message it found, whatever the
	// status or finish reason, passes the positive and gives text here.
	schema := map[string]any{"type": "object"}
	for _, item := range []struct {
		label  string
		target rashTarget
		status int
		body   string
		want   string
	}{
		{"cloud status", rashTarget{service: rashOpenAI}, 429, "", "HTTP 429"},
		{"native status", rashTarget{outputTokens: 5}, 500, "",
			"native model returned HTTP 500"},
		{"too large", rashTarget{}, 200, strings.Repeat("x", maxReplyBytes+1), "too large"},
		{"local status", rashTarget{}, 502, strings.Repeat("x", 1000), "said 502"},
		{"not json", rashTarget{}, 200, "plain", "not JSON"},
		{"no answer", rashTarget{}, 200, `{"message":{"content":""}}`, "holds no answer"},
		{"native not json", rashTarget{outputTokens: 5}, 200, "plain", "not JSON"},
		{"native cut off", rashTarget{outputTokens: 5}, 200,
			`{"message":{"content":"part"},"done_reason":"length"}`, "finish reason length"},
		{"native empty", rashTarget{outputTokens: 5}, 200,
			`{"message":{"content":""}}`, "finish reason unspecified"},
	} {
		_, err := newModeller(item.target).readReply(replyOf(item.status, item.body))
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("%s: want %q, got %v", item.label, item.want, err)
		}
	}
	_, err := newModeller(rashTarget{ollama: true, outputTokens: 5,
		replySchema: schema}).readReply(replyOf(http.StatusNotImplemented, ""))
	if !errors.Is(err, errNativeStructuredUnavailable) {
		t.Errorf("a 501 for a format gave %v", err)
	}
	broken := NewMockReplyBody(gomock.NewController(t))
	broken.EXPECT().Read(gomock.Any()).Return(0, errors.New("body broke"))
	_, err = newModeller(rashTarget{}).readReply(&http.Response{
		StatusCode: http.StatusOK, Body: io.NopCloser(broken)})
	if err == nil || err.Error() != "body broke" {
		t.Errorf("a broken body gave %v", err)
	}
}

// TestClipKeepsATextWithinTheLength
//
//	tests: clip
//	behaviour: a text no longer than the length is returned whole
//	added: 2026-12-11
func TestClipKeepsATextWithinTheLength(t *testing.T) {
	if got := clip("exact", len("exact")); got != "exact" {
		t.Errorf("got %q", got)
	}
}

// TestClipCutsATextToTheLength
//
//	tests: clip
//	behaviour: a longer text is cut to exactly the length
//	added: 2026-12-11
//	anti-test of: TestClipKeepsATextWithinTheLength
func TestClipCutsATextToTheLength(t *testing.T) {
	// A clip that returned its text whole passes the positive and keeps
	// all of it here.
	if got := clip("abcdef", 3); got != "abc" {
		t.Errorf("got %q", got)
	}
}

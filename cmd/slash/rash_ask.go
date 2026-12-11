package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What a request to a local server is made of.
const (
	// askTimeout is the longest rash waits for one answer; a large
	// model on this machine can take minutes.
	askTimeout = 10 * time.Minute
	// askTemperature keeps the model to the format and the request.
	askTemperature = 0.2
	// longestReply is the most of a server's refusal that rash says.
	longestReply = 300
	// openAIPath and ollamaPath are the chat endpoints, after the base
	// URL and the server's address.
	openAIPath    = "/chat/completions"
	ollamaPath    = "/api/chat"
	versionTag    = "/v1"
	maxReplyBytes = 256 << 10
)

// httpModeller asks the selected model server over HTTP.
type httpModeller struct {
	client *http.Client
	target rashTarget
}

// newModeller is a modeller for the target.
func newModeller(target rashTarget) httpModeller {
	return httpModeller{client: modelClient(!target.remote()), target: target}
}

// modelClient connects directly and returns redirects as errors to the
// caller. A loopback client cannot dial beyond this machine.
func modelClient(local bool) *http.Client {
	transport := &http.Transport{IdleConnTimeout: time.Minute,
		ForceAttemptHTTP2: true}
	timeout := cloudTimeout
	if local {
		transport.DialContext = dialLoopback
		timeout = askTimeout
	}
	return &http.Client{Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
}

// dialLoopback resolves localhost using only loopback addresses.
func dialLoopback(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{}
	if strings.EqualFold(host, "localhost") {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			return conn, nil
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort("::1", port))
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, errors.New("the model endpoint is outside loopback")
	}
	return dialer.DialContext(ctx, network, address)
}

// message is one turn of a chat.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest is the address and the body of a chat request: for
// llama.cpp's server and others that speak OpenAI's protocol, the
// chat completions endpoint; for Ollama, its native chat endpoint. No
// schema is sent to either; the instruction carries it as text, and
// slayer's reader judges the answer.
func chatRequest(target rashTarget, instruction, request string) (string,
	[]byte, error) {
	turns := []message{{"system", instruction}, {"user", request}}
	if target.ollama {
		address, err := ollamaAddress(target.endpoint, ollamaPath)
		options := map[string]any{"temperature": askTemperature}
		if target.contextTokens > 0 {
			options["num_ctx"] = target.contextTokens
		}
		if target.outputTokens > 0 {
			options["num_predict"] = target.outputTokens
		}
		payload := map[string]any{
			"model": target.model, "messages": turns, "stream": false,
			"think":   false,
			"options": options,
		}
		if target.replySchema != nil {
			payload["format"] = target.replySchema
		}
		body, marshalled := json.Marshal(payload)
		return address, body, errors.Join(err, marshalled)
	}
	base := strings.TrimRight(target.endpoint, "/")
	if !strings.HasSuffix(base, versionTag) {
		base += versionTag
	}
	payload := map[string]any{
		"model": target.model, "messages": turns, "stream": false,
		"temperature": askTemperature,
	}
	if target.outputTokens > 0 {
		payload["max_tokens"] = target.outputTokens
		payload["chat_template_kwargs"] = map[string]bool{"enable_thinking": false}
	}
	if target.replySchema != nil {
		payload["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "slayer_native_reply", "strict": true, "schema": target.replySchema,
			},
		}
	}
	body, err := json.Marshal(payload)
	return base + openAIPath, body, err
}

// ollamaAddress is Ollama's native chat address at the server's own
// address, whatever path its base URL has.
func ollamaAddress(endpoint, route string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	return parsed.Scheme + "://" + parsed.Host + route, nil
}

// Complete is the model's answer to the request: the text of its message,
// which holds one JSON object somewhere in it.
func (modeller httpModeller) Complete(ctx context.Context, instruction,
	request string) (string, error) {
	asked, err := modeller.request(ctx, instruction, request)
	if err != nil {
		return "", err
	}
	reply, err := modeller.client.Do(asked)
	if err != nil {
		return "", fmt.Errorf("the model server did not answer: %w", err)
	}
	defer reply.Body.Close() //nolint:errcheck // nothing to do
	return modeller.readReply(reply)
}

// request constructs a request for exactly one of the supported protocols.
func (modeller httpModeller) request(ctx context.Context, instruction,
	request string) (*http.Request, error) {
	if modeller.target.remote() {
		return cloudRequest(ctx, modeller.target, instruction, request)
	}
	if !isLocal(modeller.target.endpoint) {
		return nil, errors.New("the model endpoint is outside loopback")
	}
	if modeller.target.standalone && modeller.target.ollama {
		if err := modeller.installedOllama(ctx); err != nil {
			return nil, err
		}
	}
	address, body, err := chatRequest(modeller.target, instruction, request)
	if err != nil {
		return nil, err
	}
	if modeller.target.rememberLocalRequest != nil {
		modeller.target.rememberLocalRequest(body)
	}
	return modelPost(ctx, address, body)
}

// modelPost sends one JSON body.
func modelPost(ctx context.Context, address string, body []byte) (*http.Request, error) {
	asked, err := http.NewRequestWithContext(ctx, http.MethodPost, address,
		bytes.NewReader(body))
	if err == nil {
		asked.Header.Set("Content-Type", "application/json")
	}
	return asked, err
}

// readReply bounds the body and reports remote failures by status.
func (modeller httpModeller) readReply(reply *http.Response) (string, error) {
	if modeller.target.remote() && reply.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s returned HTTP %d", modeller.target.service,
			reply.StatusCode)
	}
	if modeller.target.outputTokens > 0 && reply.StatusCode != http.StatusOK {
		if modeller.target.ollama && modeller.target.replySchema != nil && reply.StatusCode == http.StatusNotImplemented {
			return "", errNativeStructuredUnavailable
		}
		return "", fmt.Errorf("native model returned HTTP %d", reply.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(reply.Body, maxReplyBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxReplyBytes {
		return "", errors.New("the model reply is too large")
	}
	if reply.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the model server said %d: %s",
			reply.StatusCode, clip(string(raw), longestReply))
	}
	if modeller.target.remote() {
		return cloudAnswer(modeller.target.service, raw)
	}
	if modeller.target.outputTokens > 0 {
		return nativeFinalText(raw)
	}
	return answerText(raw)
}

var errNativeStructuredUnavailable = errors.New("native Ollama model declined structured output (HTTP 501)")

// nativeFinalText extracts the model’s final answer from a native reply.
func nativeFinalText(raw []byte) (string, error) {
	var reply struct {
		Choices []struct {
			FinishReason string  `json:"finish_reason"`
			Message      message `json:"message"`
		} `json:"choices"`
		DoneReason string  `json:"done_reason"`
		Message    message `json:"message"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", fmt.Errorf("native model reply is not JSON: %w", err)
	}
	final, reason := reply.Message.Content, reply.DoneReason
	if len(reply.Choices) > 0 {
		final, reason = reply.Choices[0].Message.Content, reply.Choices[0].FinishReason
	}
	reason = nativeText(reason, 60)
	if strings.TrimSpace(final) == "" || (reason != "" && reason != "stop" && reason != "eos") {
		if reason == "" {
			reason = "unspecified"
		}
		return final, fmt.Errorf("native model returned no complete final answer (finish reason %s)", reason)
	}
	return final, nil
}

// answerText is the text of the answer in a server's reply: the first
// choice's message for the OpenAI protocol, the message for Ollama.
func answerText(raw []byte) (string, error) {
	var reply struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
		Message message `json:"message"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", fmt.Errorf("the model server's reply is not JSON: %w", err)
	}
	if len(reply.Choices) > nothing {
		return reply.Choices[nothing].Message.Content, nil
	}
	if reply.Message.Content == "" {
		return "", errors.New("the model server's reply holds no answer")
	}
	return reply.Message.Content, nil
}

// clip is text cut to at most length bytes.
func clip(text string, length int) string {
	if len(text) <= length {
		return text
	}
	return text[:length]
}

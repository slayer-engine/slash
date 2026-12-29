package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// A remote turn sends one bounded text request. The output cap is also
// shown before the user sends the turn.
const (
	cloudOutputTokens = 4096
	cloudRequestBytes = 24 << 10
	cloudTimeout      = 90 * time.Second
	anthropicVersion  = "2023-06-01"
)

// cloudRequest uses the official endpoint and reads only its own key.
func cloudRequest(ctx context.Context, target rashTarget, instruction,
	request string) (*http.Request, error) {
	if len(request) > cloudRequestBytes {
		return nil, errors.New("the remote render request is too large")
	}
	switch target.service {
	case rashAnthropic:
		return anthropicRequest(ctx, target.model, instruction, request)
	case rashOpenAI:
		return openAIRequest(ctx, target.model, instruction, request)
	default:
		return nil, errors.New("unknown remote render provider")
	}
}

// anthropicRequest builds a Messages API request without tool access.
func anthropicRequest(ctx context.Context, model, instruction,
	request string) (*http.Request, error) {
	key := strings.TrimSpace(os.Getenv(anthropicKey))
	if key == "" {
		return nil, fmt.Errorf("set %s for %s", anthropicKey, rashAnthropic)
	}
	// Marshal cannot fail here: the map holds only strings and an integer.
	body, _ := json.Marshal(map[string]any{"model": model,
		"max_tokens": cloudOutputTokens, "system": instruction,
		"messages": []message{{"user", request}}})
	asked, err := modelPost(ctx, anthropicEndpoint, body)
	if err == nil {
		asked.Header.Set("x-api-key", key)
		asked.Header.Set("anthropic-version", anthropicVersion)
	}
	return asked, err
}

// openAIRequest builds a Chat Completions request without tool access.
func openAIRequest(ctx context.Context, model, instruction,
	request string) (*http.Request, error) {
	key := strings.TrimSpace(os.Getenv(openAIKey))
	if key == "" {
		return nil, fmt.Errorf("set %s for %s", openAIKey, rashOpenAI)
	}
	// Marshal cannot fail here: the map holds only strings, an integer and
	// a boolean.
	body, _ := json.Marshal(map[string]any{"model": model,
		"max_completion_tokens": cloudOutputTokens, "store": false,
		"messages": []message{{"system", instruction}, {"user", request}}})
	asked, err := modelPost(ctx, openAIEndpoint, body)
	if err == nil {
		asked.Header.Set("Authorization", "Bearer "+key)
	}
	return asked, err
}

// cloudAnswer accepts complete assistant text from one provider.
func cloudAnswer(provider rashProvider, raw []byte) (string, error) {
	if provider == rashAnthropic {
		return anthropicAnswer(raw)
	}
	var reply struct {
		Choices []struct {
			FinishReason string  `json:"finish_reason"`
			Message      message `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", errors.New("the OpenAI service returned an invalid chat reply")
	}
	if len(reply.Choices) != 1 || reply.Choices[nothing].FinishReason != "stop" ||
		strings.TrimSpace(reply.Choices[nothing].Message.Content) == "" {
		return "", errors.New("the OpenAI service returned no complete render answer")
	}
	return reply.Choices[nothing].Message.Content, nil
}

// anthropicAnswer joins the final text blocks of a completed turn.
func anthropicAnswer(raw []byte) (string, error) {
	var reply struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", errors.New("the Anthropic service returned an invalid message reply")
	}
	var text strings.Builder
	for _, block := range reply.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if reply.StopReason != "end_turn" || strings.TrimSpace(text.String()) == "" {
		return "", errors.New("the Anthropic service returned no complete render answer")
	}
	return text.String(), nil
}

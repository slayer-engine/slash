package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/slayer-engine/scrith/slayerconfig"
)

const (
	nativePlannerMaxTokens = 3072
	nativeLayoutMaxTokens  = 1024
)

// nativePlannerMode selects the configured planner mode or its default.
func nativePlannerMode(settings slayerconfig.Settings) string {
	if settings.RashPlannerMode != "" {
		return settings.RashPlannerMode
	}
	if settings.RashPlannerEndpoint != "" || settings.RashPlannerModel != "" {
		return "auto"
	}
	return "off"
}

// nativePlannerTarget resolves the model target for scene selection.
func nativePlannerTarget(settings slayerconfig.Settings) (rashTarget, error) {
	if settings.RashPlannerEndpoint == "" || settings.RashPlannerModel == "" {
		return rashTarget{}, fmt.Errorf("native planning needs rash-planner-endpoint and rash-planner-model")
	}
	return nativeModelTarget(settings.RashPlannerEndpoint, settings.RashPlannerModel, nativePlannerMaxTokens)
}

// nativeLayoutTarget resolves the model target for placement layout.
func nativeLayoutTarget(settings slayerconfig.Settings) (rashTarget, error) {
	endpoint, model := settings.RashLayoutEndpoint, settings.RashLayoutModel
	if endpoint == "" {
		endpoint = defaultLocalEndpoint
	}
	if model == "" {
		model = defaultLocalModel
	}
	return nativeModelTarget(endpoint, model, nativeLayoutMaxTokens)
}

// nativeModelTarget validates an endpoint, model identifier and response token limit.
func nativeModelTarget(endpoint, model string, maxTokens int) (rashTarget, error) {
	if strings.EqualFold(strings.TrimSpace(model), "qwen3:0.6b") {
		return rashTarget{}, fmt.Errorf("qwen3:0.6b is reserved for separately qualified typed tasks")
	}
	target, err := standaloneTarget(slayerconfig.Settings{
		RashLocalEndpoint: endpoint, RashLocalModel: []string{model},
	})
	target.outputTokens = maxTokens
	return target, err
}

// checkNativeModel confirms the advertised model ID without starting a
// server, changing its load, or submitting a prompt.
func checkNativeModel(ctx context.Context, target rashTarget) error {
	if target.ollama {
		// Complete performs Ollama's installed-model check before its POST.
		return nil
	}
	ctx, stop := context.WithTimeout(ctx, answerTimeout)
	defer stop()
	base := strings.TrimRight(target.endpoint, "/")
	if !strings.HasSuffix(base, versionTag) {
		base += versionTag
	}
	asked, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return err
	}
	reply, err := modelClient(true).Do(asked)
	if err != nil {
		return fmt.Errorf("native model inventory at %s is unavailable: %w", target.endpoint, err)
	}
	defer reply.Body.Close() //nolint:errcheck // The body has no further use.
	if reply.StatusCode != http.StatusOK {
		return fmt.Errorf("native model inventory at %s returned HTTP %d", target.endpoint, reply.StatusCode)
	}
	var inventory struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(reply.Body, 64<<10)).Decode(&inventory); err != nil {
		return fmt.Errorf("read native model inventory: %w", err)
	}
	for _, one := range inventory.Data {
		if one.ID == target.model {
			return nil
		}
	}
	return fmt.Errorf("native model %q is not advertised by %s", target.model, target.endpoint)
}

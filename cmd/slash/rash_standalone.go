package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// The standalone authoring default uses Ollama's local model catalog.
const (
	defaultLocalEndpoint = "http://127.0.0.1:11434"
	defaultLocalModel    = "qwen3.5:4b"
	ollamaTagsPath       = "/api/tags"
)

// standaloneTarget uses no Crush configuration or startup command.
func standaloneTarget(settings slayerconfig.Settings) (rashTarget, error) {
	endpoint := settings.RashLocalEndpoint
	if endpoint == "" {
		endpoint = defaultLocalEndpoint
	}
	if !isLocal(endpoint) {
		return rashTarget{}, errors.New("rash-local-endpoint needs a loopback HTTP URL")
	}
	model := defaultLocalModel
	switch len(settings.RashLocalModel) {
	case nothing:
	case 1:
		model = settings.RashLocalModel[nothing]
	default:
		return rashTarget{}, errors.New("rash-local-endpoint needs at most one rash-local-model ID")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return rashTarget{}, err
	}
	base := strings.TrimRight(endpoint, "/")
	native := parsed.Port() == ollamaPort || strings.HasSuffix(base, "/api")
	return rashTarget{provider: "local", endpoint: base, model: model,
		standalone: true, ollama: native}, nil
}

// notListening gives the user a way to start the selected local server.
func (target rashTarget) notListening() error {
	if target.ollama {
		return fmt.Errorf("the local model server at %s does not answer. Start it with ollama serve",
			target.endpoint)
	}
	return fmt.Errorf("the local model server at %s does not answer. Start the configured server for %q",
		target.endpoint, target.model)
}

// installedOllama permits a prompt only after Ollama confirms local weights.
func (modeller httpModeller) installedOllama(ctx context.Context) error {
	ctx, stop := context.WithTimeout(ctx, answerTimeout)
	defer stop()
	address, err := ollamaAddress(modeller.target.endpoint, ollamaTagsPath)
	if err != nil {
		return err
	}
	asked, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	reply, err := modeller.client.Do(asked)
	if err != nil {
		return fmt.Errorf("could not check installed Ollama models: %w", err)
	}
	defer reply.Body.Close() //nolint:errcheck // nothing to do
	if reply.StatusCode != http.StatusOK {
		return fmt.Errorf("the Ollama model list returned HTTP %d", reply.StatusCode)
	}
	return ollamaHasModel(reply.Body, modeller.target.model)
}

// ollamaHasModel checks the local catalog for a real model at the chosen ID.
func ollamaHasModel(body io.Reader, id string) error {
	var listed struct {
		Models []struct {
			Name       string `json:"name"`
			Model      string `json:"model"`
			Size       int64  `json:"size"`
			RemoteHost string `json:"remote_host"`
			Remote     string `json:"remote_model"`
		} `json:"models"`
	}
	decoder := json.NewDecoder(io.LimitReader(body, maxReplyBytes))
	if err := decoder.Decode(&listed); err != nil {
		return errors.New("could not read the installed Ollama model list")
	}
	for _, item := range listed.Models {
		if item.Size > 0 && item.RemoteHost == "" && item.Remote == "" &&
			(ollamaModelID(id, item.Model) || ollamaModelID(id, item.Name)) {
			return nil
		}
	}
	if id == defaultLocalModel {
		return errors.New("local Ollama model qwen3.5:4b is missing. Install it with ollama pull qwen3.5:4b")
	}
	return fmt.Errorf("local Ollama model %q is missing. Run ollama pull MODEL with that ID to install it", id)
}

// ollamaModelID also matches Ollama's implicit latest tag.
func ollamaModelID(asked, listed string) bool {
	return listed != "" && (listed == asked || listed == asked+":latest")
}

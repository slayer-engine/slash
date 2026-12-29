package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/janearc/puzzlemouth/config"
	"github.com/slayer-engine/scrith/slayerconfig"
)

// mlxSceneAuthor uses the pack's trained prompt and the native MLX CLI.
// Selecting it explicitly makes requests reproducible independently of the
// HTTP models running on this machine.
type mlxSceneAuthor struct {
	runtime, base, pack, instruction string
	studio                           *studioAnchor
	notices                          io.Writer
}

type mlxAuthorConfig struct {
	Runtime string `config:"runtime,1" help:"absolute native llm-tool executable"`
	Base    string `config:"base,1" help:"absolute BF16 Qwen3.5-4B base directory"`
	Pack    string `config:"pack,1" help:"absolute downloaded scene author adapter directory"`
}

// configuredNativeAdapter loads the native model target and adapter from local Slayer settings.
func configuredNativeAdapter(notices io.Writer) (rashTarget, Modeller, error) {
	main, err := slayerconfig.Path()
	if err != nil {
		return rashTarget{}, nil, err
	}
	path := filepath.Join(filepath.Dir(main), "mlx-scene")
	raw, err := os.ReadFile(path)
	if err != nil {
		return rashTarget{}, nil, fmt.Errorf("--provider mlx needs runtime, base and pack in %s: %w", path, err)
	}
	// The configuration type is fixed and its tags are valid, so a schema
	// is always made for it.
	schema, _ := config.NewSchema[mlxAuthorConfig]()
	var values mlxAuthorConfig
	if err := schema.Read(path, raw, &values); err != nil {
		return rashTarget{}, nil, err
	}
	return nativeAdapter(values, notices)
}

// nativeAdapter constructs the native author with the selected model and adapter paths.
func nativeAdapter(s mlxAuthorConfig, notices io.Writer) (rashTarget, Modeller, error) {
	author := mlxSceneAuthor{runtime: s.Runtime, base: s.Base, pack: s.Pack, notices: notices}
	if !filepath.IsAbs(author.runtime) || !filepath.IsAbs(author.base) || !filepath.IsAbs(author.pack) {
		return rashTarget{}, nil, errors.New("--provider mlx needs absolute runtime, base and pack paths in mlx-scene")
	}
	if _, err := exec.LookPath(author.runtime); err != nil {
		return rashTarget{}, nil, fmt.Errorf("MLX runtime: %w", err)
	}
	metadata, err := readSketchFile(filepath.Join(author.pack, "lineage.json"), 64<<10)
	if err != nil {
		return rashTarget{}, nil, err
	}
	var lineage struct {
		OutputContract  string `json:"output_contract"`
		StudioAnchorSHA string `json:"studio_anchor_sha256"`
		Base            struct{ ID string }
		Adapter         struct{ SHA256 string }
	}
	if err := json.Unmarshal(metadata, &lineage); err != nil || lineage.Base.ID != "Qwen/Qwen3.5-4B" {
		return rashTarget{}, nil, errors.New("the MLX scene-authoring pack must name Qwen/Qwen3.5-4B in lineage.json")
	}
	switch lineage.OutputContract {
	case "":
	case studioSubjectsContract:
		author.studio, err = openStudioAnchor(author.pack, lineage.StudioAnchorSHA)
		if err != nil {
			return rashTarget{}, nil, err
		}
	default:
		return rashTarget{}, nil, fmt.Errorf("unknown native scene output contract %q", lineage.OutputContract)
	}
	weights, err := os.Open(filepath.Join(author.pack, "adapters.safetensors"))
	if err != nil {
		return rashTarget{}, nil, err
	}
	defer weights.Close()
	digest := sha256.New()
	if _, err = io.Copy(digest, weights); err != nil {
		return rashTarget{}, nil, err
	}
	sum := fmt.Sprintf("%x", digest.Sum(nil))
	if sum != lineage.Adapter.SHA256 {
		return rashTarget{}, nil, errors.New("the MLX adapter weights do not match lineage.json")
	}
	if _, err := readSketchFile(filepath.Join(author.pack, "adapter_config.json"), 256<<10); err != nil {
		return rashTarget{}, nil, err
	}
	if err := checkMLXSceneBase(author.base); err != nil {
		return rashTarget{}, nil, err
	}
	instruction, err := readSketchFile(filepath.Join(author.pack, "data", "instruction.txt"), 64<<10)
	if err != nil {
		return rashTarget{}, nil, err
	}
	author.instruction = strings.TrimRight(string(instruction), "\n")
	if author.instruction == "" {
		return rashTarget{}, nil, errors.New("the MLX scene pack has an empty training instruction")
	}
	return rashTarget{service: rashMLX, provider: string(rashMLX), model: lineage.Base.ID + " adapter " + sum}, author, nil
}

// checkMLXSceneBase checks that the base model has the configuration expected by the adapter.
func checkMLXSceneBase(base string) error {
	raw, err := readSketchFile(filepath.Join(base, "config.json"), 256<<10)
	if err != nil {
		return err
	}
	var cfg struct {
		ModelType string `json:"model_type"`
		Text      struct {
			Width  int    `json:"hidden_size"`
			Layers int    `json:"num_hidden_layers"`
			DType  string `json:"dtype"`
		} `json:"text_config"`
		Quantization json.RawMessage `json:"quantization"`
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.ModelType != "qwen3_5" || cfg.Text.Width != 2560 || cfg.Text.Layers != 32 || cfg.Text.DType != "bfloat16" || len(cfg.Quantization) > 0 {
		return errors.New("--provider mlx needs the pack’s original BF16 Qwen3.5-4B base")
	}
	return nil
}

// askMLX routes a scene authoring request through the configured MLX model.
func (chat rashSession) askMLX(ctx context.Context, asked request) (string, []string, error) {
	if asked.source != nil || asked.given != nil {
		return "", nil, errors.New("the experimental MLX scene adapter takes a new scene description. Use --provider local for a source-set edit")
	}
	reply, err := chat.authorCompletion(ctx, chat.model, "", asked.words)
	if err != nil {
		return "", nil, err
	}
	text := reply
	if native, ok := chat.model.(mlxSceneAuthor); ok && native.studio != nil {
		text, err = native.studio.compose(reply)
	}
	var scene string
	var cannot []string
	if err == nil {
		scene, cannot, err = chat.check(text, asked)
	}
	if err != nil {
		return "", nil, refusal{set: reply, err: errors.Join(err, chat.saveRejectedTurns(asked.words, err)), attempts: 1}
	}
	return scene, cannot, nil
}

// mlxScenePrompt formats the system and user turns for the native scene model.
func mlxScenePrompt(instruction, words string) string {
	return "<|im_start|>system\n" + instruction + "<|im_end|>\n<|im_start|>user\n" + words + " /no_think<|im_end|>\n<|im_start|>assistant\n<think>\n\n</think>\n\n"
}

// tokenLimit returns the generation limit of the selected native author mode.
func (author mlxSceneAuthor) tokenLimit() int {
	if author.studio != nil {
		return 384
	}
	return 720
}

// Complete runs the native author and checks the bounded reply.
func (author mlxSceneAuthor) Complete(ctx context.Context, _, words string) (string, error) {
	if strings.TrimSpace(words) == "" || len(words) > 16<<10 {
		return "", errors.New("the MLX scene adapter takes a brief of 1 to 16384 bytes")
	}
	file, err := files.CreateTemp("", "slayer-mlx-scene-*.prompt")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = io.WriteString(file, mlxScenePrompt(author.instruction, words))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return mlxLane(ctx, author.notices, func(held context.Context) (string, error) {
		held, cancel := context.WithTimeout(held, askTimeout)
		defer cancel()
		cmd := exec.CommandContext(held, author.runtime, "lora", "eval", "--model", author.base, "--adapter", author.pack,
			"--prompt", "@"+file.Name(), "--temperature", "0", "--seed", "2702", "--max-tokens", strconv.Itoa(author.tokenLimit()), "--cache-size", "512", "--memory-size", "24576", "--quiet")
		cmd.Env = rashChildEnvironment()
		cmd.Stderr = author.notices
		var raw mlxReplyBuffer
		cmd.Stdout = &raw
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("native MLX scene generation: %w", err)
		}
		return mlxSceneReply(raw.data.String())
	})
}

type mlxReplyBuffer struct{ data bytes.Buffer }

// Write copies model output up to the declared reply byte limit.
func (b *mlxReplyBuffer) Write(p []byte) (int, error) {
	if len(p) > maxReplyBytes-b.data.Len() {
		return 0, errors.New("MLX reply exceeded the scene output limit")
	}
	return b.data.Write(p)
}

// mlxSceneReply extracts the answer from native model command output.
func mlxSceneReply(raw string) (string, error) {
	_, rest, ok := strings.Cut(raw, "\nTrainable parameters: ")
	_, answer, end := strings.Cut(rest, "\n")
	if !ok || !end {
		return "", errors.New("missing native MLX generation preamble")
	}
	answer = strings.TrimSpace(answer)
	return strings.TrimSpace(strings.TrimPrefix(answer, "<think>\n\n</think>")), nil
}

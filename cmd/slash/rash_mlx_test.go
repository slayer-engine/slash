package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

func TestNativeScenePackIdentityAndExactPrompt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	weights := "fixture weights"
	put(t, root, "mlx-scene", fmt.Sprintf("runtime %s\nbase %s\npack %s\n", filepath.Join(root, "runtime"), root, root))
	put(t, root, "runtime", "")
	if err := os.Chmod(filepath.Join(root, "runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, root, "adapter_config.json", "{}")
	put(t, root, "config.json", `{"model_type":"qwen3_5","text_config":{"hidden_size":2560,"num_hidden_layers":32,"dtype":"bfloat16"}}`)
	digest := sha256.Sum256([]byte(weights))
	lineage := fmt.Sprintf(`{"base":{"id":"Qwen/Qwen3.5-4B"},"adapter":{"sha256":"%x"}}`, digest)
	put(t, root, "lineage.json", lineage)
	put(t, root, "adapters.safetensors", weights)
	put(t, root, "data/instruction.txt", "Draw a still.\n")
	target, model, err := configuredNativeAdapter(io.Discard)
	if err != nil || target.service != rashMLX {
		t.Fatal(target, err)
	}
	author := model.(mlxSceneAuthor)
	got := mlxScenePrompt(author.instruction, "place one box")
	want := "<|im_start|>system\nDraw a still.<|im_end|>\n<|im_start|>user\nplace one box /no_think<|im_end|>\n<|im_start|>assistant\n<think>\n\n</think>\n\n"
	if got != want {
		t.Fatalf("raw prefix %q", got)
	}
	put(t, root, "adapters.safetensors", "different")
	if _, _, err := configuredNativeAdapter(io.Discard); err == nil {
		t.Fatal("accepted changed adapter")
	}
}

func TestDirectRashAcceptsTheSameExplicitMLXProviderAsSketch(t *testing.T) {
	for _, verb := range []string{"rash", "sketch"} {
		var out, problem bytes.Buffer
		w := workflow{ctx: t.Context(), stderr: &problem}
		code := toolFor(w).RunWith([]string{verb, "--provider", "mlx", "--dry-run", "place the resonator"}, nil, &out, &problem)
		if code != 0 || !strings.Contains(out.String(), "place the resonator") || strings.Contains(out.String(), "paid") {
			t.Fatalf("%s dry-run exited %d: %s %s", verb, code, out.String(), problem.String())
		}
	}
}

func TestMLXUsesTheRawBriefOnceAndChecksTheCompleteEnvelope(t *testing.T) {
	for _, good := range []bool{true, false} {
		chat, model, _, _ := opened(t)
		chat.target.service = rashMLX
		raw := goodAnswer(t, []string{})
		if !good {
			raw += " trailing text"
		}
		model.EXPECT().Complete(gomock.Any(), "", "place a box").Return(raw, nil)
		_, _, err := chat.ask(t.Context(), request{words: "place a box"})
		if (err == nil) != good {
			t.Fatal("strict MLX reply", good, err)
		}
	}
}
func TestNativeSceneOutputIsBoundedAndSkipsOnlyTheRuntimeHeader(t *testing.T) {
	example := "Loading /models...\nModel: /models\nTotal parameters: 4,207M\nTrainable parameters: 2.029M\n{}"
	if s, err := mlxSceneReply(example); err != nil || s != "{}" {
		t.Fatal(s, err)
	}
	if _, err := mlxSceneReply("{}"); err == nil {
		t.Fatal("accepted missing runtime header")
	}
	var out mlxReplyBuffer
	if _, err := io.Copy(&out, bytes.NewBufferString(strings.Repeat("a", maxReplyBytes+1))); err == nil {
		t.Fatal("unbounded runtime output")
	}
}

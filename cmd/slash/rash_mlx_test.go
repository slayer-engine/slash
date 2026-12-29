package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// mlxBaseConfig is a base model configuration the pack accepts.
const mlxBaseConfig = `{"model_type":"qwen3_5","text_config":{"hidden_size":2560,"num_hidden_layers":32,"dtype":"bfloat16"}}`

// mlxPack writes a scene pack into a new folder and gives the folder and
// a configuration that names it. An override replaces a file's text, and
// an override that is empty leaves the file out.
func mlxPack(t *testing.T, overrides map[string]string) (string, mlxAuthorConfig) {
	t.Helper()
	root := t.TempDir()
	const weights = "fixture weights"
	digest := sha256.Sum256([]byte(weights))
	contents := map[string]string{
		"adapter_config.json":  "{}",
		"config.json":          mlxBaseConfig,
		"lineage.json":         fmt.Sprintf(`{"base":{"id":"Qwen/Qwen3.5-4B"},"adapter":{"sha256":"%x"}}`, digest),
		"adapters.safetensors": weights,
		"data/instruction.txt": "Draw a still.\n",
		"runtime":              "#!/bin/sh\n",
	}
	for name, text := range overrides {
		contents[name] = text
	}
	for name, text := range contents {
		if text != "" {
			put(t, root, name, text)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "runtime")); err == nil {
		if err := os.Chmod(filepath.Join(root, "runtime"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return root, mlxAuthorConfig{Runtime: filepath.Join(root, "runtime"), Base: root, Pack: root}
}

// mlxRuntime is an author whose runtime is a script with this text. The
// GPU lane is replaced by one that runs the call at once.
func mlxRuntime(t *testing.T, script string) mlxSceneAuthor {
	t.Helper()
	root, config := mlxPack(t, map[string]string{"runtime": script})
	was := mlxLane
	mlxLane = func(ctx context.Context, _ io.Writer, call func(context.Context) (string, error)) (string, error) {
		return call(ctx)
	}
	t.Cleanup(func() { mlxLane = was })
	return mlxSceneAuthor{runtime: config.Runtime, base: root, pack: root,
		instruction: "Draw a still.", notices: io.Discard}
}

// mlxScript is a runtime script that prints the header and an answer.
const mlxScript = "#!/bin/sh\nprintf 'Loading\\nTrainable parameters: 2M\\n{\"ok\":true}\\n'\n"

// TestNativeScenePackIdentityAndExactPrompt
//
//	tests: configuredNativeAdapter, nativeAdapter, mlxScenePrompt, checkMLXSceneBase
//	behaviour: a pack named in mlx-scene is read, its prompt is exact, and changed weights are refused
//	added: 2026-12-09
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

// TestAPackThatIsNotWholeOrNotTheRightOneIsRefused
//
//	tests: nativeAdapter, checkMLXSceneBase
//	behaviour: relative paths, a missing runtime or file, a wrong base or contract or an empty prompt fail
//	added: 2026-12-11
//	anti-test of: TestNativeScenePackIdentityAndExactPrompt
func TestAPackThatIsNotWholeOrNotTheRightOneIsRefused(t *testing.T) {
	// An adapter loader that accepts a pack without checking its parts
	// passes the positive and fails on every line here.
	for _, trial := range []struct {
		name      string
		overrides map[string]string
		problem   string
	}{
		{"no lineage", map[string]string{"lineage.json": ""}, "lineage.json"},
		{"another base", map[string]string{"lineage.json": `{"base":{"id":"Other/Model"}}`}, "Qwen/Qwen3.5-4B"},
		{"an unknown output contract", map[string]string{"lineage.json": `{"base":{"id":"Qwen/Qwen3.5-4B"},"output_contract":"mystery"}`}, "unknown native scene output contract"},
		{"a studio contract with no anchor", map[string]string{"lineage.json": `{"base":{"id":"Qwen/Qwen3.5-4B"},"output_contract":"` + studioSubjectsContract + `"}`}, "studio-anchor.json"},
		{"no weights", map[string]string{"adapters.safetensors": ""}, "adapters.safetensors"},
		{"weights that are a folder", map[string]string{"adapters.safetensors": "", "adapters.safetensors/x": "x"}, "is a directory"},
		{"no adapter configuration", map[string]string{"adapter_config.json": ""}, "adapter_config.json"},
		{"another base configuration", map[string]string{"config.json": `{"model_type":"llama"}`}, "BF16 Qwen3.5-4B"},
		{"no base configuration", map[string]string{"config.json": ""}, "config.json"},
		{"no prompt", map[string]string{"data/instruction.txt": ""}, "instruction.txt"},
		{"an empty prompt", map[string]string{"data/instruction.txt": "\n"}, "empty training instruction"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			digest := sha256.Sum256([]byte("fixture weights"))
			if _, found := trial.overrides["lineage.json"]; found && trial.overrides["lineage.json"] != "" {
				trial.overrides["lineage.json"] = strings.Replace(trial.overrides["lineage.json"],
					`"base":`, fmt.Sprintf(`"adapter":{"sha256":"%x"},"base":`, digest), 1)
			}
			_, config := mlxPack(t, trial.overrides)
			_, _, err := nativeAdapter(config, io.Discard)
			failWith(t, err, trial.problem)
		})
	}
	_, config := mlxPack(t, nil)
	config.Runtime = "runtime"
	_, _, err := nativeAdapter(config, io.Discard)
	failWith(t, err, "absolute runtime")
	config.Runtime = filepath.Join(config.Base, "missing")
	_, _, err = nativeAdapter(config, io.Discard)
	failWith(t, err, "MLX runtime")
}

// TestAWholePackIsNamedByItsBaseAndAdapterDigest
//
//	tests: nativeAdapter
//	behaviour: a pack that is whole gives a target named by its base model and adapter digest
//	added: 2026-12-11
func TestAWholePackIsNamedByItsBaseAndAdapterDigest(t *testing.T) {
	_, config := mlxPack(t, nil)
	target, model, err := nativeAdapter(config, io.Discard)
	digest := sha256.Sum256([]byte("fixture weights"))
	if err != nil || model == nil || target.service != rashMLX ||
		target.model != fmt.Sprintf("Qwen/Qwen3.5-4B adapter %x", digest) {
		t.Errorf("got %+v, %v", target, err)
	}
}

// TestASettingsFileThatCannotBePlacedOrReadIsRefused
//
//	tests: configuredNativeAdapter
//	behaviour: a relative config path, no mlx-scene file, or one missing its keys is refused
//	added: 2026-12-11
//	anti-test of: TestAWholePackIsNamedByItsBaseAndAdapterDigest
func TestASettingsFileThatCannotBePlacedOrReadIsRefused(t *testing.T) {
	// A loader that takes whatever the settings say passes the positive
	// and fails here.
	t.Setenv("SLAYER_CONFIG", "relative/config")
	_, _, err := configuredNativeAdapter(io.Discard)
	failWith(t, err, "absolute path")
	root := t.TempDir()
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	_, _, err = configuredNativeAdapter(io.Discard)
	failWith(t, err, "needs runtime, base and pack")
	put(t, root, "mlx-scene", "runtime /nowhere\n")
	if _, _, err = configuredNativeAdapter(io.Discard); err == nil {
		t.Error("a config with no base and pack was accepted")
	}
	put(t, root, "mlx-scene", "nonsense line\n")
	if _, _, err = configuredNativeAdapter(io.Discard); err == nil {
		t.Error("a config with a line that is no key was accepted")
	}
}

// TestAStudioAuthorsReplyThatIsNotSubjectsIsRefusedByTheComposer
//
//	tests: rashSession.askMLX
//	behaviour: a studio author's reply that is not subject JSON is refused by the studio composer
//	added: 2026-12-11
func TestAStudioAuthorsReplyThatIsNotSubjectsIsRefusedByTheComposer(t *testing.T) {
	author := mlxRuntime(t, "#!/bin/sh\nprintf 'Loading\\nTrainable parameters: 2M\\nnot json\\n'\n")
	author.studio = &studioAnchor{raw: []byte(subjectTestAnchor)}
	chat, _, _, _ := opened(t)
	chat.model = author
	_, _, err := chat.askMLX(t.Context(), request{words: "place a box"})
	failWith(t, err, "studio subject reply")
}

// TestAnAuthorWithNoStudioAnchorHasItsReplyCheckedAsIs
//
//	tests: rashSession.askMLX
//	behaviour: with no studio anchor the same reply goes straight to the check and the composer is not named
//	added: 2026-12-11
//	anti-test of: TestAStudioAuthorsReplyThatIsNotSubjectsIsRefusedByTheComposer
func TestAnAuthorWithNoStudioAnchorHasItsReplyCheckedAsIs(t *testing.T) {
	// An author that always composes through a studio passes the
	// positive and fails here.
	author := mlxRuntime(t, "#!/bin/sh\nprintf 'Loading\\nTrainable parameters: 2M\\nnot json\\n'\n")
	chat, _, _, _ := opened(t)
	chat.model = author
	_, _, err := chat.askMLX(t.Context(), request{words: "place a box"})
	if err == nil || strings.Contains(err.Error(), "studio subject reply") {
		t.Errorf("got %v", err)
	}
}

// TestDirectRashAcceptsTheSameExplicitMLXProviderAsSketch
//
//	tests: toolFor
//	behaviour: rash and sketch both take the explicit mlx provider and echo the brief in a dry run
//	added: 2026-12-09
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

// TestAnUnknownProviderIsRefusedByRashAndSketch
//
//	tests: toolFor
//	behaviour: rash and sketch refuse a provider that is not one of the known ones
//	added: 2026-12-11
//	anti-test of: TestDirectRashAcceptsTheSameExplicitMLXProviderAsSketch
func TestAnUnknownProviderIsRefusedByRashAndSketch(t *testing.T) {
	// A tool that takes any provider name passes the positive and fails
	// here.
	for _, verb := range []string{"rash", "sketch"} {
		var out, problem bytes.Buffer
		w := workflow{ctx: t.Context(), stderr: &problem}
		code := toolFor(w).RunWith([]string{verb, "--provider", "nowhere", "--dry-run", "place the resonator"}, nil, &out, &problem)
		if code == 0 {
			t.Errorf("%s took a provider that is not known: %s", verb, out.String())
		}
	}
}

// TestMLXUsesTheRawBriefOnceAndChecksTheCompleteEnvelope
//
//	tests: rashSession.askMLX
//	behaviour: the brief goes to the model raw and once, a clean envelope passes and trailing text does not
//	added: 2026-12-09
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

// TestMLXTakesNoSourceSetAndPassesAModelFailureOn
//
//	tests: rashSession.askMLX
//	behaviour: a source set or a stanza is refused for a new scene, and a model that fails is not retried
//	added: 2026-12-11
//	anti-test of: TestMLXUsesTheRawBriefOnceAndChecksTheCompleteEnvelope
func TestMLXTakesNoSourceSetAndPassesAModelFailureOn(t *testing.T) {
	// An adapter that sends every request to the model passes the
	// positive and fails here, where the model must not be asked.
	chat, model, _, _ := opened(t)
	chat.target.service = rashMLX
	_, _, err := chat.askMLX(t.Context(), request{words: "x", given: map[string]any{"a": 1}})
	failWith(t, err, "new scene description")
	model.EXPECT().Complete(gomock.Any(), "", "place a box").Return("", errors.New("runtime gone"))
	_, _, err = chat.askMLX(t.Context(), request{words: "place a box"})
	failWith(t, err, "runtime gone")
}

// TestNativeSceneOutputIsBoundedAndSkipsOnlyTheRuntimeHeader
//
//	tests: mlxSceneReply, mlxReplyBuffer.Write
//	behaviour: the header is skipped, a reply with none is refused, and output past the limit is refused
//	added: 2026-12-09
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

// TestTheAnswerAfterTheHeaderIsKeptWholeAndItsEmptyThinkBlockDropped
//
//	tests: mlxSceneReply
//	behaviour: every line of the answer after the header is kept, and an empty think block is dropped
//	added: 2026-12-11
//	anti-test of: TestNativeSceneOutputIsBoundedAndSkipsOnlyTheRuntimeHeader
func TestTheAnswerAfterTheHeaderIsKeptWholeAndItsEmptyThinkBlockDropped(t *testing.T) {
	// A reader that keeps only the last line passes the positive and
	// fails here.
	raw := "Loading\nTrainable parameters: 2M\n<think>\n\n</think>\n{\"a\":\n[1, 2]}\n"
	got, err := mlxSceneReply(raw)
	if err != nil || got != "{\"a\":\n[1, 2]}" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestTheTokenLimitIsTheStudiosWhenThereIsAStudioAnchor
//
//	tests: mlxSceneAuthor.tokenLimit
//	behaviour: an author with a studio anchor generates at most 384 tokens
//	added: 2026-12-11
func TestTheTokenLimitIsTheStudiosWhenThereIsAStudioAnchor(t *testing.T) {
	if got := (mlxSceneAuthor{studio: &studioAnchor{}}).tokenLimit(); got != 384 {
		t.Errorf("got %d", got)
	}
}

// TestTheTokenLimitIsTheWholeSceneLimitWithNoStudioAnchor
//
//	tests: mlxSceneAuthor.tokenLimit
//	behaviour: an author with no studio anchor generates at most 720 tokens
//	added: 2026-12-11
//	anti-test of: TestTheTokenLimitIsTheStudiosWhenThereIsAStudioAnchor
func TestTheTokenLimitIsTheWholeSceneLimitWithNoStudioAnchor(t *testing.T) {
	// A limit that is always the studio's passes the positive and fails
	// here.
	if got := (mlxSceneAuthor{}).tokenLimit(); got != 720 {
		t.Errorf("got %d", got)
	}
}

// TestTheRuntimeIsRunOnTheBriefAndItsAnswerReturned
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: the runtime is run on a prompt file, and the answer after its header is returned
//	added: 2026-12-11
func TestTheRuntimeIsRunOnTheBriefAndItsAnswerReturned(t *testing.T) {
	author := mlxRuntime(t, mlxScript)
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	got, err := author.Complete(t.Context(), "", "place a box")
	if err != nil || got != `{"ok":true}` {
		t.Errorf("got %q, %v", got, err)
	}
	if left, _ := os.ReadDir(scratch); len(left) != 0 {
		t.Errorf("the prompt file was left behind: %v", left)
	}
}

// TestARuntimeThatFailsOrAnswersWithNoHeaderIsRefused
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: a runtime that exits with an error, or prints no header, ends the generation with the reason
//	added: 2026-12-11
//	anti-test of: TestTheRuntimeIsRunOnTheBriefAndItsAnswerReturned
func TestARuntimeThatFailsOrAnswersWithNoHeaderIsRefused(t *testing.T) {
	// An author that returns whatever the runtime printed passes the
	// positive and fails here.
	failing := mlxRuntime(t, "#!/bin/sh\nexit 3\n")
	_, err := failing.Complete(t.Context(), "", "place a box")
	failWith(t, err, "native MLX scene generation")
	headless := mlxRuntime(t, "#!/bin/sh\nprintf '{}'\n")
	_, err = headless.Complete(t.Context(), "", "place a box")
	failWith(t, err, "missing native MLX generation preamble")
}

// TestABriefThatIsEmptyOrTooLongIsRefusedBeforeAnythingRuns
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: a brief of only spaces, or over sixteen kilobytes, is refused and the runtime is not started
//	added: 2026-12-11
func TestABriefThatIsEmptyOrTooLongIsRefusedBeforeAnythingRuns(t *testing.T) {
	author := mlxSceneAuthor{runtime: "/nowhere/runtime"}
	for _, words := range []string{"   ", strings.Repeat("a", 16<<10+1)} {
		_, err := author.Complete(t.Context(), "", words)
		failWith(t, err, "1 to 16384 bytes")
	}
}

// TestABriefOfTheLongestLengthIsAccepted
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: a brief of exactly sixteen kilobytes passes the length check and is run
//	added: 2026-12-11
//	anti-test of: TestABriefThatIsEmptyOrTooLongIsRefusedBeforeAnythingRuns
func TestABriefOfTheLongestLengthIsAccepted(t *testing.T) {
	// A check that is one byte too strict passes the positive and fails
	// here.
	author := mlxRuntime(t, mlxScript)
	if _, err := author.Complete(t.Context(), "", strings.Repeat("a", 16<<10)); err != nil {
		t.Error(err)
	}
}

// TestAPromptFileThatCannotBeMadeWrittenOrClosedIsRefused
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: a failure to make, write or close the prompt file ends the generation with that failure
//	added: 2026-12-11
func TestAPromptFileThatCannotBeMadeWrittenOrClosedIsRefused(t *testing.T) {
	author := mlxRuntime(t, mlxScript)
	disk := NewMockfileSystem(gomock.NewController(t))
	withFiles(t, disk)
	disk.EXPECT().CreateTemp("", gomock.Any()).Return(nil, errors.New("no space to make"))
	_, err := author.Complete(t.Context(), "", "place a box")
	failWith(t, err, "no space to make")
	for _, trial := range []struct {
		name         string
		write, close error
	}{
		{"no space to write", errors.New("no space to write"), nil},
		{"no space to close", nil, errors.New("no space to close")},
	} {
		file := NewMockopenedFile(gomock.NewController(t))
		file.EXPECT().Name().Return(filepath.Join(t.TempDir(), "prompt")).AnyTimes()
		file.EXPECT().Write(gomock.Any()).Return(0, trial.write).AnyTimes()
		file.EXPECT().Close().Return(trial.close)
		disk.EXPECT().CreateTemp("", gomock.Any()).Return(file, nil)
		_, err := author.Complete(t.Context(), "", "place a box")
		failWith(t, err, trial.name)
	}
}

// TestAPromptFileThatIsMadeWrittenAndClosedLetsTheRuntimeRun
//
//	tests: mlxSceneAuthor.Complete
//	behaviour: a prompt file that is made, written and closed without fault is followed by the run
//	added: 2026-12-11
//	anti-test of: TestAPromptFileThatCannotBeMadeWrittenOrClosedIsRefused
func TestAPromptFileThatIsMadeWrittenAndClosedLetsTheRuntimeRun(t *testing.T) {
	// An author that stops after making a prompt file passes the
	// positive and fails here.
	author := mlxRuntime(t, mlxScript)
	disk := NewMockfileSystem(gomock.NewController(t))
	withFiles(t, disk)
	file := NewMockopenedFile(gomock.NewController(t))
	file.EXPECT().Name().Return(filepath.Join(t.TempDir(), "prompt")).AnyTimes()
	file.EXPECT().Write(gomock.Any()).DoAndReturn(func(data []byte) (int, error) { return len(data), nil })
	file.EXPECT().Close().Return(nil)
	disk.EXPECT().CreateTemp("", gomock.Any()).Return(file, nil)
	got, err := author.Complete(t.Context(), "", "place a box")
	if err != nil || got != `{"ok":true}` {
		t.Errorf("got %q, %v", got, err)
	}
}

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
)

// TestSketchFromSavesSeparateCandidateAndReportsActualChanges
//
//	tests: withSketchSource, sketchChanges, showSketchChanges
//	behaviour: a follow-up saves a separate candidate and reports the structural changes it made
//	added: 2026-12-09
func TestSketchFromSavesSeparateCandidateAndReportsActualChanges(t *testing.T) {
	root := smallCheckout(t)
	original := "# preserve the original bytes\n" + string(sets.ClayBall())
	put(t, root, "original.yaml", original)
	candidate := clayBall(t)
	scene := candidate["scene"].(map[string]any)
	scene["name"] = "new showing"
	scene["film"].(map[string]any)["exposure"] = 1.4
	prompts := mockedFollowup(t, root, answerJSON(t, candidate, []string{}))
	t.Chdir(root)
	for _, shell := range []bool{false, true} {
		out, errs, failed := runSketchProvider(t, root, shell,
			[]string{"sketch", "--from", "original.yaml", "Brighten the picture"})
		path := strings.TrimSpace(out)
		if failed || !filepath.IsAbs(path) || filepath.Base(path) != setFileName || strings.Count(out, "\n") != 1 {
			t.Fatalf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
		}
		wants(t, errs, "Structural changes", "  - scene.film.exposure\n",
			"  - scene.name\n", "Azazel job 12")
		if strings.Contains(errs, "  - scene.film.width") {
			t.Errorf("unchanged film width appeared in the difference: %s", errs)
		}
		select {
		case prompt := <-prompts:
			wants(t, prompt, "Source scene set (YAML)", original, "Brighten the picture")
			if strings.Contains(prompt, filepath.Join(root, "original.yaml")) {
				t.Error("the source's local path reached the model")
			}
		default:
			t.Fatal("no local model request was captured")
		}
		checkSketchSnapshot(t, path)
	}
	if after, err := os.ReadFile(filepath.Join(root, "original.yaml")); err != nil || string(after) != original {
		t.Fatalf("original bytes changed: %v", err)
	}
}

// mockedModel serves the server book with a generated model mock that
// answers every request with reply and sends each prompt to the channel.
// A second prompt than the channel has room for is an error; a nil
// channel takes no note of the prompts.
func mockedModel(t *testing.T, reply string, prompts chan<- string) {
	t.Helper()
	model := mocks.NewMockModeller(gomock.NewController(t))
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, prompt string) (string, error) {
			if prompts == nil {
				return reply, nil
			}
			select {
			case prompts <- prompt:
			default:
				t.Error("unexpected extra model request")
			}
			return reply, nil
		}).AnyTimes()
	serving(t, model)
}

// mockedFollowup is a checkout for sketch follow-ups: a model mock that
// answers with reply, and a queue acknowledgement.
func mockedFollowup(t *testing.T, root, reply string) <-chan string {
	t.Helper()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	prompts := make(chan string, 2)
	mockedModel(t, reply, prompts)
	put(t, root, "crush.json", `{"providers":{"fixture":{"base_url":"http://127.0.0.1:1/v1","models":[{"id":"fixture"}]}}}`)
	put(t, root, "slayer.config", "rash-crush-config "+filepath.Join(root, "crush.json")+"\n")
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 99\n")
	put(t, root, "azazel", `#!/bin/sh
case "$1" in
submit) echo '{"sequence":12,"state":"queued"}';;
status) echo '{"jobs":[{"sequence":12,"state":"running"}]}';;
*) exit 99;;
esac
`)
	for _, tool := range []string{"bin/slayer", "azazel"} {
		if err := os.Chmod(filepath.Join(root, tool), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "slayer.config"))
	t.Setenv(renderHomeVariable, filepath.Join(root, "renders"))
	// The deployed client accepts submissions only to an initialized queue.
	queue := filepath.Join(root, "queue")
	if err := os.Mkdir(queue, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(queueVariable, queue)
	t.Setenv(azazelVariable, filepath.Join(root, "azazel"))
	return prompts
}

// checkSketchSnapshot checks what was fingerprinted for the preview.
func checkSketchSnapshot(t *testing.T, path string) {
	t.Helper()
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(saved, []byte("new showing")) {
		t.Fatalf("candidate missing: %v", err)
	}
	snapshots, err := filepath.Glob(filepath.Join(filepath.Dir(path), "preview-*", "source.yaml"))
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("expected one preview snapshot, got %v (%v)", snapshots, err)
	}
	snapshot, err := os.ReadFile(snapshots[0])
	if err != nil || !bytes.Equal(saved, snapshot) {
		t.Fatalf("preview did not use the accepted candidate: %v", err)
	}
}

// TestSketchFromRefusesMissingFilesAndExternalSourcesBeforeOpeningModel
//
//	tests: readSketchSource, readSketchFile
//	behaviour: missing, external, oversize and non-regular sources are refused before a model opens
//	added: 2026-12-09
//	anti-test of: TestSketchFromSavesSeparateCandidateAndReportsActualChanges
func TestSketchFromRefusesMissingFilesAndExternalSourcesBeforeOpeningModel(t *testing.T) {
	root := smallCheckout(t)
	t.Chdir(root)
	put(t, root, "slayer.config", "rash-crush-config "+filepath.Join(root, "missing-crush.json")+"\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "slayer.config"))
	original := string(sets.ClayBall())
	put(t, root, "import.yaml", strings.Replace(original, "    unit: 1", "    unit: 1\n    imports: {}", 1))
	put(t, root, "font.yaml", strings.Replace(original, "    things: {}", "    things: {}\n    texts:\n      title: {words: Title, font: sidecar.ttf, size: 1, depth: 0.1}", 1))
	put(t, root, "large.yaml", original+"# "+strings.Repeat("x", localSketchBytes))
	for _, entry := range []struct{ file, message string }{
		{"missing.yaml", "cannot read source set"},
		{"import.yaml", "external asset reference at scene.world.imports"},
		{"font.yaml", "external asset reference in a text font"},
		{"large.yaml", fmt.Sprintf("exceeds %d bytes", localSketchBytes)},
		{".", "must be a regular file"},
	} {
		out, errs, failed := runSketchProvider(t, root, true, []string{"sketch", "--from", entry.file, "Brighter"})
		if !failed || out != "" || !strings.Contains(errs, entry.message) {
			t.Errorf("%s failed=%v, stdout=%q, stderr=%q", entry.file, failed, out, errs)
		}
		if entry.file == "font.yaml" || entry.file == "import.yaml" {
			wants(t, errs, "Use an inline copy or refine for supported typed edits")
		}
	}
}

// TestSketchFromHostedLimitIncludesTheSourceAndDescription
//
//	tests: withSketchSource
//	behaviour: the hosted size limit counts the source set and the description together
//	added: 2026-12-09
func TestSketchFromHostedLimitIncludesTheSourceAndDescription(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "source.yaml", string(sets.ClayBall())+"# "+strings.Repeat("x", 20<<10))
	t.Chdir(root)
	t.Setenv(openAIKey, "")
	t.Setenv(anthropicKey, "")
	out, errs, failed := runSketchProvider(t, root, false, []string{
		"sketch", "--provider", "openai", "--from", "source.yaml", strings.Repeat("x", 5<<10),
	})
	if !failed || out != "" || !strings.Contains(errs, "exceeds 24576 bytes including its source set") {
		t.Fatalf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
	}
}

// TestSketchFromPaidNoticeIncludesTheSource
//
//	tests: previewSketchRequest, sketchRequestContent
//	behaviour: the paid notice names the source set as well as the request
//	added: 2026-12-09
func TestSketchFromPaidNoticeIncludesTheSource(t *testing.T) {
	t.Setenv(openAIKey, "")
	out, errs, failed := runSketchProvider(t, "", false,
		[]string{"sketch", "--dry-run", "--provider", "openai", "--from", "source.yaml", "Add sunlight"})
	if failed || errs != "" {
		t.Fatalf("failed=%v, stderr=%q", failed, errs)
	}
	wants(t, out, "Source set source.yaml", "and the source set to openai (paid")
	chat, _, _, said := opened(t)
	chat.target = rashTarget{service: rashOpenAI, model: "fixture-model"}
	asked, err := withSketchSource(request{words: "Add sunlight"}, validSketchSource(t), rashOpenAI)
	if err != nil || chat.attemptLimit(asked) != 1 {
		t.Fatalf("wrong hosted attempt limit: %v", err)
	}
	wants(t, said.String(), "and the source set to openai/fixture-model (paid")
}

// validSketchSource is the standard inline still in a private input file.
func validSketchSource(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, "source.yaml", string(sets.ClayBall()))
	return filepath.Join(root, "source.yaml")
}

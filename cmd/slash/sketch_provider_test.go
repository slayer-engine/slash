package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/interp"
)

// TestSketchProviderSelectsTheHostedModelInBothEntryPoints
//
//	tests: workflow.sketch, readAuthorProvider
//	behaviour: a hosted provider named on the line is chosen by both the direct and shell entries
//	added: 2026-12-09
func TestSketchProviderSelectsTheHostedModelInBothEntryPoints(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "slayer.config", "rash-openai-model fixture-openai\n"+
		"rash-anthropic-model fixture-anthropic\n")
	t.Chdir(root)
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "slayer.config"))
	t.Setenv(openAIKey, "")
	t.Setenv(anthropicKey, "")
	for _, entry := range []struct {
		name, key string
		args      []string
		shell     bool
	}{
		{"direct OpenAI", openAIKey, []string{"sketch", "--provider=openai", "a ship"}, false},
		{"direct Anthropic", anthropicKey, []string{"sketch", "--provider", "anthropic", "a lamp"}, false},
		{"shell OpenAI", openAIKey, []string{"sketch", "--provider", "openai", "a lamp"}, true},
		{"shell Anthropic", anthropicKey, []string{"sketch", "--provider=anthropic", "a lamp"}, true},
	} {
		t.Run(entry.name, func(t *testing.T) {
			out, errs, failed := runSketchProvider(t, root, entry.shell, entry.args)
			if !failed || out != "" || !strings.Contains(errs, "set "+entry.key) {
				t.Errorf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
			}
		})
	}
}

// TestSketchProviderDefaultsToLocalAndPrintsOnlyTheSetPath
//
//	tests: workflow.sketch, readAuthorProvider
//	behaviour: with no provider the local model is used and only the saved set's path is printed
//	added: 2026-12-09
//	anti-test of: TestSketchProviderSelectsTheHostedModelInBothEntryPoints
func TestSketchProviderDefaultsToLocalAndPrintsOnlyTheSetPath(t *testing.T) {
	root := smallCheckout(t)
	configureSketchFixture(t, root, goodAnswer(t, []string{}))
	t.Setenv(queueVariable, "")
	t.Setenv(openAIKey, "")
	t.Setenv(anthropicKey, "")
	t.Chdir(root)
	for _, entry := range []struct {
		args  []string
		shell bool
	}{
		{[]string{"sketch", "a clay ball"}, false},
		{[]string{"sketch", "--provider", "local", "a clay ball"}, true},
	} {
		out, errs, failed := runSketchProvider(t, root, entry.shell, entry.args)
		path := strings.TrimSpace(out)
		if failed || !filepath.IsAbs(path) || filepath.Base(path) != setFileName ||
			strings.Count(out, "\n") != 1 || strings.Contains(errs, "paid") {
			t.Fatalf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSketchProviderDryRunNamesPaidDestination
//
//	tests: previewSketchRequest
//	behaviour: a hosted dry run names the paid destination, and a bad provider is refused
//	added: 2026-12-09
func TestSketchProviderDryRunNamesPaidDestination(t *testing.T) {
	t.Setenv(openAIKey, "")
	t.Setenv(anthropicKey, "")
	for _, provider := range []string{"anthropic", "openai"} {
		args := []string{"sketch", "--dry-run", "--provider", provider, "a lamp"}
		out, errs, failed := runSketchProvider(t, "", false, args)
		if failed || errs != "" || !strings.Contains(out, "Would send") ||
			!strings.Contains(out, provider+" (paid") {
			t.Errorf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
		}
	}
	for _, value := range []string{"", "other"} {
		args := []string{"sketch", "--dry-run", "--provider=" + value, "a lamp"}
		out, errs, failed := runSketchProvider(t, "", false, args)
		if !failed || out != "" || !strings.Contains(errs, "--provider needs local, mlx, anthropic or openai") {
			t.Errorf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
		}
	}
}

// TestSketchProviderAdvertisesExternalReach
//
//	tests: toolFor
//	behaviour: the sketch verb's facts say it reaches outside this machine
//	added: 2026-12-09
func TestSketchProviderAdvertisesExternalReach(t *testing.T) {
	out, errs, failed := runSketchProvider(t, "", false, []string{"--agent-help"})
	if failed || errs != "" || !strings.Contains(out, "flag sketch --provider") {
		t.Fatalf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "facts sketch: ") && strings.Contains(line, "reaches outside this machine") {
			return
		}
	}
	t.Error("sketch did not advertise external reach")
}

// runSketchProvider exercises the direct invocation or the shell's route.
func runSketchProvider(t *testing.T, root string, shellEntry bool, args []string) (string, string, bool) {
	t.Helper()
	var out, errs bytes.Buffer
	input := strings.NewReader("")
	if shellEntry {
		inside := &shell{root: root}
		here := interp.HandlerContext{Dir: root, Stdin: input, Stdout: &out, Stderr: &errs}
		err := inside.runWorkflow(t.Context(), here, args)
		return out.String(), errs.String(), err != nil
	}
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	code := made.RunWith(args, input, &out, &errs)
	return out.String(), errs.String(), code != 0
}

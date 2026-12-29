package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/sets"
)

// TestCPUWorkerPreferenceReachesDirectAndAutomaticJobRequests
//
//	tests: renderCPUEnvironment, renderCPUWorkers
//	behaviour: the worker preference reaches preview and final requests, with the flag ahead of it
//	added: 2026-12-09
func TestCPUWorkerPreferenceReachesDirectAndAutomaticJobRequests(t *testing.T) {
	root, queue, renders := smallCheckout(t), t.TempDir(), t.TempDir()
	put(t, root, "bin/slayer", "")
	put(t, root, "scene.yaml", string(sets.ClayBall()))
	put(t, root, "config", "")
	put(t, root, slayerconfig.RenderPreferencesFile, "render-cpu-workers 2\n")
	client := filepath.Join(root, "azazel")
	script := "#!/bin/sh\n[ \"$1\" = submit ] || exit 7\nprintf '%s\\n' '{\"sequence\":1,\"state\":\"succeeded\"}'\n"
	if err := os.WriteFile(client, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "bin", "slayer"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	t.Setenv(renderHomeVariable, renders)
	t.Setenv(queueVariable, queue)
	t.Setenv(azazelVariable, client)
	t.Setenv(cpuWorkerVariable, "")
	if err := os.Unsetenv(cpuWorkerVariable); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	drawer := queueDrawer{root: root}
	err := drawer.Draw(t.Context(), filepath.Join(root, "scene.yaml"), filepath.Join(renders, "preview.png"))
	var submitted queuedPreview
	if !errors.As(err, &submitted) || submitted.receipt.State != "succeeded" {
		t.Fatalf("automatic preview receipt: %+v, %v", submitted, err)
	}
	automatic := readCPUWorkerRequest(t, filepath.Join(filepath.Dir(submitted.path), "request.json"))
	if got := automatic.Environment[cpuWorkerVariable]; got != "2" {
		t.Fatalf("automatic preview worker setting %q", got)
	}

	t.Setenv(cpuWorkerVariable, "3")
	var out, errs bytes.Buffer
	if code := tool().RunWith([]string{"final", "--cpu-workers", "4", "scene.yaml"}, strings.NewReader(""), &out, &errs); code != 0 {
		t.Fatalf("explicit final exited %d, stderr %s", code, &errs)
	}
	requests, err := filepath.Glob(filepath.Join(renders, stillsName, "*", "request.json"))
	if err != nil || len(requests) != 1 {
		t.Fatalf("final requests %v, error %v", requests, err)
	}
	final := readCPUWorkerRequest(t, requests[0])
	if got := final.Environment[cpuWorkerVariable]; got != "4" {
		t.Fatalf("scoped CLI worker setting %q", got)
	}
	if got := automatic.Environment[cpuWorkerVariable]; got != "2" {
		t.Fatalf("later override changed earlier request: %q", got)
	}
}

// TestCPUWorkerPreferenceRespectsAzazelDefaultAndGPUIsolation
//
//	tests: renderCPUEnvironment
//	behaviour: with no preference Azazel's default stands, GPU lanes are untouched and bad counts fail
//	added: 2026-12-09
//	anti-test of: TestCPUWorkerPreferenceReachesDirectAndAutomaticJobRequests
func TestCPUWorkerPreferenceRespectsAzazelDefaultAndGPUIsolation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	t.Setenv(cpuWorkerVariable, "")
	if err := os.Unsetenv(cpuWorkerVariable); err != nil {
		t.Fatal(err)
	}
	base := map[string]string{"SLAYER_CACHE": "/cache"}
	cpu := renderPlan{lane: "tests"}
	env, err := renderCPUEnvironment(base, cpu)
	if err != nil || len(env) != 1 || env[cpuWorkerVariable] != "" {
		t.Fatalf("unset preference should leave Azazel's default: %v, %v", env, err)
	}
	put(t, root, slayerconfig.RenderPreferencesFile, "render-cpu-workers 2\n")
	t.Setenv(cpuWorkerVariable, "9")
	env, err = renderCPUEnvironment(base, cpu)
	if err != nil || env[cpuWorkerVariable] != "9" || base[cpuWorkerVariable] != "" {
		t.Fatalf("environment override changed the shared environment: %v, %v", env, err)
	}
	t.Setenv(cpuWorkerVariable, "")
	env, err = renderCPUEnvironment(base, cpu)
	if err != nil || env[cpuWorkerVariable] != "" {
		t.Fatalf("explicit empty override should restore Azazel's default: %v, %v", env, err)
	}
	t.Setenv(cpuWorkerVariable, "bogus")
	env, err = renderCPUEnvironment(base, renderPlan{lane: "gpu"})
	if err != nil || env[cpuWorkerVariable] != "" {
		t.Fatalf("GPU worker settings were changed: %v, %v", env, err)
	}
	if _, err := renderCPUEnvironment(base, cpu); err == nil {
		t.Fatal("invalid CPU environment override accepted")
	}
	if err := os.Unsetenv(cpuWorkerVariable); err != nil {
		t.Fatal(err)
	}
	put(t, root, slayerconfig.RenderPreferencesFile, "render-cpu-workers 1025\n")
	if _, err := renderCPUEnvironment(base, cpu); err == nil {
		t.Fatal("out-of-range local preference accepted")
	}
	var out, errs bytes.Buffer
	code := tool().RunWith([]string{"render", "--dry-run", "--cpu-workers", "0", "scene.yaml"}, strings.NewReader(""), &out, &errs)
	if code == 0 || !strings.Contains(errs.String(), "1 and 1024") {
		t.Fatalf("invalid scoped option exit %d, stderr %q", code, &errs)
	}
}

func readCPUWorkerRequest(t *testing.T, name string) queueRequest {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var request queueRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	return request
}

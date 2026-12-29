package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/sets"
	yaml "gopkg.in/yaml.v3"
)

// TestRenderFindsTheExistingDeploymentInTheRenderRoot
//
//	tests: renderQueueFrom, setting
//	behaviour: the queue is found in the deployed renders folder, and an explicit empty queue is refused
//	added: 2026-12-09
func TestRenderFindsTheExistingDeploymentInTheRenderRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv(renderHomeVariable, root)
	t.Setenv(queueVariable, "")
	if err := os.Unsetenv(queueVariable); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "applications", "azazel", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	client := filepath.Join(bin, "azazel")
	if err := os.WriteFile(client, nil, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(azazelVariable, client)
	if _, err := renderQueueFrom(slayerconfig.Settings{}); !errors.Is(err, errNoRenderQueue) {
		t.Fatalf("without a deployed queue: %v", err)
	}
	rootQueue := filepath.Join(filepath.Dir(bin), "queue")
	if err := os.Mkdir(rootQueue, 0700); err != nil {
		t.Fatal(err)
	}
	for _, configured := range []string{"", filepath.Join(root, "custom-queue")} {
		queue, err := renderQueueFrom(slayerconfig.Settings{Queue: configured})
		want := rootQueue
		if configured != "" {
			want = configured
		}
		if err != nil || queue.root != want {
			t.Fatalf("configured %q: got %q, %v; want %q", configured, queue.root, err, want)
		}
	}
	t.Setenv(queueVariable, "")
	if _, err := renderQueueFrom(slayerconfig.Settings{Queue: rootQueue}); !errors.Is(err, errNoRenderQueue) {
		t.Fatalf("explicit empty queue: %v", err)
	}
}

// TestSlashWorkflowHelpOffersItsCommands
//
//	tests: toolFor, declareWorkflow
//	behaviour: every workflow verb prints a help page that names itself
//	added: 2026-12-09
func TestSlashWorkflowHelpOffersItsCommands(t *testing.T) {
	var out, errs bytes.Buffer
	for _, name := range []string{"sketch", "render", "refine", "final", "assess", "test", "render-status"} {
		out.Reset()
		errs.Reset()
		code := tool().RunWith([]string{name, "--help"}, strings.NewReader(""), &out, &errs)
		if code != 0 || !strings.Contains(out.String(), name) {
			t.Errorf("%s: exit %d, output %q, stderr %q", name, code, out.String(), errs.String())
		}
	}
}

// TestRenderDryRunChecksArgumentsWithoutStartingWork
//
//	tests: workflow.render, declareDrawVerb
//	behaviour: render and final dry runs echo the file and count arguments without starting work
//	added: 2026-12-09
func TestRenderDryRunChecksArgumentsWithoutStartingWork(t *testing.T) {
	for _, one := range []struct {
		args []string
		code int
		text string
	}{
		{[]string{"render", "--dry-run", "draft.set.yaml"}, 0, "draft.set.yaml"},
		{[]string{"render", "--dry-run"}, 1, "one set or job file"},
		{[]string{"final", "--dry-run", "a.yaml", "b.yaml"}, 1, "one set or job file"},
	} {
		var out, errs bytes.Buffer
		code := tool().RunWith(one.args, strings.NewReader(""), &out, &errs)
		if code != one.code || !strings.Contains(out.String()+errs.String(), one.text) {
			t.Errorf("%v: exit %d, output %q, stderr %q", one.args, code, out.String(), errs.String())
		}
	}
}

// TestSlashGameTestUsesTheDeclaredChecks
//
//	tests: gameTestArgs
//	behaviour: test and test release map to the declared Game checks, and other scopes are refused
//	added: 2026-12-09
func TestSlashGameTestUsesTheDeclaredChecks(t *testing.T) {
	for _, one := range []struct{ args, want []string }{
		{nil, []string{"check"}},
		{[]string{"release"}, []string{"run", "ship-ready"}},
	} {
		got, err := gameTestArgs(one.args)
		if err != nil || !reflect.DeepEqual(got, one.want) {
			t.Errorf("%v: args %v, err %v", one.args, got, err)
		}
	}
}

// TestSlashGameTestRefusesAnExtraArgument
//
//	tests: gameTestArgs
//	behaviour: test release with a further argument is refused and names no Game checks
//	added: 2026-12-11
//	anti-test of: TestSlashGameTestUsesTheDeclaredChecks
func TestSlashGameTestRefusesAnExtraArgument(t *testing.T) {
	// A gameTestArgs that dropped the arguments it did not know passes
	// the positive, whose forms have none, and fails here.
	got, err := gameTestArgs([]string{"release", "--publish"})
	if err == nil || got != nil {
		t.Fatalf("test release accepted an extra argument: %v, %v", got, err)
	}
}

// TestSlashShellSendsTestFormsToTheWorkflow
//
//	tests: shell.runWorkflow, isGameTest
//	behaviour: the shell sends test release and render to the same workflow the command line uses
//	added: 2026-12-09
func TestSlashShellSendsTestFormsToTheWorkflow(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	const commands = "test release --dry-run\nrender --dry-run scene.yaml\n"
	status := tool().RunWith([]string{"shell"}, strings.NewReader(commands), &out, &errs)
	if status != 0 || errs.Len() != 0 {
		t.Fatalf("status %d, stderr %s", status, &errs)
	}
	wants(t, out.String(), "\ngame run ship-ready\n", "\nAzazel preview scene.yaml\n")
}

// TestSlashShellKeepsTheShellTestExpression
//
//	tests: shell.runWorkflow, isGameTest
//	behaviour: the shell leaves a test expression such as -d . to the interpreter
//	added: 2026-12-11
//	anti-test of: TestSlashShellSendsTestFormsToTheWorkflow
func TestSlashShellKeepsTheShellTestExpression(t *testing.T) {
	// A shell that sent every test line to the workflow passes the
	// positive and fails here, where the expression must run as POSIX.
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader("test -d . && echo POSIX-test\n"), &out, &errs)
	if status != 0 || errs.Len() != 0 {
		t.Fatalf("status %d, stderr %s", status, &errs)
	}
	wants(t, out.String(), "\nPOSIX-test\n")
	if strings.Contains(out.String(), "game run") {
		t.Fatalf("the expression went to the workflow: %q", out.String())
	}
}

// TestSketchSavesASetFromARecordedLocalModelReply
//
//	tests: workflow.sketch
//	behaviour: sketch saves an accepted reply, keeps it if the queue fails, and refuses a bad one
//	added: 2026-12-09
func TestSketchSavesASetFromARecordedLocalModelReply(t *testing.T) {
	var scene map[string]any
	if err := yaml.Unmarshal(sets.ClayBall(), &scene); err != nil {
		t.Fatal(err)
	}
	accepted, err := json.Marshal(rashReply{Set: scene, Cannot: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		name, reply string
		exit        int
		files       int
		badQueue    bool
	}{
		{"accepted without queue", string(accepted), 0, 1, false},
		{"saved despite queue failure", string(accepted), 1, 1, true},
		{"refused", `{"set":{"scene":{"unknown-field":true}},"cannot_express":[]}`, 1, 0, false},
	} {
		t.Run(trial.name, func(t *testing.T) {
			root := smallCheckout(t)
			configureSketchFixture(t, root, trial.reply)
			t.Setenv(queueVariable, "")
			if trial.badQueue {
				t.Setenv(queueVariable, filepath.Join(root, "queue"))
				t.Setenv(azazelVariable, filepath.Join(root, "missing-client"))
			}
			t.Chdir(root)
			var out, errs bytes.Buffer
			made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
			code := made.RunWith([]string{"sketch", "a clay ball"}, strings.NewReader(""), &out, &errs)
			files, err := filepath.Glob(filepath.Join(root, "renders", stillsName, "*", setFileName))
			if code != trial.exit || err != nil || len(files) != trial.files {
				t.Fatalf("status %d, files %v, output %q, stderr %q, glob error %v", code, files, &out, &errs, err)
			}
			if len(files) != 0 && strings.TrimSpace(out.String()) != files[0] {
				t.Errorf("expected only the accepted sketch path, got %s", &out)
			}
			if trial.badQueue && !strings.Contains(errs.String(), "preview unavailable for saved sketch") {
				t.Errorf("missing partial preview failure: %s", &errs)
			}
		})
	}
}

func configureSketchFixture(t *testing.T, root, reply string) {
	t.Helper()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	mockedModel(t, reply, nil)
	config := `{"providers":{"fixture":{"base_url":"http://127.0.0.1:1/v1","models":[{"id":"recorded"}]}},"models":{"large":{"provider":"fixture","model":"recorded"}}}`
	put(t, root, "crush.json", config)
	put(t, root, "slayer.config", "rash-crush-config "+filepath.Join(root, "crush.json")+"\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "slayer.config"))
	t.Setenv("SLAYER_RENDERS", filepath.Join(root, "renders"))
}

func Example_sketch() {
	showWorkflow("sketch", "--dry-run", "a clay ball")
	// Output: Sketch a clay ball
}

func Example_render() {
	showWorkflow("render", "--dry-run", "scene.yaml")
	// Output: Azazel preview scene.yaml
}

func Example_final() {
	showWorkflow("final", "--dry-run", "scene.yaml")
	// Output: Azazel final scene.yaml
}

func Example_refine() {
	showWorkflow("refine", "--dry-run", "scene.yaml")
	// Output: Refine a copy of scene.yaml
}

func Example_assess() {
	showWorkflow("assess", "--help")
	// Output:
	// slash assess [ARGS]: check a set or job with Slayer
	// the same as slash --assess
	//
	// # assess
	//
	// Use `assess FILE` to check a scene and its render setup without drawing.
}

func Example_test() {
	showWorkflow("test", "release", "--dry-run")
	// Output: game run ship-ready
}

func Example_renderStatus() {
	showWorkflow("render-status", "--help")
	// Output:
	// slash render-status [ARGS]: check an Azazel render
	// the same as slash --render-status
	//
	// # render-status
	//
	// Use `render-status SEQUENCE` to check a submitted render and see its completed still path.
}

func showWorkflow(args ...string) {
	var out, errs bytes.Buffer
	if code := tool().RunWith(args, nil, &out, &errs); code != 0 {
		fmt.Print(errs.String())
		return
	}
	fmt.Print(out.String())
}

func Example_preview() {
	showWorkflow("preview", "--dry-run", "scene.yaml")
	// Output: Console preview scene.yaml
}

func Example_code() {
	showWorkflow("code", "test", "maths", "TestLookAtFacesTheTargetAndStaysLevel", "--dry-run")
	// Output: Code check test maths TestLookAtFacesTheTargetAndStaysLevel
}

func Example_script() {
	showWorkflow("script", "checks.slash", "--dry-run")
	// Output: Run Slash script checks.slash
}

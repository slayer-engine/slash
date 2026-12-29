package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"go.uber.org/mock/gomock"
)

// codeFiles are the files of the small slayer checkout the code tests ask
// about: one package with functions, types, methods and two tests.
var codeFiles = map[string]string{
	"go.mod": "module github.com/slayer-engine/slayer\n\ngo 1.22\n",
	"alpha/alpha.go": `package alpha

func Add(a, b int) int { return a + b }

type Box struct{}

func (b *Box) Open() {}

type Cell struct{}

func (c Cell) Get() {}

type Other struct{}

func (o Other) Get() {}

type Left int

type Pair struct{}

func (p Pair) Swap() {}
`,
	"alpha/alpha_test.go": `package alpha

import "testing"

func TestAdd(t *testing.T) { Add(1, 2) }

func TestBoxOpen(t *testing.T) { (&Box{}).Open() }
`,
}

// codeRig is a checkout and the mock that stands in for Game while the code
// verb runs against it.
type codeRig struct {
	root string
	mock *MockCodeGame
}

// newCodeRig writes the checkout and puts the mock where code starts Game.
func newCodeRig(t *testing.T) *codeRig {
	t.Helper()
	// Coverage profiles are made in the folder the task is given, which
	// is the system's temporary folder: give the test its own.
	t.Setenv("TMPDIR", t.TempDir())
	root := t.TempDir()
	for name, text := range codeFiles {
		put(t, root, name, text)
	}
	rig := &codeRig{root: root, mock: NewMockCodeGame(gomock.NewController(t))}
	before := codeGame
	codeGame = rig.mock
	t.Cleanup(func() { codeGame = before })
	return rig
}

// game expects Game to be started in the checkout with exactly these
// arguments.
func (rig *codeRig) game(args ...string) *gomock.Call {
	return rig.mock.EXPECT().Run(gomock.Any(), rig.root, gomock.Any(), args,
		gomock.Any(), gomock.Any(), gomock.Any())
}

// codeProfileOf is a coverage profile of alpha's Add with the given count.
func codeProfileOf(count string) string {
	return "mode: set\ngithub.com/slayer-engine/slayer/alpha/alpha.go:3.1,3.39 1 " + count + "\n"
}

// writing is what Game does when a test run is asked for a profile and
// prints lines: it writes the profile to the file the arguments name, and
// the lines to standard output.
func writing(profile, lines string) func(context.Context, string, []string,
	[]string, io.Reader, io.Writer, io.Writer) error {
	return func(_ context.Context, _ string, _ []string, args []string,
		_ io.Reader, stdout, _ io.Writer) error {
		for _, arg := range args {
			if path, found := strings.CutPrefix(arg, "-coverprofile="); found {
				if err := os.WriteFile(path, []byte(profile), 0o600); err != nil {
					return err
				}
			}
		}
		_, err := io.WriteString(stdout, lines)
		return err
	}
}

// invoke runs the code verb for work with these words, and gives its
// status, standard output and standard error.
func invoke(t *testing.T, work workflow, words ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	work.ctx, work.stderr = t.Context(), &errs
	tool := pzm.New("slash", "run a scoped Slayer code check",
		pzm.Build(build), pzm.Built(built), pzm.Who(who), pzm.Sessions(sessions))
	declareCode(tool, work)
	status := tool.RunWith(append([]string{codeCommand}, words...),
		strings.NewReader(""), &out, &errs)
	return status, out.String(), errs.String()
}

// run is the code verb with these flags and then this action in the
// checkout the shell is open in.
func (rig *codeRig) run(t *testing.T, flags []string, action string,
	args ...string) (int, string, string) {
	t.Helper()
	work := workflow{inside: &shell{root: rig.root}, directory: rig.root}
	words := append([]string{}, flags...)
	if action != "" {
		words = append(append(words, "--", action), args...)
	}
	return invoke(t, work, words...)
}

// TestCodeWithoutWordsPrintsTheGuide
//
//	tests: workflow.code
//	behaviour: the code verb with no words prints its page and starts nothing
//	added: 2026-12-11
func TestCodeWithoutWordsPrintsTheGuide(t *testing.T) {
	rig := newCodeRig(t)
	status, out, _ := rig.run(t, nil, "")
	if status != 0 || out != codePage {
		t.Fatalf("status %d, output %q", status, out)
	}
}

// TestCodeWithACommandRunsItInsteadOfPrintingTheGuide
//
//	tests: workflow.code
//	behaviour: the status command asks Game and the page is not printed
//	added: 2026-12-11
//	anti-test of: TestCodeWithoutWordsPrintsTheGuide
func TestCodeWithACommandRunsItInsteadOfPrintingTheGuide(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("status").Return(nil)
	status, out, errs := rig.run(t, nil, "status")
	if status != 0 || strings.Contains(out, "# code") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeDryRunNamesTheCheckAndStartsNothing
//
//	tests: workflow.code
//	behaviour: a dry run says the words it would check and never starts Game
//	added: 2026-12-11
func TestCodeDryRunNamesTheCheckAndStartsNothing(t *testing.T) {
	rig := newCodeRig(t)
	status, out, _ := rig.run(t, []string{"--dry-run"}, "reach", "alpha")
	if status != 0 || out != "Code check reach alpha\n" {
		t.Fatalf("status %d, output %q", status, out)
	}
}

// TestCodeWithoutDryRunStartsGame
//
//	tests: workflow.code
//	behaviour: the same words without a dry run start Game with the package
//	added: 2026-12-11
//	anti-test of: TestCodeDryRunNamesTheCheckAndStartsNothing
func TestCodeWithoutDryRunStartsGame(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("reach", "alpha").Return(nil)
	status, out, errs := rig.run(t, nil, "reach", "alpha")
	if status != 0 || strings.Contains(out, "Code check") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeRefusesMalformedCommands
//
//	tests: workflow.code
//	behaviour: each wrong count of words, unknown word and bad package is refused with its usage
//	added: 2026-12-11
func TestCodeRefusesMalformedCommands(t *testing.T) {
	rig := newCodeRig(t)
	for _, refusal := range []struct {
		words []string
		said  string
	}{
		{[]string{"packages", "a", "b"}, "usage: code packages [FILTER]"},
		{[]string{"status", "x"}, "usage: code status"},
		{[]string{"symbols"}, "usage: code symbols PACKAGE"},
		{[]string{"reach", "a", "b"}, "usage: code reach PACKAGE"},
		{[]string{"related", "alpha"}, "usage: code related PACKAGE SYMBOL"},
		{[]string{"test"}, "usage: code test PACKAGE [TARGET]"},
		{[]string{"cover", "a", "b", "c"}, "usage: code cover PACKAGE [TARGET]"},
		{[]string{"nonsense"}, `unknown code command "nonsense"`},
		{[]string{"symbols", "a,b"}, "needs to name one Slayer package"},
	} {
		words := append([]string{"--dry-run", "--", refusal.words[0]}, refusal.words[1:]...)
		status, _, errs := invoke(t, workflow{inside: &shell{root: rig.root}}, words...)
		if status == 0 || !strings.Contains(errs, refusal.said) {
			t.Errorf("%v: status %d, errors %q, want %q", refusal.words, status, errs, refusal.said)
		}
	}
}

// TestCodeAcceptsEachWellFormedCommand
//
//	tests: workflow.code
//	behaviour: every action with its right words passes the checks, with or without a filter
//	added: 2026-12-11
//	anti-test of: TestCodeRefusesMalformedCommands
func TestCodeAcceptsEachWellFormedCommand(t *testing.T) {
	rig := newCodeRig(t)
	for _, words := range [][]string{
		{"packages"}, {"packages", "alpha"}, {"status"}, {"symbols", "alpha"},
		{"tests", "alpha"}, {"collect", "alpha"}, {"reach", "alpha"},
		{"related", "alpha", "Add"}, {"test", "alpha"}, {"test", "alpha", "TestAdd"},
		{"cover", "alpha"}, {"cover", "alpha", "Add"}, {"mutate", "alpha"},
		{"mutate", "alpha", "Add"},
	} {
		status, out, errs := rig.run(t, []string{"--dry-run"}, words[0], words[1:]...)
		if status != 0 || out != "Code check "+strings.Join(words, " ")+"\n" {
			t.Errorf("%v: status %d, output %q, errors %q", words, status, out, errs)
		}
	}
}

// TestCodeRefusesOptionsThatBelongToOtherActions
//
//	tests: codeTask.checkOptions
//	behaviour: a flag on the wrong action, a bad number and clashing flags are each refused
//	added: 2026-12-11
func TestCodeRefusesOptionsThatBelongToOtherActions(t *testing.T) {
	rig := newCodeRig(t)
	for _, refusal := range []struct {
		flags  []string
		action string
		args   []string
		said   string
	}{
		{[]string{"--tags=x"}, "status", nil, "--tags is for code packages"},
		{[]string{"--test-name=TestAdd"}, "test", []string{"alpha"}, "--test-name is for code cover"},
		{[]string{"--from=p"}, "symbols", []string{"alpha"}, "--from is for code cover"},
		{[]string{"--out=p"}, "mutate", []string{"alpha"}, "--out is for code cover"},
		{[]string{"--bench"}, "test", []string{"alpha"}, "--bench is for code mutate"},
		{[]string{"--workers=2"}, "test", []string{"alpha"}, "--workers is for code collect or mutate"},
		{[]string{"--budget=2"}, "cover", []string{"alpha"}, "--budget is for code mutate"},
		{[]string{"--workers=0"}, "mutate", []string{"alpha"}, "--workers needs an integer of at least 1"},
		{[]string{"--workers=many"}, "collect", []string{"alpha"}, "--workers needs an integer"},
		{[]string{"--budget=-1"}, "mutate", []string{"alpha"}, "--budget needs an integer of at least 0"},
		{[]string{"--from=p", "--test-name=TestAdd"}, "cover", []string{"alpha"}, "--from reads an existing profile"},
		{[]string{"--from=p", "--out=q"}, "cover", []string{"alpha"}, "--from reads an existing profile"},
		{[]string{"--bench", "--budget=3"}, "mutate", []string{"alpha"}, "choose --bench or --budget"},
	} {
		flags := append([]string{"--dry-run"}, refusal.flags...)
		status, _, errs := rig.run(t, flags, refusal.action, refusal.args...)
		if status == 0 || !strings.Contains(errs, refusal.said) {
			t.Errorf("%v %s: status %d, errors %q, want %q", refusal.flags,
				refusal.action, status, errs, refusal.said)
		}
	}
}

// TestCodeAcceptsOptionsOnTheirOwnActions
//
//	tests: codeTask.checkOptions
//	behaviour: each flag passes on an action it belongs to, and a zero budget is allowed
//	added: 2026-12-11
//	anti-test of: TestCodeRefusesOptionsThatBelongToOtherActions
func TestCodeAcceptsOptionsOnTheirOwnActions(t *testing.T) {
	rig := newCodeRig(t)
	for _, allowed := range []struct {
		flags  []string
		action string
		args   []string
	}{
		{[]string{"--tags=x"}, "packages", nil},
		{[]string{"--tags=x"}, "cover", []string{"alpha"}},
		{[]string{"--test-name=TestAdd", "--out=p"}, "cover", []string{"alpha"}},
		{[]string{"--from=p"}, "cover", []string{"alpha"}},
		{[]string{"--bench", "--workers=2"}, "mutate", []string{"alpha"}},
		{[]string{"--budget=0"}, "mutate", []string{"alpha"}},
		{[]string{"--workers=3"}, "collect", []string{"alpha"}},
	} {
		flags := append([]string{"--dry-run"}, allowed.flags...)
		status, _, errs := rig.run(t, flags, allowed.action, allowed.args...)
		if status != 0 {
			t.Errorf("%v %s: status %d, errors %q", allowed.flags, allowed.action, status, errs)
		}
	}
}

// TestCodeOutsideACheckoutIsRefused
//
//	tests: workflow.code
//	behaviour: with no open shell and no checkout around, the verb refuses before starting Game
//	added: 2026-12-11
func TestCodeOutsideACheckoutIsRefused(t *testing.T) {
	newCodeRig(t)
	t.Chdir(t.TempDir())
	status, _, errs := invoke(t, workflow{}, "--", "status")
	if status == 0 || !strings.Contains(errs, "slayer checkout") {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeFindsTheCheckoutItIsRunIn
//
//	tests: workflow.code
//	behaviour: with no open shell the verb finds the checkout around the working folder
//	added: 2026-12-11
//	anti-test of: TestCodeOutsideACheckoutIsRefused
func TestCodeFindsTheCheckoutItIsRunIn(t *testing.T) {
	rig := newCodeRig(t)
	t.Chdir(rig.root)
	rig.mock.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(), []string{"status"},
		gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	status, _, errs := invoke(t, workflow{}, "--", "status")
	if status != 0 {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

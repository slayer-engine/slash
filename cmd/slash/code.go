package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/slayer-engine/slash/cmd/slash/codebase"
)

const codeCommand = "code"

const codePage = `# code

code packages [FILTER]           list packages in this checkout
code symbols PACKAGE             list types, functions and methods
code tests PACKAGE               list test entry points without running them
code test PACKAGE [TEST|SYMBOL]   run a package, one test/subtest, or a symbol's tests
code cover PACKAGE [SYMBOL]       measure or read Go statement coverage
code collect PACKAGE              collect Game's per-test reach evidence
code related PACKAGE SYMBOL       show recorded test reach for a type or function
code reach PACKAGE                ask Game what tests the current changes reach
code mutate PACKAGE [SYMBOL]      run Game mutations in a package or symbol
code status                       ask Game which packages need testing

See doc/slash-code.md for examples and scope.
`

// declareCode registers the source, test and coverage commands.
func declareCode(made *pzm.Tool, work workflow) {
	// The tests, coverage and mutations are Game's and go's processes,
	// which code starts and waits on.
	facts := verb.NewFacts(verb.WritesTo("the test evidence, caches and chosen coverage output"),
		verb.Changes, verb.ThisMachine, verb.NoOne, verb.Delegated)
	made.Verb(codeCommand, verb.NoShort, "inspect source, coverage, tests and mutations",
		codePage, "Example_code", facts, work.code,
		pzm.Value("tags", verb.NoShort, "Go build tags for source, tests and cover"),
		pzm.Value("test-name", verb.NoShort, "measure only the named test with code cover"),
		pzm.Value("from", verb.NoShort, "read an existing Go coverage profile"),
		pzm.Value("out", verb.NoShort, "save a new Go coverage profile"),
		pzm.Switch("bench", verb.NoShort, "estimate a mutation run without mutating"),
		pzm.Value("workers", verb.NoShort, "worker count for Game collect or mutate"),
		pzm.Value("budget", verb.NoShort, "sample mutations with a budget in seconds"))
}

type codeTask struct {
	workflow
	call   pzm.Call
	action string
	pkg    string
	target string
	// starter starts Game.
	starter CodeGame
	// scratch is the folder coverage profiles are made in.
	scratch string
}

// code shows the command guide or runs a validated code task.
func (work workflow) code(call pzm.Call) error {
	if len(call.Args()) == 0 {
		_, err := io.WriteString(call.Out(), codePage)
		return err
	}
	task, err := parseCodeTask(work, call)
	if err != nil {
		return err
	}
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "Code check", strings.Join(call.Args(), " "))
		return err
	}
	task.workflow, err = work.located()
	if err != nil {
		return err
	}
	return task.run()
}

// parseCodeTask validates command arity and each option's scope.
func parseCodeTask(work workflow, call pzm.Call) (codeTask, error) {
	args := call.Args()
	action, rest := args[0], args[1:]
	task := codeTask{workflow: work, call: call, action: action,
		starter: codeGame, scratch: os.TempDir()}

	switch action {
	case "packages":
		if len(rest) > 1 {
			return task, fmt.Errorf("usage: code packages [FILTER]")
		}
	case "status":
		if len(rest) != 0 {
			return task, fmt.Errorf("usage: code status")
		}
	case "symbols", "tests", "collect", "reach":
		if len(rest) != 1 {
			return task, fmt.Errorf("usage: code %s PACKAGE", action)
		}
	case "related":
		if len(rest) != 2 {
			return task, fmt.Errorf("usage: code related PACKAGE SYMBOL")
		}
	case "test", "cover", "mutate":
		if len(rest) < 1 || len(rest) > 2 {
			return task, fmt.Errorf("usage: code %s PACKAGE [TARGET]", action)
		}
	default:
		return task, fmt.Errorf("unknown code command %q; type code for options", action)
	}
	if len(rest) != 0 {
		if action == "packages" {
			task.target = rest[0]
		} else {
			name, err := codebase.PackagePath(rest[0])
			if err != nil {
				return task, err
			}
			task.pkg = name
		}
	}
	if len(rest) == 2 {
		task.target = rest[1]
	}
	return task, task.checkOptions()
}

// checkOptions checks which flags each code action accepts.
func (task codeTask) checkOptions() error {
	options := []struct {
		flag    string
		actions []string
	}{
		{"tags", []string{"packages", "symbols", "tests", "test", "cover"}},
		{"test-name", []string{"cover"}},
		{"from", []string{"cover"}},
		{"out", []string{"cover"}},
		{"bench", []string{"mutate"}},
		{"workers", []string{"collect", "mutate"}},
		{"budget", []string{"mutate"}},
	}
	for _, item := range options {
		if task.call.Given(item.flag) && !slices.Contains(item.actions, task.action) {
			return fmt.Errorf("--%s is for code %s", item.flag, strings.Join(item.actions, " or "))
		}
	}
	for _, number := range []struct {
		flag    string
		minimum int
	}{{"workers", 1}, {"budget", 0}} {
		if task.call.Given(number.flag) {
			n, err := strconv.Atoi(task.call.Value(number.flag))
			if err != nil || n < number.minimum {
				return fmt.Errorf("--%s needs an integer of at least %d", number.flag, number.minimum)
			}
		}
	}
	if task.call.Given("from") && (task.call.Given("test-name") || task.call.Given("out")) {
		return fmt.Errorf("--from reads an existing profile; use --test-name and --out when measuring")
	}
	if task.call.On("bench") && task.call.Given("budget") {
		return fmt.Errorf("choose --bench or --budget")
	}
	return nil
}

// run dispatches the action after loading its package when needed.
func (task codeTask) run() error {
	root := task.inside.root
	switch task.action {
	case "status":
		return task.game("status")
	case "packages":
		progress := startCodeProgress(task.call.Out(), "Listing packages")
		names, err := codebase.PackageNames(task.ctx, root, task.call.Value("tags"), task.target)
		progress.close()
		if err != nil {
			return err
		}
		for _, name := range names {
			fmt.Fprintln(task.call.Out(), name)
		}
		return nil
	case "reach":
		return task.game("reach", task.pkg)
	case "collect":
		args := []string{"reach", "--collect", task.pkg}
		return task.game(task.withWorkers(args)...)
	}
	progress := startCodeProgress(task.call.Out(), "Reading "+task.pkg)
	pkg, err := codebase.Load(task.ctx, root, task.pkg, task.call.Value("tags"))
	progress.close()
	if err != nil {
		return err
	}
	switch task.action {
	case "symbols":
		for _, symbol := range pkg.Symbols {
			fmt.Fprintf(task.call.Out(), "%-7s %-35s %s:%d\n",
				symbol.Kind, symbol.Name, symbol.File, symbol.Start.Line)
		}
	case "tests":
		for _, name := range pkg.Tests {
			fmt.Fprintln(task.call.Out(), name)
		}
	case "test":
		return task.runTests(pkg)
	case "cover":
		return task.cover(pkg)
	case "related":
		_, _, err := task.related(pkg)
		return err
	case "mutate":
		return task.mutate(pkg)
	}
	return nil
}

// game routes command output to the current code call.
func (task codeTask) game(args ...string) error {
	return task.gameWithOutput(task.call.Out(), args...)
}

// withWorkers adds the requested worker count to the Game command.
func (task codeTask) withWorkers(args []string) []string {
	if value := task.call.Value("workers"); value != "" {
		return append(args, "--workers="+value)
	}
	return args
}

// mutate scopes Game mutations to a package or matching methods.
func (task codeTask) mutate(pkg codebase.Package) error {
	args := []string{"mutants", "--package=" + pkg.Dir}
	if task.target != "" {
		symbols, err := pkg.Select(task.target)
		if err != nil {
			return err
		}
		pattern, err := pkg.MutationPattern(symbols)
		if err != nil {
			return err
		}
		args = append(args, "--only="+pattern)
	}
	if task.call.On("bench") {
		args = append(args, "--bench")
	}
	if task.call.Given("budget") {
		args = append(args, "--sample", "--budget="+task.call.Value("budget"))
	}
	return task.game(task.withWorkers(args)...)
}

// related prints measured test reach or source candidates.
func (task codeTask) related(pkg codebase.Package) (codebase.Selection, []codebase.Symbol, error) {
	var empty codebase.Selection
	target, err := pkg.Select(task.target)
	if err != nil {
		return empty, nil, err
	}
	if len(target) == 0 {
		return empty, nil, fmt.Errorf("%s has no receiver methods", task.target)
	}
	evidence, err := codebase.Recorded(task.inside.root, pkg.Path)
	if err != nil {
		return empty, nil, err
	}
	if evidence.When.IsZero() {
		candidates := pkg.DirectCandidates(task.target, target)
		fmt.Fprintf(task.call.Out(), "%s · direct source references. Use code collect %s to measure test reach.\n",
			task.target, pkg.Dir)
		for _, test := range candidates {
			fmt.Fprintln(task.call.Out(), "  candidate", test)
		}
		return codebase.Selection{Unknown: candidates}, target, nil
	}
	fmt.Fprintf(task.call.Out(), "%s · recorded reach from %s\n", task.target,
		evidence.When.Local().Format(time.RFC3339))
	selected := pkg.Related(evidence, target)
	for _, test := range selected.Measured {
		fmt.Fprintln(task.call.Out(), "  reached", test)
	}
	for _, test := range selected.Unknown {
		fmt.Fprintln(task.call.Out(), "  unknown", test)
	}
	if len(selected.Measured)+len(selected.Unknown) == 0 {
		fmt.Fprintln(task.call.Out(), "  no matching tests in the recorded evidence")
	}
	return selected, target, nil
}

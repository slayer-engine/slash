package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

const scriptCommand = "script"

const scriptPage = `# script

Run a shell file using Slash's commands at the checkout root. Use
slash script FILE -- ARGS for positional arguments, or slash script -
to read the script from standard input. Commands and pipelines fail the
script by default. The script can use shell conditionals to handle failure.
`

// declareScript registers the script verb and its execution effects.
func declareScript(made *pzm.Tool, work workflow) {
	// A script's heavy work is the commands it runs, each a process of
	// its own that the script waits on.
	facts := verb.NewFacts(verb.WritesTo("paths and services named by the script"),
		verb.Changes, verb.Outside, verb.NoOne, verb.Delegated)
	made.Verb(scriptCommand, verb.NoShort, "run a Slash test script with failure propagation",
		scriptPage, "Example_script", facts, work.script)
}

// script runs at the checkout root and propagates command failures.
func (work workflow) script(call pzm.Call) error {
	args := call.Args()
	if len(args) == 0 {
		return fmt.Errorf("usage: slash script FILE -- ARGS")
	}
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "Run Slash script", args[0])
		return err
	}
	work, err := work.located()
	if err != nil {
		return err
	}
	body, err := scriptText(work.directory, args[0], call.In())
	if err != nil {
		return err
	}
	parsed, err := syntax.NewParser().Parse(strings.NewReader(body), args[0])
	if err != nil {
		return err
	}
	in := call.In()
	if args[0] == "-" {
		in = strings.NewReader("")
	}
	root := work.inside.root
	shell, err := open(root, root, in, call.Out(),
		interp.StdIO(in, call.Out(), work.stderr),
		interp.Params(append([]string{"-e", "-o", "pipefail", "--"}, args[1:]...)...))
	if err != nil {
		return err
	}
	return shell.runner.Run(work.ctx, parsed)
}

// scriptText reads the script from a file or from standard input.
func scriptText(directory, name string, in io.Reader) (string, error) {
	if name == "-" {
		raw, err := io.ReadAll(in)
		return string(raw), err
	}
	raw, err := os.ReadFile(absolute(directory, name))
	return string(raw), err
}

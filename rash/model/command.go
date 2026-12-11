package model

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

// checkpointDigits is how many leading digits of a manifest's hash
// follow the name in a reply's checkpoint.
const checkpointDigits = 12

// standardErrorTail is the most bytes of a failed program's standard
// error that its refusal carries.
const standardErrorTail = 600

// Runner runs one command with something on its standard input.
type Runner interface {
	// Run runs argv in directory, with environment added to the
	// process's own, and input on standard input. It gives standard
	// output. A command that exits other than zero is an error whose
	// text carries the end of its standard error.
	Run(ctx context.Context, directory string, environment, argv []string, input []byte) ([]byte, error)
}

// execRunner is the Runner that starts real processes.
type execRunner struct{}

// NewExecRunner is the Runner that starts real processes.
func NewExecRunner() Runner {
	return execRunner{}
}

// Run starts argv as a process of its own, as the Runner interface
// says.
func (execRunner) Run(
	ctx context.Context, directory string, environment, argv []string,
	input []byte,
) ([]byte, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("rash/model: a command was run with no " +
			"words, but a program to run was needed")
	}
	process := exec.CommandContext(ctx, argv[0], argv[1:]...)
	process.Dir = directory
	process.Env = append(os.Environ(), environment...)
	process.Stdin = bytes.NewReader(input)
	var output, complaint bytes.Buffer
	process.Stdout = &output
	process.Stderr = &complaint
	if err := process.Run(); err != nil {
		return nil, fmt.Errorf("rash/model: %s did not run to the end: %w; "+
			"the end of its standard error was: %s", argv[0], err,
			endOf(complaint.Bytes()))
	}
	return output.Bytes(), nil
}

// endOf is the last standardErrorTail bytes of raw, or all of it when it
// is shorter, with a letter cut in half at the front dropped and the
// space around it trimmed.
func endOf(raw []byte) string {
	if len(raw) > standardErrorTail {
		raw = raw[len(raw)-standardErrorTail:]
		for len(raw) > 0 && !utf8.RuneStart(raw[0]) {
			raw = raw[1:]
		}
	}
	return strings.TrimSpace(string(raw))
}

// Command is a model that is a program: each request is one run of the
// manifest's command, with the request on standard input as
//
//	{"source": STATE, "request": "words"}
//
// and the reply read from standard output. The native caller for the
// trained checkpoint is such a program; it takes the gpu lane itself,
// so Command does not.
type Command struct {
	manifest *Manifest
	runner   Runner
	now      func() time.Time
}

// NewCommand makes the model, and verifies the manifest's pinned files
// through opener first: a Command that exists is running with the
// files its manifest names. It refuses a nil argument and a manifest
// that does not verify.
func NewCommand(manifest *Manifest, runner Runner, opener Opener, now func() time.Time) (*Command, error) {
	if manifest == nil || runner == nil || opener == nil || now == nil {
		return nil, fmt.Errorf("rash/model: a command model was made with a " +
			"nil manifest, runner, opener or clock, and needed all four")
	}
	if err := manifest.Verify(opener); err != nil {
		return nil, fmt.Errorf("rash/model: the files of %s did not verify, "+
			"so no command was made: %w", manifest.name, err)
	}
	return &Command{manifest: manifest, runner: runner, now: now}, nil
}

// commandInput is what a command is given on standard input.
type commandInput struct {
	Source  jsontext.Value `json:"source"`
	Request string         `json:"request"`
}

// Answer runs the command once for request. It refuses a request whose
// contract name or version is not the manifest's, without running
// anything.
//
// The reply's raw bytes are standard output with the space
// around it trimmed; its checkpoint is the manifest's name, an at sign,
// and the first twelve digits of the manifest's hash; its elapsed time
// is measured around the run with now. An empty standard output is a
// refusal: the program said nothing.
func (command *Command) Answer(ctx context.Context, request *Request) (*Reply, error) {
	if request == nil || request.Contract() == nil || request.State() == nil {
		return nil, fmt.Errorf("rash/model: a request with a contract, a " +
			"state and words was needed to run the command")
	}
	if err := command.agrees(request); err != nil {
		return nil, err
	}
	input, err := json.Marshal(commandInput{Source: request.State().JSON(),
		Request: request.Words()})
	if err != nil {
		return nil, fmt.Errorf("rash/model: the request could not be written "+
			"as JSON for the command, which was needed: %w", err)
	}
	output, elapsed, err := command.timedRun(ctx, input)
	if err != nil {
		return nil, err
	}
	raw := bytes.TrimSpace(output)
	if len(raw) == 0 {
		return nil, fmt.Errorf("rash/model: the command of %s said nothing, "+
			"but an answer was needed", command.manifest.name)
	}
	return NewReply(raw, command.checkpoint(), elapsed)
}

// agrees refuses a request whose contract name or version is not the
// manifest's, saying both.
func (command *Command) agrees(request *Request) error {
	manifest := command.manifest
	name, version := request.Contract().Name(), request.Contract().Version()
	if name == manifest.contract && version == manifest.version {
		return nil
	}
	return fmt.Errorf("rash/model: the request is under contract %q version "+
		"%d, but %s answers contract %q version %d", name, version,
		manifest.name, manifest.contract, manifest.version)
}

// timedRun runs the manifest's command with input and says how long it
// took by the clock. A failed run is a refusal that names the
// checkpoint.
func (command *Command) timedRun(
	ctx context.Context, input []byte,
) ([]byte, time.Duration, error) {
	started := command.now()
	output, err := command.runner.Run(ctx, command.manifest.directory,
		command.manifest.environment, command.manifest.command, input)
	elapsed := command.now().Sub(started)
	if err != nil {
		return nil, 0, fmt.Errorf("rash/model: the command of %s did not "+
			"answer: %w", command.manifest.name, err)
	}
	return output, elapsed, nil
}

// checkpoint is the manifest's name, an at sign and the first digits of
// the manifest's hash.
func (command *Command) checkpoint() string {
	return command.manifest.name + "@" +
		command.manifest.hash[:checkpointDigits]
}

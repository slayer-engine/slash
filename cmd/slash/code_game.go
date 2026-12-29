package main

import (
	"context"
	"io"
	"os/exec"
)

// gameProgram is the program that code starts for tests, coverage, reach
// and mutations.
const gameProgram = "game"

// CodeGame starts Game for the code verb. It is an interface so tests start
// no process.
type CodeGame interface {
	// Run starts the program with args in directory, with environment as
	// its whole environment, and waits for it. Its streams are the given
	// ones.
	Run(ctx context.Context, directory string, environment, args []string,
		stdin io.Reader, stdout, stderr io.Writer) error
}

// execGame is the CodeGame that starts a real process.
type execGame struct {
	program string
}

// codeGame is the CodeGame that code tasks start Game with. Tests replace
// it.
var codeGame CodeGame = execGame{program: gameProgram}

// Run starts the process and waits for it.
func (game execGame) Run(ctx context.Context, directory string,
	environment, args []string, stdin io.Reader, stdout,
	stderr io.Writer) error {
	command := exec.CommandContext(ctx, game.program, args...)
	command.Dir, command.Stdin = directory, stdin
	command.Stdout, command.Stderr = stdout, stderr
	command.Env = environment
	return command.Run()
}

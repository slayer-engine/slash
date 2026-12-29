package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestExecGameStartsTheProgramWhereAndAsAsked
//
//	tests: execGame.Run
//	behaviour: the program runs in the folder given with only the environment given
//	added: 2026-12-11
func TestExecGameStartsTheProgramWhereAndAsAsked(t *testing.T) {
	folder := t.TempDir()
	var out, errs bytes.Buffer
	environment := execGame{program: "env"}
	if err := environment.Run(t.Context(), folder, []string{"ONE=1"}, nil,
		strings.NewReader(""), &out, &errs); err != nil || out.String() != "ONE=1\n" {
		t.Fatalf("env gave %q, %v", out.String(), err)
	}
	out.Reset()
	where := execGame{program: "pwd"}
	if err := where.Run(t.Context(), folder, nil, nil, strings.NewReader(""),
		&out, &errs); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(folder)
	if got, _ := filepath.EvalSymlinks(strings.TrimSpace(out.String())); got != resolved {
		t.Fatalf("pwd gave %q, want %q", got, resolved)
	}
}

// TestExecGameReportsAProgramThatFailsOrIsNotThere
//
//	tests: execGame.Run
//	behaviour: a nonzero exit and a program that cannot be found are both errors
//	added: 2026-12-11
//	anti-test of: TestExecGameStartsTheProgramWhereAndAsAsked
func TestExecGameReportsAProgramThatFailsOrIsNotThere(t *testing.T) {
	var out, errs bytes.Buffer
	for _, program := range []string{"false", "no-such-program-here"} {
		game := execGame{program: program}
		if err := game.Run(t.Context(), t.TempDir(), []string{"PATH=/usr/bin:/bin"}, nil,
			strings.NewReader(""), &out, &errs); err == nil {
			t.Errorf("%s was reported as a success", program)
		}
	}
}

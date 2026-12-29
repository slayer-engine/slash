package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestScriptRunsSlashCommandsAndPropagatesPipeFailure
//
//	tests: workflow.script
//	behaviour: a script runs slash commands with its arguments and stops with a failed pipeline's status
//	added: 2026-12-09
func TestScriptRunsSlashCommandsAndPropagatesPipeFailure(t *testing.T) {
	root := smallCheckout(t)
	t.Chdir(root)
	put(t, root, "checks.slash", "code packages --dry-run\nprintf '%s\\n' \"$1\"\nfalse | cat\necho unexpected\n")
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"script", "checks.slash", "--", "argument"}, nil, &out, &errs)
	wants(t, out.String(), "Code check packages", "argument")
	if status == 0 || strings.Contains(out.String(), "unexpected") {
		t.Fatalf("failed pipeline was ignored: %d %q %q", status, out.String(), errs.String())
	}
}

// TestScriptCanHandleFailureAndReadFromStdin
//
//	tests: workflow.script, scriptText
//	behaviour: a script read from standard input that handles a failure with a conditional exits zero
//	added: 2026-12-09
//	anti-test of: TestScriptRunsSlashCommandsAndPropagatesPipeFailure
func TestScriptCanHandleFailureAndReadFromStdin(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"script", "-"}, strings.NewReader("if false; then echo bad; else echo handled; fi\n"), &out, &errs)
	if status != 0 || out.String() != "handled\n" {
		t.Fatalf("script exit %d, %q %q", status, out.String(), errs.String())
	}
}

// TestCodeObservesExactSubtestEvenAcrossWrites
//
//	tests: observedTest.Write
//	behaviour: the exact subtest's run line is found even when it arrives split over several writes
//	added: 2026-12-09
func TestCodeObservesExactSubtestEvenAcrossWrites(t *testing.T) {
	seen := observedTest{name: "TestRoot/alpha"}
	for _, piece := range []string{"=== RUN   TestRoot\n", "=== RUN   TestRoot/alphabet\n", "=== RUN ", "  TestRoot/al", "pha\n"} {
		seen.Write([]byte(piece))
		if seen.found && piece != "pha\n" {
			t.Fatalf("matched the wrong subtest after %q", piece)
		}
	}
	if !seen.found {
		t.Fatal("missed the exact subtest")
	}
}

// TestCodeProgressClearsBeforeProgramOutput
//
//	tests: codeProgress.tick, codeStream.Write, startCodeProgress
//	behaviour: status waits for a quiet spell, is cleared before output, and is off for a redirected stream
//	added: 2026-12-09
func TestCodeProgressClearsBeforeProgramOutput(t *testing.T) {
	var display bytes.Buffer
	start := time.Now()
	progress := &codeProgress{out: &display, label: "Game test", quietSince: start}
	progress.tick(start.Add(100 * time.Millisecond))
	if display.Len() != 0 {
		t.Fatal("progress flashed during a short operation")
	}
	progress.tick(start.Add(time.Second))
	codeStream{progress: progress, out: &display}.Write([]byte("result\n"))
	wants(t, display.String(), "| Game test\r\x1b[2Kresult\n")
	if startCodeProgress(&display, "redirected") != nil {
		t.Fatal("progress escaped into a redirected stream")
	}
}

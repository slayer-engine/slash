package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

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

func TestScriptCanHandleFailureAndReadFromStdin(t *testing.T) {
	t.Chdir(smallCheckout(t))
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"script", "-"}, strings.NewReader("if false; then echo bad; else echo handled; fi\n"), &out, &errs)
	if status != 0 || out.String() != "handled\n" {
		t.Fatalf("script exit %d, %q %q", status, out.String(), errs.String())
	}
}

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

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
)

// TestReadFailuresReachTheCaller
//
//	tests: hasGoFiles, topComment, models
//	behaviour: a missing folder, set file or manufactory is a failure the caller sees, not a silent answer
//	added: 2026-12-09
func TestReadFailuresReachTheCaller(t *testing.T) {
	t.Run("package directory", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "notes/PACKAGE.md", "**What it is.** Local notes.\n")
		if hasGoFiles(root+"/notes") || notice(root, root+"/notes") != "# Local notes." {
			t.Fatal("valid package notice was lost")
		}
	})
	t.Run("missing directory", func(t *testing.T) {
		if hasGoFiles(filepath.Join(t.TempDir(), "missing")) {
			t.Fatal("a missing directory appeared to contain Go files")
		}
	})
	t.Run("missing set", func(t *testing.T) {
		if _, err := topComment(filepath.Join(t.TempDir(), "missing.yaml")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("topComment returned %v", err)
		}
	})
	t.Run("missing manufactory", func(t *testing.T) {
		if _, err := models(t.TempDir(), "seal", nil); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("models returned %v", err)
		}
	})
}

// TestProfileBooksReadKindsAndRejectUnreadablePaths
//
//	tests: profileKinds
//	behaviour: profile books give their kinds, skip an empty kind, and a book that cannot be read fails
//	added: 2026-12-09
func TestProfileBooksReadKindsAndRejectUnreadablePaths(t *testing.T) {
	root := t.TempDir()
	put(t, root, "profiles.yaml", "profiles: [{kind: seal}, {kind: ''}]\n")
	got, err := profileKinds(root)
	if err != nil || strings.Join(got, ",") != "seal" {
		t.Fatalf("read %v, %v", got, err)
	}
	t.Run("unreadable book", func(t *testing.T) {
		if err := os.Mkdir(filepath.Join(root, "extra-profiles.yaml"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := profileKinds(root); err == nil {
			t.Fatal("accepted a directory as a profile book")
		}
	})
	t.Run("invalid glob", func(t *testing.T) {
		if _, err := profileKinds(filepath.Join(root, "[")); !errors.Is(err, filepath.ErrBadPattern) {
			t.Fatalf("profileKinds returned %v", err)
		}
	})
}

// TestShellReportsEachLookupRefusal
//
//	tests: shell.what, shell.whichModel, shell.whichSet
//	behaviour: in a bare checkout each lookup command reports its own refusal and exits one
//	added: 2026-12-09
func TestShellReportsEachLookupRefusal(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	withShellTools(t, fixtureTools(t, filepath.Join(root, "manufactory")))
	out := session(t, root, "what . extra 2>&1\necho what=$?\nwhat missing 2>&1\necho missing=$?\n"+
		"which-model whale 2>&1\necho model=$?\n"+
		"which-set 2>&1\necho set=$?\n"+
		"which-set dawn 2>&1\necho scenes=$?\n")
	requireTranscript(t, out, "usage: what [path]", "what=1", "model=1",
		"usage: which-set TERM", "set=1", "scenes=1", "manufacture:", "sets:", "no PACKAGE.md", "missing=1")
}

// TestShellEntryAcceptsOnlyAUsableCheckout
//
//	tests: walkFrom, keep
//	behaviour: the shell refuses extra words, a start outside any checkout and a start that is gone
//	added: 2026-12-09
func TestShellEntryAcceptsOnlyAUsableCheckout(t *testing.T) {
	t.Run("inside", func(t *testing.T) {
		root := smallCheckout(t)
		if out := session(t, root, "echo ready\n"); !strings.HasSuffix(out, "ready\n") {
			t.Fatalf("session: %q", out)
		}
	})
	t.Run("extra argument", func(t *testing.T) {
		ownSettings(t)
		t.Chdir(smallCheckout(t))
		assertShellFailure(t, "takes no arguments", "shell", "extra")
	})
	t.Run("other module", func(t *testing.T) {
		ownSettings(t)
		t.Chdir(t.TempDir())
		assertShellFailure(t, "not inside a slayer checkout", "shell")
	})
	t.Run("removed working directory", func(t *testing.T) {
		err := walkFrom(pzm.Call{}, func() (string, error) { return "", os.ErrNotExist })
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("walk returned %v", err)
		}
	})
	t.Run("unavailable start", func(t *testing.T) {
		root := t.TempDir()
		if err := keep(pzm.Call{}, root, filepath.Join(root, "gone"), shellTheme{}); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("keep returned %v", err)
		}
	})
}

func assertShellFailure(t *testing.T, message string, args ...string) {
	t.Helper()
	var out, wrong bytes.Buffer
	if status := tool().RunWith(args, strings.NewReader("echo unexpected\n"), &out, &wrong); status != 1 ||
		out.Len() != 0 || !strings.Contains(wrong.String(), message) {
		t.Fatalf("status %d, output %q, diagnostic %q", status, out.String(), wrong.String())
	}
}

// TestShellRunsCompleteMultilineCommandAndLeavesUnfinishedInputAlone
//
//	tests: shell.command
//	behaviour: a quoted multiline command runs whole and a command left open at the end runs nothing
//	added: 2026-12-09
func TestShellRunsCompleteMultilineCommandAndLeavesUnfinishedInputAlone(t *testing.T) {
	root := smallCheckout(t)
	out := session(t, root, "echo 'two\nlines'\necho unfinished > never-created && (\n")
	requireTranscript(t, out, "> lines'\n", "two\nlines\n")
	if _, err := os.Stat(filepath.Join(root, "never-created")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unfinished input changed the checkout: %v", err)
	}
}

// TestExecuteRejectsSyntaxAndReportsCancellation
//
//	tests: shell.execute
//	behaviour: execute says a syntax error without running anything and says a cancelled command's reason
//	added: 2026-12-09
func TestExecuteRejectsSyntaxAndReportsCancellation(t *testing.T) {
	var output bytes.Buffer
	root := t.TempDir()
	inside, err := open(root, root, nil, &output)
	if err != nil {
		t.Fatal(err)
	}
	stderr := filepath.Join(t.TempDir(), "stderr")
	file, err := os.Create(stderr)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	t.Cleanup(func() {
		os.Stderr = previous
		file.Close()
	})
	inside.execute(context.Background(), "echo bad; )")
	bad, err := os.ReadFile(stderr)
	if err != nil {
		t.Fatal(err)
	}
	requireTranscript(t, string(bad), "slash:", "1:11:")
	if output.Len() != 0 {
		t.Fatalf("invalid command ran: %q", output.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	inside.execute(ctx, "sleep 5")
	raw, err := os.ReadFile(stderr)
	if err != nil {
		t.Fatal(err)
	}
	requireTranscript(t, string(raw), "slash:", "context canceled")
}

func requireTranscript(t *testing.T, out string, wanted ...string) {
	t.Helper()
	for _, line := range wanted {
		if !strings.Contains(out, line) {
			t.Errorf("transcript lacks %q:\n%s", line, out)
		}
	}
}

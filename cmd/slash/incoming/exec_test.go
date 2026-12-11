package incoming

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitIn runs git with args in dir, with no global or system settings, and
// stops the test if it fails.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir, "-c",
		"user.name=test", "-c", "user.email=test@example.invalid", "-c",
		"commit.gpgsign=false"}, args...)...)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// write puts content in the file name of dir and commits it.
func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content),
		0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-q", "-m", "write "+name)
}

// repository is a small local repository on main, with a branch that
// merges cleanly, one that conflicts in a.txt, and one with no common
// history.
func repository(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "a.txt", "one\n")
	gitIn(t, dir, "checkout", "-q", "-b", "clean")
	write(t, dir, "b.txt", "b\n")
	gitIn(t, dir, "checkout", "-q", "-b", "conflict", "main")
	write(t, dir, "a.txt", "two\n")
	gitIn(t, dir, "checkout", "-q", "--orphan", "stray")
	gitIn(t, dir, "rm", "-q", "-rf", ".")
	write(t, dir, "z.txt", "z\n")
	gitIn(t, dir, "checkout", "-q", "main")
	write(t, dir, "a.txt", "three\n")
	return dir
}

// TestQuietVerdictAgainstGit runs the real git: the quiet verdict is clean
// for one branch, not clean for another, and says no common history for
// the third. The full run names the conflicted file.
func TestQuietVerdictAgainstGit(t *testing.T) {
	git := NewExec(repository(t))
	ctx := context.Background()
	if clean, err := git.MergeTree(ctx, "clean"); !clean || err != nil {
		t.Errorf("clean branch: %v, %v", clean, err)
	}
	if clean, err := git.MergeTree(ctx, "conflict"); clean || err != nil {
		t.Errorf("conflicting branch: %v, %v", clean, err)
	}
	if _, err := git.MergeTree(ctx, "stray"); !errors.Is(err, errUnrelated) {
		t.Errorf("unrelated branch: %v", err)
	}
	files, err := git.Conflicts(ctx, "conflict")
	if err != nil || !slices.Equal(files, []string{"a.txt"}) {
		t.Errorf("conflicts are %v, %v", files, err)
	}
	lines, err := git.Log(ctx, "clean", LogLimit)
	if err != nil || len(lines) != 1 || !strings.Contains(lines[0],
		"write b.txt") {
		t.Errorf("log is %v, %v", lines, err)
	}
}

// TestQuietVerdictLeavesNothingToRead is the anti-test: the quiet verdict
// gives no file names, so a conflicted branch costs only its exit status.
func TestQuietVerdictLeavesNothingToRead(t *testing.T) {
	git := runner{root: repository(t)}
	out, clean, err := git.mergeTree(context.Background(), "--quiet",
		"conflict")
	if out != "" || clean || err != nil {
		t.Errorf("quiet run gave %q, %v, %v", out, clean, err)
	}
}

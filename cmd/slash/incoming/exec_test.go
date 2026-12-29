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
	isolate(t)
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

// isolate keeps git off the user's settings and home for the test.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("HOME", t.TempDir())
}

// cloned is a clone of a bare remote, on main tracking origin/main, and
// the working folder of another clone that pushes to the same remote.
func cloned(t *testing.T) (clone, pusher string) {
	t.Helper()
	isolate(t)
	bare := t.TempDir()
	gitIn(t, bare, "init", "-q", "--bare", "-b", "main")
	pusher = t.TempDir()
	gitIn(t, pusher, "init", "-q", "-b", "main")
	write(t, pusher, "a.txt", "one\n")
	gitIn(t, pusher, "remote", "add", "origin", bare)
	gitIn(t, pusher, "push", "-q", "-u", "origin", "main")
	clone = filepath.Join(t.TempDir(), "work")
	gitIn(t, t.TempDir(), "clone", "-q", bare, clone)
	return clone, pusher
}

// TestQuietVerdictAgainstGit
//
//	tests: runner.MergeTree, runner.Conflicts, runner.Log, NewExec
//	behaviour: real git says clean, conflicting, and unrelated, and names the conflicted file
//	added: 2026-12-09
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

// TestACleanBranchHasNoConflictedFiles
//
//	tests: runner.MergeTree, runner.Conflicts
//	behaviour: real git lists no conflicted file for a branch that merges cleanly
//	added: 2026-12-09
//	anti-test of: TestQuietVerdictAgainstGit
func TestACleanBranchHasNoConflictedFiles(t *testing.T) {
	// A Conflicts that listed every file the branch touches passes the
	// positive, whose conflicted branch touches only a.txt, and fails
	// here, where the clean branch touches b.txt and conflicts nowhere.
	git := NewExec(repository(t))
	ctx := context.Background()
	if clean, err := git.MergeTree(ctx, "clean"); !clean || err != nil {
		t.Fatalf("clean branch: %v, %v", clean, err)
	}
	files, err := git.Conflicts(ctx, "clean")
	if err != nil || len(files) != 0 {
		t.Errorf("conflicts are %v, %v", files, err)
	}
}

// TestRunnerReadsAClonedRepository
//
//	tests: runner.Remotes, runner.RemoteList, runner.Upstream, runner.Head, runner.Fetch, runner.RemoteBranches, runner.Unmerged, runner.Commits, runner.Dates, runner.Log
//	behaviour: after a fetch real git lists the pushed branch as unmerged, one ahead, and dated
//	added: 2026-12-11
func TestRunnerReadsAClonedRepository(t *testing.T) {
	clone, pusher := cloned(t)
	git := NewExec(clone)
	ctx := context.Background()
	if remotes, err := git.Remotes(ctx); err != nil ||
		!slices.Equal(remotes, []string{"origin"}) {
		t.Errorf("remotes are %v, %v", remotes, err)
	}
	if listed, err := git.RemoteList(ctx); err != nil ||
		!strings.Contains(listed, "origin\t") ||
		!strings.Contains(listed, "(fetch)") {
		t.Errorf("remote list is %q, %v", listed, err)
	}
	if upstream, err := git.Upstream(ctx); err != nil ||
		upstream != "origin/main" {
		t.Errorf("upstream is %q, %v", upstream, err)
	}
	if head, err := git.Head(ctx); err != nil || len(head) != headLength {
		t.Errorf("head is %q, %v", head, err)
	}
	gitIn(t, pusher, "checkout", "-q", "-b", "topic")
	write(t, pusher, "b.txt", "b\n")
	gitIn(t, pusher, "push", "-q", "origin", "topic")
	if err := git.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	branches, err := git.RemoteBranches(ctx)
	if err != nil || len(branches) != 2 || branches["origin/topic"] == "" ||
		branches["origin/main"] == "" {
		t.Errorf("remote branches are %v, %v", branches, err)
	}
	unmerged, err := git.Unmerged(ctx)
	if err != nil || !slices.Equal(unmerged, []string{"origin/topic"}) {
		t.Errorf("unmerged are %v, %v", unmerged, err)
	}
	if ahead, err := git.Commits(ctx, "origin/topic"); err != nil ||
		ahead != 1 {
		t.Errorf("topic is %d ahead, %v", ahead, err)
	}
	dates, err := git.Dates(ctx)
	if err != nil || dates["origin/topic"] <= 0 ||
		dates["origin/main"] <= 0 {
		t.Errorf("dates are %v, %v", dates, err)
	}
	if lines, err := git.Log(ctx, "origin/topic", LogLimit); err != nil ||
		len(lines) != 1 {
		t.Errorf("log is %v, %v", lines, err)
	}
}

// headLength is the characters of a full commit name.
const headLength = 40

// TestRunnerReadsARepositoryWithNoRemote
//
//	tests: runner.Remotes, runner.RemoteList, runner.Upstream, runner.RemoteBranches, runner.Unmerged, runner.Dates, runner.Log
//	behaviour: a repository with no remote has no remotes, no upstream, no branches and an empty log
//	added: 2026-12-11
//	anti-test of: TestRunnerReadsAClonedRepository
func TestRunnerReadsARepositoryWithNoRemote(t *testing.T) {
	git := NewExec(repository(t))
	ctx := context.Background()
	if remotes, err := git.Remotes(ctx); err != nil || len(remotes) != 0 {
		t.Errorf("remotes are %v, %v", remotes, err)
	}
	if listed, err := git.RemoteList(ctx); err != nil || listed != "" {
		t.Errorf("remote list is %q, %v; want none", listed, err)
	}
	if upstream, err := git.Upstream(ctx); err == nil {
		t.Errorf("upstream is %q, want a refusal", upstream)
	}
	if branches, err := git.RemoteBranches(ctx); err != nil ||
		len(branches) != 0 {
		t.Errorf("remote branches are %v, %v", branches, err)
	}
	if unmerged, err := git.Unmerged(ctx); err != nil || len(unmerged) != 0 {
		t.Errorf("unmerged are %v, %v", unmerged, err)
	}
	if dates, err := git.Dates(ctx); err != nil || len(dates) != 0 {
		t.Errorf("dates are %v, %v", dates, err)
	}
	if lines, err := git.Log(ctx, "main", LogLimit); err != nil ||
		lines != nil {
		t.Errorf("log of main is %v, %v", lines, err)
	}
}

// TestRunnerRefusesWhereGitRefuses
//
//	tests: runner.run, runner.mergeTree, runner.Remotes, runner.Fetch, runner.Commits, runner.RemoteBranches, runner.Unmerged, runner.Dates, runner.Log, runner.Conflicts
//	behaviour: outside a checkout every question fails with git's own words, and a merge is unexpected
//	added: 2026-12-11
func TestRunnerRefusesWhereGitRefuses(t *testing.T) {
	isolate(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	git := NewExec(t.TempDir())
	ctx := context.Background()
	_, remotesErr := git.Remotes(ctx)
	_, headErr := git.Head(ctx)
	_, branchesErr := git.RemoteBranches(ctx)
	_, unmergedErr := git.Unmerged(ctx)
	_, datesErr := git.Dates(ctx)
	_, logErr := git.Log(ctx, "main", LogLimit)
	_, commitsErr := git.Commits(ctx, "main")
	_, conflictsErr := git.Conflicts(ctx, "main")
	_, mergeErr := git.MergeTree(ctx, "main")
	for name, err := range map[string]error{"remotes": remotesErr,
		"head": headErr, "branches": branchesErr, "unmerged": unmergedErr,
		"dates": datesErr, "log": logErr, "commits": commitsErr,
		"conflicts": conflictsErr, "merge": mergeErr,
		"fetch": git.Fetch(ctx)} {
		if err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
	if !strings.HasPrefix(remotesErr.Error(), "git remote: ") {
		t.Errorf("remotes refusal is %q", remotesErr)
	}
	if !errors.Is(mergeErr, errUnexpected) {
		t.Errorf("a merge outside a checkout gave %v", mergeErr)
	}
}

// TestRunnerReportsGitThatCannotStart
//
//	tests: runner.run, runner.mergeTree, runner.Remotes
//	behaviour: with no git on the path the error is the failed start, not a git refusal
//	added: 2026-12-11
//	anti-test of: TestRunnerRefusesWhereGitRefuses
func TestRunnerReportsGitThatCannotStart(t *testing.T) {
	root := repository(t)
	t.Setenv("PATH", t.TempDir())
	git := NewExec(root)
	ctx := context.Background()
	_, err := git.Remotes(ctx)
	if !errors.Is(err, exec.ErrNotFound) || strings.Contains(err.Error(),
		"git remote: ") {
		t.Errorf("remotes gave %v", err)
	}
	if clean, err := git.MergeTree(ctx, "main"); clean ||
		!errors.Is(err, exec.ErrNotFound) {
		t.Errorf("merge gave %v, %v", clean, err)
	}
}

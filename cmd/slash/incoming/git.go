// Package incoming watches a checkout's remotes for work the checkout does
// not have, and says which remote branches would merge cleanly into HEAD.
// It fetches and reads. It never pulls, merges, checks out or resets.
package incoming

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Git is the handful of git questions the watcher asks. Every method is
// one git run against the checkout; the watcher puts the time limits on
// the context.
type Git interface {
	// Remotes is the names of the checkout's remotes. It fails when the
	// directory is not a git checkout.
	Remotes(ctx context.Context) ([]string, error)
	// RemoteList is what `git remote -v` prints: every remote's name and
	// the addresses it fetches from and pushes to, one to a line.
	RemoteList(ctx context.Context) (string, error)
	// Upstream is the short name of the current branch's upstream, such
	// as origin/main. It fails when the branch has none.
	Upstream(ctx context.Context) (string, error)
	// Head is the commit HEAD names.
	Head(ctx context.Context) (string, error)
	// Fetch brings every remote's branches up to date.
	Fetch(ctx context.Context) error
	// RemoteBranches is every remote branch's short name and tip commit.
	RemoteBranches(ctx context.Context) (map[string]string, error)
	// Unmerged is the short names of the remote branches that are not
	// part of HEAD's history.
	Unmerged(ctx context.Context) ([]string, error)
	// Commits is how many commits ref has that HEAD does not.
	Commits(ctx context.Context, ref string) (int, error)
	// MergeTree is whether ref would merge into HEAD without conflict. It
	// asks for the exit status only, and git stops at the first conflict.
	MergeTree(ctx context.Context, ref string) (bool, error)
	// Conflicts is the paths that conflict in merging ref into HEAD: the
	// full merge-tree, run for one branch the person asked about.
	Conflicts(ctx context.Context, ref string) ([]string, error)
	// Log is up to limit one-line summaries of the commits ref has that
	// HEAD does not, newest first.
	Log(ctx context.Context, ref string, limit int) ([]string, error)
	// Dates is the unix time of every remote branch's tip commit.
	Dates(ctx context.Context) (map[string]int64, error)
}

// The exit numbers of git commands the watcher reads as answers.
const (
	exitYes = 0 // defined: git's number for success, and for "yes"
	exitNo  = 1 // defined: git's number for "no", and for conflicts
)

// The words of git's output the watcher takes apart.
const (
	remoteRefs  = "refs/remotes/"
	headSuffix  = "/HEAD"
	refAndTip   = 2 // defined: the fields of one for-each-ref line
	treeLine    = 1 // defined: merge-tree's first line is the tree id
	noPrompting = "GIT_TERMINAL_PROMPT=0"
)

// unrelatedWords is what git merge-tree says of two histories that share
// no commit.
const unrelatedWords = "unrelated histories"

// errUnexpected is the refusal for output git was not expected to give.
var errUnexpected = errors.New("unexpected git output")

// errUnrelated is the answer for a branch that shares no history with HEAD.
var errUnrelated = errors.New("no common history with HEAD")

// runner is git run in one checkout through os/exec, one argument list at
// a time and never through a shell.
type runner struct{ root string }

// NewExec is Git run in the checkout at root.
func NewExec(root string) Git { return runner{root: root} }

// run is git with args in the checkout: its output, its exit number, and
// an error when git could not be run at all.
func (here runner) run(ctx context.Context, args ...string) (string, int,
	error) {
	command := exec.CommandContext(ctx, "git",
		append([]string{"-C", here.root}, args...)...)
	command.Env = append(os.Environ(), noPrompting)
	var out, errs bytes.Buffer
	command.Stdout, command.Stderr = &out, &errs
	err := command.Run()
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return out.String(), exited.ExitCode(),
			fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(errs.String()))
	}
	return out.String(), exitYes, err
}

// text is the trimmed output of a git run that must succeed.
func (here runner) text(ctx context.Context, args ...string) (string,
	error) {
	out, _, err := here.run(ctx, args...)
	return strings.TrimSpace(out), err
}

// Remotes is the names `git remote` lists.
func (here runner) Remotes(ctx context.Context) ([]string, error) {
	out, err := here.text(ctx, "remote")
	return strings.Fields(out), err
}

// RemoteList is the trimmed output of `git remote -v`.
func (here runner) RemoteList(ctx context.Context) (string, error) {
	return here.text(ctx, "remote", "-v")
}

// Upstream is what the current branch's @{upstream} is.
func (here runner) Upstream(ctx context.Context) (string, error) {
	return here.text(ctx, "rev-parse", "--abbrev-ref",
		"--symbolic-full-name", "@{upstream}")
}

// Head is what `git rev-parse HEAD` says.
func (here runner) Head(ctx context.Context) (string, error) {
	return here.text(ctx, "rev-parse", "HEAD")
}

// Fetch is `git fetch --all`, which writes only what fetch writes.
func (here runner) Fetch(ctx context.Context) error {
	_, err := here.text(ctx, "fetch", "--all", "--quiet")
	return err
}

// RemoteBranches reads refs/remotes, leaving out each remote's HEAD.
func (here runner) RemoteBranches(ctx context.Context) (map[string]string,
	error) {
	out, err := here.text(ctx, "for-each-ref",
		"--format=%(refname) %(objectname)", remoteRefs)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != refAndTip {
			continue
		}
		name := strings.TrimPrefix(fields[0], remoteRefs)
		if !strings.HasSuffix(name, headSuffix) {
			found[name] = fields[1]
		}
	}
	return found, nil
}

// Unmerged is `git for-each-ref --no-merged HEAD` over refs/remotes: one
// run for every branch, however many there are.
func (here runner) Unmerged(ctx context.Context) ([]string, error) {
	out, err := here.text(ctx, "for-each-ref", "--no-merged", "HEAD",
		"--format=%(refname)", remoteRefs)
	var names []string
	for _, line := range strings.Fields(out) {
		name := strings.TrimPrefix(line, remoteRefs)
		if !strings.HasSuffix(name, headSuffix) {
			names = append(names, name)
		}
	}
	return names, err
}

// Commits is `git rev-list --count HEAD..REF`.
func (here runner) Commits(ctx context.Context, ref string) (int, error) {
	out, err := here.text(ctx, "rev-list", "--count", "HEAD.."+ref)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// mergeTree is `git merge-tree --write-tree FLAG HEAD REF`: its output,
// and whether the merge is clean. Exit 0 is clean and exit 1 is conflicts;
// anything else is an error. It touches no ref, index or file.
func (here runner) mergeTree(ctx context.Context, flag, ref string) (string,
	bool, error) {
	out, code, err := here.run(ctx, "merge-tree", "--write-tree", flag,
		"HEAD", ref)
	switch code {
	case exitNo:
		return out, false, nil
	case exitYes:
		return out, err == nil, err
	}
	if err != nil && strings.Contains(err.Error(), unrelatedWords) {
		return "", false, errUnrelated
	}
	return "", false, fmt.Errorf("%w: %v", errUnexpected, err)
}

// MergeTree is the verdict alone, from `merge-tree --quiet`: git gives no
// output and stops at the first conflict.
func (here runner) MergeTree(ctx context.Context, ref string) (bool,
	error) {
	_, clean, err := here.mergeTree(ctx, "--quiet", ref)
	return clean, err
}

// Conflicts is the paths `merge-tree --name-only` lists after the tree id.
func (here runner) Conflicts(ctx context.Context, ref string) ([]string,
	error) {
	out, _, err := here.mergeTree(ctx, "--name-only", ref)
	return conflictedPaths(out), err
}

// Log is `git log --format=%h %s -n LIMIT HEAD..REF`.
func (here runner) Log(ctx context.Context, ref string, limit int) ([]string,
	error) {
	out, err := here.text(ctx, "log", "--format=%h %s", "-n",
		strconv.Itoa(limit), "HEAD.."+ref)
	if out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), err
}

// Dates is the committer date of every remote branch's tip, from one
// for-each-ref.
func (here runner) Dates(ctx context.Context) (map[string]int64, error) {
	out, err := here.text(ctx, "for-each-ref",
		"--format=%(refname) %(committerdate:unix)", remoteRefs)
	found := map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != refAndTip {
			continue
		}
		seconds, parseErr := strconv.ParseInt(fields[1], 10, 64)
		if parseErr == nil {
			found[strings.TrimPrefix(fields[0], remoteRefs)] = seconds
		}
	}
	return found, err
}

// conflictedPaths is the file names merge-tree --name-only lists after
// the tree id.
func conflictedPaths(out string) []string {
	var paths []string
	lines := strings.Split(out, "\n")
	for _, line := range lines[min(treeLine, len(lines)):] {
		if line == "" {
			break
		}
		paths = append(paths, line)
	}
	return paths
}

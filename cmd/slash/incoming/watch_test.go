package incoming

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/slayer-engine/slash/cmd/slash/incoming/mocks"
)

// errNetwork is the failure the mocked git gives.
var errNetwork = errors.New("could not resolve host")

// today is the time every watcher in these tests believes it is.
var today = time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)

// ago is the unix time of a moment the given number of days before today.
func ago(days int) int64 { return today.AddDate(0, 0, -days).Unix() }

// watching is a Watcher over git that believes it is today.
func watching(git Git) *Watcher {
	watch := New(git)
	watch.now = func() time.Time { return today }
	return watch
}

// checkout is a mocked git with one remote, an upstream and the branches
// of after, all unmerged. The tips maps are what for-each-ref says before
// and after the fetch; dates is when each tip moved, and nil means today.
func checkout(t *testing.T, upstream string, before, after map[string]string,
	dates map[string]int64) *mocks.MockGit {
	t.Helper()
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil).
		AnyTimes()
	git.EXPECT().Upstream(gomock.Any()).Return(upstream, nil).AnyTimes()
	git.EXPECT().Head(gomock.Any()).Return("h1", nil).AnyTimes()
	calls := 0
	git.EXPECT().RemoteBranches(gomock.Any()).DoAndReturn(
		func(context.Context) (map[string]string, error) {
			calls++
			if calls == 1 {
				return before, nil
			}
			return after, nil
		}).AnyTimes()
	moved := map[string]int64{}
	var names []string
	for name := range after {
		names = append(names, name)
		moved[name] = today.Unix()
	}
	if dates != nil {
		moved = dates
	}
	git.EXPECT().Unmerged(gomock.Any()).Return(names, nil).AnyTimes()
	git.EXPECT().Dates(gomock.Any()).Return(moved, nil).AnyTimes()
	return git
}

// TestBehindCount: the upstream has three commits HEAD lacks.
func TestBehindCount(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := checkout(t, "origin/main", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/main").Return(3, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/main").Return(true, nil)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Suffix(); got != " 3 behind 1 clean to merge" {
		t.Errorf("suffix is %q", got)
	}
}

// TestStaleOnFailedFetch: a failed fetch shows the counts as stale, and
// not as current.
func TestStaleOnFailedFetch(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := checkout(t, "origin/main", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(errNetwork)
	git.EXPECT().Commits(gomock.Any(), "origin/main").Return(2, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/main").Return(true, nil)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Suffix(); !strings.HasSuffix(got, " stale") ||
		!strings.Contains(got, "2 behind") {
		t.Errorf("suffix is %q", got)
	}
	if !strings.Contains(watch.Report(false), "# stale:") {
		t.Errorf("report does not say stale:\n%s", watch.Report(false))
	}
}

// TestFetchedFineIsNotStale is the anti-test: a good fetch says nothing
// about stale, and a conflicting upstream is behind but not clean.
func TestFetchedFineIsNotStale(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := checkout(t, "origin/main", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil)
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(false, nil)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Suffix(); got != " 1 behind" {
		t.Errorf("suffix is %q", got)
	}
}

// filtered is a checkout whose branches the default listing must sort:
// the upstream and a release candidate that are old, an old topic, a fresh
// topic, and a fresh branch with no common history.
func filtered(t *testing.T) *Watcher {
	tips := map[string]string{"origin/main": "t1", "origin/rc-v2": "t2",
		"origin/old-topic": "t3", "origin/fresh": "t4", "origin/orphan": "t5"}
	git := checkout(t, "origin/main", tips, tips, map[string]int64{
		"origin/main": ago(90), "origin/rc-v2": ago(60),
		"origin/old-topic": ago(30), "origin/fresh": ago(2),
		"origin/orphan": ago(1)})
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), "origin/orphan").
		Return(false, errUnrelated)
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.Check(context.Background())
	return watch
}

// TestDefaultListingFilter: the upstream, the rc and the fresh branch are
// listed; the old topic is left out and counted, and so is the branch
// with no common history, which is counted and not listed.
func TestDefaultListingFilter(t *testing.T) {
	want := "origin/main  1 ahead  merges cleanly\n" +
		"origin/fresh  1 ahead  merges cleanly\n" +
		"origin/rc-v2  1 ahead  merges cleanly\n" +
		"# left out 2 (1 with no common history); branches older than 7 " +
		"days left out; set incoming-days in slayer's settings file or " +
		"use --all\n"
	if got := filtered(t).Report(false); got != want {
		t.Errorf("report is\n%s\nwant\n%s", got, want)
	}
}

// TestPromptCountsOnlyTheListing: the old topic merges cleanly too, but
// the prompt counts only what the default listing shows.
func TestPromptCountsOnlyTheListing(t *testing.T) {
	if got := filtered(t).Suffix(); got != " 1 behind 3 clean to merge" {
		t.Errorf("suffix is %q", got)
	}
}

// TestAllListsEverything: --all shows the old topic and the unrelated
// branch, and ends by saying how many that was.
func TestAllListsEverything(t *testing.T) {
	got := filtered(t).Report(true)
	for _, want := range []string{"origin/old-topic  1 ahead  merges cleanly\n",
		"origin/orphan  1 ahead  no common history with HEAD\n",
		"# all 5 unmerged remote branches shown\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
}

// TestDefaultListingHidesTheOldAndUnrelated is the anti-test: neither the
// old topic nor the unrelated branch is named in the default listing.
func TestDefaultListingHidesTheOldAndUnrelated(t *testing.T) {
	got := filtered(t).Report(false)
	for _, banned := range []string{"old-topic", "orphan"} {
		if strings.Contains(got, banned) {
			t.Errorf("default listing names %s:\n%s", banned, got)
		}
	}
}

// aged is a watcher with the upstream and one branch whose tip moved ten
// days ago, with the window set to days and named in where.
func aged(t *testing.T, days int, where string) *Watcher {
	tips := map[string]string{"origin/main": "t1", "origin/mid": "t2"}
	git := checkout(t, "origin/main", tips, tips, map[string]int64{
		"origin/main": ago(90), "origin/mid": ago(10)})
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.SetWindow(days, where)
	watch.Check(context.Background())
	return watch
}

// TestTheSettingChangesTheWindow: a branch ten days old is left out by a
// seven day window and listed by a fourteen day one, and the closing line
// names the days, the key and the settings file.
func TestTheSettingChangesTheWindow(t *testing.T) {
	narrow := aged(t, 7, "config/slayer/settings").Report(false)
	if strings.Contains(narrow, "origin/mid") ||
		!strings.Contains(narrow, "# left out 1 (0 with no common history); "+
			"branches older than 7 days left out; set incoming-days in "+
			"config/slayer/settings or use --all\n") {
		t.Errorf("seven days gave:\n%s", narrow)
	}
	wide := aged(t, 14, "config/slayer/settings").Report(false)
	if !strings.Contains(wide, "origin/mid  1 ahead  merges cleanly\n") ||
		!strings.Contains(wide, "older than 14 days") {
		t.Errorf("fourteen days gave:\n%s", wide)
	}
}

// TestDetailWithConflicts: one branch in full names its conflicted files
// and lists its commits to the limit, then says how many are left.
func TestDetailWithConflicts(t *testing.T) {
	tips := map[string]string{"origin/a": "t1"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/a").Return(LogLimit+5, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/a").Return(false, nil)
	git.EXPECT().Conflicts(gomock.Any(), "origin/a").
		Return([]string{"x.go", "y.go"}, nil)
	var commits []string
	for number := range LogLimit {
		commits = append(commits, fmt.Sprintf("abc%d commit %d", number,
			number))
	}
	git.EXPECT().Log(gomock.Any(), "origin/a", LogLimit).Return(commits, nil)
	watch := watching(git)
	watch.Check(context.Background())
	got := watch.Detail(context.Background(), "origin/a")
	for _, want := range []string{
		"origin/a  25 ahead  conflicts: x.go, y.go\n",
		"  abc0 commit 0\n", "  abc19 commit 19\n", "  ... and 5 more\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("detail lacks %q:\n%s", want, got)
		}
	}
}

// TestDetailCleanAsksForNoFiles is the anti-test: a branch that merges
// cleanly is not run through the full merge-tree, and a name that is not
// an unmerged branch is said so. The mock has no Conflicts expectation, so
// a call to it fails the test.
func TestDetailCleanAsksForNoFiles(t *testing.T) {
	tips := map[string]string{"origin/a": "t1"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/a").Return(1, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/a").Return(true, nil)
	git.EXPECT().Log(gomock.Any(), "origin/a", LogLimit).
		Return([]string{"abc1 one"}, nil)
	watch := watching(git)
	watch.Check(context.Background())
	want := "origin/a  1 ahead  merges cleanly\n  abc1 one\n"
	if got := watch.Detail(context.Background(), "origin/a"); got != want {
		t.Errorf("detail is %q", got)
	}
	if got := watch.Detail(context.Background(), "origin/b"); !strings.Contains(
		got, "is not a remote branch HEAD lacks") {
		t.Errorf("detail of a stranger is %q", got)
	}
}

// TestVerdictKeptUntilTheTipMoves: a second check with the same tips does
// not run merge-tree again, and one with a moved tip does.
func TestVerdictKeptUntilTheTipMoves(t *testing.T) {
	first := map[string]string{"origin/main": "t1"}
	moved := map[string]string{"origin/main": "t2"}
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil).
		AnyTimes()
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil).AnyTimes()
	git.EXPECT().Head(gomock.Any()).Return("h1", nil).AnyTimes()
	git.EXPECT().Dates(gomock.Any()).Return(nil, nil).AnyTimes()
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().Unmerged(gomock.Any()).Return([]string{"origin/main"}, nil).
		AnyTimes()
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).Times(2)
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		Times(2)
	listings := []map[string]string{first, first, first, first, moved, moved}
	git.EXPECT().RemoteBranches(gomock.Any()).DoAndReturn(
		func(context.Context) (map[string]string, error) {
			next := listings[0]
			listings = listings[1:]
			return next, nil
		}).Times(6)
	watch := watching(git)
	for range 3 {
		watch.Check(context.Background())
	}
}

// TestMergedBranchesLeftOut is the anti-test: nothing unmerged means
// nothing listed or counted.
func TestMergedBranchesLeftOut(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil)
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil)
	git.EXPECT().Head(gomock.Any()).Return("h1", nil)
	git.EXPECT().Dates(gomock.Any()).Return(nil, nil)
	git.EXPECT().RemoteBranches(gomock.Any()).Return(tips, nil).Times(2)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Unmerged(gomock.Any()).Return(nil, nil)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Suffix(); got != "" {
		t.Errorf("suffix is %q; want none", got)
	}
	if got := watch.Report(false); !strings.HasPrefix(got,
		"# left out 0 (0 with no common history)") {
		t.Errorf("report is %q", got)
	}
}

// TestNewBranchAnnouncedOnce: a branch the fetch brought is said at the
// next prompt, and not again. A branch that was already there is not said.
func TestNewBranchAnnouncedOnce(t *testing.T) {
	before := map[string]string{"origin/main": "t1"}
	after := map[string]string{"origin/main": "t1", "origin/rc-v0.2.0": "t2"}
	git := checkout(t, "origin/main", before, after, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.Check(context.Background())
	got := watch.Announce()
	want := "slash: new remote branch origin/rc-v0.2.0"
	if len(got) != 1 || got[0] != want {
		t.Errorf("announced %q; want one line %q", got, want)
	}
	if again := watch.Announce(); len(again) != 0 {
		t.Errorf("announced again: %q", again)
	}
	watch.Check(context.Background())
	if again := watch.Announce(); len(again) != 0 {
		t.Errorf("announced after the next check: %q", again)
	}
}

// TestNothingOutsideACheckout: not a git checkout, no remote and no
// upstream each leave the prompt as it was and give a reason.
func TestNothingOutsideACheckout(t *testing.T) {
	for reason, setup := range map[string]func(*mocks.MockGit){
		"not a git checkout": func(git *mocks.MockGit) {
			git.EXPECT().Remotes(gomock.Any()).Return(nil, errNetwork)
		},
		"has no remote": func(git *mocks.MockGit) {
			git.EXPECT().Remotes(gomock.Any()).Return(nil, nil)
		},
		"has no upstream": func(git *mocks.MockGit) {
			git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil)
			git.EXPECT().Upstream(gomock.Any()).Return("", errNetwork)
		},
	} {
		git := mocks.NewMockGit(gomock.NewController(t))
		setup(git)
		watch := watching(git)
		watch.Check(context.Background())
		if got := watch.Suffix(); got != "" {
			t.Errorf("%s: suffix is %q", reason, got)
		}
		if got := watch.Report(false); !strings.HasPrefix(got, "# ") ||
			!strings.Contains(got, reason) {
			t.Errorf("%s: report is %q", reason, got)
		}
	}
}

// TestBeforeTheFirstCheck: nothing extra on the prompt, and the report
// says the check has not finished.
func TestBeforeTheFirstCheck(t *testing.T) {
	watch := watching(mocks.NewMockGit(gomock.NewController(t)))
	if got := watch.Suffix(); got != "" {
		t.Errorf("suffix is %q", got)
	}
	if got := watch.Report(false); !strings.Contains(got,
		"has not finished") {
		t.Errorf("report is %q", got)
	}
}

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

// TestBehindCount
//
//	tests: Watcher.Check, Watcher.Suffix
//	behaviour: the prompt says how many commits the upstream has and that it merges cleanly
//	added: 2026-12-09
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

// TestStaleOnFailedFetch
//
//	tests: Watcher.Check, Watcher.Suffix, Watcher.Report
//	behaviour: a failed fetch marks the prompt and the report stale
//	added: 2026-12-09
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

// TestFetchedFineIsNotStale
//
//	tests: Watcher.Check, Watcher.Suffix
//	behaviour: a good fetch of a conflicting upstream says behind, and neither stale nor clean
//	added: 2026-12-09
//	anti-test of: TestStaleOnFailedFetch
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
	t.Helper()
	return filteredWithin(t, defaultDays)
}

// defaultDays is the window the listing tests use unless they say so.
const defaultDays = 7

// filteredWithin is filtered with a window of days.
func filteredWithin(t *testing.T, days int) *Watcher {
	t.Helper()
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
	watch.SetWindow(days, "slayer's settings file")
	watch.Check(context.Background())
	return watch
}

// TestDefaultListingFilter
//
//	tests: Watcher.Report, Watcher.worthListing
//	behaviour: the default listing shows the upstream, rc and fresh tips, and counts what it leaves out
//	added: 2026-12-09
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

// TestPromptCountsOnlyTheListing
//
//	tests: Watcher.Suffix, State.cleanCount
//	behaviour: the prompt counts clean merges among the listed branches only, not the old topic
//	added: 2026-12-09
func TestPromptCountsOnlyTheListing(t *testing.T) {
	if got := filtered(t).Suffix(); got != " 1 behind 3 clean to merge" {
		t.Errorf("suffix is %q", got)
	}
}

// TestAllListsEverything
//
//	tests: Watcher.Report, Watcher.closing
//	behaviour: the all listing shows the old and unrelated branches and counts them all
//	added: 2026-12-09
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

// TestDefaultListingHidesTheOldAndUnrelated
//
//	tests: Watcher.Report
//	behaviour: the default listing does not name the old topic or the unrelated branch
//	added: 2026-12-09
//	anti-test of: TestAllListsEverything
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

// TestTheSettingChangesTheWindow
//
//	tests: Watcher.SetWindow, Watcher.Report, Watcher.closing
//	behaviour: a ten day old tip is hidden by seven days and shown by fourteen, with the setting named
//	added: 2026-12-09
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

// TestDetailWithConflicts
//
//	tests: Watcher.Detail, Watcher.describe, Branch.line
//	behaviour: detail names the conflicted files, lists commits to the limit and counts the rest
//	added: 2026-12-09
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

// TestDetailCleanAsksForNoFiles
//
//	tests: Watcher.Detail, Watcher.describe
//	behaviour: a clean branch is not asked for conflicts, and a stranger's name is refused
//	added: 2026-12-09
//	anti-test of: TestDetailWithConflicts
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

// TestVerdictKeptUntilTheTipMoves
//
//	tests: Watcher.branches, Watcher.judge
//	behaviour: unchanged tips keep their verdict between checks, and a moved tip is judged again
//	added: 2026-12-09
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

// TestMergedBranchesLeftOut
//
//	tests: Watcher.Suffix, Watcher.Report, behind
//	behaviour: with nothing unmerged the prompt adds nothing and the report counts none left out
//	added: 2026-12-09
//	anti-test of: TestBehindCount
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

// TestNewBranchAnnouncedOnce
//
//	tests: Watcher.Announce, Watcher.fresh
//	behaviour: a branch the fetch brought is announced once and not again at later checks
//	added: 2026-12-09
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

// TestNothingOutsideACheckout
//
//	tests: Watcher.Check, Watcher.unavailable, Watcher.Suffix, Watcher.Report
//	behaviour: no checkout, no remote and no upstream each give a reason, not "has not finished"
//	added: 2026-12-09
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
			!strings.Contains(got, reason) ||
			strings.Contains(got, "has not finished") {
			t.Errorf("%s: report is %q", reason, got)
		}
	}
}

// TestBeforeTheFirstCheck
//
//	tests: Watcher.Suffix, Watcher.Report
//	behaviour: before any check the report says it has not finished and gives no reason
//	added: 2026-12-09
//	anti-test of: TestNothingOutsideACheckout
func TestBeforeTheFirstCheck(t *testing.T) {
	// A report that gave a default reason before the first check would
	// pass the positive, which only reads reports after a check, and fail
	// here.
	watch := watching(mocks.NewMockGit(gomock.NewController(t)))
	if got := watch.Suffix(); got != "" {
		t.Errorf("suffix is %q", got)
	}
	got := watch.Report(false)
	if !strings.Contains(got, "has not finished") {
		t.Errorf("report is %q", got)
	}
	for _, reason := range []string{"not a git checkout", "has no remote",
		"has no upstream"} {
		if strings.Contains(got, reason) {
			t.Errorf("report gives the reason %q before any check: %q",
				reason, got)
		}
	}
}

// TestFreshBranchesAreAllListed
//
//	tests: Watcher.Report, Watcher.worthListing
//	behaviour: branches whose tips are new are all listed and none is counted as left out
//	added: 2026-12-11
//	anti-test of: TestDefaultListingFilter
func TestFreshBranchesAreAllListed(t *testing.T) {
	tips := map[string]string{"origin/main": "t1", "origin/new": "t2"}
	git := checkout(t, "origin/main", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.Check(context.Background())
	got := watch.Report(false)
	if !strings.Contains(got, "origin/new  1 ahead") ||
		!strings.HasPrefix(got[strings.Index(got, "#"):],
			"# left out 0 (0 with no common history)") {
		t.Errorf("report is\n%s", got)
	}
}

// TestPromptCountsEveryCleanBranchInAWideWindow
//
//	tests: Watcher.Suffix, State.cleanCount
//	behaviour: a wide window lists the old topic too, so the prompt counts four clean merges
//	added: 2026-12-11
//	anti-test of: TestPromptCountsOnlyTheListing
func TestPromptCountsEveryCleanBranchInAWideWindow(t *testing.T) {
	const wide = 365
	if got := filteredWithin(t, wide).Suffix(); got !=
		" 1 behind 4 clean to merge" {
		t.Errorf("suffix is %q", got)
	}
}

// TestUpstreamAndReleaseCandidatesIgnoreTheWindow
//
//	tests: Watcher.worthListing, Watcher.Report
//	behaviour: an old upstream and rc are listed in a one day window while a ten day old topic is not
//	added: 2026-12-11
//	anti-test of: TestTheSettingChangesTheWindow
func TestUpstreamAndReleaseCandidatesIgnoreTheWindow(t *testing.T) {
	tips := map[string]string{"origin/main": "t1", "origin/rc-v3": "t2",
		"origin/mid": "t3"}
	git := checkout(t, "origin/main", tips, tips, map[string]int64{
		"origin/main": ago(90), "origin/rc-v3": ago(60), "origin/mid": ago(10)})
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.SetWindow(1, "config")
	watch.Check(context.Background())
	got := watch.Report(false)
	if !strings.Contains(got, "origin/main  1 ahead") ||
		!strings.Contains(got, "origin/rc-v3  1 ahead") ||
		strings.Contains(got, "origin/mid") {
		t.Errorf("report is\n%s", got)
	}
}

// TestVerdictJudgedAgainWhenHeadMoves
//
//	tests: Watcher.branches, Watcher.judge
//	behaviour: with the same tip a moved HEAD makes the branch be judged again
//	added: 2026-12-11
//	anti-test of: TestVerdictKeptUntilTheTipMoves
func TestVerdictJudgedAgainWhenHeadMoves(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil).
		AnyTimes()
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil).AnyTimes()
	heads := []string{"h1", "h2"}
	git.EXPECT().Head(gomock.Any()).DoAndReturn(
		func(context.Context) (string, error) {
			next := heads[0]
			heads = heads[1:]
			return next, nil
		}).Times(2)
	git.EXPECT().Dates(gomock.Any()).Return(nil, nil).AnyTimes()
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().RemoteBranches(gomock.Any()).Return(tips, nil).AnyTimes()
	git.EXPECT().Unmerged(gomock.Any()).Return([]string{"origin/main"}, nil).
		AnyTimes()
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).Times(2)
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		Times(2)
	watch := watching(git)
	watch.Check(context.Background())
	watch.Check(context.Background())
}

// TestBranchesThatWereThereAreNotAnnounced
//
//	tests: Watcher.Announce, Watcher.fresh
//	behaviour: when the fetch brings no new branch nothing is announced at any check
//	added: 2026-12-11
//	anti-test of: TestNewBranchAnnouncedOnce
func TestBranchesThatWereThereAreNotAnnounced(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := checkout(t, "origin/main", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	watch := watching(git)
	watch.Check(context.Background())
	watch.Check(context.Background())
	if got := watch.Announce(); len(got) != 0 {
		t.Errorf("announced %q", got)
	}
}

// TestRunChecksAgainAfterEachInterval
//
//	tests: Watcher.Run
//	behaviour: Run checks again after each interval and returns once its context has ended
//	added: 2026-12-11
func TestRunChecksAgainAfterEachInterval(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	git := mocks.NewMockGit(gomock.NewController(t))
	calls := 0
	git.EXPECT().Remotes(gomock.Any()).DoAndReturn(
		func(context.Context) ([]string, error) {
			calls++
			if calls == 2 {
				cancel()
			}
			return nil, errNetwork
		}).AnyTimes()
	watching(git).Run(ctx, time.Millisecond)
	if calls < 2 {
		t.Errorf("checked %d times; want at least 2", calls)
	}
}

// TestRunStopsAtOnceOnAnEndedContext
//
//	tests: Watcher.Run
//	behaviour: Run with a context already ended checks once and returns without waiting an interval
//	added: 2026-12-11
//	anti-test of: TestRunChecksAgainAfterEachInterval
func TestRunStopsAtOnceOnAnEndedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return(nil, errNetwork).Times(1)
	watching(git).Run(ctx, time.Hour)
}

// TestRemoteListFailingAfterTheFetchIsTheReason
//
//	tests: Watcher.Check
//	behaviour: when the remote branches cannot be read after the fetch, the report says why
//	added: 2026-12-11
func TestRemoteListFailingAfterTheFetchIsTheReason(t *testing.T) {
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil)
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().RemoteBranches(gomock.Any()).Return(nil, errNetwork).Times(2)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Report(false); got != "# "+errNetwork.Error()+"\n" {
		t.Errorf("report is %q", got)
	}
	if got := watch.Suffix(); got != "" {
		t.Errorf("suffix is %q", got)
	}
}

// TestRemoteListFailingBeforeTheFetchIsIgnored
//
//	tests: Watcher.Check
//	behaviour: when only the listing before the fetch fails, the check goes on and reports normally
//	added: 2026-12-11
//	anti-test of: TestRemoteListFailingAfterTheFetchIsTheReason
func TestRemoteListFailingBeforeTheFetchIsIgnored(t *testing.T) {
	tips := map[string]string{"origin/main": "t1"}
	git := mocks.NewMockGit(gomock.NewController(t))
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil)
	git.EXPECT().Upstream(gomock.Any()).Return("origin/main", nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	calls := 0
	git.EXPECT().RemoteBranches(gomock.Any()).DoAndReturn(
		func(context.Context) (map[string]string, error) {
			calls++
			if calls == 1 {
				return nil, errNetwork
			}
			return tips, nil
		}).Times(2)
	git.EXPECT().Head(gomock.Any()).Return("h1", nil)
	git.EXPECT().Dates(gomock.Any()).Return(nil, nil)
	git.EXPECT().Unmerged(gomock.Any()).Return(nil, nil)
	watch := watching(git)
	watch.Check(context.Background())
	if got := watch.Report(false); !strings.HasPrefix(got,
		"# left out 0 (0 with no common history)") {
		t.Errorf("report is %q", got)
	}
}

// TestAJudgeThatFailsLeavesAProblemNotAVerdict
//
//	tests: Watcher.judge, Branch.line, Watcher.Report
//	behaviour: a failed ahead count or merge test shows as no verdict with the reason
//	added: 2026-12-11
func TestAJudgeThatFailsLeavesAProblemNotAVerdict(t *testing.T) {
	tips := map[string]string{"origin/a": "t1", "origin/b": "t2"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/a").Return(0, errNetwork)
	git.EXPECT().Commits(gomock.Any(), "origin/b").Return(2, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/b").Return(false, errNetwork)
	watch := watching(git)
	watch.Check(context.Background())
	got := watch.Report(true)
	for _, want := range []string{
		"origin/a  0 ahead  no verdict: could not resolve host\n",
		"origin/b  2 ahead  no verdict: could not resolve host\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
}

// TestAnUnrelatedBranchIsNoProblem
//
//	tests: Watcher.judge, Branch.line
//	behaviour: a branch with no common history says so, and does not say no verdict
//	added: 2026-12-11
//	anti-test of: TestAJudgeThatFailsLeavesAProblemNotAVerdict
func TestAnUnrelatedBranchIsNoProblem(t *testing.T) {
	tips := map[string]string{"origin/a": "t1"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/a").Return(1, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/a").Return(false, errUnrelated)
	watch := watching(git)
	watch.Check(context.Background())
	got := watch.Report(true)
	if !strings.Contains(got, "origin/a  1 ahead  no common history with HEAD\n") ||
		strings.Contains(got, "no verdict") {
		t.Errorf("report is\n%s", got)
	}
}

// TestDetailOfAConflictWithNoNamedFilesJustSaysConflicts
//
//	tests: Watcher.describe, Branch.line
//	behaviour: a conflicting branch whose files are not named is described as conflicts alone
//	added: 2026-12-11
func TestDetailOfAConflictWithNoNamedFilesJustSaysConflicts(t *testing.T) {
	tips := map[string]string{"origin/a": "t1"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), "origin/a").Return(1, nil)
	git.EXPECT().MergeTree(gomock.Any(), "origin/a").Return(false, nil)
	git.EXPECT().Conflicts(gomock.Any(), "origin/a").Return(nil, nil)
	git.EXPECT().Log(gomock.Any(), "origin/a", LogLimit).Return(nil, nil)
	watch := watching(git)
	watch.Check(context.Background())
	want := "origin/a  1 ahead  conflicts\n  ... and 1 more\n"
	if got := watch.Detail(context.Background(), "origin/a"); got != want {
		t.Errorf("detail is %q", got)
	}
}

// TestDetailOfUnrelatedAndUnjudgedBranchesAsksForNoFiles
//
//	tests: Watcher.describe, Branch.line
//	behaviour: unrelated and unjudged branches are described without asking git for conflicts
//	added: 2026-12-11
//	anti-test of: TestDetailOfAConflictWithNoNamedFilesJustSaysConflicts
func TestDetailOfUnrelatedAndUnjudgedBranchesAsksForNoFiles(t *testing.T) {
	tips := map[string]string{"origin/a": "t1", "origin/b": "t2"}
	git := checkout(t, "origin/a", tips, tips, nil)
	git.EXPECT().Fetch(gomock.Any()).Return(nil)
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(1, nil).
		AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), "origin/a").Return(false, errUnrelated)
	git.EXPECT().MergeTree(gomock.Any(), "origin/b").Return(false, errNetwork)
	git.EXPECT().Log(gomock.Any(), gomock.Any(), LogLimit).
		Return([]string{"abc one"}, nil).Times(2)
	watch := watching(git)
	watch.Check(context.Background())
	ctx := context.Background()
	if got := watch.Detail(ctx, "origin/a"); got !=
		"origin/a  1 ahead  no common history with HEAD\n  abc one\n" {
		t.Errorf("unrelated detail is %q", got)
	}
	if got := watch.Detail(ctx, "origin/b"); got !=
		"origin/b  1 ahead  no verdict: could not resolve host\n  abc one\n" {
		t.Errorf("unjudged detail is %q", got)
	}
}

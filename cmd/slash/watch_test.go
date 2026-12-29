package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/slayer-engine/slash/cmd/slash/incoming"
	"github.com/slayer-engine/slash/cmd/slash/incoming/mocks"
)

// watched is a shell over the small checkout whose remotes a mocked git
// answers for: one upstream with two commits ahead, merging cleanly.
// checked says whether the first check has run.
func watched(t *testing.T, out *bytes.Buffer, checked bool) *shell {
	t.Helper()
	git := mocks.NewMockGit(gomock.NewController(t))
	tips := map[string]string{"origin/rc": "t1"}
	git.EXPECT().Remotes(gomock.Any()).Return([]string{"origin"}, nil).
		AnyTimes()
	git.EXPECT().Upstream(gomock.Any()).Return("origin/rc", nil).AnyTimes()
	git.EXPECT().Head(gomock.Any()).Return("h1", nil).AnyTimes()
	git.EXPECT().Fetch(gomock.Any()).Return(nil).AnyTimes()
	git.EXPECT().RemoteBranches(gomock.Any()).Return(tips, nil).AnyTimes()
	git.EXPECT().Unmerged(gomock.Any()).Return([]string{"origin/rc"}, nil).
		AnyTimes()
	git.EXPECT().Commits(gomock.Any(), gomock.Any()).Return(2, nil).AnyTimes()
	git.EXPECT().MergeTree(gomock.Any(), gomock.Any()).Return(true, nil).
		AnyTimes()
	git.EXPECT().Dates(gomock.Any()).Return(map[string]int64{}, nil).
		AnyTimes()
	git.EXPECT().Log(gomock.Any(), gomock.Any(), gomock.Any()).
		Return([]string{"c1 first commit"}, nil).AnyTimes()
	root := smallCheckout(t)
	inside, err := open(root, root, nil, out)
	if err != nil {
		t.Fatal(err)
	}
	inside.watch = incoming.New(git)
	if checked {
		inside.watch.Check(context.Background())
	}
	return inside
}

// TestIncomingInAPipe
//
//	tests: shell.incomingReport
//	behaviour: in a pipe incoming prints one line per branch and the prompt carries the counts
//	added: 2026-12-09
func TestIncomingInAPipe(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, true)
	inside.loop(context.Background(), scripted(strings.NewReader(
		"incoming | cat\n"), &out))
	for _, want := range []string{
		"slash (slayer rc-v0.1.10 2 behind 1 clean to merge) > incoming",
		"\norigin/rc  2 ahead  merges cleanly\n# left out 0 (0 with no " +
			"common history); branches older than 7 days left out; set " +
			"incoming-days in slayer's settings file or use --all\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("transcript lacks %q:\n%s", want, out.String())
		}
	}
}

// TestIncomingBeforeTheCheckEnds
//
//	tests: shell.incomingReport
//	behaviour: before the first check ends incoming says so and the prompt shows no counts
//	added: 2026-12-09
//	anti-test of: TestIncomingInAPipe
func TestIncomingBeforeTheCheckEnds(t *testing.T) {
	var out bytes.Buffer
	inside := watched(t, &out, false)
	inside.loop(context.Background(), scripted(strings.NewReader(
		"incoming\n"), &out))
	if !strings.Contains(out.String(), "has not finished yet") {
		t.Errorf("transcript is %q", out.String())
	}
	if strings.Contains(out.String(), "behind") {
		t.Errorf("the prompt shows counts before a check:\n%s", out.String())
	}
}

// TestNoWatchNothingExtra
//
//	tests: shell.incomingReport
//	behaviour: a shell with no watcher has the plain prompt and incoming says it is not watching
//	added: 2026-12-09
func TestNoWatchNothingExtra(t *testing.T) {
	root := smallCheckout(t)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.loop(context.Background(), scripted(strings.NewReader(
		"incoming\n"), &out))
	for _, want := range []string{"slash (slayer rc-v0.1.10) > incoming",
		"# the remotes are not being watched"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("transcript lacks %q:\n%s", want, out.String())
		}
	}
}

package incoming

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// CheckInterval is the time between checks of the remotes. Five minutes
// is soon enough to see a new rc while a coffee is poured, and slow enough
// that the remote is not asked more often than a person would ask it.
const CheckInterval = 5 * time.Minute

// FetchTimeout is how long one fetch may take before it counts as failed.
// A road on this machine answers at once and a slow network can take a
// while, so a minute separates a slow fetch from a stuck one.
const FetchTimeout = time.Minute

// LocalTimeout is how long any one of the checks that read only the local
// repository may take.
const LocalTimeout = 20 * time.Second

// DaysKey is the key in slayer's settings file that says how recently a
// remote branch's tip must have moved for the default listing to show it.
const DaysKey = "incoming-days"

// hoursPerDay turns the setting's days into a duration.
const hoursPerDay = 24 * time.Hour

// LogLimit is the most commits `incoming BRANCH` lists, one to a line. A
// branch with more says how many it left out.
const LogLimit = 20

// ReleasePrefix is what a release candidate's name starts with, after the
// remote's name.
const ReleasePrefix = "rc-"

// Branch is one remote branch not yet part of HEAD.
type Branch struct {
	Name      string // the remote branch, such as origin/rc-v0.1.11
	Ahead     int    // commits it has that HEAD does not
	Clean     bool   // it would merge into HEAD without conflict
	Unrelated bool   // it shares no history with HEAD
	Listed    bool   // the default listing shows it
	Problem   string // what went wrong asking, when something did
}

// State is what the last check found.
type State struct {
	Done     bool     // the first check has finished
	Reason   string   // why there is nothing to say, when there is not
	Stale    bool     // the last fetch failed, so the rest may be old
	Behind   int      // commits the upstream has that HEAD does not
	Branches []Branch // every unmerged one: the upstream first, then by name
}

// verdict is what was worked out of one branch tip against one HEAD.
type verdict struct {
	ahead     int
	clean     bool
	unrelated bool
	problem   string
}

// Watcher keeps State up to date from a Git. The state it hands out is a
// copy, and reading it never waits on a check.
type Watcher struct {
	git      Git
	now      func() time.Time
	days     int        // the recent window, in days
	where    string     // the file the window is set in, for the report
	checking sync.Mutex // held while a check runs; guards the next two
	known    map[string]string
	verdicts map[string]verdict
	mu       sync.Mutex // guards state and the announcements waiting
	state    State
	waiting  []string
}

// New is a Watcher that asks git.
func New(git Git) *Watcher {
	return &Watcher{git: git, now: time.Now, days: slayerconfig.
		DefaultIncomingDays, where: "slayer's settings file"}
}

// SetWindow sets how many days of branch tips the default listing shows,
// and the settings file that says so, which the report names. It is for
// use before the first check.
func (watch *Watcher) SetWindow(days int, where string) {
	watch.days, watch.where = days, where
}

// Run checks now and then every interval, until ctx ends.
func (watch *Watcher) Run(ctx context.Context, interval time.Duration) {
	for {
		watch.Check(ctx)
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// within is call run with its own time limit.
func within[T any](ctx context.Context, limit time.Duration,
	call func(context.Context) (T, error)) (T, error) {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return call(limited)
}

// Check is one pass: fetch, then work out what the remotes hold that HEAD
// lacks. It is run by Run; tests call it directly.
func (watch *Watcher) Check(ctx context.Context) {
	watch.checking.Lock()
	defer watch.checking.Unlock()
	upstream, reason := watch.unavailable(ctx)
	if reason != "" {
		watch.publish(State{Done: true, Reason: reason}, nil)
		return
	}
	before, _ := within(ctx, LocalTimeout, watch.git.RemoteBranches)
	_, fetchErr := within(ctx, FetchTimeout, func(c context.Context) (int,
		error) {
		return 0, watch.git.Fetch(c)
	})
	after, err := within(ctx, LocalTimeout, watch.git.RemoteBranches)
	if err != nil {
		watch.publish(State{Done: true, Reason: err.Error()}, nil)
		return
	}
	announce := watch.fresh(before, after)
	state := State{Done: true, Stale: fetchErr != nil}
	state.Branches = watch.branches(ctx, upstream, after)
	state.Behind = behind(state.Branches, upstream)
	watch.publish(state, announce)
}

// unavailable is the current upstream, and why there is nothing to watch
// when there is not: the reason is "" when there is.
func (watch *Watcher) unavailable(ctx context.Context) (string, string) {
	remotes, err := within(ctx, LocalTimeout, watch.git.Remotes)
	if err != nil {
		return "", "not a git checkout"
	}
	if len(remotes) == 0 {
		return "", "this checkout has no remote"
	}
	upstream, err := within(ctx, LocalTimeout, watch.git.Upstream)
	if err != nil {
		return "", "the current branch has no upstream"
	}
	return upstream, ""
}

// fresh is the lines for remote branches that were not there before: not
// there at the last check, or for the first check, not there before its
// fetch. It then takes after as what is known.
func (watch *Watcher) fresh(before, after map[string]string) []string {
	baseline := watch.known
	if baseline == nil {
		baseline = before
	}
	var lines []string
	for name := range after {
		if _, seen := baseline[name]; !seen {
			lines = append(lines, "slash: new remote branch "+name)
		}
	}
	sort.Strings(lines)
	watch.known = after
	return lines
}

// branches is every remote branch not part of HEAD, the upstream first.
// A verdict for a tip is kept until the tip or HEAD moves.
func (watch *Watcher) branches(ctx context.Context, upstream string,
	remote map[string]string) []Branch {
	head, _ := within(ctx, LocalTimeout, watch.git.Head)
	dates, _ := within(ctx, LocalTimeout, watch.git.Dates)
	unmerged, _ := within(ctx, LocalTimeout, watch.git.Unmerged)
	kept := map[string]verdict{}
	var found []Branch
	for _, name := range unmerged {
		key := name + " " + remote[name] + " " + head
		answer, have := watch.verdicts[key]
		if !have {
			answer = watch.judge(ctx, name)
		}
		kept[key] = answer
		found = append(found, Branch{Name: name, Ahead: answer.ahead,
			Clean: answer.clean, Unrelated: answer.unrelated,
			Problem: answer.problem, Listed: !answer.unrelated &&
				watch.worthListing(name, upstream, dates[name])})
	}
	watch.verdicts = kept
	sort.Slice(found, func(left, right int) bool {
		return order(upstream, found[left].Name, found[right].Name)
	})
	return found
}

// worthListing is whether the default listing shows a branch: the
// upstream, a release candidate, or one whose tip moved within the
// recent window.
func (watch *Watcher) worthListing(name, upstream string,
	moved int64) bool {
	_, base, _ := strings.Cut(name, "/")
	return name == upstream || strings.HasPrefix(base, ReleasePrefix) ||
		watch.now().Sub(time.Unix(moved, 0)) <= time.Duration(watch.days)*
			hoursPerDay
}

// order is whether the branch named left comes before right: the upstream
// first, the rest by name.
func order(upstream, left, right string) bool {
	if left == upstream || right == upstream {
		return left == upstream
	}
	return left < right
}

// judge asks how far ahead of HEAD a branch is and whether it would merge.
func (watch *Watcher) judge(ctx context.Context, name string) verdict {
	ahead, err := within(ctx, LocalTimeout, func(c context.Context) (int,
		error) {
		return watch.git.Commits(c, name)
	})
	if err != nil {
		return verdict{problem: err.Error()}
	}
	clean, err := within(ctx, LocalTimeout, func(c context.Context) (bool,
		error) {
		return watch.git.MergeTree(c, name)
	})
	switch {
	case errors.Is(err, errUnrelated):
		return verdict{ahead: ahead, unrelated: true}
	case err != nil:
		return verdict{ahead: ahead, problem: err.Error()}
	}
	return verdict{ahead: ahead, clean: clean}
}

// behind is how many commits the upstream has that HEAD does not: zero
// when the upstream is merged and so is not among the branches.
func behind(found []Branch, upstream string) int {
	for _, branch := range found {
		if branch.Name == upstream {
			return branch.Ahead
		}
	}
	return 0
}

// publish replaces the state and adds lines to those waiting to be said.
func (watch *Watcher) publish(state State, lines []string) {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	watch.state = state
	watch.waiting = append(watch.waiting, lines...)
}

// State is a copy of what the last check found.
func (watch *Watcher) State() State {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	copied := watch.state
	copied.Branches = append([]Branch(nil), watch.state.Branches...)
	return copied
}

// Announce is the lines about new remote branches that have not been said
// yet. Each is given once.
func (watch *Watcher) Announce() []string {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	lines := watch.waiting
	watch.waiting = nil
	return lines
}

// Suffix is what the prompt adds after the branch, with a leading space,
// or "" when there is nothing to add.
func (watch *Watcher) Suffix() string {
	state := watch.State()
	if !state.Done || state.Reason != "" {
		return ""
	}
	var words []string
	if state.Behind > 0 {
		words = append(words, fmt.Sprintf("%d behind", state.Behind))
	}
	if clean := state.cleanCount(); clean > 0 {
		words = append(words, fmt.Sprintf("%d clean to merge", clean))
	}
	if state.Stale {
		words = append(words, "stale")
	}
	if len(words) == 0 {
		return ""
	}
	return " " + strings.Join(words, " ")
}

// cleanCount is how many of the branches the default listing shows would
// merge without conflict.
func (state State) cleanCount() int {
	count := 0
	for _, branch := range state.Branches {
		if branch.Listed && branch.Clean {
			count++
		}
	}
	return count
}

// Report is the text of the incoming command, one remote branch to a
// line: the default listing, or every unmerged branch when all is set. It
// ends with a line saying how many it left out. When there is nothing to
// list it gives the reason.
func (watch *Watcher) Report(all bool) string {
	state := watch.State()
	switch {
	case !state.Done:
		return "# the first check of the remotes has not finished yet\n"
	case state.Reason != "":
		return "# " + state.Reason + "\n"
	}
	var out strings.Builder
	if state.Stale {
		out.WriteString("# stale: the last fetch failed or timed out\n")
	}
	left, unrelated := 0, 0
	for _, branch := range state.Branches {
		switch {
		case branch.Listed || all:
			out.WriteString(branch.line(nil) + "\n")
		case branch.Unrelated:
			unrelated++
			left++
		default:
			left++
		}
	}
	out.WriteString(watch.closing(all, len(state.Branches), left, unrelated))
	return out.String()
}

// closing is the last line of the report. It always says how many were
// left out and how to see them.
func (watch *Watcher) closing(all bool, total, left, unrelated int) string {
	if all {
		return fmt.Sprintf("# all %d unmerged remote branches shown\n", total)
	}
	return fmt.Sprintf("# left out %d (%d with no common history); branches "+
		"older than %d days left out; set %s in %s or use --all\n", left,
		unrelated, watch.days, DaysKey, watch.where)
}

// Detail is one branch in full: its summary line, the files that conflict
// when it does, and the commits it has that HEAD lacks, at most LogLimit
// of them with a count of the rest.
func (watch *Watcher) Detail(ctx context.Context, name string) string {
	for _, branch := range watch.State().Branches {
		if branch.Name == name {
			return watch.describe(ctx, branch)
		}
	}
	return "# " + name + " is not a remote branch HEAD lacks\n"
}

// describe is the full text of Detail for a branch that is there.
func (watch *Watcher) describe(ctx context.Context, branch Branch) string {
	var files []string
	if !branch.Clean && !branch.Unrelated && branch.Problem == "" {
		files, _ = within(ctx, LocalTimeout, func(c context.Context) ([]string,
			error) {
			return watch.git.Conflicts(c, branch.Name)
		})
	}
	commits, _ := within(ctx, LocalTimeout, func(c context.Context) ([]string,
		error) {
		return watch.git.Log(c, branch.Name, LogLimit)
	})
	out := branch.line(files) + "\n"
	for _, commit := range commits {
		out += "  " + commit + "\n"
	}
	if rest := branch.Ahead - len(commits); rest > 0 {
		out += fmt.Sprintf("  ... and %d more\n", rest)
	}
	return out
}

// line is the branch as one line of the report, with the conflicted files
// when they are known.
func (branch Branch) line(files []string) string {
	head := fmt.Sprintf("%s  %d ahead  ", branch.Name, branch.Ahead)
	switch {
	case branch.Unrelated:
		return head + "no common history with HEAD"
	case branch.Problem != "":
		return head + "no verdict: " + branch.Problem
	case branch.Clean:
		return head + "merges cleanly"
	case len(files) == 0:
		return head + "conflicts"
	}
	return head + "conflicts: " + strings.Join(files, ", ")
}

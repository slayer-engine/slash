package main

import (
	"context"
	"fmt"

	"mvdan.cc/sh/v3/interp"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/cmd/slash/incoming"
)

// incomingCommand is the command that lists what the remotes hold.
const incomingCommand = "incoming"

// window is how far back incoming lists branch tips, and the settings
// file that says so.
type window struct {
	days  int
	where string
}

// windowSetting reads incoming-days from slayer's settings file, which
// puzzlemouth's config reads and refuses when it is wrong.
func windowSetting() (window, error) {
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return window{}, err
	}
	where, err := slayerconfig.Path()
	return window{days: settings.IncomingDays, where: where}, err
}

// watchRemotes starts the background check of the checkout's remotes,
// which runs until ctx ends. The prompt and the incoming command read
// what it has found so far and never wait on it.
func (inside *shell) watchRemotes(ctx context.Context, setting window) {
	inside.watch = incoming.New(incoming.NewExec(inside.root))
	inside.watch.SetWindow(setting.days, setting.where)
	go inside.watch.Run(ctx, incoming.CheckInterval)
}

// remoteNote is what the prompt adds after the branch: the commits behind,
// the branches that merge cleanly, and whether those are stale. It is ""
// when nothing is watched or there is nothing to say.
func (inside *shell) remoteNote() string {
	if inside.watch == nil {
		return ""
	}
	return inside.watch.Suffix()
}

// announce says, once, the remote branches that appeared since the last
// prompt, as status lines.
func (inside *shell) announce() {
	if inside.watch == nil {
		return
	}
	for _, line := range announcement(inside.watch.Announce()) {
		inside.status(line)
	}
}

// announcement is the lines to say for the watcher's lines about new
// remote branches: one line stays as it is, and several become one that
// says how many, with incoming to list them. incoming --all lists every
// branch, the ones whose tips are old too.
func announcement(lines []string) []string {
	if len(lines) <= 1 {
		return lines
	}
	return []string{fmt.Sprintf(manyBranches, len(lines))}
}

// manyBranches is the one line said for several new remote branches.
const manyBranches = "slash: %d new remote branches; incoming lists them"

// allFlag is the argument of incoming that lifts the default filter.
const allFlag = "--all"

// incomingReport prints the remote branches HEAD lacks, to the command's
// own stdout so that it works in a pipe: the default listing, every
// branch for --all, or one branch in full when it is named.
func (inside *shell) incomingReport(ctx context.Context,
	here interp.HandlerContext, args []string) error {
	if len(args) > 1 {
		return fail(here, "usage: incoming [--all | BRANCH]")
	}
	if inside.watch == nil {
		fmt.Fprintln(here.Stdout, "# the remotes are not being watched")
		return nil
	}
	switch {
	case len(args) == 0:
		fmt.Fprint(here.Stdout, inside.watch.Report(false))
	case args[0] == allFlag:
		fmt.Fprint(here.Stdout, inside.watch.Report(true))
	default:
		fmt.Fprint(here.Stdout, inside.watch.Detail(ctx, args[0]))
	}
	return nil
}

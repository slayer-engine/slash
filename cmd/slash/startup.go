package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/slash/cmd/slash/incoming"
)

// startup reports local Git configuration before the watcher can fetch.
// Keep the prompt responsive if Git or the filesystem is slow.
func (inside *shell) startup(ctx context.Context) {
	inside.status("Checkout  " + safeRashText(inside.root, false))
	for _, line := range startupRemotes(ctx, inside.git, inside.startupBudget) {
		inside.status(line)
	}
}

// startupBudget is how long startup may spend asking git before it
// reports what it has. A shell sets its own, so a test gives a short one.
const startupBudget = time.Second

// startupRemotes reports remote destinations and upstream status, from
// the answers git gives within budget.
func startupRemotes(ctx context.Context, git incoming.Git,
	budget time.Duration) []string {
	ctx, stop := context.WithTimeout(ctx, budget)
	defer stop()

	raw, err := git.RemoteList(ctx)
	if err != nil {
		return []string{"Git remotes unavailable. Incoming can report why."}
	}
	lines := remoteLines(raw)
	if len(lines) == 0 {
		return []string{"Git remotes  none"}
	}
	upstream, err := git.Upstream(ctx)
	switch {
	case ctx.Err() != nil:
		return append(lines, "Incoming  upstream check timed out")
	case err != nil:
		return append(lines, "Incoming  paused until the branch has an upstream")
	default:
		return append(lines, fmt.Sprintf("Incoming  %s · background fetch every %g minutes",
			safeRashText(upstream, false), incoming.CheckInterval.Minutes()))
	}
}

type remoteDestinations struct {
	fetch []string
	push  []string
}

// remoteLines groups the destinations Git reports, including distinct push
// URLs. Matching fetch and push URLs get one line.
func remoteLines(raw string) []string {
	var names []string
	remotes := make(map[string]*remoteDestinations)
	for _, row := range strings.Split(raw, "\n") {
		name, destination, ok := strings.Cut(row, "\t")
		if !ok {
			continue
		}
		end := strings.LastIndex(destination, " (")
		if end < 0 {
			continue
		}
		direction := destination[end+2:]
		if direction != "fetch)" && direction != "push)" {
			continue
		}
		found := remotes[name]
		if found == nil {
			found = &remoteDestinations{}
			names = append(names, name)
			remotes[name] = found
		}
		target := safeRashText(remoteDisplay(destination[:end]), false)
		if direction == "fetch)" {
			found.fetch = append(found.fetch, target)
		} else {
			found.push = append(found.push, target)
		}
	}
	var lines []string
	for _, name := range names {
		remote := remotes[name]
		label := "Remote " + safeRashText(name, false)
		if slices.Equal(remote.fetch, remote.push) {
			lines = append(lines, label+"  "+strings.Join(remote.fetch, ", "))
			continue
		}
		if len(remote.fetch) != 0 {
			lines = append(lines, label+" fetch  "+strings.Join(remote.fetch, ", "))
		}
		if len(remote.push) != 0 {
			lines = append(lines, label+" push  "+strings.Join(remote.push, ", "))
		}
	}
	return lines
}

// remoteDisplay keeps credentials and helper arguments out of the banner.
// Git's SCP form is host:path or user@host:path.
func remoteDisplay(destination string) string {
	if strings.Contains(destination, "://") {
		remote, err := url.Parse(destination)
		if err != nil {
			return "remote (address hidden)"
		}
		switch remote.Scheme {
		case "file":
			if remote.Host == "" || strings.EqualFold(remote.Host, "localhost") {
				return "local · " + remote.Path
			}
		case "http", "https", "ssh", "git":
			if remote.Hostname() != "" {
				return remoteHost(remote.Hostname()) + " · " + remote.Scheme + "://" +
					remote.Host + remote.EscapedPath()
			}
		}
		return "remote (address hidden)"
	}
	host, path, separated := strings.Cut(destination, ":")
	if separated && !strings.Contains(host, "/") {
		if strings.HasPrefix(path, ":") {
			return "remote helper (address hidden)"
		}
		if _, after, hasUser := strings.Cut(host, "@"); hasUser {
			host = after
		}
		path, _, _ = strings.Cut(path, "?")
		path, _, _ = strings.Cut(path, "#")
		return remoteHost(host) + " · " + host + ":" + path
	}
	return "local · " + destination
}

// remoteHost labels GitHub hosts and other network destinations.
func remoteHost(host string) string {
	if strings.EqualFold(host, "github.com") || strings.EqualFold(host, "ssh.github.com") {
		return "GitHub"
	}
	return "network"
}

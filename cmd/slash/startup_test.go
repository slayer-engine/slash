package main

import (
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRemoteStartupShowsLocalAndGitHubWithoutCredentials
//
//	tests: remoteLines
//	behaviour: remote lines name local and GitHub destinations and keep credentials and options out
//	added: 2026-12-09
func TestRemoteStartupShowsLocalAndGitHubWithoutCredentials(t *testing.T) {
	const host = "github.com"
	const path = "janearc/slayer.git"
	push := url.URL{
		Scheme:   "https",
		User:     url.UserPassword("person", "password"),
		Host:     host,
		Path:     "/" + path,
		RawQuery: "token=secret",
	}
	ssh := "git@" + host + ":" + path
	raw := "origin\t/local/my road.git (fetch)\n" +
		"origin\t" + push.String() + " (push)\n" +
		"release\t" + ssh + " (fetch)\n" +
		"release\t" + ssh + " (push)\n" +
		"helper\text::helper-with-secret-options (fetch)"
	lines := strings.Join(remoteLines(raw), "\n")
	wants(t, lines, "Remote origin fetch  local · /local/my road.git",
		"Remote origin push  GitHub · https://github.com/janearc/slayer.git",
		"Remote release  GitHub · github.com:janearc/slayer.git",
		"Remote helper fetch  remote helper (address hidden)")
	for _, hidden := range []string{"person", "password", "token", "secret", "git@"} {
		if strings.Contains(lines, hidden) {
			t.Fatalf("startup exposed %q in %q", hidden, lines)
		}
	}
}

// TestSlashStartupPrintsCheckoutAndRemotesOnlyAtTheTerminal
//
//	tests: shell.startup
//	behaviour: at a terminal startup names the checkout and remotes, and a script transcript has none
//	added: 2026-12-09
func TestSlashStartupPrintsCheckoutAndRemotesOnlyAtTheTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	root := smallCheckout(t)
	push := url.URL{Scheme: "https", User: url.User("git"), Host: "github.com", Path: "/janearc/slayer.git"}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"remote", "add", "origin", root + "/local road.git"},
		{"remote", "set-url", "--push", "origin", push.String()},
	} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	term := inTerminal(t, root, "shell")
	text := term.readUntil(t, "slash (slayer")
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	wants(t, text, "Checkout  "+resolved, "Remote origin fetch  local · "+root,
		"Remote origin push  GitHub · https://github.com/janearc/slayer.git",
		"Incoming  paused until the branch has an upstream")
	term.finish(t, "exit\r")
	if got := session(t, root, "echo ready\n"); strings.Contains(got, "Remote origin") {
		t.Fatalf("startup diagnostics changed the script output: %s", got)
	}
}

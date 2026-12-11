package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Provider spellings are public. Session hosts and IDs remain private.
var (
	privateSession = regexp.MustCompile(`(?i)claude[.]ai|session[_][0-9][a-z0-9]{7}`)
	webAddress     = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"'\x60\\|,;()\[\]{}]+`)
)

// TestHostedProviderSweepKeepsSessionChecks covers every Game sessions
// exception in this repository. It reports only the file, never the match.
func TestHostedProviderSweepKeepsSessionChecks(t *testing.T) {
	root := filepath.Join("..", "..")
	allowed, err := os.ReadFile(filepath.Join(root, ".game5", "sweep", "allow.game"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, line := range strings.Split(string(allowed), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "allow" || !slices.Contains(fields[2:], "sessions") {
			continue
		}
		file := fields[1]
		if !filepath.IsLocal(file) {
			t.Fatalf("sweep exception must name a local file: %s", file)
		}
		raw, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if providerSession(string(raw)) {
			t.Errorf("private provider session reference in %s", file)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no session exception was checked")
	}
}

// TestHostedProviderSweepRefusesSessionLinks preserves checks for both
// known session forms, shadow provider hosts and amended API endpoints.
func TestHostedProviderSweepRefusesSessionLinks(t *testing.T) {
	for _, one := range []struct {
		label, text string
		blocked     bool
	}{
		{"public label", "Choose Anthropic for Messages.", false},
		{"public endpoint", "https://api.Anthropic.com/v1/messages", false},
		{"client docs", "https://platform.claude.com/docs/en/api/messages/create", false},
		{"session host", "https://claude.Ai/code/example", true},
		{"raw session", fmt.Sprintf("session_%dabcdef9", 1), true},
		{"console session", "https://console.Anthropic.com/session/example", true},
		{"api query", "https://api.Anthropic.com/v1/messages?session=example", true},
		{"api fragment", "https://api.Anthropic.com/v1/messages#example", true},
		{"api port", "https://api.Anthropic.com:8443/v1/messages", true},
		{"api user information", "https://@api.Anthropic.com/v1/messages", true},
		{"shadow provider", "https://api.Anthropic.com.example.test/v1/messages", true},
		{"cleartext route", "http://api.Anthropic.com/v1/messages", true},
	} {
		if got := providerSession(one.text); got != one.blocked {
			t.Errorf("%s flagged %t, want %t", one.label, got, one.blocked)
		}
	}
}

// providerSession accepts official API references and checks the file's
// personal session IDs and every other Anthropic address.
func providerSession(raw string) bool {
	if privateSession.MatchString(raw) {
		return true
	}
	provider := strings.ToLower("Anthropic")
	for _, link := range webAddress.FindAllString(raw, -1) {
		if !strings.Contains(strings.ToLower(link), provider) {
			continue
		}
		address, err := url.Parse(link)
		if err != nil || !publicMessagesAPI(address) {
			return true
		}
	}
	return false
}

// publicMessagesAPI accepts the credential-free public TLS endpoint.
func publicMessagesAPI(address *url.URL) bool {
	return strings.EqualFold(address.Scheme, "https") &&
		strings.EqualFold(address.Host, "api.Anthropic.com") &&
		address.EscapedPath() == "/v1/messages" && address.User == nil &&
		address.Fragment == "" && address.RawQuery == "" && !address.ForceQuery
}

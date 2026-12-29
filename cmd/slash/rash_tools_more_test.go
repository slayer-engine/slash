package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolSettings writes a settings file of these lines and points
// SLAYER_CONFIG at it for the test.
func toolSettings(t *testing.T, lines string) {
	t.Helper()
	settings := filepath.Join(t.TempDir(), "slayer-config")
	if err := os.WriteFile(settings, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
}

// TestToolsWithNoServerNamedListsTheConfiguredOnes
//
//	tests: takeToolCommand, runToolCommand
//	behaviour: tools with no server name lists the configured servers by name
//	added: 2026-12-11
func TestToolsWithNoServerNamedListsTheConfiguredOnes(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tools")
	if err != nil || out != "probe\n" {
		t.Errorf("%q, %v", out, err)
	}
}

// TestToolsWithNoServerConfiguredSaysHowToAddOne
//
//	tests: takeToolCommand, runToolCommand
//	behaviour: with no server configured tools says so and names the setting to add
//	added: 2026-12-11
//	anti-test of: TestToolsWithNoServerNamedListsTheConfiguredOnes
func TestToolsWithNoServerConfiguredSaysHowToAddOne(t *testing.T) {
	// A lister that prints nothing when there is nothing passes the
	// positive and fails this.
	toolSettings(t, "")
	out, err := tooled(t, "tools")
	if err != nil || !strings.Contains(out, "No MCP servers configured") {
		t.Errorf("%q, %v", out, err)
	}
}

// TestAnUnknownServerAndRefusedSettingsAreErrors
//
//	tests: takeToolCommand, runToolCommand
//	behaviour: a server that is not configured, and settings that are refused, are errors
//	added: 2026-12-11
func TestAnUnknownServerAndRefusedSettingsAreErrors(t *testing.T) {
	toolServer(t, 0)
	if _, err := tooled(t, "tools nonesuch"); err == nil ||
		!strings.Contains(err.Error(), `unknown MCP server "nonesuch"`) {
		t.Errorf("unknown server: %v", err)
	}
	toolSettings(t, "rash-checkpoint relative/manifest.yaml\n")
	if _, err := tooled(t, "tools"); err == nil {
		t.Error("settings that were refused gave no error")
	}
}

// TestTheToolsCommandRefusesWordsItDoesNotTake
//
//	tests: takeToolCommand, runToolCommand
//	behaviour: tool with no name and tools with extra words are refused with the usage line
//	added: 2026-12-11
//	anti-test of: TestAnUnknownServerAndRefusedSettingsAreErrors
func TestTheToolsCommandRefusesWordsItDoesNotTake(t *testing.T) {
	// A command that looks up the server before checking its words passes
	// the positive and says the server is unknown here.
	toolServer(t, 0)
	for _, line := range []string{"tool probe", "tools probe echo extra"} {
		if _, err := tooled(t, line); err == nil ||
			!strings.Contains(err.Error(), "usage: tools") {
			t.Errorf("%q: %v", line, err)
		}
	}
}

// TestACallToAToolTheServerLacksIsRefusedByTheServer
//
//	tests: takeToolCommand, runServerToolCommand
//	behaviour: calling a tool the server does not have gives the server's refusal
//	added: 2026-12-11
func TestACallToAToolTheServerLacksIsRefusedByTheServer(t *testing.T) {
	toolServer(t, 0)
	if _, err := tooled(t, "tool probe nonesuch {}"); err == nil {
		t.Error("a call to a tool that is not there succeeded")
	}
}

// TestACallWithNoArgumentsSendsAnEmptyObject
//
//	tests: takeToolCommand, runServerToolCommand
//	behaviour: a tool called with no arguments is sent an empty object and answers
//	added: 2026-12-11
//	anti-test of: TestACallToAToolTheServerLacksIsRefusedByTheServer
func TestACallWithNoArgumentsSendsAnEmptyObject(t *testing.T) {
	// A caller that sends no arguments at all passes the positive and is
	// refused by the server's argument check here.
	toolServer(t, 0)
	out, err := tooled(t, "tool probe echo")
	if err != nil || out != toolTestEchoed+"\n" {
		t.Errorf("%q, %v", out, err)
	}
}

// TestATooLongReplyIsStoppedAtTheTextLimit
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a reply past the text limit drops the blocks after it and is marked truncated
//	added: 2026-12-11
func TestATooLongReplyIsStoppedAtTheTextLimit(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tool probe long")
	if err != nil || strings.Contains(out, "dropped") ||
		!strings.Contains(out, "[truncated]") {
		t.Errorf("%d bytes, %v", len(out), err)
	}
}

// TestAReplyOfSeveralBlocksIsJoinedInOrder
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a reply of two short text blocks prints both, one to a line, in order
//	added: 2026-12-11
//	anti-test of: TestATooLongReplyIsStoppedAtTheTextLimit
func TestAReplyOfSeveralBlocksIsJoinedInOrder(t *testing.T) {
	// A printer that stops after the first block passes the positive and
	// drops the second here.
	toolServer(t, 0)
	out, err := tooled(t, "tool probe pair")
	if err != nil || out != "first\nsecond\n" {
		t.Errorf("%q, %v", out, err)
	}
}

// TestARedirectFromTheServerIsNotFollowed
//
//	tests: takeToolCommand, toolTransport
//	behaviour: a server that redirects is not followed and the connection is refused
//	added: 2026-12-11
func TestARedirectFromTheServerIsNotFollowed(t *testing.T) {
	followed := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		followed = true
	}))
	t.Cleanup(elsewhere.Close)
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)
	toolSettings(t, "rash-mcp-server probe "+redirecting.URL+"\n")
	_, err := tooled(t, "tools probe")
	if err == nil || !strings.Contains(err.Error(), "connect to MCP server") || followed {
		t.Errorf("followed %v: %v", followed, err)
	}
}

// TestAServerOverSSEIsReachedWhenTheSettingSaysSo
//
//	tests: takeToolCommand, toolTransport
//	behaviour: a server configured for sse is listed over server-sent events
//	added: 2026-12-11
//	anti-test of: TestARedirectFromTheServerIsNotFollowed
func TestAServerOverSSEIsReachedWhenTheSettingSaysSo(t *testing.T) {
	// A transport that is always the streamable one passes the positive,
	// which never connects, and fails against this server.
	server := mcp.NewServer(&mcp.Implementation{Name: "probe", Version: "1"}, nil)
	addResultTools(server)
	web := httptest.NewServer(mcp.NewSSEHandler(
		func(*http.Request) *mcp.Server { return server }, nil))
	t.Cleanup(web.Close)
	toolSettings(t, "rash-mcp-server probe "+web.URL+" sse\n")
	out, err := tooled(t, "tools probe")
	if err != nil || !strings.Contains(out, "echo") {
		t.Errorf("%q, %v", out, err)
	}
}

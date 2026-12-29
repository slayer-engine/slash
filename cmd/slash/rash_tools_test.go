package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The sizes the tool tests use.
const (
	toolListLimit    = 100                 // the tools a listing shows, as the code says
	toolTestAccented = "é"                 // chosen: a two-byte rune, to be cut between bytes
	toolTestRunes    = rashToolTextLimit   // chosen: enough two-byte runes to pass the limit
	toolTestEchoed   = "hello from a tool" // chosen: any text
)

// echoInput is what the echo tool takes.
type echoInput struct {
	Text string `json:"text,omitempty" jsonschema:"the text to echo"`
}

// structuredOutput is what the structured tool gives.
type structuredOutput struct {
	Answer int `json:"answer"`
}

// toolServer is a running MCP server of count generated tools, and the
// tools the result tests call. It writes SLAYER_CONFIG to name it "probe".
func toolServer(t *testing.T, generated int) {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "probe", Version: "1"}, nil)
	for number := range generated {
		mcp.AddTool(server, &mcp.Tool{Name: fmt.Sprintf("tool%03d", number),
			Description: "a generated tool"},
			func(context.Context, *mcp.CallToolRequest, echoInput) (*mcp.CallToolResult, any, error) {
				return &mcp.CallToolResult{}, nil, nil
			})
	}
	if generated == 0 {
		addResultTools(server)
	}
	web := httptest.NewServer(mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(web.Close)
	settings := filepath.Join(t.TempDir(), "slayer-config")
	line := "rash-mcp-server probe " + web.URL + "\n"
	if err := os.WriteFile(settings, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
}

// textResult is a tool result of one text block.
func textResult(text string, failed bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: failed,
		Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// addResultTools gives the server the tools that answer in each way.
func addResultTools(server *mcp.Server) {
	kinds := map[string]func() (*mcp.CallToolResult, any, error){
		"echo": func() (*mcp.CallToolResult, any, error) {
			return textResult(toolTestEchoed, false), nil, nil
		},
		"long": func() (*mcp.CallToolResult, any, error) {
			text := strings.Repeat("x", rashToolTextLimit+1)
			return &mcp.CallToolResult{Content: []mcp.Content{
				&mcp.TextContent{Text: text}, &mcp.TextContent{Text: "dropped"}}}, nil, nil
		},
		"pair": func() (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{
				&mcp.TextContent{Text: "first"}, &mcp.TextContent{Text: "second"}}}, nil, nil
		},
		"structured": func() (*mcp.CallToolResult, any, error) {
			return nil, structuredOutput{Answer: 42}, nil
		},
		"silent": func() (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		},
		"broken": func() (*mcp.CallToolResult, any, error) {
			return textResult("it broke", true), nil, nil
		},
		"mute": func() (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{IsError: true}, nil, nil
		},
	}
	for name, answer := range kinds {
		mcp.AddTool(server, &mcp.Tool{Name: name, Description: "the " + name + " tool"},
			func(context.Context, *mcp.CallToolRequest, echoInput) (*mcp.CallToolResult, any, error) {
				return answer()
			})
	}
}

// tooled runs one line of the tools command and gives its output and error.
func tooled(t *testing.T, line string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	handled, err := takeToolCommand(t.Context(), &out, line)
	if !handled {
		t.Fatalf("%q was not taken as a tool command", line)
	}
	return out.String(), err
}

// TestAToolListingNamesEachToolWithItsDescription
//
//	tests: takeToolCommand, printMCPTools
//	behaviour: the tools command lists each of a server's tools with its description
//	added: 2026-12-11
func TestAToolListingNamesEachToolWithItsDescription(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tools probe")
	if err != nil {
		t.Fatal(err)
	}
	wants(t, out, "echo the echo tool", "structured the structured tool")
}

// TestAServerWithNoToolsSaysSo
//
//	tests: takeToolCommand, printMCPTools
//	behaviour: a server that has no tools is listed as having reported none
//	added: 2026-12-11
//	anti-test of: TestAToolListingNamesEachToolWithItsDescription
func TestAServerWithNoToolsSaysSo(t *testing.T) {
	// A lister that prints nothing for an empty server passes the
	// positive and fails this.
	server := mcp.NewServer(&mcp.Implementation{Name: "empty", Version: "1"}, nil)
	web := httptest.NewServer(mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(web.Close)
	settings := filepath.Join(t.TempDir(), "slayer-config")
	if err := os.WriteFile(settings, []byte("rash-mcp-server probe "+web.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
	out, err := tooled(t, "tools probe")
	if err != nil || !strings.Contains(out, "The server reported no tools.") {
		t.Errorf("%q, %v", out, err)
	}
}

// TestAListOfManyToolsIsCutAtTheLimit
//
//	tests: takeToolCommand, printMCPTools
//	behaviour: a server with more than a hundred tools lists a hundred and says it stopped
//	added: 2026-12-11
func TestAListOfManyToolsIsCutAtTheLimit(t *testing.T) {
	toolServer(t, toolListLimit+1)
	out, err := tooled(t, "tools probe")
	if err != nil || !strings.Contains(out, "Showing the first 100 tools") ||
		strings.Count(out, "a generated tool") != toolListLimit {
		t.Errorf("%d lines, %v", strings.Count(out, "\n"), err)
	}
}

// TestAListOfExactlyTheLimitIsNotCut
//
//	tests: takeToolCommand, printMCPTools
//	behaviour: a server with exactly a hundred tools is listed whole but for the notice
//	added: 2026-12-11
//	anti-test of: TestAListOfManyToolsIsCutAtTheLimit
func TestAListOfExactlyTheLimitIsNotCut(t *testing.T) {
	// A lister that cuts at ninety-nine passes the positive's count of a
	// hundred only if it prints the notice; it prints one tool fewer here.
	toolServer(t, toolListLimit)
	out, err := tooled(t, "tools probe")
	if err != nil || strings.Count(out, "a generated tool") != toolListLimit {
		t.Errorf("%d lines, %v", strings.Count(out, "\n"), err)
	}
}

// TestANamedToolPrintsItsDescriptionAndSchema
//
//	tests: takeToolCommand, printMCPTools, printMCPJSON
//	behaviour: tools with a tool name prints that tool's description and input schema
//	added: 2026-12-11
func TestANamedToolPrintsItsDescriptionAndSchema(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tools probe echo")
	if err != nil {
		t.Fatal(err)
	}
	wants(t, out, "the echo tool", `"text"`, "the text to echo")
}

// TestANameThatIsNoToolIsRefused
//
//	tests: takeToolCommand, printMCPTools
//	behaviour: tools with a name the server does not have is refused by name
//	added: 2026-12-11
//	anti-test of: TestANamedToolPrintsItsDescriptionAndSchema
func TestANameThatIsNoToolIsRefused(t *testing.T) {
	// A lister that prints nothing for an unknown name passes the
	// positive and fails this.
	toolServer(t, 0)
	_, err := tooled(t, "tools probe nonesuch")
	if err == nil || !strings.Contains(err.Error(), `no MCP tool named "nonesuch"`) {
		t.Errorf("got %v", err)
	}
}

// TestAStructuredResultIsPrintedAsJSON
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a tool that gives structured output has it printed as indented JSON
//	added: 2026-12-11
func TestAStructuredResultIsPrintedAsJSON(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tool probe structured {}")
	if err != nil || !strings.Contains(out, `"answer": 42`) {
		t.Errorf("%q, %v", out, err)
	}
}

// TestATextResultIsPrintedWithoutItsFinalNewline
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a tool that gives text has it printed once with the trailing blank line trimmed
//	added: 2026-12-11
//	anti-test of: TestAStructuredResultIsPrintedAsJSON
func TestATextResultIsPrintedWithoutItsFinalNewline(t *testing.T) {
	// A printer that always prints JSON passes the positive and quotes
	// the text here.
	toolServer(t, 0)
	out, err := tooled(t, "tool probe echo")
	if err != nil || out != toolTestEchoed+"\n" {
		t.Errorf("%q, %v", out, err)
	}
}

// TestAToolThatReturnsNothingSaysSo
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a tool that returns no text and no structure is said to have returned none
//	added: 2026-12-11
func TestAToolThatReturnsNothingSaysSo(t *testing.T) {
	toolServer(t, 0)
	out, err := tooled(t, "tool probe silent")
	if err != nil || !strings.Contains(out, "returned no text or structured output") {
		t.Errorf("%q, %v", out, err)
	}
}

// TestAToolWithAnErrorIsAnErrorWithItsText
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a tool that reports an error with text gives that text in the error
//	added: 2026-12-11
//	anti-test of: TestAToolThatReturnsNothingSaysSo
func TestAToolWithAnErrorIsAnErrorWithItsText(t *testing.T) {
	// A printer that treats every empty result as fine passes the
	// positive and returns no error here.
	toolServer(t, 0)
	_, err := tooled(t, "tool probe broken")
	if err == nil || !strings.Contains(err.Error(), "MCP tool error: it broke") {
		t.Errorf("got %v", err)
	}
}

// TestAToolErrorWithNoTextStillSaysItFailed
//
//	tests: takeToolCommand, printMCPResult
//	behaviour: a tool that reports an error with no text gives a plain error
//	added: 2026-12-11
func TestAToolErrorWithNoTextStillSaysItFailed(t *testing.T) {
	toolServer(t, 0)
	_, err := tooled(t, "tool probe mute")
	if err == nil || !strings.Contains(err.Error(), "the MCP tool reported an error") {
		t.Errorf("got %v", err)
	}
}

// TestAToolArgumentThatIsNotAnObjectIsRefusedBeforeConnecting
//
//	tests: takeToolCommand, runServerToolCommand
//	behaviour: arguments that are not a JSON object are refused and no server is asked
//	added: 2026-12-11
//	anti-test of: TestAToolErrorWithNoTextStillSaysItFailed
func TestAToolArgumentThatIsNotAnObjectIsRefusedBeforeConnecting(t *testing.T) {
	// A runner that connects first passes the positive and reports a
	// connection error here, since no server is named in the settings.
	toolServer(t, 0)
	_, err := tooled(t, "tool probe echo [1]")
	if err == nil || !strings.Contains(err.Error(), "must be a JSON object") {
		t.Errorf("got %v", err)
	}
}

// TestARequestToTheConfiguredOriginIsSent
//
//	tests: mcpOrigin.RoundTrip
//	behaviour: a request to the configured origin is passed to the direct transport
//	added: 2026-12-11
func TestARequestToTheConfiguredOriginIsSent(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(web.Close)
	endpoint, err := url.Parse(web.URL)
	if err != nil {
		t.Fatal(err)
	}
	origin := mcpOrigin{endpoint, &http.Transport{}}
	asked, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, web.URL, nil)
	reply, err := origin.RoundTrip(asked)
	if err != nil || reply.StatusCode != http.StatusNoContent {
		t.Fatalf("%v, %v", reply, err)
	}
	_ = reply.Body.Close()
	origin.CloseIdleConnections()
}

// TestARequestToAnotherOriginIsRefused
//
//	tests: mcpOrigin.RoundTrip
//	behaviour: a request to another host, or with credentials in its address, is refused unsent
//	added: 2026-12-11
//	anti-test of: TestARequestToTheConfiguredOriginIsSent
func TestARequestToAnotherOriginIsRefused(t *testing.T) {
	// A transport that sends whatever it is given passes the positive
	// and sends these.
	endpoint, _ := url.Parse("http://127.0.0.1:9")
	origin := mcpOrigin{endpoint, &http.Transport{}}
	for _, address := range []string{"http://203.0.113.1:9/", "https://127.0.0.1:9/",
		"http://user:pass@127.0.0.1:9/"} {
		asked, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		if reply, err := origin.RoundTrip(asked); err == nil || reply != nil {
			t.Errorf("%s was sent", address)
		}
	}
}

// TestAToolErrorIsPrintedAndTheLineIsTaken
//
//	tests: reportToolCommand
//	behaviour: a tool line that fails prints its error and is taken
//	added: 2026-12-11
func TestAToolErrorIsPrintedAndTheLineIsTaken(t *testing.T) {
	var out bytes.Buffer
	if !reportToolCommand(t.Context(), &out, painter{}, "tool") ||
		!strings.Contains(out.String(), "usage: tools") {
		t.Errorf("%q", out.String())
	}
}

// TestALineThatIsNotAToolCommandIsLeftAlone
//
//	tests: reportToolCommand
//	behaviour: a line that is not a tool command is not taken and prints nothing
//	added: 2026-12-11
//	anti-test of: TestAToolErrorIsPrintedAndTheLineIsTaken
func TestALineThatIsNotAToolCommandIsLeftAlone(t *testing.T) {
	// A reporter that takes every line passes the positive and takes this.
	var out bytes.Buffer
	if reportToolCommand(t.Context(), &out, painter{}, "add two balls") || out.Len() != 0 {
		t.Errorf("%q", out.String())
	}
}

// TestShortToolTextIsPassedThrough
//
//	tests: safeToolText
//	behaviour: text within the limit is returned as the safe text of it
//	added: 2026-12-11
func TestShortToolTextIsPassedThrough(t *testing.T) {
	if got := safeToolText("plain text", false); got != "plain text" {
		t.Errorf("got %q", got)
	}
}

// TestLongToolTextIsCutAtARuneAndMarked
//
//	tests: safeToolText
//	behaviour: text over the limit is cut on a rune boundary and marked as truncated
//	added: 2026-12-11
//	anti-test of: TestShortToolTextIsPassedThrough
func TestLongToolTextIsCutAtARuneAndMarked(t *testing.T) {
	// A cutter that slices at the byte limit passes the positive and
	// leaves half a rune here.
	text := "a" + strings.Repeat(toolTestAccented, toolTestRunes)
	got := safeToolText(text, false)
	if !strings.HasSuffix(got, " [truncated]") || !utf8.ValidString(got) ||
		len(got) >= len(text) {
		t.Errorf("%d bytes, valid %v", len(got), utf8.ValidString(got))
	}
}

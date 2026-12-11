package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/slayer-engine/scrith/slayerconfig"
)

const (
	rashToolsHelp     = "Type tools to list MCP servers or tools SERVER to list its tools."
	rashToolUsage     = "usage: tools [SERVER [NAME]] or tool SERVER NAME [JSON_OBJECT]"
	rashToolTimeout   = 30 * time.Second
	rashToolTextLimit = 12_000
	rashToolListLimit = 100
)

// takeToolCommand recognizes explicit MCP requests before model routing.
func takeToolCommand(ctx context.Context, out io.Writer, line string) (bool, error) {
	command, rest := toolWord(line)
	if command != "tools" && command != "tool" {
		return false, nil
	}
	return true, runToolCommand(ctx, out, command, rest)
}

// toolWord splits off the first word and keeps the rest of the input.
func toolWord(line string) (string, string) {
	line = strings.TrimSpace(line)
	if split := strings.IndexFunc(line, unicode.IsSpace); split >= 0 {
		return line[:split], strings.TrimSpace(line[split:])
	}
	return line, ""
}

// runToolCommand lists configured servers or selects one by name.
func runToolCommand(ctx context.Context, out io.Writer, command, rest string) error {
	server, rest := toolWord(rest)
	name, raw := toolWord(rest)
	if (command == "tool" && name == "") || (command == "tools" && raw != "") {
		return errors.New(rashToolUsage)
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return err
	}
	if server == "" {
		if len(settings.RashMCPServers) == 0 {
			fmt.Fprintln(out, "No MCP servers configured. Add rash-mcp-server NAME URL to Slayer's config.")
		}
		for _, entry := range settings.RashMCPServers {
			fmt.Fprintln(out, entry.Name)
		}
		return nil
	}
	for _, entry := range settings.RashMCPServers {
		if entry.Name == server {
			return runServerToolCommand(ctx, out, entry, command, name, raw)
		}
	}
	return fmt.Errorf("unknown MCP server %q. Type tools to see configured servers", server)
}

// runServerToolCommand opens a session to inspect or call a tool.
func runServerToolCommand(ctx context.Context, out io.Writer, server slayerconfig.MCPServer,
	command, name, raw string) error {
	if command == "tool" {
		if raw == "" {
			raw = "{}"
		}
		if raw[0] != '{' || !json.Valid([]byte(raw)) {
			return errors.New("tool arguments must be a JSON object")
		}
	}
	timeout := rashToolTimeout
	if command == "tool" {
		timeout = mcpTestTimeout + 10*time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "Rash"}, nil)
	transport, closeIdle := toolTransport(server)
	defer closeIdle()
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return fmt.Errorf("connect to MCP server %q: %w", server.Name, err)
	}
	defer session.Close()
	if command == "tools" {
		return printMCPTools(ctx, out, session, name)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: name, Arguments: json.RawMessage(raw),
	})
	if err != nil {
		return err
	}
	return printMCPResult(out, result)
}

// mcpOrigin keeps all protocol requests, including SSE message posts, at the
// configured local origin. Its transport uses a direct connection.
type mcpOrigin struct {
	endpoint *url.URL
	direct   *http.Transport
}

// RoundTrip sends requests only to the configured origin.
func (origin mcpOrigin) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != origin.endpoint.Scheme ||
		request.URL.Host != origin.endpoint.Host || request.URL.User != nil {
		return nil, errors.New("MCP request left the configured server origin")
	}
	return origin.direct.RoundTrip(request)
}

// CloseIdleConnections releases unused connections to the server.
func (origin mcpOrigin) CloseIdleConnections() { origin.direct.CloseIdleConnections() }

// toolTransport selects the server protocol and confines it to its origin.
func toolTransport(server slayerconfig.MCPServer) (mcp.Transport, func()) {
	endpoint, _ := url.Parse(server.URL) // validated by slayerconfig
	httpClient := &http.Client{Transport: mcpOrigin{endpoint, &http.Transport{}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if server.Transport == "sse" {
		return &mcp.SSEClientTransport{Endpoint: server.URL, HTTPClient: httpClient}, httpClient.CloseIdleConnections
	}
	return &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: httpClient,
		DisableStandaloneSSE: true, MaxRetries: -1}, httpClient.CloseIdleConnections
}

// printMCPTools lists tools or prints the schema of one named tool.
func printMCPTools(ctx context.Context, out io.Writer, session *mcp.ClientSession, name string) error {
	count := 0
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return err
		}
		if name == "" {
			fmt.Fprintln(out, safeToolText(tool.Name, false), safeToolText(tool.Description, false))
			count++
			if count == rashToolListLimit {
				fmt.Fprintln(out, "Showing the first 100 tools. Inspect another tool by name.")
				return nil
			}
		} else if tool.Name == name {
			fmt.Fprintln(out, safeToolText(tool.Description, true))
			return printMCPJSON(out, tool.InputSchema)
		}
	}
	if name != "" {
		return fmt.Errorf("no MCP tool named %q", name)
	}
	if count == 0 {
		fmt.Fprintln(out, "The server reported no tools.")
	}
	return nil
}

// printMCPJSON prints an indented value with terminal-safe text.
func printMCPJSON(out io.Writer, value any) error {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, safeToolText(string(body), true))
	return err
}

// printMCPResult shows structured output or collects text from the reply.
func printMCPResult(out io.Writer, result *mcp.CallToolResult) error {
	if result.StructuredContent != nil && !result.IsError {
		return printMCPJSON(out, result.StructuredContent)
	}
	var reply strings.Builder
	for _, item := range result.Content {
		if reply.Len() >= rashToolTextLimit {
			break
		}
		if text, ok := item.(*mcp.TextContent); ok {
			fmt.Fprintln(&reply, safeToolText(text.Text, true))
		}
	}
	if result.IsError {
		if reply.Len() == 0 {
			return errors.New("the MCP tool reported an error")
		}
		return fmt.Errorf("MCP tool error: %s", strings.TrimSpace(safeToolText(reply.String(), true)))
	}
	if reply.Len() == 0 {
		fmt.Fprintln(out, "The MCP tool returned no text or structured output.")
		return nil
	}
	fmt.Fprintln(out, strings.TrimSuffix(safeToolText(reply.String(), true), "\n"))
	return nil
}

// safeToolText bounds terminal output without splitting a UTF-8 rune.
func safeToolText(text string, multiline bool) string {
	if len(text) <= rashToolTextLimit {
		return safeRashText(text, multiline)
	}
	end := rashToolTextLimit
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return safeRashText(text[:end], multiline) + " [truncated]"
}

// reportToolCommand handles explicit tool requests and prints any error.
func reportToolCommand(ctx context.Context, out io.Writer, look painter, line string) bool {
	handled, err := takeToolCommand(ctx, out, line)
	if err != nil {
		fmt.Fprintln(out, look.rashSpan(roleError, safeToolText(err.Error(), true)))
	}
	return handled
}

package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestSlashStartsAndStopsTaxaAndCodeMCP
//
//	tests: shell.openMCP
//	behaviour: at a terminal slash serves taxa and code tools over loopback and stops serving on exit
//	added: 2026-12-09
func TestSlashStartsAndStopsTaxaAndCodeMCP(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "undocumented/code.go", "package undocumented\nfunc Doubled(n int) int { return n * 2 }\n")
	put(t, root, "undocumented/code_test.go", "package undocumented\nimport \"testing\"\nfunc TestDoubled(t *testing.T) { if Doubled(2) != 4 { t.Fail() } }\n")
	fakeGame := filepath.Join(root, "game")
	if err := os.WriteFile(fakeGame, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\nprintf '=== RUN   TestDoubled\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("NO_COLOR", "1")
	terminal := inTerminal(t, root, "shell")
	text := terminal.readUntil(t, "slash (slayer")
	url := regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+/mcp`).FindString(text)
	if url == "" {
		t.Fatalf("no MCP URL in %s", text)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "https://example.invalid")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin request returned %d, want %d", response.StatusCode, http.StatusForbidden)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "startup test"}, nil)
	connection, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: url, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	for _, check := range []struct {
		name, want string
		args       map[string]string
	}{
		{"taxa_search", "orca", map[string]string{"term": "orca"}},
		{"code_packages", "undocumented", map[string]string{"filter": "undocumented"}},
		{"code_symbols", "Doubled", map[string]string{"package": "undocumented"}},
		{"code_tests", "TestDoubled", map[string]string{"package": "undocumented"}},
		{"code_test", `"ok":true`, map[string]string{"package": "undocumented", "target": "TestDoubled"}},
	} {
		result, err := connection.CallTool(t.Context(), &mcp.CallToolParams{Name: check.name, Arguments: check.args})
		if err != nil || result.IsError {
			t.Fatalf("%s: result %v, error %v", check.name, result, err)
		}
		content, ok := result.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(content.Text, check.want) {
			t.Fatalf("%s: missing %q in %v", check.name, check.want, result.Content)
		}
	}
	terminal.finish(t, "exit\r")
	address := strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/mcp")
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("MCP listener survived Slash exit")
	}
}

// TestSlashMCPOff
//
//	tests: shell.openMCP
//	behaviour: the address off opens no listener and gives a stop function that does nothing
//	added: 2026-12-09
func TestSlashMCPOff(t *testing.T) {
	inside := &shell{out: io.Discard}
	stop, err := inside.openMCP(t.Context(), "off")
	if err != nil {
		t.Fatal(err)
	}
	stop()
}

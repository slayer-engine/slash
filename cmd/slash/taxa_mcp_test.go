package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestRashCallsTaxaOverMCP
//
//	tests: newTaxaMCP, takeToolCommand
//	behaviour: rash lists, searches, inspects and places taxa over streamable HTTP
//	added: 2026-12-09
func TestRashCallsTaxaOverMCP(t *testing.T) {
	catalog := newTaxaMCP()
	server := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return catalog
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(server.Close)
	settings := filepath.Join(t.TempDir(), "slayer-config")
	if err := os.WriteFile(settings, []byte("rash-mcp-server taxa "+server.URL+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)

	const orca = "taxa/vertebrates/mammals/whales/orca"
	for _, test := range []struct {
		line, want string
	}{
		{"tools", "taxa\n"},
		{"tools taxa", "taxa_inspect"},
		{"tools taxa taxa_search", `"term"`},
		{`tool taxa taxa_search {"term":"ORCA"}`, orca},
		{`tool taxa taxa_inspect {"path":"` + orca + `"}`, "spy-hop"},
		{`tool taxa taxa_place {"path":"` + orca + `","seed":"7","options":{"pose":"spy-hop"}}`, "seed: 7"},
	} {
		var out bytes.Buffer
		handled, err := takeToolCommand(t.Context(), &out, test.line)
		if !handled || err != nil || !strings.Contains(out.String(), test.want) {
			t.Errorf("%q: handled %v, err %v, output %q", test.line, handled, err, out.String())
		}
	}
	for _, command := range []string{
		`tool taxa taxa_search []`,
		`tool missing taxa_search {"term":"orca"}`,
		`tool taxa taxa_inspect {"path":"../../orca"}`,
		`tool taxa taxa_place {"path":"` + orca + `","options":{"pose":"unknown-pose"}}`,
	} {
		var out bytes.Buffer
		if handled, err := takeToolCommand(t.Context(), &out, command); !handled || err == nil {
			t.Errorf("accepted %q: handled %v, err %v", command, handled, err)
		}
	}
	if handled, err := takeToolCommand(t.Context(), &bytes.Buffer{}, "Add an orca."); handled || err != nil {
		t.Fatalf("scene brief reached MCP: handled %v, err %v", handled, err)
	}
}

// TestRashCallsMCPOverSSE
//
//	tests: newTaxaMCP, takeToolCommand
//	behaviour: rash reaches the taxa server over server-sent events when told to
//	added: 2026-12-09
func TestRashCallsMCPOverSSE(t *testing.T) {
	catalog := newTaxaMCP()
	server := httptest.NewServer(mcp.NewSSEHandler(func(*http.Request) *mcp.Server {
		return catalog
	}, nil))
	t.Cleanup(server.Close)
	settings := filepath.Join(t.TempDir(), "slayer-config")
	if err := os.WriteFile(settings, []byte("rash-mcp-server taxa "+server.URL+" sse\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
	var out bytes.Buffer
	handled, err := takeToolCommand(t.Context(), &out, `tool taxa taxa_search {"term":"orca"}`)
	if !handled || err != nil || !strings.Contains(out.String(), "taxa/vertebrates/mammals/whales/orca") {
		t.Fatalf("SSE call: handled %v, err %v, output %q", handled, err, out.String())
	}
}

func Example_taxaMCP() {
	showWorkflow("taxa-mcp", "--help")
	// Output:
	// slash taxa-mcp [ARGS]: serve Taxa over MCP
	// the same as slash --taxa-mcp
	//   --listen VALUE    loopback host and port for HTTP
	//
	// Expose the Taxa catalog and constructor parameters as
	// MCP tools. Run without options for stdio, or pass --listen 127.0.0.1:8765
	// to serve Streamable HTTP at /mcp. See doc/slash-mcp.md.
}

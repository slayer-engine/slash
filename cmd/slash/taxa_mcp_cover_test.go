package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// taxaOrcaPath is the catalogue path of the whale package's orca.
const taxaOrcaPath = "taxa/vertebrates/mammals/whales/orca"

// taxaSettings writes a settings file with these lines and points
// SLAYER_CONFIG at it for the test.
func taxaSettings(t *testing.T, lines string) {
	t.Helper()
	settings := filepath.Join(t.TempDir(), "slayer-config")
	if err := os.WriteFile(settings, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAYER_CONFIG", settings)
}

// taxaCatalogue is the paths of the embedded catalogue, in order.
func taxaCatalogue() []string {
	return newTaxaView("", nil).matchingPaths("",
		func(string) bool { return true })
}

// taxaServe runs slash taxa-mcp over these arguments until the test stops
// it, and gives the receipt it writes and how to stop it and learn its
// status.
func taxaServe(t *testing.T, args ...string) (*taxaReceipt, func() int) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	receipt := &taxaReceipt{}
	status := make(chan int, 1)
	go func() {
		made := toolFor(workflow{ctx: ctx, stderr: receipt})
		status <- made.RunWith(args, strings.NewReader(""), io.Discard, receipt)
	}()
	return receipt, func() int {
		stop()
		return <-status
	}
}

// TestRashRefusesAToolServerThatIsNotConfigured
//
//	tests: takeToolCommand
//	behaviour: a tool call to a server the settings do not name is refused
//	added: 2026-12-11
//	anti-test of: TestRashCallsTaxaOverMCP
func TestRashRefusesAToolServerThatIsNotConfigured(t *testing.T) {
	taxaSettings(t, "")
	var out bytes.Buffer
	handled, err := takeToolCommand(t.Context(), &out,
		`tool taxa taxa_search {"term":"orca"}`)
	if !handled || err == nil {
		t.Errorf("handled %v, err %v", handled, err)
	}
	if _, err := takeToolCommand(t.Context(), &out, "tools"); err != nil ||
		!strings.Contains(out.String(), "No MCP servers configured") {
		t.Errorf("tools gave %v, %q", err, out.String())
	}
}

// TestRashRefusesSSEFromAStreamableOnlyServer
//
//	tests: takeToolCommand, newTaxaMCP
//	behaviour: a server set down as sse that only speaks streamable HTTP is refused
//	added: 2026-12-11
//	anti-test of: TestRashCallsMCPOverSSE
func TestRashRefusesSSEFromAStreamableOnlyServer(t *testing.T) {
	catalog := newTaxaMCP()
	server := httptest.NewServer(mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return catalog },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(server.Close)
	taxaSettings(t, "rash-mcp-server taxa "+server.URL+" sse\n")
	ctx, stop := context.WithTimeout(t.Context(), taxaPatience)
	defer stop()
	var out bytes.Buffer
	handled, err := takeToolCommand(ctx, &out,
		`tool taxa taxa_search {"term":"orca"}`)
	if !handled || err == nil {
		t.Errorf("handled %v, err %v, output %q", handled, err, out.String())
	}
}

// TestTaxaMCPServesStreamableHTTPOnALoopbackPort
//
//	tests: workflow.taxaMCP, serveTaxaMCP, startSlashMCP
//	behaviour: taxa-mcp --listen serves the catalogue over HTTP until it is stopped
//	added: 2026-12-11
func TestTaxaMCPServesStreamableHTTPOnALoopbackPort(t *testing.T) {
	receipt, stop := taxaServe(t, "taxa-mcp", "--listen", "127.0.0.1:0")
	deadline := time.Now().Add(taxaPatience)
	var url string
	for url == "" && time.Now().Before(deadline) {
		_, url, _ = strings.Cut(receipt.String(), "listening at ")
		url = strings.TrimSpace(url)
		time.Sleep(10 * time.Millisecond) // chosen: a short poll of the receipt
	}
	taxaSettings(t, "rash-mcp-server taxa "+url+"\n")
	var out bytes.Buffer
	handled, err := takeToolCommand(t.Context(), &out,
		`tool taxa taxa_search {"term":"orca"}`)
	if !handled || err != nil || !strings.Contains(out.String(), taxaOrcaPath) {
		t.Errorf("handled %v, err %v, output %q", handled, err, out.String())
	}
	if status := stop(); status != 0 {
		t.Errorf("taxa-mcp ended with %d: %s", status, receipt.String())
	}
}

// TestTaxaMCPRefusesWhatIsNotALoopbackAddress
//
//	tests: workflow.taxaMCP, loopbackListen, startSlashMCP
//	behaviour: taxa-mcp refuses extra words, a host off this machine, and a busy port
//	added: 2026-12-11
//	anti-test of: TestTaxaMCPServesStreamableHTTPOnALoopbackPort
func TestTaxaMCPRefusesWhatIsNotALoopbackAddress(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { busy.Close() })
	for name, args := range map[string][]string{
		"extra word": {"taxa-mcp", "extra"},
		"far host":   {"taxa-mcp", "--listen", "example.invalid:80"},
		"busy port":  {"taxa-mcp", "--listen", busy.Addr().String()},
	} {
		_, stop := taxaServe(t, args...)
		if status := stop(); status == 0 {
			t.Errorf("%s: taxa-mcp was accepted", name)
		}
	}
}

// TestTaxaMCPServesOverStandardInput
//
//	tests: workflow.taxaMCP, taxaMCPOutput.Close
//	behaviour: taxa-mcp with no address answers a client on its input until the input ends
//	added: 2026-12-11
func TestTaxaMCPServesOverStandardInput(t *testing.T) {
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize",` +
		`"params":{"protocolVersion":"2025-06-18","capabilities":{},` +
		`"clientInfo":{"name":"test","version":"0"}}}` + "\n"
	for _, wrapped := range []bool{true, false} {
		input, writer := io.Pipe()
		var reading io.Reader = input
		if !wrapped {
			reading = struct{ io.Reader }{input}
		}
		out, errs := &taxaReceipt{}, &taxaReceipt{}
		status := make(chan int, 1)
		go func() {
			made := toolFor(workflow{ctx: t.Context(), stderr: errs})
			status <- made.RunWith([]string{"taxa-mcp"}, reading, out, errs)
		}()
		writer.Write([]byte(initialize))
		deadline := time.Now().Add(taxaPatience)
		for !strings.Contains(out.String(), "Slayer Taxa") &&
			time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond) // chosen: a short poll of the output
		}
		writer.Close()
		if got := <-status; got != 0 ||
			!strings.Contains(out.String(), "Slayer Taxa") {
			t.Errorf("status %d, output %q, errors %q", got, out.String(),
				errs.String())
		}
	}
}

// TestTaxaMCPEndsAtOnceWhenItsInputIsEmpty
//
//	tests: workflow.taxaMCP
//	behaviour: taxa-mcp with an input that holds nothing answers nothing and ends well
//	added: 2026-12-11
//	anti-test of: TestTaxaMCPServesOverStandardInput
func TestTaxaMCPEndsAtOnceWhenItsInputIsEmpty(t *testing.T) {
	var out, errs bytes.Buffer
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	status := made.RunWith([]string{"taxa-mcp"}, strings.NewReader(""), &out,
		&errs)
	if status != 0 || out.Len() != 0 {
		t.Errorf("status %d, output %q, errors %q", status, out.String(),
			errs.String())
	}
}

// TestTaxaMCPSearchMatchesPathsWithoutCase
//
//	tests: searchTaxaMCP
//	behaviour: a term matches catalogue paths whatever its case or the spaces around it
//	added: 2026-12-11
func TestTaxaMCPSearchMatchesPathsWithoutCase(t *testing.T) {
	got, err := searchTaxaMCP(taxaCatalogue(), "  ORCA ")
	if err != nil || len(got.Paths) == 0 {
		t.Fatalf("search gave %v, %v", got, err)
	}
	if got, _ := searchTaxaMCP(taxaCatalogue(), "no-such-kind-anywhere"); len(got.Paths) != 0 {
		t.Errorf("an unknown term found %v", got.Paths)
	}
}

// TestTaxaMCPSearchRefusesABlankTerm
//
//	tests: searchTaxaMCP
//	behaviour: a term of nothing but spaces is refused
//	added: 2026-12-11
//	anti-test of: TestTaxaMCPSearchMatchesPathsWithoutCase
func TestTaxaMCPSearchRefusesABlankTerm(t *testing.T) {
	if _, err := searchTaxaMCP(taxaCatalogue(), "   "); err == nil {
		t.Error("a blank term was accepted")
	}
}

// TestTaxaMCPPlaceWritesASet
//
//	tests: placeTaxaMCP, findTaxaMCP
//	behaviour: a path, a seed and an option give a stanza that carries them
//	added: 2026-12-11
func TestTaxaMCPPlaceWritesASet(t *testing.T) {
	got, err := placeTaxaMCP(taxaCatalogue(), taxaPlaceQuery{Path: taxaOrcaPath,
		Seed: "7", Options: map[string]string{"pose": "swim"}})
	if err != nil || !strings.Contains(got.YAML, "seed: 7") ||
		!strings.Contains(got.YAML, "pose: swim") {
		t.Errorf("place gave %q, %v", got.YAML, err)
	}
}

// TestTaxaMCPPlaceRefusesASeedInOptionsAndAnUnknownPath
//
//	tests: placeTaxaMCP, findTaxaMCP
//	behaviour: a seed among the options and a path that is no constructor are refused
//	added: 2026-12-11
//	anti-test of: TestTaxaMCPPlaceWritesASet
func TestTaxaMCPPlaceRefusesASeedInOptionsAndAnUnknownPath(t *testing.T) {
	paths := taxaCatalogue()
	if _, err := placeTaxaMCP(paths, taxaPlaceQuery{Path: taxaOrcaPath,
		Options: map[string]string{"seed": "7"}}); err == nil {
		t.Error("a seed among the options was accepted")
	}
	if _, err := placeTaxaMCP(paths, taxaPlaceQuery{Path: "taxa/none"}); err == nil {
		t.Error("an unknown path was accepted")
	}
}

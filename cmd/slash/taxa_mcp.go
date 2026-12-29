package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/set"
)

const taxaMCPPage = `Expose the Taxa catalog and constructor parameters as
MCP tools. Run without options for stdio, or pass --listen 127.0.0.1:8765
to serve Streamable HTTP at /mcp. See doc/slash-mcp.md.`

// declareTaxaMCP registers the standalone catalogue server.
func declareTaxaMCP(tool *pzm.Tool, work workflow) {
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.NoOne, verb.Light)
	tool.Verb("taxa-mcp", verb.NoShort, "serve Taxa over MCP", taxaMCPPage,
		"Example_taxaMCP", facts, work.taxaMCP,
		pzm.Value("listen", verb.NoShort, "loopback host and port for HTTP"))
}

type taxaMCPOutput struct{ io.Writer }

// Close leaves the shell's output stream available after MCP exits.
func (taxaMCPOutput) Close() error { return nil }

// taxaMCP selects stdio or the requested loopback HTTP transport.
func (work workflow) taxaMCP(call pzm.Call) error {
	if len(call.Args()) != 0 {
		return errors.New("usage: slash taxa-mcp [--listen HOST:PORT]")
	}
	address := call.Value("listen")
	if address != "" {
		if err := loopbackListen(address); err != nil {
			return err
		}
	}
	server := newTaxaMCP()
	if address != "" {
		return serveTaxaMCP(work.ctx, work.stderr, server, address)
	}
	input, ok := call.In().(io.ReadCloser)
	if !ok {
		input = io.NopCloser(call.In())
	}
	return server.Run(work.ctx, &mcp.IOTransport{Reader: input, Writer: taxaMCPOutput{call.Out()}})
}

const mcpTestTimeout = 5 * time.Minute

type slashMCPHTTP struct {
	addr   net.Addr
	server *http.Server
	done   chan struct{}
	err    error
}

// loopbackListen checks the address before a local MCP server binds it.
func loopbackListen(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port == "" || !slayerconfig.LoopbackHost(host) {
		return errors.New("the MCP listener needs a loopback host and port")
	}
	return nil
}

// listenMCP binds the address the MCP server listens on. Only a test
// replaces it, to give a listener that fails.
var listenMCP = func(ctx context.Context, address string) (net.Listener, error) {
	return new(net.ListenConfig).Listen(ctx, "tcp", address)
}

// startSlashMCP serves the catalogue on a listener owned by the caller.
func startSlashMCP(ctx context.Context, catalog *mcp.Server, address string) (*slashMCPHTTP, error) {
	listener, err := listenMCP(ctx, address)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return catalog
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	protection := http.NewCrossOriginProtection()
	mux.Handle("/mcp", protection.Handler(handler))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: mcpTestTimeout + 15*time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	running := &slashMCPHTTP{addr: listener.Addr(), server: server, done: make(chan struct{})}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			running.err = err
		}
		close(running.done)
	}()
	return running, nil
}

// url gives clients the bound address, including an assigned port.
func (running *slashMCPHTTP) url() string {
	return "http://" + running.addr.String() + "/mcp"
}

// close stops the listener and waits for its serving goroutine.
func (running *slashMCPHTTP) close() {
	_ = running.server.Close()
	<-running.done
}

// serveTaxaMCP reports the endpoint and serves until cancellation or failure.
func serveTaxaMCP(ctx context.Context, receipt io.Writer, catalog *mcp.Server, address string) error {
	running, err := startSlashMCP(ctx, catalog, address)
	if err != nil {
		return err
	}
	defer running.close()
	fmt.Fprintln(receipt, "Taxa MCP listening at", running.url())
	select {
	case <-ctx.Done():
		return nil
	case <-running.done:
		return running.err
	}
}

type taxaQuery struct {
	Term string `json:"term" jsonschema:"Constructor name or part of a taxon path"`
}

type taxaMatches struct {
	Paths []string `json:"paths"`
}

type taxaInspectQuery struct {
	Path string `json:"path" jsonschema:"The full constructor path returned by taxa_search"`
}

type taxaPlaceQuery struct {
	Path    string            `json:"path" jsonschema:"The full constructor path returned by taxa_search"`
	Seed    string            `json:"seed,omitempty" jsonschema:"The seed, written as an integer string"`
	Options map[string]string `json:"options,omitempty" jsonschema:"Constructor option names and values, as strings"`
}

type taxaPlacement struct {
	YAML string `json:"yaml"`
}

type taxaInspection struct {
	Path       string          `json:"path"`
	Parameters []taxaParameter `json:"parameters"`
}

type taxaParameter struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Default string `json:"default"`
	Range   string `json:"range"`
}

// newTaxaMCP uses the registered kinds and constructor definitions. Those
// are embedded in Slash, so a packaged server needs no source checkout.
func newTaxaMCP() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "Slayer Taxa", Version: build}, nil)
	registerTaxaMCP(server)
	return server
}

// registerTaxaMCP exposes catalogue lookup and recipe generation.
func registerTaxaMCP(server *mcp.Server) {
	catalog := newTaxaView("", newManufactoryLookup("", nil))
	paths := catalog.matchingPaths("", func(string) bool { return true })
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{Name: "taxa_search", Annotations: readOnly,
		Description: "Find animal and plant constructors by name or taxon path."},
		func(_ context.Context, _ *mcp.CallToolRequest, query taxaQuery) (*mcp.CallToolResult, taxaMatches, error) {
			matches, err := searchTaxaMCP(paths, query.Term)
			return nil, matches, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "taxa_inspect", Annotations: readOnly,
		Description: "Read a Taxa constructor's parameters, defaults and allowed values."},
		func(_ context.Context, _ *mcp.CallToolRequest, query taxaInspectQuery) (*mcp.CallToolResult, taxaInspection, error) {
			info, err := inspectTaxaMCP(paths, query.Path)
			return nil, info, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "taxa_place", Annotations: readOnly,
		Description: "Generate a validated Slayer set in YAML for one constructor."},
		func(_ context.Context, _ *mcp.CallToolRequest, query taxaPlaceQuery) (*mcp.CallToolResult, taxaPlacement, error) {
			placement, err := placeTaxaMCP(paths, query)
			return nil, placement, err
		})
}

// searchTaxaMCP finds catalogue paths containing the supplied term.
func searchTaxaMCP(paths []string, term string) (taxaMatches, error) {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return taxaMatches{}, errors.New("enter a constructor name or part of a taxon path")
	}
	matches := make([]string, 0)
	for _, candidate := range paths {
		if strings.Contains(strings.ToLower(candidate), term) {
			matches = append(matches, candidate)
		}
	}
	return taxaMatches{Paths: matches}, nil
}

// inspectTaxaMCP describes the inputs accepted by a catalogue member.
func inspectTaxaMCP(paths []string, target string) (taxaInspection, error) {
	canonical, constructor, err := findTaxaMCP(paths, target)
	if err != nil {
		return taxaInspection{}, err
	}
	info := taxaInspection{Path: canonical}
	for _, param := range constructor.Parameters() {
		info.Parameters = append(info.Parameters, taxaParameter{
			Name: param.Name, Type: param.Type, Default: param.Default, Range: param.Range(),
		})
	}
	return info, nil
}

// placeTaxaMCP validates constructor options and returns a set recipe.
func placeTaxaMCP(paths []string, query taxaPlaceQuery) (taxaPlacement, error) {
	_, constructor, err := findTaxaMCP(paths, query.Path)
	if err != nil {
		return taxaPlacement{}, err
	}
	options := make([]set.Option, 0, len(query.Options))
	for _, name := range slices.Sorted(maps.Keys(query.Options)) {
		if name == seedFlag {
			return taxaPlacement{}, errors.New("put seed in the seed field")
		}
		options = append(options, set.Option{Name: name, Value: query.Options[name]})
	}
	yaml, _, err := constructor.Place(query.Seed, options)
	if err != nil {
		return taxaPlacement{}, err
	}
	return taxaPlacement{YAML: yaml}, nil
}

// findTaxaMCP resolves an exact catalogue path to its constructor.
func findTaxaMCP(paths []string, target string) (string, set.Constructor, error) {
	target = strings.TrimPrefix(strings.TrimSpace(target), "/")
	if _, found := slices.BinarySearch(paths, target); found {
		return target, set.ConstructorOf(path.Base(target)), nil
	}
	return "", set.Constructor{}, fmt.Errorf("no Taxa constructor at %q. Use taxa_search to find its path", target)
}

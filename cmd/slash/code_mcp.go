package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/slayer-engine/slash/cmd/slash/codebase"
)

type mcpPackageQuery struct {
	Package string `json:"package" jsonschema:"One package relative to the Slayer checkout, such as render/progress"`
}

type mcpPackagesQuery struct {
	Filter string `json:"filter,omitempty" jsonschema:"Substring to match in the package path"`
}

type mcpCodeNames struct {
	Names []string `json:"names"`
}

type mcpCodeSymbol struct {
	Name string        `json:"name"`
	Kind codebase.Kind `json:"kind"`
	File string        `json:"file"`
	Line int           `json:"line"`
}

type mcpCodeSymbols struct {
	Symbols []mcpCodeSymbol `json:"symbols"`
}

type mcpTestQuery struct {
	Package string `json:"package" jsonschema:"One package relative to the Slayer checkout"`
	Target  string `json:"target,omitempty" jsonschema:"Exact test, test/subtest, function, method or type"`
}

type mcpCoverageQuery struct {
	Package string `json:"package" jsonschema:"One package relative to the Slayer checkout"`
	Symbol  string `json:"symbol,omitempty" jsonschema:"Function, method or type to report"`
	Test    string `json:"test,omitempty" jsonschema:"Exact test or test/subtest to measure"`
}

type mcpMutateQuery struct {
	Package       string `json:"package" jsonschema:"One package relative to the Slayer checkout"`
	Symbol        string `json:"symbol,omitempty" jsonschema:"Function, method or type to mutate"`
	BudgetSeconds int    `json:"budget_seconds" jsonschema:"Maximum sample budget from 1 to 180 seconds"`
}

type mcpCodeResult struct {
	OK        bool   `json:"ok"`
	ExitCode  int    `json:"exit_code"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated"`
}

// registerCodeMCP exposes code inspection and scoped checks from Slash.
func registerCodeMCP(server *mcp.Server, root string) {
	code := mcpCode{root: root}
	read := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{Name: "code_packages", Annotations: read,
		Description: "List Go packages in the open Slayer checkout."}, code.packages)
	mcp.AddTool(server, &mcp.Tool{Name: "code_symbols", Annotations: read,
		Description: "List a package's functions, methods and types with source locations."}, code.symbols)
	mcp.AddTool(server, &mcp.Tool{Name: "code_tests", Annotations: read,
		Description: "List a package's named test entry points."}, code.tests)
	mcp.AddTool(server, &mcp.Tool{Name: "code_related", Annotations: read,
		Description: "Find tests related to a function, method or type using Game's recorded reach or source references."}, code.related)
	mcp.AddTool(server, &mcp.Tool{Name: "code_test",
		Description: "Run one package, an exact test or subtest, or tests for one symbol through Game."}, code.test)
	mcp.AddTool(server, &mcp.Tool{Name: "code_cover",
		Description: "Measure Go statement coverage through Game for one package, optionally scoped to a test or symbol."}, code.cover)
	mcp.AddTool(server, &mcp.Tool{Name: "code_mutate",
		Description: "Sample mutations for one package or symbol through Game, using a required time budget."}, code.mutate)
}

type mcpCode struct{ root string }

// packages lists matching packages in the open checkout.
func (code mcpCode) packages(ctx context.Context, _ *mcp.CallToolRequest, query mcpPackagesQuery) (*mcp.CallToolResult, mcpCodeNames, error) {
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	names, err := codebase.PackageNames(ctx, code.root, "", query.Filter)
	return nil, mcpCodeNames{Names: names}, err
}

// symbols lists source declarations and their locations.
func (code mcpCode) symbols(ctx context.Context, _ *mcp.CallToolRequest, query mcpPackageQuery) (*mcp.CallToolResult, mcpCodeSymbols, error) {
	pkg, err := code.load(ctx, query.Package)
	if err != nil {
		return nil, mcpCodeSymbols{}, err
	}
	symbols := make([]mcpCodeSymbol, 0, len(pkg.Symbols))
	for _, symbol := range pkg.Symbols {
		symbols = append(symbols, mcpCodeSymbol{symbol.Name, symbol.Kind, symbol.File, symbol.Start.Line})
	}
	return nil, mcpCodeSymbols{Symbols: symbols}, nil
}

// tests lists the named test entry points in a package.
func (code mcpCode) tests(ctx context.Context, _ *mcp.CallToolRequest, query mcpPackageQuery) (*mcp.CallToolResult, mcpCodeNames, error) {
	pkg, err := code.load(ctx, query.Package)
	return nil, mcpCodeNames{Names: append([]string{}, pkg.Tests...)}, err
}

// load resolves a checkout package under a bounded deadline.
func (code mcpCode) load(ctx context.Context, word string) (codebase.Package, error) {
	name, err := codebase.PackagePath(word)
	if err != nil {
		return codebase.Package{}, err
	}
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	return codebase.Load(ctx, code.root, name, "")
}

// related finds tests linked to a selected declaration.
func (code mcpCode) related(ctx context.Context, _ *mcp.CallToolRequest, query mcpTestQuery) (*mcp.CallToolResult, mcpCodeResult, error) {
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	if strings.TrimSpace(query.Target) == "" {
		return nil, mcpCodeResult{}, errors.New("name a function, method or type")
	}
	return code.runTarget(ctx, query, "related")
}

// test runs the named test or the tests selected for a symbol.
func (code mcpCode) test(ctx context.Context, _ *mcp.CallToolRequest, query mcpTestQuery) (*mcp.CallToolResult, mcpCodeResult, error) {
	return code.runTarget(ctx, query, "test")
}

// runTarget checks the package before dispatching a code action.
func (code mcpCode) runTarget(ctx context.Context, query mcpTestQuery, action string) (*mcp.CallToolResult, mcpCodeResult, error) {
	if _, err := codebase.PackagePath(query.Package); err != nil {
		return nil, mcpCodeResult{}, err
	}
	return nil, code.run(ctx, action, nil, codeMCPArgs(query.Package, query.Target)...), nil
}

// cover measures package coverage with an optional test or symbol filter.
func (code mcpCode) cover(ctx context.Context, _ *mcp.CallToolRequest, query mcpCoverageQuery) (*mcp.CallToolResult, mcpCodeResult, error) {
	if _, err := codebase.PackagePath(query.Package); err != nil {
		return nil, mcpCodeResult{}, err
	}
	var flags []string
	if query.Test != "" {
		flags = []string{"--test-name=" + query.Test}
	}
	return nil, code.run(ctx, "cover", flags, codeMCPArgs(query.Package, query.Symbol)...), nil
}

// A mutation call is sampled with one Game worker.
func (code mcpCode) mutate(ctx context.Context, _ *mcp.CallToolRequest, query mcpMutateQuery) (*mcp.CallToolResult, mcpCodeResult, error) {
	if _, err := codebase.PackagePath(query.Package); err != nil {
		return nil, mcpCodeResult{}, err
	}
	if query.BudgetSeconds < 1 || query.BudgetSeconds > 180 {
		return nil, mcpCodeResult{}, errors.New("budget_seconds must be between 1 and 180")
	}
	flags := []string{"--workers=1", "--budget=" + strconv.Itoa(query.BudgetSeconds)}
	return nil, code.run(ctx, "mutate", flags, codeMCPArgs(query.Package, query.Symbol)...), nil
}

// codeMCPArgs places the package before the optional target.
func codeMCPArgs(pkg, target string) []string {
	args := []string{pkg}
	if target != "" {
		args = append(args, target)
	}
	return args
}

// run uses the same Puzzlemouth verb as the shell. The caller provides one
// package and a typed selector, with no arbitrary flags or shell commands.
func (code mcpCode) run(ctx context.Context, action string, flags []string, args ...string) mcpCodeResult {
	ctx, stop := context.WithTimeout(ctx, mcpTestTimeout)
	defer stop()
	var output mcpCodeOutput
	work := workflow{ctx: ctx, inside: &shell{root: code.root},
		directory: code.root, stderr: &output}
	tool := pzm.New("slash", "run a scoped Slayer code check",
		pzm.Build(build), pzm.Built(built), pzm.Who(who), pzm.Sessions(sessions))
	declareCode(tool, work)
	argv := append([]string{codeCommand}, flags...)
	argv = append(append(argv, "--", action), args...)
	status := tool.RunWith(argv, strings.NewReader(""), &output, &output)
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(&output, err)
	}
	return mcpCodeResult{OK: status == 0, ExitCode: status,
		Output: strings.ToValidUTF8(output.text.String(), string(utf8.RuneError)), Truncated: output.truncated}
}

type mcpCodeOutput struct {
	mu        sync.Mutex
	text      bytes.Buffer
	truncated bool
}

// Write captures up to 64 KiB and records whether output was truncated.
func (out *mcpCodeOutput) Write(raw []byte) (int, error) {
	const limit = 64 << 10
	out.mu.Lock()
	defer out.mu.Unlock()
	room := limit - out.text.Len()
	if len(raw) > room {
		out.truncated = true
	}
	_, _ = out.text.Write(raw[:min(room, len(raw))])
	return len(raw), nil
}

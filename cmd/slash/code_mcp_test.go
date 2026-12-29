package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/slayer-engine/slash/cmd/slash/codebase"
	"go.uber.org/mock/gomock"
)

// codeMCPTools are the tools a client of the code server lists, by name.
func codeMCPTools(t *testing.T, root string) map[string]*mcp.Tool {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "code test"}, nil)
	registerCodeMCP(server, root)
	serverEnd, clientEnd := mcp.NewInMemoryTransports()
	serving, err := server.Connect(t.Context(), serverEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serving.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "code client"}, nil).
		Connect(t.Context(), clientEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	listed, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := make(map[string]*mcp.Tool)
	for _, tool := range listed.Tools {
		tools[tool.Name] = tool
	}
	return tools
}

// toolsMarkedReadOnly is the sorted names of the tools the server offers
// whose read only annotation is the given one.
func toolsMarkedReadOnly(t *testing.T, readOnly bool) []string {
	t.Helper()
	var names []string
	for name, tool := range codeMCPTools(t, t.TempDir()) {
		if (tool.Annotations != nil && tool.Annotations.ReadOnlyHint) == readOnly {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// TestCodeMCPOffersTheFourLookupToolsMarkedReadOnly
//
//	tests: registerCodeMCP
//	behaviour: the tools marked read only are the four that list and relate, and no others
//	added: 2026-12-11
func TestCodeMCPOffersTheFourLookupToolsMarkedReadOnly(t *testing.T) {
	want := []string{"code_packages", "code_related", "code_symbols", "code_tests"}
	if got := toolsMarkedReadOnly(t, true); !slices.Equal(got, want) {
		t.Fatalf("read only tools %v, want %v", got, want)
	}
}

// TestCodeMCPOffersTheThreeRunningToolsNotMarkedReadOnly
//
//	tests: registerCodeMCP
//	behaviour: the tools not marked read only are the three that run tests, coverage and mutation
//	added: 2026-12-11
//	anti-test of: TestCodeMCPOffersTheFourLookupToolsMarkedReadOnly
func TestCodeMCPOffersTheThreeRunningToolsNotMarkedReadOnly(t *testing.T) {
	// A server that marked every tool read only passes the positive's
	// four and fails here, where the running tools must not be.
	want := []string{"code_cover", "code_mutate", "code_test"}
	if got := toolsMarkedReadOnly(t, false); !slices.Equal(got, want) {
		t.Fatalf("other tools %v, want %v", got, want)
	}
}

// TestCodeMCPLooksUpPackagesSymbolsAndTests
//
//	tests: mcpCode.packages, mcpCode.symbols, mcpCode.tests, mcpCode.load
//	behaviour: the lookups list the checkout's packages, a package's symbols with lines and tests
//	added: 2026-12-11
func TestCodeMCPLooksUpPackagesSymbolsAndTests(t *testing.T) {
	code := mcpCode{root: newCodeRig(t).root}
	_, packages, err := code.packages(t.Context(), nil, mcpPackagesQuery{Filter: "alph"})
	if err != nil || !slices.Equal(packages.Names, []string{"alpha"}) {
		t.Errorf("packages %v, %v", packages.Names, err)
	}
	_, symbols, err := code.symbols(t.Context(), nil, mcpPackageQuery{Package: "alpha"})
	add := mcpCodeSymbol{Name: "Add", Kind: codebase.Function, File: "alpha/alpha.go", Line: 3}
	if err != nil || !slices.Contains(symbols.Symbols, add) {
		t.Errorf("symbols %v, %v", symbols.Symbols, err)
	}
	_, tests, err := code.tests(t.Context(), nil, mcpPackageQuery{Package: "alpha"})
	if err != nil || !slices.Equal(tests.Names, []string{"TestAdd", "TestBoxOpen"}) {
		t.Errorf("tests %v, %v", tests.Names, err)
	}
}

// TestCodeMCPLookupsRefuseABadOrMissingPackage
//
//	tests: mcpCode.packages, mcpCode.symbols, mcpCode.tests, mcpCode.load
//	behaviour: a list of packages, an absent one and a go command that cannot start are errors
//	added: 2026-12-11
//	anti-test of: TestCodeMCPLooksUpPackagesSymbolsAndTests
func TestCodeMCPLookupsRefuseABadOrMissingPackage(t *testing.T) {
	code := mcpCode{root: newCodeRig(t).root}
	for _, word := range []string{"a,b", "absent"} {
		if _, _, err := code.symbols(t.Context(), nil, mcpPackageQuery{Package: word}); err == nil {
			t.Errorf("symbols of %q were listed", word)
		}
		if _, tests, err := code.tests(t.Context(), nil, mcpPackageQuery{Package: word}); err == nil ||
			len(tests.Names) != 0 {
			t.Errorf("tests of %q were listed: %v, %v", word, tests.Names, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if _, _, err := code.packages(t.Context(), nil, mcpPackagesQuery{}); err == nil {
		t.Error("packages were listed with no go command")
	}
}

// TestCodeMCPRelatedAndTestGoThroughTheCodeVerb
//
//	tests: mcpCode.related, mcpCode.test, mcpCode.runTarget, mcpCode.run, codeMCPArgs
//	behaviour: related and test run the shell's code verb and report its output and status
//	added: 2026-12-11
func TestCodeMCPRelatedAndTestGoThroughTheCodeVerb(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("test", "--", "-p=2", "-run=^TestAdd$", "-v", "./alpha").
		DoAndReturn(writing("", "=== RUN   TestAdd\n"))
	code := mcpCode{root: rig.root}
	_, related, err := code.related(t.Context(), nil, mcpTestQuery{Package: "alpha", Target: "Add"})
	if err != nil || !related.OK || !strings.Contains(related.Output, "  candidate TestAdd\n") {
		t.Errorf("related %+v, %v", related, err)
	}
	_, ran, err := code.test(t.Context(), nil, mcpTestQuery{Package: "alpha", Target: "TestAdd"})
	if err != nil || !ran.OK || !strings.Contains(ran.Output, "=== RUN   TestAdd") {
		t.Errorf("test %+v, %v", ran, err)
	}
}

// TestCodeMCPRefusesACallThatNamesNothingOrNoPackage
//
//	tests: mcpCode.related, mcpCode.test, mcpCode.cover, mcpCode.mutate
//	behaviour: a blank target to relate and a bad package to any running tool are errors
//	added: 2026-12-11
//	anti-test of: TestCodeMCPRelatedAndTestGoThroughTheCodeVerb
func TestCodeMCPRefusesACallThatNamesNothingOrNoPackage(t *testing.T) {
	code := mcpCode{root: newCodeRig(t).root}
	if _, _, err := code.related(t.Context(), nil, mcpTestQuery{Package: "alpha", Target: " "}); err == nil {
		t.Error("related with no target ran")
	}
	if _, _, err := code.related(t.Context(), nil, mcpTestQuery{Package: "a,b", Target: "Add"}); err == nil {
		t.Error("related in a bad package ran")
	}
	if _, _, err := code.test(t.Context(), nil, mcpTestQuery{Package: "a,b"}); err == nil {
		t.Error("test in a bad package ran")
	}
	if _, _, err := code.cover(t.Context(), nil, mcpCoverageQuery{Package: "a,b"}); err == nil {
		t.Error("cover in a bad package ran")
	}
	if _, _, err := code.mutate(t.Context(), nil, mcpMutateQuery{Package: "a,b", BudgetSeconds: 5}); err == nil {
		t.Error("mutate in a bad package ran")
	}
}

// TestCodeMCPCoverAndMutateSendTheirOwnFlags
//
//	tests: mcpCode.cover, mcpCode.mutate
//	behaviour: cover passes a test name and mutate passes one worker and the sample budget
//	added: 2026-12-11
func TestCodeMCPCoverAndMutateSendTheirOwnFlags(t *testing.T) {
	rig := newCodeRig(t)
	rig.mock.EXPECT().Run(gomock.Any(), rig.root, gomock.Any(), gomock.Cond(func(args []string) bool {
		return slices.Contains(args, "-run=^TestAdd$") && slices.Contains(args, "-v")
	}), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(writing(codeProfileOf("1"), "=== RUN   TestAdd\n"))
	rig.profiled("").DoAndReturn(writing(codeProfileOf("1"), ""))
	rig.game("mutants", "--package=alpha", "--sample", "--budget=5", "--workers=1").Return(nil)
	code := mcpCode{root: rig.root}
	_, named, err := code.cover(t.Context(), nil, mcpCoverageQuery{Package: "alpha", Symbol: "Add", Test: "TestAdd"})
	if err != nil || !named.OK || !strings.Contains(named.Output, "Coverage Add") {
		t.Errorf("cover of a test %+v, %v", named, err)
	}
	_, whole, err := code.cover(t.Context(), nil, mcpCoverageQuery{Package: "alpha"})
	if err != nil || !whole.OK || !strings.Contains(whole.Output, "Coverage alpha") {
		t.Errorf("cover of a package %+v, %v", whole, err)
	}
	_, mutated, err := code.mutate(t.Context(), nil, mcpMutateQuery{Package: "alpha", BudgetSeconds: 5})
	if err != nil || !mutated.OK {
		t.Errorf("mutate %+v, %v", mutated, err)
	}
}

// TestCodeMCPMutateRefusesABudgetOutsideItsRange
//
//	tests: mcpCode.mutate
//	behaviour: a budget of 0 or past 180 seconds is refused before anything runs
//	added: 2026-12-11
//	anti-test of: TestCodeMCPCoverAndMutateSendTheirOwnFlags
func TestCodeMCPMutateRefusesABudgetOutsideItsRange(t *testing.T) {
	code := mcpCode{root: newCodeRig(t).root}
	for _, seconds := range []int{0, 181} {
		query := mcpMutateQuery{Package: "alpha", BudgetSeconds: seconds}
		if _, _, err := code.mutate(t.Context(), nil, query); err == nil {
			t.Errorf("a budget of %d seconds ran", seconds)
		}
	}
}

// TestCodeMCPReportsAFailedOrCancelledGame
//
//	tests: mcpCode.run
//	behaviour: a failed Game run is not OK with its message, and a cancelled call says so
//	added: 2026-12-11
func TestCodeMCPReportsAFailedOrCancelledGame(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("status").Return(errors.New("boom"))
	rig.game("status").Return(nil)
	code := mcpCode{root: rig.root}
	failed := code.run(t.Context(), "status", nil)
	if failed.OK || failed.ExitCode == 0 || !strings.Contains(failed.Output, "boom") {
		t.Errorf("failed run %+v", failed)
	}
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	got := code.run(cancelled, "status", nil)
	if !strings.Contains(got.Output, "context canceled") {
		t.Errorf("cancelled run %+v", got)
	}
}

// TestCodeMCPReportsASuccessfulGameWithCleanText
//
//	tests: mcpCode.run
//	behaviour: a good run is OK with exit code zero and bytes that are not text are replaced
//	added: 2026-12-11
//	anti-test of: TestCodeMCPReportsAFailedOrCancelledGame
func TestCodeMCPReportsASuccessfulGameWithCleanText(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("status").DoAndReturn(writing("", "fine \xff\n"))
	got := mcpCode{root: rig.root}.run(t.Context(), "status", nil)
	if !got.OK || got.ExitCode != 0 || got.Truncated || got.Output != "fine �\n" {
		t.Fatalf("run %+v", got)
	}
}

// codeOutputLimit is how much output a tool call keeps.
const codeOutputLimit = 64 << 10

// TestCodeOutputKeepsASmallWriteWhole
//
//	tests: mcpCodeOutput.Write
//	behaviour: a write inside the limit is kept whole and not marked truncated
//	added: 2026-12-11
func TestCodeOutputKeepsASmallWriteWhole(t *testing.T) {
	var out mcpCodeOutput
	if n, err := out.Write([]byte("small")); n != 5 || err != nil || out.text.String() != "small" ||
		out.truncated {
		t.Fatalf("kept %q, truncated %v", out.text.String(), out.truncated)
	}
}

// TestCodeOutputTruncatesAtTheLimit
//
//	tests: mcpCodeOutput.Write
//	behaviour: output past 64 KiB is cut there, marked truncated and still reported as written
//	added: 2026-12-11
//	anti-test of: TestCodeOutputKeepsASmallWriteWhole
func TestCodeOutputTruncatesAtTheLimit(t *testing.T) {
	var out mcpCodeOutput
	raw := []byte(strings.Repeat("x", codeOutputLimit+10))
	if n, err := out.Write(raw); n != len(raw) || err != nil || out.text.Len() != codeOutputLimit ||
		!out.truncated {
		t.Fatalf("kept %d bytes, truncated %v", out.text.Len(), out.truncated)
	}
}

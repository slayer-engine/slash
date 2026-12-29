package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// listingSession is a client session to an in-process MCP server with one
// tool. When refuse is set the server answers every tool listing with an
// error, which no HTTP server of ours is made to do.
func listingSession(t *testing.T, refuse bool) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "probe", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "tool000", Description: "a listed tool"},
		func(context.Context, *mcp.CallToolRequest, echoInput) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})
	if refuse {
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
				if method == "tools/list" {
					return nil, errors.New("the listing is refused")
				}
				return next(ctx, method, request)
			}
		})
	}
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "Rash", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestAToolListingThatTheServerRefusesIsAnError
//
//	tests: printMCPTools
//	behaviour: a server that refuses to list its tools gives its error and prints nothing
//	added: 2026-12-11
func TestAToolListingThatTheServerRefusesIsAnError(t *testing.T) {
	var out bytes.Buffer
	err := printMCPTools(t.Context(), &out, listingSession(t, true), "")
	if err == nil || !strings.Contains(err.Error(), "the listing is refused") ||
		out.Len() != 0 {
		t.Errorf("%v, printed %q", err, out.String())
	}
}

// TestAToolListingThatTheServerAnswersIsPrinted
//
//	tests: printMCPTools
//	behaviour: a server that lists its tools has each printed with its description
//	added: 2026-12-11
//	anti-test of: TestAToolListingThatTheServerRefusesIsAnError
func TestAToolListingThatTheServerAnswersIsPrinted(t *testing.T) {
	// A listing that fails for every server passes the positive and
	// returns an error here.
	var out bytes.Buffer
	err := printMCPTools(t.Context(), &out, listingSession(t, false), "")
	if err != nil || !strings.Contains(out.String(), "tool000 a listed tool") {
		t.Errorf("%v, printed %q", err, out.String())
	}
}

// TestAValueThatCannotBeEncodedIsAnErrorAndNotPrinted
//
//	tests: printMCPJSON
//	behaviour: a value JSON cannot hold gives an error and prints nothing
//	added: 2026-12-11
func TestAValueThatCannotBeEncodedIsAnErrorAndNotPrinted(t *testing.T) {
	var out bytes.Buffer
	if err := printMCPJSON(&out, make(chan int)); err == nil || out.Len() != 0 {
		t.Errorf("%v, printed %q", err, out.String())
	}
}

// TestAValueThatCanBeEncodedIsPrintedIndented
//
//	tests: printMCPJSON
//	behaviour: a mapping is printed as indented JSON
//	added: 2026-12-11
//	anti-test of: TestAValueThatCannotBeEncodedIsAnErrorAndNotPrinted
func TestAValueThatCanBeEncodedIsPrintedIndented(t *testing.T) {
	// A printer that refuses every value passes the positive and gives an
	// error here.
	var out bytes.Buffer
	if err := printMCPJSON(&out, map[string]int{"answer": 42}); err != nil ||
		!strings.Contains(out.String(), "\n  \"answer\": 42") {
		t.Errorf("%v, printed %q", err, out.String())
	}
}

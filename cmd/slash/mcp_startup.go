package main

import (
	"cmp"
	"context"
	"errors"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const defaultMCPListen = "127.0.0.1:8765"

// openMCP serves this checkout for the lifetime of the live Slash prompt.
func (inside *shell) openMCP(ctx context.Context, address string) (func(), error) {
	if address == "off" {
		inside.status("MCP  off")
		return func() {}, nil
	}
	preferred := address == ""
	if preferred {
		address = cmp.Or(inside.mcpPreferred, defaultMCPListen)
	}
	if err := loopbackListen(address); err != nil {
		return nil, err
	}
	catalog := mcp.NewServer(&mcp.Implementation{Name: "Slayer", Version: build}, nil)
	registerTaxaMCP(catalog)
	registerCodeMCP(catalog, inside.root)
	running, err := startSlashMCP(ctx, catalog, address)
	if preferred && errors.Is(err, syscall.EADDRINUSE) {
		running, err = startSlashMCP(ctx, catalog, "127.0.0.1:0")
	}
	if err != nil {
		return nil, err
	}
	inside.status("MCP  " + running.url() + " · Taxa and Code")
	return running.close, nil
}

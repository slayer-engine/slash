package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// manufactoryPrefix is how a taxon folder names the manufactory module:
// the folders below it are the module's own, wherever the module is.
const manufactoryPrefix = "manufactory/"

// errNoManufactory is the refusal when the checkout's go.mod names a
// manufactory with no folder on disk.
var errNoManufactory = errors.New("the manufactory module has no folder")

// errNoLookup is the refusal of a view built with no checkout to look
// in, such as the catalogue the MCP server shows.
var errNoLookup = errors.New("the manufactory is not looked up here")

// manufactoryCommand asks the go command where the manufactory the
// checkout requires lives.
var manufactoryCommand = []string{"go", "list", "-m", "-f", "{{.Dir}}",
	manufactoryModule}

// manufactoryLookup finds the manufactory module the checkout at root
// requires, once, with the runner tools gives at the time.
type manufactoryLookup struct {
	root  string
	tools *loopTools
	once  sync.Once
	dir   string
	err   error
	said  sync.Once
}

// newManufactoryLookup is the lookup for the checkout at root. It reads
// tools when it first runs, so a shell may change them after it opens.
func newManufactoryLookup(root string, tools *loopTools) *manufactoryLookup {
	return &manufactoryLookup{root: root, tools: tools}
}

// where is the folder of the manufactory module, or why it is not found.
// A nil lookup, or one with no tools, says it has none to look in. The
// reasons carry no "slash:" of their own: fail puts that on once.
func (lookup *manufactoryLookup) where() (string, error) {
	if lookup == nil || lookup.tools == nil {
		return "", errNoLookup
	}
	lookup.once.Do(func() {
		runner, _ := (*lookup.tools)()
		raw, err := runner.Run(context.Background(), lookup.root, nil,
			manufactoryCommand, nil)
		if err != nil {
			lookup.err = fmt.Errorf("the manufactory is not found "+
				"from %s: %w", lookup.root, err)
			return
		}
		lookup.dir = strings.TrimSpace(string(raw))
		if lookup.dir == "" {
			lookup.err = errNoManufactory
		}
	})
	return lookup.dir, lookup.err
}

// tell says to out, once in the session, why the manufactory is not
// found, in the words which-model gives. It says nothing when it is found
// or when the lookup has no place to look.
func (lookup *manufactoryLookup) tell(out io.Writer) {
	if _, err := lookup.where(); err != nil && !errors.Is(err, errNoLookup) {
		lookup.said.Do(func() { fmt.Fprintln(out, "slash:", err) })
	}
}

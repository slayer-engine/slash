# cmd/slash/codebase

rg search terms: codebase, Symbol, Package, Load, PackageNames, GoList,
PackagePath, PackageArg, Coverage, Count, ReadCoverage, Evidence,
ReachTest, Selection, Recorded, TestPattern, reach collection, slash code

**What it is.** What the `code` command knows about a slayer checkout's
Go source. `Load` reads one package as the Go tool selects it (platform
and build tags included) into its types, functions and methods, each
with its file and span, and its test names.

`ReadCoverage` joins a Go cover profile to those symbols, so a function
or a type's methods each have a `Count` of statements hit and total.
`Recorded` finds the newest complete reach collection Game filed for a
package, which tests reached which functions, and `TestPattern` turns
test names into a literal `-run` selector.

**Where it sits.** Imported only by `slash/cmd/slash` (`code.go`,
`code_run.go`, `code_mcp.go`). `GoList` runs `go list` with no
enclosing workspace, so the answer is the checkout's own; `Module` is
slayer's module path, and `PackagePath` refuses a package outside it.

**Start reading at.** `source.go` for the index, `coverage.go` for the
join, `selection.go` for Game's evidence and the test selector.

**Notes.** Tests read small fixture modules written into `t.TempDir()`;
nothing here reads the real checkout or the network.

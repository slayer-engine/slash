# Code checks from Slash

After [setting up Slash](tutorials/README.md), run `code` inside Slash, or prefix the same command with `slash` in your
normal shell. Package names are checkout-relative, such as `render/live`,
or full Slayer import paths. `.` names the module root.

To drive these checks from an MCP client, connect it to the URL printed
when Slash opens at a terminal. Call `code_tests` with
`{"package":"render/progress"}` to list tests without running them. Then
call `code_test` with the same package and a `target` such as
`TestABandKeepsWhatItWasMadeOf`.

The endpoint also exposes symbols, related tests, statement coverage,
and budgeted mutation sampling through Game.
[Code tool inputs and results](slash-mcp.md#inspect-and-test-the-open-checkout)

```sh
code packages render
code symbols render/live
code tests render/live
code test render/live TestWatchDrawsCoarseThenFine
code cover render/live Watcher --out live.cover
code cover render/live Watcher --from live.cover
code mutate render/live Watcher.key --bench
code mutate render/live Watcher.key --budget 30 --workers 1
```

The inventory uses Go's build selection and parses those files for types,
functions and methods. Tests and coverage run through Game's tests lane. Slash
shows a terminal throbber during quiet waits and clears it for output.

Names select one test or subtest literally. Use `--tags draw` for a Go
build tag on inventory, test or coverage. Use `--test-name TEST` to
measure a single named test.

Saved coverage is a snapshot of the source and build configuration
that produced it. Type coverage sums the statement blocks in its
receiver methods.

`code reach PACKAGE` asks Game which tests ongoing changes reach.
`code collect PACKAGE` explicitly collects per-test reach. This can take
time because Game runs each test separately. Once evidence exists,
`code related PACKAGE Type.Method` explains the selection and
`code test PACKAGE Type.Method` runs the selected tests. Tests with
unknown reach or without records are included.

Reach is historical and the focused test run reports fresh coverage
of the target. Before collection, Slash proposes tests with direct
source references to the symbol and checks their coverage when run.
Run the package suite to check the full package.

Mutation commands use Game's package and file/function filters. For Go
methods Game identifies the bare method name within a file. Slash refuses
a method selection when two methods in the same file share that name.
`--bench` estimates cost, and `--budget SECONDS` runs a sampled check.
The budget counts time spent on mutants, after the unchanged suite.
Methods can be selected as `Type.Method`, and a type selects its methods.

After building Slash, save a sequence in a file and run
`slash script checks.slash`. It starts at the checkout root and uses the
same commands, redirections and conditionals as interactive Slash. The
script stops on a failed command by default, including a failed stage in
a pipeline. `slash script -` reads script text from standard input.
`slash script FILE -- ARG` supplies positional arguments.

```sh
code test render/progress TestABandKeepsWhatItWasMadeOf
code cover render/progress Band --out progress.cover
code mutate render/progress Meter.Rows --bench --workers 1
```

# Slash, Rash, and Taxa over MCP

[Set up Slash](tutorials/README.md) and choose the Slayer checkout. A live Slash shell offers
Taxa and Code tools to MCP clients. Rash can also call MCP tools hosted
by ToolHive and other local servers.

## Connect an MCP client to Slash

Open Slash at a terminal. The startup banner prints an `MCP` line with
the Streamable HTTP endpoint for that shell. Use the URL on that line.
Slash tries `http://127.0.0.1:8765/mcp` first and chooses a free port
when another process is using it. Each session serves the checkout it
opened and stops serving when the shell exits.

Use `slash shell --mcp-listen 127.0.0.1:8766` to reserve a different
address for a client, `--mcp-listen 127.0.0.1:0` for a free port, or
`--mcp-listen off` to skip MCP. Scripted shells and dry runs skip the
listener.

## Inspect and test the open checkout

The live Slash endpoint exposes these Code tools.

| Tool | Inputs |
| --- | --- |
| `code_packages` | Optional `filter` substring |
| `code_symbols` | `package` |
| `code_tests` | `package` |
| `code_related` | `package` and a function, method, or type in `target` |
| `code_test` | `package` and optional exact test, test/subtest, or symbol in `target` |
| `code_cover` | `package` and optional `symbol` and `test` |
| `code_mutate` | `package`, optional `symbol`, and `budget_seconds` from 1 to 180 |

For a first call, give `code_tests` the package `render/progress`.
Then call `code_test` with the same package and the target
`TestABandKeepsWhatItWasMadeOf`. To measure coverage for that test, call
`code_cover` with that name in `test` and `Band` in `symbol`.

Test, coverage, and mutation calls run through Game. Mutation samples
use one worker. Results contain `ok`, the Slash `exit_code`, combined
`output`, and a `truncated` marker for long logs. Give clients up to
five minutes for these calls, including time waiting for Game's tests
lane. A failed check or a surviving mutant appears in the returned
status and log. [Slash Code guide](slash-code.md)

## Connect Rash to a ToolHive server

Start a server in ToolHive Studio and copy its client URL. Add a line to
`~/.config/slayer/config`, or to the file named by `SLAYER_CONFIG`. Replace
the sample name and URL with the ones you want to use.

```text
rash-mcp-server references http://127.0.0.1:8765/mcp
```

Add one line per server with a unique name. Rash accepts loopback HTTP
URLs. Streamable HTTP is the default. For a ToolHive endpoint using
legacy SSE, append `sse` after its URL.

At the blank or working-set Rash prompt, type:

```text
tools
tools references
tools references lookup
tool references lookup {"query":"harbor seal muzzle anatomy"}
```

Use the tool names and input schema shown by your server. The last line
sends the JSON object to the named tool and prints the result as text or
JSON. With no arguments, Rash sends an empty object. You can also call
tools from your regular shell, quoting JSON as a single argument.

```sh
slash rash tool references lookup '{"query":"harbor seal muzzle anatomy"}'
```

Calls are explicit. Rash sends the arguments you enter and displays the
result at the prompt. Scene prompts, files, and model context stay in the
normal authoring flow. [ToolHive client configuration](https://docs.stacklok.com/toolhive/guides-cli/client-configuration)

## Expose Taxa to an MCP client

The live Slash endpoint includes Taxa. For a separate catalog-only
server, set your stdio client's command to the absolute path to
`bin/slash` with the single argument `taxa-mcp`. To run only Taxa over
Streamable HTTP, start:

```sh
slash taxa-mcp --listen 127.0.0.1:8765
```

Add `http://127.0.0.1:8765/mcp` to your MCP client. To use Taxa from Rash
itself, configure that URL as `rash-mcp-server taxa http://127.0.0.1:8765/mcp`.
Then try:

```text
tool taxa taxa_search {"term":"orca"}
tool taxa taxa_inspect {"path":"taxa/vertebrates/mammals/whales/orca"}
tool taxa taxa_place {"path":"taxa/vertebrates/mammals/whales/orca","seed":"7","options":{"pose":"spy-hop"}}
```

`taxa_search` returns catalog paths. `taxa_inspect` returns the same
parameter names, defaults, and ranges as the Taxa browser. `taxa_place`
returns validated set YAML using the same reader as the browser. Pass
the seed and option values as strings. Each call returns data without
writing a file or submitting a render. The server uses the catalog
embedded in Slash and can run outside a Slayer checkout.

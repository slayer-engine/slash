# Rash render assistant

Rash runs inside [Slash](../README.md).
[Set up the shell](tutorials/README.md) and choose a Slayer
checkout before opening or editing a scene.

`sketch WORDS` builds a checked still set from a description. Use it at
the Slash prompt or run `slash sketch WORDS` directly. A piped Taxa
stanza can supply a subject to keep verbatim. Slash prints the saved
YAML path on standard output and submits a small preview when Azazel
is configured. `rash WORDS` also supports whole-set authoring.

For a local gearbox sketch, try `sketch --provider local show me a planetary gearbox`.
Slash starts from the checked fixed-ring specimen. It copies the scene and
its assembly libraries into the sketch folder and records their hashes in
`sketch-provenance.json` beside the saved scene. Open that scene with
`refine FILE` or submit it with `render FILE` and `final FILE`. For custom
gear teeth, parts, or layouts, start from an authored assembly set.

To place two gallery parts with a local model, try
`sketch make a gadget display with a gallery plinth on the left and a label on the right`.
Name opposite sides for the two parts. The sketch folder includes the
empty and populated sets, the model reply, and the assembly library.

## Proposing a new version of a scene

```text
sketch --from scene.yaml give the room a late-afternoon light
```

Slash reads the existing inline set and asks for a complete candidate
scene. It saves the candidate separately and prints the structural
paths that changed on standard error. Review the full candidate and
the preview before adopting it. The original file stays in place.
Use `refine FILE` for typed edits with an undo history.

This workflow accepts self-contained sets. For a set with imports,
external profiles, textures, fonts, or other sidecars, use the existing
set with `refine` for supported controls or prepare an inline copy first.
A local follow-up accepts up to 1 MiB of combined source, description
and stanza. This is a file-read limit in bytes. The model server's
token window separately determines how much of the request it sees.

## Call an external tool from Rash

Add a named loopback MCP server to Slayer's config. This example uses
the endpoint from a running Slash shell, which publishes Taxa and Code.

```text
rash-mcp-server taxa http://127.0.0.1:8765/mcp
```

Use the actual URL from Slash's startup banner or ToolHive Studio. At
the Rash prompt, `tools taxa` lists the available tools and
`tools taxa taxa_search` shows that tool's input. Run
`tool taxa taxa_search {"term":"orca"}` to search the catalog. Rash sends
the JSON arguments you supply and prints the result at the prompt.
[Full setup and SSE options](slash-mcp.md#connect-rash-to-a-toolhive-server)

## Selecting a model

The local router handles general descriptions. Two published MLX fine-tunes
cover camera-film edits and explicit human measurements. An experimental
native MLX author can also handle a fresh scene brief on Apple silicon.
Use `slash rash --provider mlx` to select the installed scene adapter. Each
model card records its compatible runtime, examples and measured scope.
[Checkpoints and pinned models](slash-render-workflow.md#models)

`sketch` and `rash` use a configured loopback model from Crush when one
is available. With no Crush configuration, they use Ollama at
`127.0.0.1:11434` and the local model `qwen3.5:4b`. Start the server with
`ollama serve` and install the model with `ollama pull qwen3.5:4b`.
Slash checks Ollama's local model list before sending a request.
[Ollama's Qwen3.5 model](https://ollama.com/library/qwen3.5:4b)

Set one model ID to choose a standalone model independently of Crush.
Use a custom loopback endpoint when needed:

```text
rash-local-model qwen3.5:4b
rash-local-endpoint http://127.0.0.1:11434
```

Port 11434 and endpoints ending in `/api` use the native Ollama protocol.
For longer local prompts, `rash-ollama-context 65536` requests a
65,536-token window from Ollama. The setting applies to its native
chat endpoint, including a local Ollama selected through Crush. Zero
uses the server's default. Choose a size the model and machine support.
Other standalone endpoints use the OpenAI-compatible chat protocol.

The model ID must already be registered with that server.

`rash-local-model PROVIDER MODEL` selects a named Crush provider and
model. Its configured endpoint and PreModelUse hook apply. The default
whole-set authoring route does not inherit the edit checkpoint's
qualification.

The two remote providers require a model ID in Slayer's personal file:

```text
rash-anthropic-model YOUR_ANTHROPIC_MODEL_ID
rash-openai-model YOUR_OPENAI_MODEL_ID
```

Export `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` before using the matching
provider. Select it explicitly for each sketch:

```text
sketch --provider anthropic a red paper lantern on an empty pier at dusk
slash sketch --provider openai a small boat with an eight-knot wake
```

The remote turns send the request, any piped stanza, the authoring
instruction and its public examples to the named API. Slash announces
the destination on standard error before a paid sketch. Each turn makes
one request with a 4,096-output-token cap. Provider errors and invalid
output end the turn.

The hosted request allows 24 KiB for the description, piped stanza and
any source set combined. With `sketch --from FILE --provider ...`, the
notice also identifies the source set as part of the request.

`sketch --dry-run` reports the selected hosted service and token cap.

`--provider local` expressly chooses the loopback route. A whole-set
`rash` request or prompt session accepts the same provider flag.
`rash --scene` uses its own local checkpoint and replay options.

## Authoring contract

Rash asks for one JSON object with `set` and `cannot_express`. The
prompt prioritizes a legible subject, a usable camera, film and light.
It gives actual Slayer field names, units, a complete small still, and
an example of the craft wake supported by the renderer. It asks for
inline geometry and documented procedural kinds. It directs the model
to disclose unsupported details and preserve a supplied stanza.

Local whole-set authoring also supplies relevant fragments from the
checkout’s ecosystem-v2 schema. A request for extruded lettering or
spotlights gets the exact fields, constraints and definitions for
those features. When editing an existing scene, a named object can
select the relevant fragment even if the request omits its type.

New local scenes that request inline lettering, overlays, spotlights
or cloud decks go through this authoring route.

The checked reply includes each explicitly requested feature or names
it in `cannot_express`. If a reply leaves a feature out, Rash asks
for a correction with a small checked example. A HUD needs a separate
theme file, so a self-contained reply reports a requested overlay as
an omission.

For a studio brief with explicit solid lettering and an exact word,
Rash starts with one small local style plan. Slayer measures the bundled
font's glyphs to place the line and fit the shot, then checks the set
before rendering. Mixed scenes start with whole-set authoring and can
try the studio plan if those attempts exhaust.

Rash accepts a scene set with the pinned ecosystem schema. The set goes
through the local reader with external asset loading disabled. The local
reader must accept the set before Rash saves it and submits a preview to
Azazel. Raw model output never becomes shell input.

Cloud replies must match the envelope exactly. Local compatible servers
can continue to wrap it in prose or a fence, and local turns can make up
to three attempts after reader errors.

The transports use the providers' direct APIs. Credentials are given
only to the explicitly selected HTTPS service. Endpoints are fixed for
remote services, and both local and remote HTTP clients stop at
redirects. Provider errors report a status without printing remote
response bodies. The request contains text. `--from` includes only the
explicitly selected inline set and never loads its sidecar files.

[Anthropic Messages](https://platform.claude.com/docs/en/api/messages/create)
[OpenAI Chat Completions](https://developers.openai.com/api/reference/resources/chat)

## Local planning and placement

For a scene with several subjects, the native planner chooses a compatible environment,
camera and subjects from the local catalogue. The layout model places up to four
subjects per call. Later calls receive the positions that already passed Slayer's
checks.

If a multi-subject reply still fails validation after the available repair, Rash can
split one failed group into two smaller calls per scene. A failed subgroup stops the
sketch. The native plan receipt records the rejected reply, the split and the placements
that passed. Transport failures stop the call without subdivision.

A follow-up such as `halve the exposure` in the editor uses the installed
camera-film checkpoint. Its checked edit enters the same undo history as the
other edits. The native planner and layout model are configured separately
from this checkpoint.

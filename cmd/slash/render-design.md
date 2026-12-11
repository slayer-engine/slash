# Rendering from Slash

`sketch WORDS` asks the configured local model for a checked set and
prints the saved path. With an Azazel queue configured it also requests
a small preview. A preview error leaves the checked set available. A
refused model reply saves nothing. The `rash` command also requests a
preview.

`render FILE` requests a small still through Azazel. `final FILE` asks
for the authored render settings through the same queue. Both give the
job identity and result path. The queue owns admission, results and
publication. A request uses the checkout's Slayer, a fresh output path,
and the renderer it declares. A terminal can read status with the
existing Charmtone roles. A script gets plain paths and status.

`refine FILE [--replay FILE] [WORDS...]` is the existing `rash --scene`
workflow. It copies the input and records checks and model turns next to
the working set. A declined turn makes no preview request. An applied
turn keeps its edit if the preview is unavailable and reports the
queue error. The older `rash --scene` spelling still reaches this path.

`assess FILE` runs the checkout's Slayer assess without tracing.
`test` runs `game check` from the checkout root. `test release` runs
`game run ship-ready`, which assesses the committed release candidate.
These commands relay the underlying status and diagnostics. They appear
in the interactive shell's completion and have Puzzlemouth help for
one-shot use.

The terminal profile remains the source of ordinary text and background.
For semantic accents, the existing dark and light Charmtone tables are
held to the contrast floor in libreadme's pinned current snapshot. Only
Slash's own status and verdicts take a role colour. Piped output stays
plain. Browser type settings in the same profile do not apply to Slash.

The checks exercise both entry points, prove the queue receives the
expected render mode, and refuse malformed input before any submission.
They also cover assessment and Game routing without launching a draw or
running release checks from a unit test.

## Use from a checkout

Build `game build slayer` and `game build slash`. Set the absolute
`renders` and `queue` paths in Slayer's personal settings. `SLAYER_RENDERS`
and `SLAYER_QUEUE` override them. `azazel-bin` or `SLAYER_AZAZEL_BIN` can
choose a ledger-compatible executable. The default is the deployed
`applications/azazel/bin/azazel` below the renders root, resolved before
submission. Use the installed deployment for your queue version.

From the checkout, `bin/slash` opens the shell. Run the same verbs as
one-shot commands by prefixing them with `bin/slash`.

```text
sketch a clay ball with one warm side light
assess /path/to/scene.set.yaml
render --wait /path/to/scene.set.yaml
refine /path/to/scene.set.yaml
final /path/to/working/scene.set.yaml
render-status 123
test
test release
```

Sketch puts the set path on stdout and model feedback, preview status
and queue diagnostics on stderr. Refine prints the path to its working
copy. `render` takes a still set or job.

`final` also takes film jobs. It preserves camera, timing, film settings
and output types. Each operation picks a fresh output directory with
`source.yaml`, `request.json` and the acknowledged `receipt.json`.

Relative inputs resolve from the original source location and Azazel
fingerprints the files the job declares. If a file changes before the
worker starts, Azazel refuses the stale request.

Without `--wait`, submitting returns the durable sequence and planned
paths. The queued state means the files may still be pending. Run
`render-status` with the sequence to see the job state and its recorded
still path after success. For small PNGs, Slash prints an advisory when
every pixel has zero visible RGB. The queue status stays as recorded.

Slash uses Azazel's existing worker if the queue has one. For a client
that leaves an accepted job without dispatch, Slash starts that client's
one-shot worker and checks its startup against the queue's worker lock.
A paused queue stays paused. Startup diagnostics are in the queue's
`worker.log`.

`--wait` waits up to one hour. Ctrl-C stops waiting and the queue retains
the job. Release checks need a clean committed checkout and `SLAYER_SETS`.

`bin/slash colours --profile` shows the pinned libreadme snapshot and its
contrast targets alongside the active Charmtone samples.

Refine records the absolute source path next to its working set. The
reader, candidate assessment, preview request and later `final` all
resolve relative sidecars from that original directory. The working-set
bytes remain intact. Sidecars must remain available there, and Azazel
fingerprints them when each preview or final is submitted.

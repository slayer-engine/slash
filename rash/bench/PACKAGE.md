# rash/bench

rg search terms: bench, Slayer, NewSlayer, Assess, Draw, Size, NewSize,
Runner, NewExecRunner, clipEnd, gpu lane, preview, rash bench

**What it is.** The checkout's own slayer, run on a set file. `NewSlayer`
takes a checkout root and a `Runner`, and refuses a nil runner or a root
with no `bin/slayer`. `Assess` runs `bin/slayer assess SETPATH` in the
root.

`Draw` runs `game lane gpu -- bin/slayer draw SETPATH --out PICTUREPATH --width W --height H --rays R` in the root, so the draw
waits its turn on the GPU. `NewSize` holds W, H and R: 16 to 4096 pixels
a side and 1 to 16 rays.

**Where it sits.** A leaf: it imports only the standard library. It
knows nothing of rash's contracts or sessions and takes paths. Its mock
of `Runner` is in `slash/rash/bench/mocks`.

**Start reading at.** `bench.go`, whose declarations are the
specification. `clipEnd` is the one helper worth knowing.

**Notes.**

- A failed run is an error that wraps the runner's error and ends with
  the last 600 bytes of what was printed, cut on a rune boundary, since
  the reason is at the end.
- `NewExecRunner` uses `os/exec` with both streams together. A command
  that exits other than zero gives its output and the error. An empty
  argv is refused.
- `Draw` needs `game` on PATH. `Assess` needs no GPU.
- `Draw` refuses a nil `*Size` rather than panic.
- Tests use a mock `Runner` with the exact argv and directory, and real
  `true`, `false` and `sh` for the exec runner. They do not run slayer.

# rash/model

rg search terms: rash model, Model, Request, Reply, Replay, NewReplay,
ReplayCheckpoint, recorded replies, replay model, jsonl, body-ratio,
Manifest, NewManifest, Verify, Opener, Runner, Command, NewCommand,
NewExecRunner, pins, sha256, checkpoint manifest

**What it is.** What a model is to rash: something that answers one
request against one state with one reply. `Request` holds a contract, a
state and the person's words. `Reply` holds the raw bytes of an answer,
the checkpoint that gave them and how long it took. `Replay` is a model
that answers from recorded replies and needs no GPU. Its source is JSON
lines of `contract`, `state`, `request` and `reply`.

A request is matched
on the contract's name, the state's hash and the exact words, so two
requests on one state with different words get their own answers. The
`state` of a line goes through `contract.NewState`, so its hash is worked
out as a live state's is. Every replayed reply has the checkpoint
`replay` and a time of zero.

**The manifest.** The trained model is not behind a server. It is a
program run once per request, and a `Manifest` says what that is: the
contract and version it answers, the command, the directory and added
environment it runs with, and the weight files it must be running with,
each pinned to a SHA-256.

It is a small YAML file read strictly by
`NewManifest` (puzzlemouth's `yamlfile`): an unknown key, a repeated key,
a missing name, contract, command or directory, a version below 1, a
relative directory or pinned file, a sha256 that is not 64 hex digits,
and an environment name that is empty or holds an equals sign are each
refused, naming the file.

`Hash` is the SHA-256 of the source bytes
exactly as given, and is recorded with every answer. `Gate` is where the
result that qualified the checkpoint is written; with none, `Qualified`
is false.

`Verify` opens each pin through an `Opener` (`NewFiles` is the
disk), hashes it in a stream, closes it and compares without regard to
case. The first file that will not open, will not read, will not close or
hashes to something else ends it with a refusal that names the file.

**The command model.** `Command` is a second `Model` beside `Replay`.
`NewCommand` verifies the manifest first, so a `Command` that exists is
running with the files its manifest names. `Answer` refuses, before
running anything, a request whose contract name or version is not the
manifest's.

It then runs the manifest's command once through a `Runner`
with `{"source": STATE, "request": "words"}` on standard input, the state
as its JSON is, and the words written by `encoding/json/v2`. The reply is
standard output with the space trimmed, the checkpoint is the name, an at
sign and the first twelve digits of the manifest's hash, and the time is
measured around the run with the clock given. Empty output is a refusal.

`NewExecRunner` starts real processes: the directory given, the process's
own environment with the manifest's appended, standard error kept apart.
A non-zero exit is an error that wraps the exit and ends with the last
600 bytes of standard error, cut on a character's edge.

**Where it sits.** Imports `slash/rash/contract` and puzzlemouth's `yamlfile`.
Meant to be imported by `slash/rash/edits`, which asks a model for each turn.
Its mocks (`Model`, `Opener`, `Runner`) are in `slash/rash/model/mocks`. The
command takes no gpu lane: the program it runs does.

**Start reading at.** `slash/rash/DESIGN.md` for the loop, then `model.go`,
then `manifest.go` and `command.go`. `testdata/body-ratio.jsonl` is a
recorded three-turn session on the body-ratio contract.
`testdata/body-ratio.manifest.yaml` is a manifest of the documented
shape; its paths are made up and its two pins are real digests.

**Notes.** A line that is not such an object, a line missing one of the
four members, and two lines that answer one request are refused with the
line number. Blank lines are skipped. A refusal is a plain error and the
value returned with it is nil. The tests of the command run `cat` and
`sh` as real programs, so they need a Unix machine.

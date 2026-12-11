# rash/edits

rg search terms: edits, Session, NewSession, Ask, Keep, Undo, Redo,
Refresh, Turn, Word, Store, NewFolder, Judge, turns.jsonl, scene.set.yaml,
by-hand, append-only record, rash session

**What it is.** The session of the rash loop: the scene in hand, the
turns taken on it, and the person's keep, undo and redo. `Session.Ask`
takes one turn: the contract cuts a state, the model answers, the
contract parses and resolves, the judge checks. A turn whose report says
applied becomes the scene in hand. Every turn is recorded, applied or
not, with each verdict as it stood.

A reply that will not parse and an
action that will not resolve are turns with a failed verdict, not
errors. `Keep`, `Undo` and `Redo` record the person's word; `Refresh`
picks up an edit a person made to the scene file.

**Where it sits.** Imports `slash/rash/contract`, `slash/rash/model`, `slash/rash/check`
and `slash/rash/setdoc`; nothing imports it yet. It holds no state outside one
folder, reached through the `Store` interface. `NewFolder` is the Store
over a real folder; the mocks of `Store` and `Judge` are in
`slash/rash/edits/mocks`.

**Start reading at.** `session.go`, whose declarations and doc comments
are the specification. Then `ask.go` (the steps of one turn), `scene.go`
(scenes kept by hash), `record.go` (the record's lines) and `folder.go`.

**The folder.** `scene.set.yaml` is the scene in hand. `scenes/` holds
every scene the session has had as `HASH.yaml`, so undo and redo can
give one back. `turns.jsonl` is the record, one JSON object a line, in a
fixed key order, mode 0600, only ever appended to.

Events: `start`,
`turn`, `keep`, `undo`, `redo` and `by-hand`. A turn's `reply` is
written only when the reply did not parse; its `after` equals `before`
when the turn was not applied. `at` is UTC.

**Notes.**

- The order inside a turn is: files, record, then the session's own
  fields. The scene in hand does not move when the record cannot be
  written. A store that fails on the append leaves the new scene in the
  scene file; the next `Refresh` will take it as an edit by hand.
- `NewFolder` refuses on every call a name that is absolute, empty or
  has a `.`, `..` or empty element. It makes folders with 0700 and
  files with 0600. A symbolic link inside the folder is followed.
- Undo and redo read the stored copy back and refuse it unless it
  reads as a scene and hashes to the name it is kept under.
- `Refresh` compares bytes and only bytes. Any byte of the scene file
  that differs from the scene in hand's `Bytes` is a hand edit, even a
  change of spacing or a comment: the file becomes the scene in hand and
  the by-hand event is recorded. The next edit is spliced into the bytes
  the session holds, so a re-spacing that was ignored would be written
  away.
- `Store` is the only way the session touches disk. The folder opens a
  file for appending through an unexported field, `open`, so that a test
  in the package (`folder_internal_test.go`) can give it a file whose
  write or close fails.
- Tests: `session_test.go` (NewSession, Ask), `history_test.go` (Keep,
  Undo, Redo, Refresh), `folder_test.go` (NewFolder, on a temporary
  folder), `folder_internal_test.go` (Append on a failing file).

  `whole_test.go` (a whole session on a real folder),
  `property_test.go` (rapid, and the anti-tests that show its checks
  notice a wrong scene, a lost record, a doubled turn and a write to the
  record).

  `fixture_test.go` holds the scripted turns the mocks are set
  up from. Each test has an anti-test that changes one input and expects
  the opposite.

# rash: the loop, slice 1

rash turns a request in plain words into one small typed edit to the
scene in hand, checks it, and keeps a record. A local model chooses the
edit; code does the arithmetic and the checking.

Slice 1 is the whole loop on one contract with no model: a recorded
reply stands in for the model. It has no command and no picture yet;
those come next and sit on these packages.

## One turn

1. The contract cuts the scene down to the small state a model is shown
   (for body-ratio: two numbers).
2. The model answers the request against that state with one action, or
   with the empty action when the request is not an edit.
3. The contract parses the reply. A reply that is not exactly one action
   is refused here ("shape").
4. The contract resolves the action against the scene: all arithmetic
   and every bound. A value out of range is refused here ("bounds").
5. The checker reads the new scene with slayer's own reader ("read"),
   assesses it ("assess"), and confirms that nothing changed except
   what the action names ("preserved").
6. A turn that passes becomes the working scene. Whether it is what the
   person meant is not something code can know; that verdict is
   recorded as not verified.
7. `keep` records the person's yes, `undo` their no. Neither is implied
   by typing the next request.

## The packages

- `slash/rash/setdoc`: a set file held as its YAML tree. Reads and writes one
  value at a path, keeps order and comments, and says which values
  differ between two documents.
- `slash/rash/contract`: what a contract is. The cut, the schema, the parse
  and the resolve belong to it. Its mocks are in `slash/rash/contract/mocks`.
- `slash/rash/contract/bodyratio`: the first contract. One of two body ratios
  of an adult human, by `field`, `op` and `value`; ops are set, add and
  multiply, in decimal arithmetic. Its bounds are the manufactory's own.
- `slash/rash/model`: what a model is, and the replay model that answers from
  recorded replies.
- `slash/rash/check`: the verdicts code can give, and the report of a turn.
- `slash/rash/edits`: the session. The scene in hand, the append-only record
  of turns, keep, undo and redo.

## Rules these packages hold to

- A model's reply is data. It is parsed into an action or refused. It
  is never run.
- Same scene and same action give the same bytes.
- The first attempt's outcome is recorded as it was. Nothing is retried
  silently.
- The record is private to its owner (mode 0600) and append-only.

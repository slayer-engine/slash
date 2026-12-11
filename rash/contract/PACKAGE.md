# rash/contract

rg search terms: rash contract, Contract, Action, State, NewState,
canonical JSON, state hash, body-ratio, cut, schema, parse, resolve

**What it is.** What a contract is to rash: one narrow kind of edit a
model may be asked for. `contract.go` declares the `Contract` and
`Action` interfaces and the `State` type. A `State` is the
small piece of a scene a model is shown, held as canonical JSON.

`NewState` marshals a value with `encoding/json/v2`, refuses anything
that is not a JSON object, and writes the keys in sorted order, so the
same value always gives the same bytes. `State.Hash` is the SHA-256 of
those bytes in hex; the replay model uses it to match a request.

**Where it sits.** Imported by `slash/rash/model`, `slash/rash/check`, `slash/rash/edits`
and the contracts themselves (`slash/rash/contract/bodyratio`). It leans on
`slash/rash/setdoc` for the document the interface methods take. Its mocks
are in `slash/rash/contract/mocks`.

**Start reading at.** `slash/rash/DESIGN.md` for the loop, then `contract.go`.

**Notes.** `State` is the only type here that is not an interface; `Contract` and
`Action` are implemented elsewhere. `contract_test.go` holds the unit
tests, an anti-test for each, and two property tests: the order keys
are inserted in does not change the state, and a changed value changes
the hash. A refusal is a plain error and the state returned with it is
nil.

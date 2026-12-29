# rash/check

rg search terms: check, Report, Verdict, Standing, Checker, NewChecker,
NewShapeRefusal, NewBoundsRefusal, NewDeclined, NewSetReader, NewSetReaderOver, Applied, preserved, shape,
bounds, read, assess, meaning not verified, rash turn report

**What it is.** The verdicts code can give on one turn of the rash
loop, and the report that holds them. A `Report` holds its verdicts in
a fixed order: shape, bounds, read, assess, preserved, meaning.
`TargetMismatch` adds a requested-target verdict before meaning, and
`ForWholeSet` leaves out a preserved verdict that passed. Each has a
`Standing`: ok, failed, not run or not verified.

`Checker.Check` gives the three that need a scene: read (slayer's own
set reader accepts the new scene), assess (the assessor says it will
draw) and preserved (no value changed except at the paths the contract
allowed). Meaning, whether the edit is what the person meant, is always
not verified.

`NewShapeRefusal`, `NewBoundsRefusal` and `NewDeclined`
make the reports of turns that ended before the checker ran; none of
them can fail, and the first two take the refusing error's text.

**Where it sits.** Imports `slash/rash/setdoc` for the document type and
slayer's `set` package for its `set.Reader`. `slash/rash/edits` calls it
for each turn, and cmd/slash's rash loop builds its checker with
`NewSetReaderOver` on the shell's one set reader. `Reader` and `Assessor`
are interfaces so tests can stand in for slayer; their mocks are in
`slash/rash/check/mocks`.

**Start reading at.** `check.go`, whose declarations and doc comments
are the specification. `Line` is the report as one printed line, such
as `shape ok, bounds ok, read ok, assess ok, preserved ok, meaning not
verified`; a failed verdict is followed by its detail in brackets.

**Notes.**

- `Applied` is true only when shape, bounds, read, assess and preserved
  all passed. A declined turn is not applied: there is nothing to apply.
- Assess is not run when read failed. Preserved is worked out whether
  or not read passed, because it does not need slayer.
- The paths a failed preserved names are sorted and joined with a comma
  and no space, as `b,c`.
- `Check` returns an error only when the two documents cannot be
  compared. A document's bytes cannot fail, so the comparison is the one
  way. Make it fail in a test with a value that is not readable, such as
  binary text that is not base64.
- `NewSetReaderOver` reads through the `set.Reader` it is given, slayer's
  own `set.DefaultReader()` when that is nil, and keeps only the error.
  `NewSetReader` is `NewSetReaderOver(nil)`. A test hands it a
  `set/mocks.MockReader` to make a read refuse.
- Tests: `check_test.go` (the declarations), `checker_test.go` (Check,
  with mocks that count calls), `property_test.go` (rapid). Each test
  has an anti-test that changes one input and expects the opposite.

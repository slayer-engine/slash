# rash/setdoc

rg search terms: setdoc, Document, NewDocument, Path, NewPath, WithNumber,
Changed, set file, yaml.v3 Node, flow style, pretty-printed JSON, splice,
layout-preserving edit, rash document

**What it is.** One set file held as the bytes it was read from, beside
their `gopkg.in/yaml.v3` Node tree. `NewDocument` reads it; `Number`,
`Keys` and `Has` look at one value by a `Path`; `WithNumber` gives a new
Document with one number set; `Bytes` and `Hash` give the bytes and their
SHA-256; `Changed` names the dotted paths whose decoded values differ
from another Document. A Document is never changed after it is made.

**Where it sits.** A leaf: it imports only yaml.v3 and the standard
library. `slash/rash/contract/bodyratio` and `slash/rash/check` lean on it.

**Start reading at.** `document.go`, whose declarations are the
specification. `tree.go` holds the helpers: `lookup`, `offset`, the
splices `replaceNumber` and `addKey`, `held`, and `values`, which
flattens a tree for `Changed`.

**Notes.**

- `Bytes` is the file as it was read, never a re-encoding. `WithNumber`
  splices the new number's text into those bytes: an existing number is
  found by the node's line and column and replaced in place.

  A new key is put in just before the mapping's first key, written as
  that mapping is written (block: `key: value`, a newline and the first key's indent;
  flow: `key: value, `; empty `{}`: just inside the brace). The new key is
  in double quotes when the first key is, and always in an empty `{}`.
- Every splice is read back with `NewDocument` and checked: the only
  paths `Changed` reports against the old document are the target and the
  mappings above it, and `Number` at the target is the value asked for.

  Otherwise `WithNumber` refuses ("could not be placed in the file without
  disturbing it") and gives nil. A number shared by an alias, a tagged or
  anchored number, and a file whose lines the YAML reader counts
  differently from newline all end in that refusal.
- A number is written as the shortest decimal that reads back to the same
  float64, with no exponent. `WithNumber` also refuses NaN and infinity.
- `Changed` compares sequences whole at the sequence's own path, and
  numbers as numbers (1 equals 1.0, inside lists too). A path does not run
  through an alias: `Has` is false below one, while `Changed` reads
  aliased values at their own paths.
- A `Path` has at least one key, so the keys of the top mapping cannot be
  listed with `Keys`. A key that holds a dot reads the same as two keys.
- Tests: `document_test.go` (each test with an anti-test),
  `property_test.go` (rapid).

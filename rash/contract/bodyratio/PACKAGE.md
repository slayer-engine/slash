# rash/contract/bodyratio

rg search terms: body-ratio, bodyratio, Editor, Edit, shoulder_breadth_ratio,
hip_breadth_ratio, ProportionRange, applyDecimal, field op value, set add
multiply, rash contract

**What it is.** The first contract of the rash loop. It lets a model ask
for one edit to one of two body ratios of an adult human in a scene:
shoulder breadth or hip breadth. An answer is `field`, `op` and `value`;
the ops are `set`, `add` and `multiply`. `Editor` implements
`contract.Contract`; `Edit` implements `contract.Action`.

- `Cut` reads the two ratios of the one recipe under `scene.recipes`
  that has a `human` key and gives the state a model is shown: exactly
  `hip_breadth_ratio` and `shoulder_breadth_ratio` with their numbers. A
  ratio absent from `proportions` reads as 1. No human recipe, or more
  than one, is refused.
- `Schema` is a JSON Schema (draft 2020-12): the empty object, or an
  object with exactly `field` (an enum of the state's keys, sorted),
  `op` and `value`. The bytes are the same on every call.
- `Parse` takes a reply that is one JSON object and nothing after it.
  `{}` is the empty edit. Anything else must be exactly the three keys,
  with a field the state holds, a known op and a number for `value`. A
  repeated key is refused by `encoding/json/v2`, not by code here.
- `Resolve` reads the current number, works the op in exact decimal
  arithmetic (`math/big.Rat`, ported from `finetuning/cmd/refine-human`), refuses a
  result outside the manufactory's range, and writes it with
  `setdoc.WithNumber`. It gives the new document and the one dotted path
  it wrote. The empty edit gives the document itself and no paths.

**Where it sits.** Imports `slash/rash/contract`, `slash/rash/setdoc` and
`manufactory/manufacture/animals/vertebrates/mammals/primates`, which declares the
ranges. The bounds are not copied here: `primates.ProportionRange`
reads the same table `AdultProportions` enforces. `slash/rash/edits` and the
checker use it through the `Contract` interface.

**Start reading at.** `slash/rash/DESIGN.md`, then `editor.go`. The wire names
and the file keys are the `ratios` table at the top of `editor.go`.

**Notes.**
- Every refusal is a plain error beginning `slash/rash/contract/bodyratio:`
  and gives nil with it.
- The instruction is written from `actionInstruction` in
  `finetuning/cmd/refine-human`, with one sentence added for an unrelated question,
  and its last sentence says only that the current controls follow.
- `testdata/human.set.yaml` is a real scene: hip 0.98, shoulder 1.03,
  recipe `specimen`. `editor_test.go` replays a three-turn session on
  it: set hip to 1.04; an empty edit; multiply shoulder by 1.02, which
  is exactly 1.0506. `property_test.go` holds the rapid properties:
  deterministic resolve, one changed path, a set inside the range reads
  back, a result outside it is refused and never written.
- `Edit` has no usable zero value; `Parse` makes them.

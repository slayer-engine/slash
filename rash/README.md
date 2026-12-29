![Rash — ask in words, get one checked edit.](../doc/media/rash-banner.png)

_One edit of the kind rash's camera-film contract makes, asked for as "a
view half as wide": the film's `wide` from 40 to 20 degrees, and every
other byte of the scene as it was. Both sides are ray-traced with Slayer;
this edit was made by hand, as the contract makes it.
[Before](../doc/media/rash-before.yaml) · [after](../doc/media/rash-after.yaml)_

# Rash

Rash (`github.com/slayer-engine/slash/rash`) turns a request in plain words
into one small, typed edit to the scene in hand, checks it, and keeps a
record. A local model chooses the edit. Code does the arithmetic, holds
every bound, and checks that nothing changed but what the edit names.
Whether the edit is what the person meant is theirs to say: `keep` records
their yes and `undo` their no, and neither is taken from the next request.

**[Design](DESIGN.md)** · **[Slash](../README.md)** · **[The shell's rash](../cmd/slash/PACKAGE.md)** · **[Slayer engine](https://github.com/slayer-engine/slayer)**

## One turn

1. A contract cuts the scene down to the small state a model is shown.
2. The model answers with one action, or with none when the request is not
   an edit.
3. The contract parses the reply and refuses anything that is not exactly
   one action, then resolves it against the scene: the arithmetic and
   every bound.
4. The checker reads the new scene with Slayer's own reader, assesses it,
   and confirms that nothing changed except what the action names.
5. A turn that passes becomes the scene in hand.

`slash refine FILE` opens this loop on a copy of the scene, in a session
folder of its own; the original is never written. At slash's prompt,
`refine FILE` and `rash --scene FILE` do the same.

## How it works, in two recordings

### One turn, and taking it back

![Rash refines a human scene: one request, one action, six verdicts, then log, undo and redo.](../doc/tutorials/media/05-rash-edit.gif)

```sh
slash refine $TOUR/rash-body.set.yaml --replay $TOUR/rash-body.replay.jsonl
```

`$TOUR` is [the tutorials folder](../doc/tutorials/README.md), which holds
[the scene](../doc/tutorials/rash-body.set.yaml) and [the recorded
reply](../doc/tutorials/rash-body.replay.jsonl). `--replay` answers from
that recording instead of a model, so the recording comes out the same
every time; without it, the checkpoint slayer's settings name answers.

The request is *Set the hip breadth multiplier to 1.04, keeping shoulder
breadth unchanged.* The turn prints three lines, the steps above made
visible:

```
1  body-ratio, replay, replay, 0.0s
   hip_breadth_ratio set 1.04
   shape ok, bounds ok, read ok, assess ok, preserved ok, meaning not verified
```

The first is the turn's number, the contract, what answered, its
standing (a checkpoint is `qualified` or `unqualified`; a recording is
`replay`) and the seconds it took. The second is the one action, parsed
and resolved: the arithmetic is code's, not the model's.

The third is the checker's report. Shape and bounds are the contract's
own checks; read is Slayer's reader taking the new scene; assess is
Slayer judging it will draw; preserved is every other value unchanged.
Meaning is never ok from code: whether the edit is what you meant is
yours, and `keep` says so.

The red line after it, `no Azazel queue configured`, only says no
preview was queued: with `SLAYER_QUEUE` set, each applied turn queues a
small draw of the scene in hand. `log` lists the turns, `undo` takes the
last one back and `log` shows it undone, and `redo` returns it. Nothing
is ever removed from the record.

### A session from a stock specimen

![Rash opens a planetary gearbox, lists its cameras, accepts a new one and shows the scene in sextants.](../doc/tutorials/media/04-rash.gif)

`slash rash planetary gearbox` opens a session on a specimen from the
manufactory's catalogue, which needs no model. `status` names the camera
in use and the turns so far; `cameras` lists the scene's own cameras.

`camera exploded` proposes switching to one; `accept` applies it as a
turn (`discard` drops it), and `show` draws the scene in hand in the
terminal, to orbit with <kbd>W</kbd> <kbd>A</kbd> <kbd>S</kbd>
<kbd>D</kbd> and leave with <kbd>Q</kbd>. With a model configured, the
same session takes requests in words.

## What is here

- `setdoc/` holds one set file as the bytes it was read from beside its
  YAML tree. It reads and writes one value at a path, keeps order and
  comments, and says which values differ between two documents.
- `contract/` is what a contract is: one narrow kind of edit a model may be
  asked for, and the state it is shown, as canonical JSON with a hash.
  - `contract/bodyratio/` edits one of two body ratios of an adult human,
    within the manufactory's own bounds.
  - `contract/camerafilm/` edits one of the five numbers of a scene's film:
    width, height, rays, exposure and `wide`. It refuses a fractional pixel
    or ray count.
  - `contract/humanpatch/` edits one human recipe in a set: its stature,
    and its shoulder, hip and nasal breadths against the reference
    dimensions.
- `model/` is what a model is to rash, the replay model that answers from
  recorded replies, and the command model that runs a pinned checkpoint.
- `check/` is the report of a turn: its verdicts in a fixed order (shape,
  bounds, read, assess, preserved, meaning, and a requested-target
  verdict before meaning when a request named a value), each ok, failed,
  not run or not verified. Meaning is never ok from code alone.
- `edits/` is the session: the scene in hand, the record of turns that is
  only ever added to, and keep, undo and redo.

Running slayer itself is slayer's: rash calls `door/bench`, whose
`bench.Slayer` assesses and draws a set file with the checkout's own
`bin/slayer`, and whose `door/bench/mocks` stand in for it in tests.

Each package has a `PACKAGE.md` that says what it is and where it sits.

# Slash in a terminal

Slash is a shell for a slayer checkout: it walks the checkout, says what
each package is, browses what the manufactory makes, checks code, and
opens Rash to describe and edit scenes. These short recordings show each
part; the commands under each are the ones in the picture.

## Before you start

Slash and slayer are separate checkouts. Build slash from its checkout
and put it on your path, and build slayer's own binary in the slayer
checkout, which slash runs to check and draw:

```sh
go build -o bin/slash ./cmd/slash              # in the slash checkout
go -C door build -o ../bin/slayer ./cmd/slayer # in the slayer checkout
```

Open slash from inside the slayer checkout, or from anywhere with
`SLAYER_CHECKOUT` set to it. In the recordings, `$TOUR` is this folder,
so `$TOUR/console.set.yaml` is the [still life](console.set.yaml) beside
this page. Use a terminal and font that draw coloured sextants.

## 1. Open slash and preview a scene

![Slash opens in a slayer checkout, shows its help, completes a command and orbits a still life drawn in sextants.](media/01-slash.gif)

1. Run `slash`. The banner names the checkout, its remote, the branch it
   watches for incoming work, and the local MCP address that serves Taxa
   and Code to other tools.
2. Type `help slash` for the commands that make and draw a scene.
3. Type `prev` and press <kbd>Tab</kbd>; slash completes commands and
   paths, and never offers a path outside the checkout.
4. Run `preview $TOUR/console.set.yaml`. The scene is drawn in the
   terminal. <kbd>W</kbd> <kbd>A</kbd> <kbd>S</kbd> <kbd>D</kbd> orbit the
   camera's aim, <kbd>R</kbd> resets it and <kbd>Q</kbd> goes back.

A preview writes no picture file; it keeps its work in slayer's cache
(`SLAYER_CACHE`). `render FILE` queues a preview draw and `final FILE` a
draw at the set's own quality. [Sketch, refine and draw](../slash-render-workflow.md)

## 2. Find a constructor in Taxa

![Taxa finds the orca, lists its options, prints its set stanza, and browses the whales.](media/02-taxa.gif)

1. `taxa search orca` gives the orca's place in the taxonomy,
   `taxa/vertebrates/mammals/whales/orca`.
2. `taxa orca --help` lists its parameters: name, type, default, range.
3. `taxa orca --seed 7 --pose spy-hop` prints the set stanza that would
   place it, checked by slayer's own reader. Add `> orca.set.yaml` to
   keep it; another seed gives another animal.
4. `taxa` enters the browser. `ls` lists the taxa, `cd` moves (with
   <kbd>Tab</kbd>), and `ls -l` shows each constructor's parameters. A
   bare `cd` goes to the top, and `cd ..` from there leaves.

Taxa reads the manufactory's own list of what it makes; it holds no list
of its own, and nothing is drawn.

## 3. Inspect and test code

![Slash lists a package's symbols and tests, names the test it would run, and reads coverage from a saved profile.](media/03-code.gif)

Package names are relative to the slayer checkout, such as
`render/progress`. Inside slash type the commands bare; from your own
shell put `slash` in front, as the recording does.

```sh
slash code symbols render/progress
slash code tests render/progress
slash code test render/progress Due --dry-run
slash script $TOUR/inspect.slash
```

`code test` takes a test or subtest name, a function, a method or a type.
Slash runs the tests Game's collected reach says touch it, or, without a
collection, the tests whose source names it (`code collect PACKAGE`
measures reach, one test at a time). [The script](inspect.slash) reads
the [saved profile](progress.cover) of a real `render/progress` run, so
it needs no tests lane. [Code checks from Slash](../slash-code.md)

## 4. Describe and edit a scene with Rash

![Rash opens a planetary gearbox, lists its cameras, accepts a new one and shows the scene in sextants.](media/04-rash.gif)

1. `slash rash planetary gearbox` opens a session on a stock specimen
   from the manufactory's catalogue; it needs no model.
2. `status` names the camera in use, and `cameras` lists the scene's own.
3. `camera exploded` proposes one; `accept` applies it as a turn, and
   `discard` would drop it.
4. `show` draws the scene in hand. <kbd>W</kbd> <kbd>A</kbd>
   <kbd>S</kbd> <kbd>D</kbd> orbit and <kbd>Q</kbd> goes back.

![Rash refines a human scene: one request, one action, six verdicts, then log, undo and redo.](media/05-rash-edit.gif)

`slash refine $TOUR/rash-body.set.yaml --replay $TOUR/rash-body.replay.jsonl`
opens the edit loop on a copy of [a scene](rash-body.set.yaml), with [a
recorded reply](rash-body.replay.jsonl) answering in place of a model so
the recording is the same each time. One request gives one action and
the checker's six verdicts; `log`, `undo` and `redo` walk the record.

The red `no Azazel queue configured` only means no preview was queued;
set `SLAYER_QUEUE` to have each turn drawn. What each printed line means:
[how Rash works](../../rash/README.md#how-it-works-in-two-recordings).

## 5. The rest of Rash

Each of these is one recording. The first ten need no model.

- [Finding your way](media/06-rash-help.gif): `help`, `?`, and *what's in the
  scene?* A question that begins with *how could I* gets an answer, and changes
  nothing.
- [Three ways in](media/07-rash-from-slash.gif): `refine FILE` and
  `rash --scene FILE` from Slash's prompt, and `--dry-run` from your own shell.
- [Cameras](media/08-rash-cameras.gif): go to one, accept it, try another, throw it
  away, and then slide the camera sideways in words.
- [A gadget and its parts](media/09-rash-gadget.gif): what parts it has, the
  exploded view, *show only sun gear*, and back together.
- [Looking round](media/10-rash-sextants.gif): the viewer, inside a session and
  outside of one.
- [Render it](media/11-rash-render.gif): a preview, then the finished picture,
  through [Azazel](https://github.com/slayer-engine/azazel).
- [The catalogue](media/12-rash-catalogue.gif): *list turbines*, open one, look at
  it, and queue a picture.
- [Machines from a sentence](media/13-rash-machines.gif): a seven-sided Napier
  Deltic, a Wankel with three rotors, and what it says to ninety-nine.
- [An exhibit](media/14-rash-exhibit.gif): the reactor and turbines of NS Savannah.
- [Voxels](media/15-rash-voxel.gif): turn a grid that is there already, resize it,
  and take that back.

For the last three a model on the same machine wrote the thing. The time spent
waiting for it has been cut.

<table>
<tr>
<td width="33%" valign="top"><a href="media/16-rash-workshop.gif"><img src="media/16-rash-workshop.png" alt="A copper drum between two spoked flywheels on one shaft."></a><br><i>invent a winch with two flywheels</i></td>

<td width="33%" valign="top"><a href="media/17-rash-scenery.gif"><img src="media/17-rash-scenery.png" alt="A brick hall between two tall grey towers with a purple band."></a><br><i>a fictional power station with two cooling towers</i></td>

<td width="33%" valign="top"><a href="media/18-rash-engine.gif"><img src="media/18-rash-engine.png" alt="Three cylinders in a row, cut open, over a crankshaft with a flywheel."></a><br><i>design a new three-cylinder inline engine</i></td>
</tr>
</table>

## Re-record the GIFs

From the root of the slash checkout, with vhs 0.12 or later, bash, the
Iosevka Term font, slash on the path and a clean slayer checkout with
`bin/slayer` built (a clean one, so nothing of your machine shows):

```sh
export SLAYER_TOUR=/path/to/clean/slayer TOUR="$PWD/doc/tutorials"
export SLAYER_CACHE=/path/to/a/cache/folder
vhs validate doc/tutorials/*.tape
for tape in doc/tutorials/*.tape; do vhs "$tape" || break; done
```

Each tape says the same in its opening comment. The Rash tapes make a
scratch folder beside the slayer checkout for their session and remove
it when they end. [vhs](https://github.com/charmbracelet/vhs)

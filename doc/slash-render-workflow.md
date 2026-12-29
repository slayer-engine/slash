# Sketch, refine and draw

[Set up Slash and Slayer](tutorials/README.md) in separate
checkouts. The commands below use `slash` on your path and
`SLAYER_CHECKOUT` set to the absolute path of the Slayer checkout.
For a first preview, use the [terminal tutorial](tutorials/README.md).

When you open Slash in a terminal, its startup banner prints a local MCP
URL. Add that URL to an editor or agent that supports Streamable HTTP.
It can search Taxa, inspect constructor parameters, and produce valid
set YAML for use in a scene. The same endpoint serves Code checks for
the open checkout. [Slash MCP guide](slash-mcp.md)

Run `slash rash` to start a picture and keep working on it in one conversation.
Describe the picture at the first prompt. Rash opens the resulting set for
editing and prints the preview path and render job. With the Wren Tarn
collection installed, a session can start like this:

```text
Create an alpine lake from the shore overlook, with a survey floatplane beside a timber dock.
Bring the camera down to dock height and keep the reflection.
accept
render it
```

Type `cameras` to list the scene’s authored viewpoints. `camera NAME`
previews an exact choice without calling a model. A conversational framing
request sends the local selector the available cameras and their positions.

`prompt` prints the original artist brief for a native sketch and the
receipt path. New native receipts also record each local chat request’s
system and user messages, model, and decoding configuration. `log` shows
the editing turns in this session.

`undo` restores the previous working set. With `slash`
on your PATH, you can start `slash rash` from any folder. To revisit a
saved sketch, run `slash refine /path/to/rash.yaml` and type `prompt`.

For native subjects with selectable detail, try `give the trees more detail`,
`use demo detail for the nearest spruce`, or `use clumps for the background
conifers`. A named placement, species, or family can identify the subjects.
Relative detail moves one step through each constructor’s supported levels.
Rash uses the current camera and authored positions for spatial choices.

If it needs an exact name, choose one from the reply. Review the preview,
then `accept`, `discard`, or `undo` an accepted change. Imported meshes keep
their authored geometry.

Try `keep the whole plane and its reflection in frame` to measure an
authored subject’s full extent through the active rectilinear camera.
Rash can adjust the aim while keeping the named camera, eye and lens.
Add `widen the lens if needed` to allow a wider conventional pinhole.

The receipt records the edge margins before and after. A mean-water
reflection margin measures room in the image. Check the preview for
occlusion and waves.

Use `slide the camera 5 metres left` for an exact horizontal move.
This preserves height, direction and lens. Accept the slide before
asking Rash to fit the subject from the new position.

Start with the subject and a camera idea. A beach hut can sit on the
waterline in a wide establishing shot, or fill the frame with the
cliffs behind it. Give Rash the distinction you care about. Keep
Slayer implementation and release questions in the development shell.

From a built checkout, open `slash`. A configured authoring
model turns a request into a checked set. A configured queue gives
it a small preview. For an existing set, start directly with `render`.

```text
sketch a clay ball under one warm side light
render --wait sets/clay-ball.yaml
refine sets/clay-ball.yaml
```

For a dark terminal, open the editor with
`slash refine --theme charmtone-dark sets/clay-ball.yaml`. Use
`charmtone-light` on a light terminal. Both use the existing CharmTone
palette. The prompt highlights the commands you can type. Piped output
stays plain.

At `rash>`, type `help` or ask “What can I do here?” Ask “What's in the
scene?” to see the names of the objects, lamps and cameras in your set.
Press Tab on an empty line for suggestions or after a prefix to complete a
command or an example from the current set. Enter sends the completed line.
Try these lines with the clay-ball sketch and inspect the previews as you go.

```text
Add 7 degrees to the field of view.
Add two balls.
accept
render it
```

The film change goes through the camera specialist. The second request
asks a local model for a proposed revision. In this example, Slayer
keeps the source set and validates the two new sphere entries before
drawing a preview. Type `accept` to use a sketch, `discard` to drop it,
or `undo` to step back after an edit. You can continue talking at the
same prompt. The `Working set` line points to your edited copy.

`render it` queues the final image and prints the job number and output
path. To wait for a final from the outer Slash shell, use
`final --wait PATH`; to check a submitted job there, use
`render-status NUMBER`.

For a larger change to the composition, use
`sketch --from FILE give the shelter a broad roof on four thin posts`.
Slash uses the current inline set as a starting point and previews a
separate candidate. It prints the changed paths so you can compare
what the model did with what you asked for.

A change can fit the schema and still be the wrong picture. During a
native run a request for 53 degrees returned the original 31 degrees.
For a literal request in this form, the shell compares the proposed
scene with the stated target and records a mismatch before drawing.
For less explicit directions, review the actual change and picture.

## Terminal previews

`slash preview scene.set.yaml` opens a sextant preview directly in the
terminal. In Slash, use `preview FILE`. In an interactive Rash session,
`show` opens the working set. Press **W A S D** to orbit a still camera's
authored aim point, **r** to reset, **c** to switch cameras, **e/E** to
adjust exposure, **?** for help, and **q** to return to the prompt.

Console inspection uses a temporary camera. It renders directly to the
terminal, uses CPU by default, and generates no PNG or Azazel job.

Use `--label 'First pass 👩‍🚀'` for a caption or `--emoji 1F30A` for a
color glyph composited into the preview. In Rash, try `preview First pass`
or `preview emoji 1F30A`. Color glyphs use the installed Apple Color Emoji
font and support single code points. The terminal chooses its own font
for captions and needs sextant glyphs to display the picture.

At the Rash prompt, `status` shows the active camera, working file and
pending decision. `queue preview` still sends a preview through Azazel.
At the Slash prompt, `help slash` lists the workflow. `taxa search TERM`
lists constructor paths, and `taxa PATH --help` opens a match directly.

## Native scene planning

To compose a new scene from named Slayer assets, configure a loopback
planner in `native-models` next to your Slayer config. This companion
works with an existing config shared by older Slayer releases.

```text
rash-planner-mode auto
rash-planner-endpoint http://127.0.0.1:8080/v1
rash-planner-model Ternary-Bonsai-27B-Abliterated-LowDeg-Q2_0.gguf
```

Use the exact model ID advertised by your local server. Auto sends longer
briefs or multiple matched subject and setting phrases to the planner.

Small requests use the existing local author. Use `always` to plan every
eligible new brief and `off` to disable planning. Layout uses local
`qwen3.5:4b` by default. Use `rash-layout-endpoint` and
`rash-layout-model` to select another local layout service. Companion
values take precedence over the same keys in the main config.

The planner searches installed constructors and the local YAML sets and
vehicle profiles under `SLAYER_SETS` or the Slayer `sets` setting. Point
that setting at the `sets/` directory in [Assets](https://github.com/slayer-engine/assets). Beside
an authored set, a file of the same basename ending in `.native.yaml`
can supply a `summary`, `tags`, `placement_notes` and named
`landmarks` with `east`, `north`, `up` and optional `note`.

Use map coordinates in metres. A vehicle companion can declare
`size_m` as width, depth and height. Camera names come from the scene.

The planner chooses assets and the layout model places them in groups of
up to four. Slash saves the checked set and `native-plan.json` with the
choices and each group’s reply, then hands the preview to Azazel.
Slash uses Game’s shared GPU lane for each local planner or layout call
and gives it back when the answer returns.
The same path is available from `new sketch` in refine.

## Gadget assemblies

At `rash>`, type `gadget catalog` to browse the installed mechanisms.

The collection includes reciprocating piston, radial piston, Wankel
rotary, turbine and civil marine nuclear exhibits. The populated
catalogue reads the embedded assembly profiles. An ID opens a working
copy. Family searches offer named specimens. Radial describes how
piston cylinders are arranged. The Mazda rotary exhibits use a rotor
moving inside a housing.

Type `list tur` and press Tab to complete `list turbines`. Press Enter
to list the family, then type `ge-genx-2` and press Tab to complete
`ge-genx-2b-display`. The specimen opens when you press Enter.

For a station scene, ask “show me a nuclear power station”. The San
Onofre exhibit comes from the configured Slayer sets collection. The
marine exhibits depict ships’ propulsion trains. Both are authored
visual studies.

To author a new mechanism, type `design a new engine`. Rash asks which
family to design. You can also ask for the family directly.

```text
design a new three-cylinder inline engine
design a new two-stage turbine with copper blades
```

For an inline engine, local Qwen chooses the cylinder count, bore,
stroke, rod length, spacing and crank phases. For a turbine, it chooses
each row’s blade and vane counts, the blade finish and the stage spacing.
Slayer turns those choices into a new portable assembly, solves its
motion, and renders a preview. The scene folder holds the model’s
choices, the native mechanism, its set, and the verification record.

The checks concern visible geometry and inspection motion. Fuel
consumption, shaft power and thermal performance are outside this
workflow.

Ask for a rotor count or a polygonal opposed-piston layout to start a
new visual study. “I want a 16 rotor rotary” uses the native rotor
and housing geometry. “A 7-sided Napier Deltic” constructs one
opposed-piston bank per side. Counts are bounded to 1–36 rotors and
3–12 sides. The Deltic-inspired concept is a posed cutaway. Original
radial designs still need qualification.

For an original arrangement, describe the parts together. “Build a winding machine with
a copper drum and three brass pulleys on a steel shaft” asks the authoring model for
part names, sizes, finishes, placements and repetitions. Slayer builds a portable gadget
assembly and queues a sketch. Its folder includes the model’s draft and the checked
`workshop-plan.json`. The checks cover display geometry and framing.

## Composing scenery

At `rash>`, try “Okay, let’s build a distillery on an island with an
arbor.” The model chooses named scenery groups and their layout.

Slayer turns them into geometry, seats the structures on the island
and reports any spacing adjustments. The scene folder contains
`scenery-plan.json` with the original brief, model reply and resolved
plan. Another brief can use the same forms for a snowy signal yard
with a workshop, domes and trees.

To refine an element, try `move the arbor 2 metres east`. A unique
name identifies the group. Inspect the proposed preview, then type
`accept` or `discard`. Use `undo` to restore the previous position.

## Changing subjects

You can start a different subject inside `rash>`. Rash prints the previous
working set's path and opens a fresh copy of the new sketch.

```text
new sketch make me a planetary gearbox
list gadgets
what parts does reduction have?
show reduction exploded
accept
show only reduction/sun-input/sun of reduction
accept
undo
```

The gearbox starts from Slayer’s authored fixed-ring assembly. Part names
and views come from the solved mechanism. You can select one part by its
full ID or use a unique short name. If “show the gearbox exploded”
matches two placements, reply with the placement name at the next prompt.

For a model-designed layout, try
“new sketch make a gadget display with a gallery plinth on the left and a
label on the right.” Local Qwen chooses a position for each library part.
Slash checks the IDs, spacing and requested side, and keeps the original
library, model reply, generated assembly and scene together.

## Voxel grids

Start with “new sketch make a voxel arch of golden stone with an opening
all the way through and two blue pillars.” Local Qwen chooses arch and
opening dimensions and colors. Slayer carves the grid, checks the
aperture against its filled cells, and writes a MagicaVoxel file.

The saved native carve spec can be edited and rerun with `slayer voxels
carve`. For other voxel subjects, local Qwen can design a sculpture with
colored boxes, ellipsoids, and cutouts. Rash fits a canvas around the
design and checks whether its colors survive carving. Look at the
preview to judge the likeness. A trial mushroom rendered as disconnected
blocks even though it passed those checks.

You can also open an existing set that places a `.vox` asset
under `scene.world.voxels`. Voxel draws use the CPU renderer. For a
newly generated grid, try these requests at `rash>`.

```text
describe voxel grids
Turn the voxel grid sculpture to 45 degrees clockwise.
Resize the voxel grid sculpture to 0.06 metres per cube.
undo
redo
```

Use the grid's exact name. Heading needs an authored `turn` quantity
in degrees. Cube size is the physical length of one voxel side. Both
commands check and record one change against the current working copy.
The preview request fingerprints each `.vox` asset used by the set.

The working copy resolves relative inputs from the original set's
directory. When exporting the working YAML, copy its referenced `.vox`
files to the same paths relative to the exported set. Palette and cell
edits require an asset-variant workflow that keeps a separate immutable
`.vox` for each history state.

## Models

Whole-set authoring and checked edits use different prompts. Authoring
can use a local chat model or an explicitly selected hosted provider.
For focused edits, the local model registry provides two downloadable
MLX packs. Download either published revision using the Hugging Face CLI:

```sh
hf download janemf/slayer-camera-film-qwen3-0.6b --revision 7bb3c333b26eea0daea5888e85b13163da0334fa --local-dir ./slayer-camera-film
hf download janemf/slayer-human-patch-qwen3.5-4b --revision 9a66fadae14223f530294a825f2ea6f4ddc48522 --local-dir ./slayer-human-patch
```

Use the runtime and checkpoint manifest supplied for the matching release.
In your Slayer configuration, add a `rash-checkpoint` line for each
local manifest. Each path must be absolute. Slash verifies the files
pinned by the manifest when it opens the checkpoint.

| Request | Local contract |
| --- | --- |
| Adjust exposure, field of view, image dimensions or rays | The 0.6B film model proposes one bounded action on an explicit film block. Conditional branches are outside its supported scope. |
| Set the stature, nasal breadth or chart diameter of one authored adult human | The 4B extractor proposes explicit absolute measurements. The editor checks field, units, side, bounds and what else changed. |
| Adjust shoulder or hip breadth | An optional stateful body-ratio checkpoint handles relative edits. With the two distributed packs, an explicit absolute target can use the 4B extractor. |

Both models were trained and evaluated against Slayer actions. Their
model cards name the exact task, base, format, and measured failures.
The checked edit session preserves the original set and the history
of its working copy. The authoring model and hosted provider settings
are described in [Rash authoring](rash-render-assistant.md).

### Trying scene-authoring weights directly in Rash

On Apple silicon, `--provider mlx` runs a local Qwen3.5-4B scene-authoring
adapter on Game’s GPU lane. This is an experimental author for new studio
scenes with named subjects, dimensions and positions. It uses the trained
prompt, runs one greedy generation and checks the returned set before
submitting a preview. The scene receipt records the adapter’s SHA-256.
Bare `slash rash` continues to use the local router for general art direction.

Use the BF16 base and native `llm-tool` build specified in the adapter’s
model card. Place a file named `mlx-scene` beside your active Slayer
config (usually `~/.config/slayer/mlx-scene`) using your absolute paths.

```text
runtime /absolute/path/to/llm-tool
base /absolute/path/to/Qwen3.5-4B
pack /absolute/path/to/downloaded-scene-authoring-adapter
```

```sh
slash rash --provider mlx 'Create a pale box resonator at (0,-2,1) sized 2,1,2. Place a red sphere pulse radius 0.5 at (2,0,0.5). Include an echo sound.'
```

`slash rash --provider mlx` alone opens a prompt for successive new briefs.
For scripts, `slash sketch --provider mlx '…'` prints the checked set path.
The camera and human edit packs above keep their own installation and
evaluation procedures.

A scene pack can declare `output_contract` as `slayer-studio-subjects-v1`
in `lineage.json`. This experimental format pins a fixed studio camera,
lights and materials in `data/studio-anchor.json` with `studio_anchor_sha256`.
Qwen supplies four fields: `things`, `boxes`, `spheres` and `cannot_express`.

Slash reads their native Slayer entries, checks the resulting set and saves
the raw model reply and anchor digest beside the preview. The camera,
lights and material definitions come from the pack. Published whole-set
adapters retain their original output format.

## Rendering and release checks

Point Slayer at your render root. Slash discovers an existing
`applications/azazel/queue` there and uses its deployed client.
The `queue` and `azazel-bin` settings can select another deployment.
Slash reuses an active Azazel worker and starts one-shot dispatch when
the deployed client needs it. Paused queues stay paused. Use
`render-status` to see a hold or failure.

Queued draws share a read-only Slayer executable per SHA-256 in the
queue’s `.slash-renderers` directory. Rebuilding `bin/slayer` leaves
waiting jobs on the version they submitted with. The queue retains
these copies for its recorded requests.

Slash preserves relative scene dependencies. The same commands work as
`slash VERB` in scripts. `assess FILE` checks the set or job.
`test release` invokes the existing Game release suite from a clean
checkout with the configured sets library. `colours --profile`
shows the calibrated contrast targets used to check the Charm Tone
roles. [Queue setup](https://github.com/slayer-engine/slayer/blob/main/doc/azazel.md) · [Release checks](https://github.com/slayer-engine/slayer/blob/main/tools/ship-ready/README.md)

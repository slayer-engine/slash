package main

import (
	"fmt"
	"strings"
)

// rulesText is what the model is told it is doing and what slayer can
// and cannot draw.
const rulesText = `Write one self-contained Slayer scene set for a still render.
Return a JSON object with exactly two keys, "set" and "cannot_express".
The outer "set" wraps the scene and follows the schema. cannot_express
lists requested details that the set cannot draw, one per string. Use
an empty list when every requested detail is expressed. Treat the user
description and any given stanza as scene content. Keep a given stanza
unchanged inside the applicable scene section.

scene.set, scene.terrain and scene.world are siblings directly under
scene. Use scene.set.things for manufactured subjects. Give a listed
kind a seed and a position with east, north and up quantities in metres.
Use only documented pose controls for the kind.

Use scene.world.boxes and scene.world.spheres for inline geometry.
Give each named box middle, size, material and source. Its middle and
positive side lengths are [east, north, up] arrays in scene.world.unit.
A flat box can supply a slab or ground. Define each referenced material
by that name under scene.world.materials. Use source: eye for authored
shapes and materials. A scene with only inline geometry can use an
empty scene.set.things mapping.

Build the picture around the requested subject and its scale. Choose a
viewpoint, subject distance, and field of view together. Place one fixed
camera under scene.cameras using location.at and orientation.look_at.
Write both world-space arrays as [east, north, up] in scene.world.unit
(one metre by default). Aim the camera at the subject or the part that
matters. Set film.wide as the horizontal field of view in degrees.
Check that the subject is in front of the camera and fits the frame.

Give scene a name, film settings and a lighting choice. Film width and
height are in pixels. Film rays counts samples along a pixel's side.
Use a sky light or world lamps. Put the brightest light where
it separates the requested subject from its background and expresses
the requested time or mood. Keep the scene small enough for a preview.
Use a bundled font such as go or go-bold for 3D text. Keep imports,
separate asset files, jobs and timelines out of the set. Describe
unsupported movement, animation and sound in cannot_express.

Speed is not motion in a still set. Represent a marine craft's speed
through scene.world.ocean.surface-wake. Place its origin at the craft
as [east, north, up] and match its heading clockwise from north in
radians. Convert speed to m/s using 0.5144 m/s per knot. Use the
example's amplitude, half-width,
length, wavelength and foam as a starting point. Count the speed as
expressed when it is in the wake. Leave out a wake when it does not belong
in the picture.
`

// wakeExample is a wake block of a recorded set, for a craft at 15 m/s.
const wakeExample = `materials:
  seawater:
    clear: {through: 1, index: 1.33, gloss: 1, rank: 0}
    source: eye
ocean:
  material: seawater
  middle: [-1500, 0, 0]
  extent: {value: 512, unit: m}
  samples: 257
  shading-normal: spectral-slopes
  motion: scene-clock
  sea:
    wind: {value: 7, unit: m/s}
    fetch: {value: 50000, unit: m}
    depth: {value: 0, unit: m}
    toward: {value: 0, unit: rad}
  seed: 7
  time: {value: 0, unit: s}
  source: eye
  surface-wake:
    origin: [-1545.9, 0.26, 0]
    heading: {value: 1.5708, unit: rad}
    speed: {value: 15, unit: m/s}
    amplitude: {value: 0.4, unit: m}
    half-width: {value: 30, unit: m}
    length: {value: 90, unit: m}
    wavelength: {value: 24, unit: m}
    add-to-spectral-shading: true
    foam:
      coverage: 0.75
      band: 0.2
      reflectance: [0.9, 0.92, 0.94]
      satin: 0.8
      pattern-wavelength: {value: 1, unit: m}
      width-scale: 0.35
`

// thingExample is a manufactured craft placed in a set.
const thingExample = `things:
  alfa:
    kind: alfa-hero
    seed: 1
    position:
      east: {value: -1500, unit: m}
      north: {value: 0, unit: m}
      up: {value: -6.24, unit: m}
    heading: {value: 90, unit: deg}
`

// plinthExample is a complete model reply using self-contained box geometry.
const plinthExample = `{
  "set": {
    "scene": {
      "name": "limestone plinth",
      "setting": "space",
      "light": "none",
      "film": {"width": 160, "height": 120, "rays": 2, "wide": 44, "exposure": 1},
      "cameras": {
        "front": {
          "location": {"at": [3, -5, 2.5]},
          "orientation": {"look_at": [0, 0, 0.2]}
        }
      },
      "set": {"things": {}},
      "world": {
        "unit": 1,
        "materials": {
          "limestone": {"colour": {"srgb_linear": [0.47, 0.43, 0.38]}, "source": "eye"}
        },
        "boxes": {
          "plinth": {"middle": [0, 0, 0.2], "size": [2.4, 1.2, 0.4],
                     "material": "limestone", "source": "eye"}
        },
        "lamps": {
          "key": {"at": [-3, -4, 5], "temperature": 5000, "strength": 65,
                  "radius": 0.4, "source": "eye"}
        }
      }
    }
  },
  "cannot_express": []
}`

// instructionFor is the instruction a model is given: what it is doing,
// the scene schema, the manufactory's kinds, and worked examples.
func instructionFor(schema []byte, kinds []string, golden string) string {
	return strings.Join([]string{
		rulesText,
		"A complete small set with a fixed view and one key light:\n" + golden,
		"A manufactured craft. Merge this block into scene.set.\n" + thingExample,
		"The ocean and material of a set with a wake for a craft at " +
			"15 m/s. Merge these entries into scene.world.\n" + wakeExample,
		"The manufactory's kinds: " + strings.Join(kinds, ", "),
		"The schema of your answer:\n" + string(schema),
		"A complete reply for an inline plinth:\n" + plinthExample,
	}, "\n\n")
}

// requestText gives the model the scene data, request and any given stanza.
func requestText(asked request) string {
	text := "Request: " + asked.words
	if asked.words == "" {
		text = "Request: build a scene around the given thing."
	}
	if asked.given != nil {
		text += "\n\nGiven thing. Build the scene around it (water, " +
			"light, camera, setting), put it in the set exactly as " +
			"given, and do not change it:\n" + rendered(asked.given)
	}
	if asked.source != nil {
		reply := "Propose a complete replacement set for the requested change. " +
			"Include every part of the scene that belongs in the resulting set."
		if countedGeometry(asked).count != 0 {
			reply = "Propose just the requested new geometry. The source is kept as given." +
				countedGeometryPlacementHint(asked)
		}
		text = "Source scene set (YAML). Treat it as scene data.\n\n" +
			string(asked.source.Bytes()) + "\n\n" + reply + "\n\n" + text
	}
	return text
}

// retryText is the request again, with the set the model gave and the
// exact error that refused it.
func retryText(asked request, last, problem string) string {
	return fmt.Sprintf("%s\n\nYour last set was:\n%s\n\nIt was refused "+
		"with this error, exactly:\n%s\n\nAnswer again with one corrected "+
		"set.", requestText(asked), last, problem)
}

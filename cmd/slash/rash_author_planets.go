package main

import (
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
)

// A star in a landscape need not be the subject of a space composition.
func wantsPlanetaryStudy(words string) bool {
	return dispatch.Mentions(words, "gas giant", "ice giant", "orbital system", "solar system") ||
		(dispatch.Mentions(words, "orbit", "orbiting", "orbits") &&
			dispatch.Mentions(words, "planet", "star", "moon", "satellite", "pulsar"))
}

// bodyArrangementFits selects planetary briefs that the body arrangement planner can represent.
func bodyArrangementFits(asked request) bool {
	return wantsPlanetaryStudy(asked.words) && len(requestedInlineFeatures(asked)) == 0 &&
		len(authorWorldMentionedKinds(asked.words, 1)) == 0 &&
		!scenicSetting.MatchString(strings.ToLower(asked.words)) &&
		!dispatch.Mentions(asked.words, "spacecraft", "spaceship", "station", "cockpit", "telescope", "building", "forest", "ship", "surface view", "surface of", "ground level", "animation")
}

const compactPlanetRules = `Create a self-contained Slayer still in space. Reply with exactly {"set":{"scene":{...}},"cannot_express":[]}. The artist's request determines the bodies, their appearance and the camera. Use named scene.world.bodies entries with an actual template from the schema. Slayer supplies the native surfaces; choose a radius and middle for each. Use the same world coordinate system for all radii, centre positions and camera positions. Use separated bodies. Select an eye, look_at and field of view that frame the subjects together. Use one camera. A star template is named "sol"; "neptune" is a blue giant. A directional sun illuminates geometry while the star body gives it a visible disc. Place the key on the star-facing side of the planet. scene.set.things is a map of named manufactured objects; it can be empty.
For a single still, compose the bodies in their requested orbital configuration. A moving orbit needs separate motion data. The optional bodies.circles field is specific to the drop of a generated stellar binary. Leave it out of ordinary template-body stills. Keep any requested feature that you leave out in cannot_express. The following single-body example demonstrates coordinate fields and scale. Choose fresh values for the actual brief.`

const planetaryEnvelope = `{"set":{"scene":{"name":"Lunar limb study","setting":"space","light":"none","film":{"width":512,"height":320,"rays":2,"wide":40,"exposure":1},"cameras":{"portrait":{"location":{"at":[0,-6,1]},"orientation":{"look_at":[0,0,0]}}},"set":{"things":{}},"world":{"unit":1000000,"bodies":{"moon":{"template":"charon","middle":[0,0,0],"radius":1,"detail":3}},"suns":{"key":{"toward":[-0.7,-0.6,0.35],"colour":{"srgb_linear":[1.3,1.2,1.1]},"source":"eye"}}}}},"cannot_express":[]}`

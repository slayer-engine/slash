package main

import (
	"fmt"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/door/dispatch"
)

// These are JSON values for the corresponding ecosystem-v2 paths. The sky
// and sun shapes also occur in Wren Tarn. The cloud volume comes from the
// local-cloud-deck example and is exercised by the set reader in tests.
var authorWorldExamples = map[string]string{
	"scene.world.sky":         `{"horizon":{"srgb_linear":[0.56,0.43,0.46]},"zenith":{"srgb_linear":[0.12,0.29,0.61]},"ground":{"srgb_linear":[0.13,0.15,0.19]},"source":"eye"}`,
	"scene.world.suns":        `{"key":{"toward":[-0.88,-0.16,0.42],"colour":{"srgb_linear":[2.45,1.72,1.1]},"source":"eye"}}`,
	"scene.world.cloud-decks": `{"cloud-bank":{"base":[0,0,0],"size":[260,260,60],"colour":{"srgb_linear":[0.83,0.9,1]},"coverage":0.65,"extinction":0.05,"scale":35,"seed":315,"source":"eye"}}`,
}

// authorWorldExample retrieves the embedded authoring example for the requested scene path.
func authorWorldExample(path string) string {
	return authorWorldExamples[path]
}

const compactWorldRules = `Author one drawable, self-contained Slayer still. Output JSON only:
{"set":{"scene":{...}},"cannot_express":[]}
Keep "scene" inside "set", including on repair. State any actual artistic omissions.
For an authored world made of inline shapes use scene.setting "space" and scene.light "none". No terrain file is needed. Make ground from a broad flat world.boxes entry; "ground" setting instead requires a real scene.terrain. Never put terrain inside world.
Give the scene a name, film and one fixed camera. In world.unit metres, say camera location.at, orientation.look_at, box middle/size and sphere middle as [east,north,up]. Film wide is horizontal degrees. Plan the subject positions together first, separated and in front of the lens. Keep the eye outside all shapes and several subject diameters back, with the aim near horizontal when the horizon should be visible.
Use world.boxes (middle, size, material, source) for flat geometry or rectangular subjects. Use the named available native kind for a recognizable irregular subject. Round inline solids use world.spheres (middle, radius, material, source). Define every supplied material as a named world.materials entry with colour and source. Use source "eye" for artistic data. Keep external files, unlisted kinds, animation and invented fields out.
For a gradient sky use sky.horizon, sky.zenith and sky.ground together. Include sky.stars only when requested. In world.suns, toward is a three-component east/north/up direction toward the light, with positive up for a sun above the horizon. For coloured clouds use world.cloud-decks. Its base is the centre of the volume's bottom in metres [east,north,up]. Put it above the scene ground and away from the camera along the viewing direction. Its size is [width,depth,height]. The sky.clouds overlay has no per-cloud colour.
Make your own composition for the brief. Copy field shapes from the examples, then choose values appropriate to the scene. The complete small set below demonstrates the envelope and coordinate fields.`

// compactWorldInstruction chooses compact authoring instructions for the requested world family.
func compactWorldInstruction(asked request, guidance string) string {
	if tabletopStudy(asked) {
		return compactStudioRules + "\n\n" + studioEnvelope + authorWorldKindHints(asked.words)
	}
	if asked.source == nil && asked.given == nil && bodyArrangementFits(asked) &&
		strings.Contains(guidance, "\n\nscene.world.bodies\n") {
		return compactPlanetRules + "\n\n" + planetaryEnvelope + authorWorldKindHints(asked.words) + guidance
	}
	if !eligibleCompactWorld(asked, guidance) {
		return ""
	}
	return compactWorldRules + "\n\n" + plinthExample + authorWorldKindHints(asked.words) + guidance
}

// eligibleCompactWorld checks whether a request can start from the compact world format.
func eligibleCompactWorld(asked request, guidance string) bool {
	if asked.source != nil || asked.given != nil ||
		!strings.Contains(guidance, "\n\nscene.world.sky\n") ||
		(!strings.Contains(guidance, "\n\nscene.world.suns\n") &&
			!strings.Contains(guidance, "\n\nscene.world.cloud-decks\n")) ||
		strings.Contains(guidance, "\n\nscene.world.ocean") ||
		dispatch.Mentions(asked.words, "boat", "boats", "ship", "ships", "wake", "ocean", "sea", "vessel", "marine", "submarine", "underwater") {
		return false
	}
	return true
}

// Retain exact native catalog matches without dumping the entire catalogue.
func authorWorldMentionedKinds(brief string, limit int) []string {
	brief = nativeSubjectWords(brief)
	var names []string
	for _, name := range manufacture.KindNames() {
		words := strings.ReplaceAll(name, "-", " ")
		if dispatch.Mentions(brief, name, words, words+"s", words+"es") {
			names = append(names, name)
			if len(names) == limit {
				break
			}
		}
	}
	return names
}

// authorWorldKindHints lists a bounded number of known kinds named in the brief.
func authorWorldKindHints(brief string) string {
	names := authorWorldMentionedKinds(brief, 6)
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf(`%sActual native kind names mentioned in the brief: %s.
A named entry in scene.set.things can use this field shape:
{"kind":%q,"seed":7,"position":{"east":{"value":0,"unit":"m"},"north":{"value":0,"unit":"m"},"up":{"value":0,"unit":"m"}}}
Use distinct names, seeds and positions for separate instances. Choose an appropriate viewing distance for their actual scale.`,
		"\n\n", strings.Join(names, ", "), names[0])
}

// A fresh reply follows the real field examples. Repeating an invalid
// draft made the local model repeat its invented fields on later turns.
func retryCompactWorld(brief, problem string) string {
	const maxErrorBytes, maxPaths = 1250, 5
	var detail strings.Builder
	count := 0
	for _, line := range strings.Split(problem, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- at '/") || len(line) > maxErrorBytes-detail.Len()-1 {
			continue
		}
		detail.WriteString(line)
		detail.WriteByte('\n')
		count++
		if count == maxPaths {
			break
		}
	}
	if count == 0 {
		end := min(len(problem), maxErrorBytes)
		detail.WriteString(strings.ToValidUTF8(problem[:end], ""))
	}
	return brief + "\n\nThe reader refused the preceding reply. Correct these reported paths or fields:\n" +
		detail.String() + "\nBuild a fresh complete JSON reply with the scene inside set. Use the checked shapes for the requested effects and remove any invented fields."
}

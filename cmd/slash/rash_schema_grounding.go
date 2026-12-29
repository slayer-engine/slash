package main

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/dispatch"
)

const (
	maxAuthorFragments     = 4
	maxAuthorFragmentBytes = 5700
	maxAuthorGuidanceBytes = 9400
	authorGuidanceOpening  = "\n\nRelevant ecosystem-v2 schema fragments from this checkout. " +
		"Each path locates a feature inside the set. An asterisk stands for an authored name. " +
		"The JSON describes allowed data. " +
		"Use its required fields, types, alternatives and bounds when writing the requested feature. " +
		"Include only requested features and their prerequisites. Keep all assets inline."
)

// Paths describe inline capabilities of the whole-set author. The cues are
// artist vocabulary. Syntax, required keys and constraints come from Slayer.
type authorSchemaTopic struct {
	path, cues string
	inlineOnly bool
}

var authorSchemaTopics = []authorSchemaTopic{
	{"scene.cameras.*.optics", "lens|rectilinear|equidistant|fisheye|telephoto|focal length|film gauge", false},
	{"scene.cameras.*.orientation", "camera|viewpoint|framing|look at|look toward", false},
	{"scene.cameras.*.location", "camera position|camera eye|standoff|relative camera", false},
	{"scene.film", "aspect ratio|exposure|resolution|pixel|pixels|field of view|fov|panorama|portrait format", false},
	{"scene.set.texts", "text|lettering|letters|typography|extruded lettering|three dimensional word|three dimensional words|three dimensional text|3d word|3d text|inscription|engraving|sign|label", true},
	{"scene.hud", "caption|overlay|hud|lower third|title card", true},
	{"scene.world.boxes", "box|boxes|slab|plinth|cuboid|rectangular|block", false},
	{"scene.world.spheres", "sphere|spheres|ball|balls|orb|globe", false},
	{"scene.world.materials", "material|materials|translucent|transparent|glass|clear water|mirror|reflection|glow|emissive", false},
	{"scene.world.lamps", "lamp|lamps|key light|fill light|rim light|point light", false},
	{"scene.world.lamp-fields", "lamp field|lamp fields|scattered lights|fairy lights|string lights", false},
	{"scene.world.beams", "beam|beams|light column|light shaft|light shafts", false},
	{"scene.world.spots", "spotlight|spotlights|spot light|spot lights", true},
	{"scene.world.floods", "floodlight|floodlights|flood light|flood lights", false},
	{"scene.world.suns", "sun|suns|directional sun|directional light|sunlight|sunrise|sunset|golden hour", false},
	{"scene.world.sky", "sky|horizon|sunrise|sunset|dusk|dawn|twilight", false},
	{"scene.world.cloud-decks", "cloud|clouds|cloud deck|cloud bank|overcast|cloud layer", true},
	{"scene.world.wisps", "wisp|wisps|mist|fog|haze|smoke", false},
	{"scene.world.ocean", "ocean|lake|sea|water surface|open water|wave|waves|ripples|shore", false},
	{"scene.world.ocean.surface-wake", "wake|boat wake|wake foam|knots", false},
	{"scene.world.vapor-cavities", "propeller vapor|cavitation|vapor cavities", false},
	{"scene.world.fizzes", "fizz|fizzes|bubbles|bubble stream", false},
	{"scene.world.bodies", "celestial body|planet|planets|moon|moons|star|stars|orbital|orbiting|gas giant|ice giant|solar system", false},
	{"scene.world.binaries", "binary star|binary planet|binary system|two suns", false},
}

// The set writer can author inline scene elements that neither placement
// nor the scenery composer can add. Keep them in the original request.
func wantsInlineSchemaAuthoring(words string) bool {
	if bodyArrangementFits(request{words: words}) {
		return true
	}
	for _, topic := range authorSchemaTopics {
		if topic.inlineOnly && dispatch.Mentions(words, strings.Split(topic.cues, "|")...) {
			return true
		}
	}
	return false
}

// startsInlineSchemaScene recognizes a new scene request suitable for inline schema guidance.
func startsInlineSchemaScene(words string) bool {
	return !dispatch.Mentions(words, "this scene", "this set", "current scene", "current set", "existing scene", "existing set") &&
		(nativeNewBrief(words) || startsSceneryStudy(words))
}

type authorSchemaFragment struct {
	path   *setdoc.Path
	cues   []string
	prompt string
}

// authorSchemaGrounding extracts reusable schema fragments once when
// the local author opens. It never reads model or source-set content as schema.
func authorSchemaGrounding(raw []byte) ([]authorSchemaFragment, error) {
	var registry map[string]any
	if err := json.Unmarshal(raw, &registry); err != nil {
		return nil, err
	}
	definitions, _ := registry["$defs"].(map[string]any)
	var result []authorSchemaFragment
	for _, topic := range discoverAuthorTopics(registry, definitions) {
		keys := strings.Split(topic.path, ".")
		node := authorSchemaAt(registry, definitions, keys)
		if node == nil {
			continue
		}
		full := node
		needed := map[string]any{}
		collectAuthorDefinitions(node, definitions, needed)
		if len(needed) > 0 {
			node = map[string]any{"allOf": []any{node}, "$defs": needed}
		}
		// The node was decoded from JSON a moment ago, so encoding it cannot fail.
		raw, _ := json.Marshal(node)
		path, err := setdoc.NewPath(keys...)
		if err != nil {
			return nil, err
		}
		block := path.String() + "\n" + string(raw)
		if len(block) > maxAuthorFragmentBytes {
			// Broad sections such as planetary bodies still have useful native
			// fields and constructor names. Keep the deepest outline that fits.
			for depth := shrinkDepth; depth >= 1; depth-- {
				small := shrinker{definitions: definitions}.shrink(full, depth, "")
				// The outline is cut from the same decoded JSON, so it encodes.
				raw, _ := json.Marshal(small)
				block = path.String() + "\nField outline (nested constraints abbreviated): " + string(raw)
				if len(block) <= maxAuthorFragmentBytes {
					break
				}
			}
		}
		if len(block) <= maxAuthorFragmentBytes {
			result = append(result, authorSchemaFragment{path, strings.Split(topic.cues, "|"), block})
		}
	}
	return result, nil
}

// authorSchemaAt follows immediate schema references so callers can select a
// nested feature rather than putting an entire containing branch in the prompt.
func authorSchemaAt(root, definitions map[string]any, keys []string) map[string]any {
	node := root
	for _, key := range keys {
		if ref, ok := node["$ref"].(string); ok {
			node = (shrinker{definitions: definitions}).definition(ref)
		}
		if key == "*" {
			node, _ = node["additionalProperties"].(map[string]any)
			continue
		}
		properties, _ := node["properties"].(map[string]any)
		node, _ = properties[key].(map[string]any)
	}
	return node
}

// collectAuthorDefinitions walks the schema fragment and retains its referenced definitions.
func collectAuthorDefinitions(node any, definitions, found map[string]any) {
	switch value := node.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok && strings.HasPrefix(ref, definitionPrefix) {
			key, _, _ := strings.Cut(strings.TrimPrefix(ref, definitionPrefix), "/")
			if definition, exists := definitions[key]; exists && found[key] == nil {
				found[key] = definition
				collectAuthorDefinitions(definition, definitions, found)
			}
		}
		for _, child := range value {
			collectAuthorDefinitions(child, definitions, found)
		}
	case []any:
		for _, child := range value {
			collectAuthorDefinitions(child, definitions, found)
		}
	}
}

// authorSchemaGuidance selects the schema fragments relevant to the authoring request.
func authorSchemaGuidance(fragments []authorSchemaFragment, asked request) string {
	type match struct {
		prompt string
		score  int
	}
	var relevant []match
	for _, fragment := range fragments {
		score := 0
		for _, cue := range fragment.cues {
			if dispatch.Mentions(asked.words, cue) {
				score = max(score, 1+strings.Count(cue, " "))
			}
		}
		if asked.source != nil {
			names, _ := asked.source.Keys(fragment.path)
			for _, name := range names {
				if dispatch.Mentions(asked.words, name) {
					score = max(score, 4)
					break
				}
			}
		}
		if score > 0 {
			prompt := fragment.prompt
			if sample := authorWorldExample(fragment.path.String()); sample != "" {
				prompt += "\nExample JSON value at this path: " + sample
			}
			relevant = append(relevant, match{prompt, score})
		}
	}
	slices.SortStableFunc(relevant, func(a, b match) int { return cmp.Compare(b.score, a.score) })
	var guidance strings.Builder
	written := 0
	for _, item := range relevant {
		if len(authorGuidanceOpening)+guidance.Len()+2+len(item.prompt) > maxAuthorGuidanceBytes {
			continue
		}
		guidance.WriteString("\n\n")
		guidance.WriteString(item.prompt)
		written++
		if written == maxAuthorFragments {
			break
		}
	}
	if guidance.Len() == 0 {
		return ""
	}
	return authorGuidanceOpening + guidance.String()
}

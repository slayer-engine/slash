package main

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/typography"
)

const letteringRescueTokens = 640

const letteringPlanInstructions = `Extract art direction for a still picture of one freestanding line of solid lettering in a simple studio. Return one JSON object using these exact key spellings. Replace the example values with the artist's choices.
{"title":"Studio study","words":"EXAMPLE","font":"go-bold","lettering_rgb":[0.75,0.55,0.25],"floor_rgb":[0.025,0.028,0.033],"plinth_rgb":[0.82,0.74,0.60],"key_kelvin":3200,"fill_rgb":[0.16,0.29,0.75],"cannot_express":[]}
Use the exact lettering in the brief and "go" or "go-bold" for font. RGB values are exactly three linear channels from 0 to 1. Use null for plinth_rgb or fill_rgb when absent. For a warm key use around 3100 K; a cool key is around 6300 K. The renderer handles size, placement and framing. List secondary details the studio cannot express in cannot_express. Return {"decline":true} if another subject or a larger environment is essential.`

type letteringStyle struct {
	Decline   bool      `json:"decline,omitempty"`
	Title     string    `json:"title"`
	Words     string    `json:"words"`
	Font      string    `json:"font"`
	Lettering []float64 `json:"lettering_rgb"`
	Floor     []float64 `json:"floor_rgb"`
	Plinth    []float64 `json:"plinth_rgb,omitempty"`
	Key       float64   `json:"key_kelvin"`
	Fill      []float64 `json:"fill_rgb,omitempty"`
	Cannot    []string  `json:"cannot_express"`
}

var quotedLettering = regexp.MustCompile(`(?i)\b(?:word|words|spelling|reading|reads|says|lettering|text)\s+["“]([^"”\r\n]{1,48})["”]`)
var capitalLettering = regexp.MustCompile(`(?i)\b(?:word|spelling|reading|reads|says)\s+((?-i:[A-Z][A-Z0-9]{1,31}))\b`)
var letteringSupport = regexp.MustCompile(`(?i)\b(?:plinth|pedestal)\b`)
var letteringFill = regexp.MustCompile(`(?i)\bfill\b`)

// explicitLetteringLine extracts the quoted lettering text from a supported brief form.
func explicitLetteringLine(brief string) string {
	for _, form := range []*regexp.Regexp{quotedLettering, capitalLettering} {
		if matching := form.FindStringSubmatch(brief); matching != nil {
			return matching[1]
		}
	}
	return ""
}

// standaloneLettering recognizes lettering requests eligible for a new dedicated set.
func standaloneLettering(asked request) bool {
	if asked.source != nil || asked.given != nil {
		return false
	}
	lettering := false
	for _, feature := range requestedInlineFeatures(asked) {
		switch feature.path {
		case "scene.set.texts":
			lettering = true
		case "scene.world.spots":
		default:
			return false
		}
	}
	return lettering
}

// The compact studio can lead only when both the literal lettering and
// the studio setting are explicit. Mixed compositions retain the full
// author first and can reach this plan only after those attempts fail.
func directLetteringStudio(asked request) bool {
	return standaloneLettering(asked) && explicitLetteringLine(asked.words) != "" &&
		dispatch.Mentions(asked.words, "studio", "gallery study", "lettering study", "typography study")
}

// recoverLettering asks for a lettering style and compiles the checked response.
func (chat rashSession) recoverLettering(ctx context.Context, asked request) (string, []string, error) {
	started := chat.now()
	model := chat.letteringModel
	if _, live := model.(httpModeller); live {
		model = gameNativeModeller{base: model, out: chat.out}
	}
	reply, err := chat.authorCompletion(ctx, model, letteringPlanInstructions, requestText(asked))
	if err != nil {
		return "", nil, err
	}
	candidate, err := compileLetteringStyle(reply, asked)
	if err != nil {
		fmt.Fprintln(chat.out, "Rejected lettering plan", safeRashText(clip(reply, 1000), true))
		return "", nil, err
	}
	text, cannot, err := chat.check(candidate, asked)
	fmt.Fprintf(chat.out, "Local lettering plan took %s. %s.\n", chat.now().Sub(started).Round(time.Second),
		safeRashText(verdict(err), false))
	return text, cannot, err
}

// compileLetteringStyle validates lettering choices and builds the requested authored text scene.
func compileLetteringStyle(reply string, asked request) (string, error) {
	if len(reply) > 8192 {
		return "", errors.New("the lettering plan exceeds 8192 bytes")
	}
	var style letteringStyle
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &style, jsonv2.RejectUnknownMembers(true)); err != nil {
		return "", fmt.Errorf("read local lettering plan: %w", err)
	}
	if style.Decline {
		return "", errors.New("the local lettering studio declined the brief")
	}
	if !letteringPhrase(style.Title, 80) || !letteringPhrase(style.Words, 48) ||
		(style.Font != "go" && style.Font != "go-bold") {
		return "", errors.New("the lettering plan needs a short title, one line of words and a bundled Go font")
	}
	if exact := explicitLetteringLine(asked.words); exact != "" && style.Words != exact {
		return "", fmt.Errorf("the lettering plan must preserve the requested words %q", exact)
	}
	if !letteringRGB(style.Lettering) || !letteringRGB(style.Floor) ||
		style.Plinth != nil && !letteringRGB(style.Plinth) || style.Fill != nil && !letteringRGB(style.Fill) ||
		!(style.Key >= 2000 && style.Key <= 12000) {
		return "", errors.New("the lettering plan needs bounded RGB colours and key temperature")
	}
	if style.Plinth == nil && positiveLetteringCue(asked.words, letteringSupport) {
		return "", errors.New("the lettering plan omitted the requested plinth colour")
	}
	if style.Fill == nil && positiveLetteringCue(asked.words, letteringFill) {
		return "", errors.New("the lettering plan omitted the requested fill colour")
	}
	if len(style.Cannot) > 8 {
		return "", errors.New("the lettering plan must name at most eight omissions")
	}
	for _, one := range style.Cannot {
		if !letteringPhrase(one, 160) {
			return "", errors.New("the lettering plan must name each omission in one short line")
		}
	}

	const letterSize, letterDepth, letterBevel = 1.0, .20, .014
	box, err := letteringBounds(style.Words, style.Font, letterSize, letterDepth, letterBevel)
	if err != nil {
		return "", err
	}
	span, top := box.right-box.left, box.top-box.bottom
	baseline := -box.bottom
	if style.Plinth != nil {
		baseline += .49
		top += .49
	}
	if span <= 0 || top <= 0 {
		return "", errors.New("the lettering plan has no measurable glyph surfaces")
	}
	const width, height, wide = 480, 320, 37.0
	plinthWidth, plinthDepth := span+.42, max(.82, .15*span)
	extent := max(plinthWidth, top*width/height)
	distance := extent/(2*math.Tan(wide*math.Pi/360)*.73) + plinthDepth/2
	aimUp := top * .51
	eye := [3]float64{0, -distance, aimUp + .14*distance}
	target := [3]float64{0, 0, aimUp}

	text := letteringMap{
		"words": style.Words, "font": style.Font, "size": letterSize, "depth": letterDepth,
		"bevel": letterBevel, "gloss": .24, "up": baseline, "facing": 180,
		"colour": letteringMap{"red": style.Lettering[0], "green": style.Lettering[1], "blue": style.Lettering[2]},
	}
	world := letteringWorld(style, span, top, plinthWidth, plinthDepth, asked)
	set := letteringMap{"scene": letteringMap{
		"name": style.Title, "setting": "space", "light": "none", "renderer": "cpu",
		"film": letteringMap{"width": width, "height": height, "rays": 2, "wide": wide, "exposure": 1},
		"cameras": letteringMap{"studio": letteringMap{
			"location": letteringMap{"at": eye}, "orientation": letteringMap{"look_at": target},
		}},
		"set":   letteringMap{"things": letteringMap{}, "texts": letteringMap{"lettering": text}},
		"world": world,
	}}
	omissions := style.Cannot
	if omissions == nil {
		omissions = []string{}
	}
	raw, err := json.Marshal(letteringMap{"set": set, "cannot_express": omissions})
	return string(raw), err
}

type letteringMap = map[string]any

// letteringWorld builds the display world around the measured lettering bounds.
func letteringWorld(style letteringStyle, span, top, plinthWidth, plinthDepth float64, asked request) letteringMap {
	rgb := func(colour []float64) letteringMap {
		return letteringMap{"srgb_linear": colour}
	}
	materials := letteringMap{"floor": letteringMap{"colour": rgb(style.Floor), "source": "eye"}}
	boxes := letteringMap{"floor": letteringMap{
		"middle": [3]float64{0, 0, -.055}, "size": [3]float64{max(24, 6*span), max(24, 6*span), .10},
		"material": "floor", "source": "eye",
	}}
	if style.Plinth != nil {
		materials["plinth"] = letteringMap{"colour": rgb(style.Plinth), "source": "eye"}
		boxes["plinth"] = letteringMap{
			"middle": [3]float64{0, 0, .24}, "size": [3]float64{plinthWidth, plinthDepth, .50},
			"material": "plinth", "source": "eye",
		}
	}
	world := letteringMap{"unit": 1, "materials": materials, "boxes": boxes}
	key := max(2.8, 2*span)
	at := [3]float64{-.32 * key, -.88 * key, top + .72*key}
	keyFields := letteringMap{"at": at, "temperature": style.Key, "strength": 4.4 * key * key, "source": "eye"}
	spot := false
	for _, feature := range requestedInlineFeatures(asked) {
		spot = spot || feature.path == "scene.world.spots"
	}
	if spot {
		keyFields["aim"] = [3]float64{-at[0], -at[1], top*.5 - at[2]}
		keyFields["cone"] = math.Atan2(.58*span, key) * 180 / math.Pi
		keyFields["soft"] = 7
		world["spots"] = letteringMap{"key": keyFields}
	} else {
		keyFields["radius"] = .2
		world["lamps"] = letteringMap{"key": keyFields}
	}
	if style.Fill != nil {
		world["floods"] = letteringMap{"fill": letteringMap{"colour": rgb(style.Fill), "strength": .17, "source": "eye"}}
	}
	return world
}

// positiveLetteringCue checks that the brief requests a cue without negating it.
func positiveLetteringCue(words string, cue *regexp.Regexp) bool {
	intent := inlineAuthorFeature{words: cue}
	words = inlineContinuation.ReplaceAllString(words, "; ${1}")
	for _, clause := range inlineClauses.Split(words, -1) {
		if intent.inClause(clause) {
			return true
		}
	}
	return false
}

// letteringPhrase checks the bounds and spacing of one authored text field.
func letteringPhrase(value string, limit int) bool {
	return strings.TrimSpace(value) == value && value != "" && utf8.RuneCountInString(value) <= limit &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

// letteringRGB checks the normalized colour supplied for a lettering material.
func letteringRGB(value []float64) bool {
	if len(value) != 3 {
		return false
	}
	for _, channel := range value {
		if !(channel >= 0 && channel <= 1) {
			return false
		}
	}
	return true
}

type letteringExtent struct {
	left, bottom, right, top float64
}

// letteringBounds measures the glyph run including its extrusion and bevel.
func letteringBounds(words, font string, size, depth, bevel float64) (letteringExtent, error) {
	face, err := typography.Named(font, "")
	if err != nil {
		return letteringExtent{}, err
	}
	letters, err := typography.Make(face, typography.Text{Words: words, Size: size, Depth: depth, Bevel: bevel})
	if err != nil {
		return letteringExtent{}, err
	}
	box := letteringExtent{left: math.Inf(1), bottom: math.Inf(1), right: math.Inf(-1), top: math.Inf(-1)}
	for _, one := range letters {
		if one.Mesh == nil {
			continue
		}
		part := one.Mesh.Bounds()
		box.left, box.right = min(box.left, one.At.X+part.Min.X), max(box.right, one.At.X+part.Max.X)
		box.bottom, box.top = min(box.bottom, part.Min.Y), max(box.top, part.Max.Y)
	}
	return box, nil
}

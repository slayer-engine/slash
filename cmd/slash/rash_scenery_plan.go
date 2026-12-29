package main

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const sceneryInstructions = `Compose the visual brief as one compact JSON object. Choose the elements and their layout yourself. Return only JSON, with no commentary or Markdown.
Use exactly title, ground, light, and elements. ground is grass, sand, stone, snow, or water. light is daylight, dusk, or overcast.
Every element has name (unique lowercase slug), kind, at, size and color. at is [east, north, base height] in metres, size is [width, depth, height] in metres. Optional turn rotates clockwise by degrees. For a row of copies use repeat (2 to 8) plus step [east, north] metres per copy. For multiple rows write separate elements.
Use these reusable forms (combine them, with sizes and positions chosen for the brief):
- landform: low rounded terraces; its top is at base plus height. A water scene can have multiple landforms. Put land buildings and trees on the top, and lead a pier from shore when useful.
- gabled-hall: a building with pitched roof, windows, frames and doorway. Its front faces south before turn. tank: round vessel with trim. stack: tall flue with rounded collar. dome: rounded cap over a drum. Use these for architectural silhouettes.
- arbor: open garden shelter with four posts, crossbeams and a lattice roof. Use for a walk-through trellis. path: shallow pavement. pier: deck on spaced supports.
- tree: trunk and a rounded leafy crown. rock: low rounded outcrop. box: solid block, useful for walls and plinths.
- capsule: one closed oval hull with a rounded crown. spire: one closed oval body tapering to a point. Either can take an optional accent from the same color list for contrasting bands and surface trim. Use these for single sculptures and fictional exterior exhibits.
Colors: grass, forest, sand, stone, snow, teal, blue, red, brick, copper, wood, ivory, slate, steel, violet, gold.
Use 1 to 24 named elements. Keep distinct buildings visibly apart, and give their fronts some open space. Place each building, tree or arbor base on the ground at zero, or on its landform at the landform top. Use realistic proportions, common visual anchors and distinct choices from the brief. Do not place detached scenic objects in the air unless explicitly requested.
Format example: {"title":"Winter signal yard","ground":"snow","light":"overcast","elements":[{"name":"hut","kind":"gabled-hall","at":[0,0,0],"size":[5,4,4],"color":"red"},{"name":"path","kind":"path","at":[0,-4,0],"size":[2,5,0.08],"color":"stone"}]}`

type sceneryPlan struct {
	Title    string           `json:"title"`
	Ground   string           `json:"ground"`
	Light    string           `json:"light"`
	Elements []sceneryElement `json:"elements"`
}

type sceneryElement struct {
	Name   string     `json:"name"`
	Kind   string     `json:"kind"`
	At     [3]float64 `json:"at"`
	Size   [3]float64 `json:"size"`
	Color  string     `json:"color"`
	Accent string     `json:"accent,omitempty"`
	Turn   float64    `json:"turn,omitempty"`
	Repeat int        `json:"repeat,omitempty"`
	Step   [2]float64 `json:"step,omitempty"`
}

var sceneryName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// readSceneryPlan decodes a model’s scenery plan and verifies its supported values.
func readSceneryPlan(reply string) (sceneryPlan, error) {
	var plan sceneryPlan
	if len(reply) > 8192 {
		return plan, fmt.Errorf("return one scenery plan under 8 KiB")
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &plan, jsonv2.RejectUnknownMembers(true)); err != nil {
		return plan, fmt.Errorf("return the scenery plan as one JSON object: %w", err)
	}
	for i := range plan.Elements {
		plan.Elements[i].Name = strings.ReplaceAll(plan.Elements[i].Name, "_", "-")
	}
	// A zero at is meaningful, so require it on the wire as well as its shape.
	var layout struct {
		Elements []struct {
			At *[3]float64 `json:"at"`
		} `json:"elements"`
	}
	// The same text just read into the whole plan, so it reads again into
	// this part of it.
	_ = jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &layout)
	for index, at := range layout.Elements {
		if at.At == nil {
			return plan, fmt.Errorf("element %d needs an at coordinate [east, north, base height]", index+1)
		}
	}
	return plan, plan.check()
}

// check checks the study’s title, elements and overall limits.
func (plan sceneryPlan) check() error {
	title := strings.TrimSpace(plan.Title)
	if title == "" || utf8.RuneCountInString(title) > 90 || strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf("choose a title of 1 to 90 printable characters")
	}
	if !slices.Contains([]string{"grass", "sand", "stone", "snow", "water"}, plan.Ground) {
		return fmt.Errorf("ground must be grass, sand, stone, snow, or water")
	}
	if !slices.Contains([]string{"daylight", "dusk", "overcast"}, plan.Light) {
		return fmt.Errorf("light must be daylight, dusk, or overcast")
	}
	if len(plan.Elements) < 1 || len(plan.Elements) > 24 {
		return fmt.Errorf("give between 1 and 24 named elements")
	}
	names := map[string]bool{}
	for _, element := range plan.Elements {
		if !sceneryName.MatchString(element.Name) || element.Name == "scenery-ground" || names[element.Name] {
			return fmt.Errorf("element %q needs a unique lowercase slug", element.Name)
		}
		names[element.Name] = true
		if err := element.check(); err != nil {
			return fmt.Errorf("element %s: %w", element.Name, err)
		}
	}
	return nil
}

// check validates an individual scenery form’s dimensions and finish.
func (element sceneryElement) check() error {
	if _, ok := sceneryForms[element.Kind]; !ok {
		return fmt.Errorf("unknown kind %q, choose a listed scenery form", element.Kind)
	}
	if !sceneryPaletteColor(element.Color) {
		return fmt.Errorf("unknown element color %q, choose a listed color", element.Color)
	}
	if element.Accent != "" && (!isScenerySilhouette(element.Kind) || !sceneryPaletteColor(element.Accent)) {
		return fmt.Errorf("accent is a listed color on a capsule or spire")
	}
	for _, extent := range element.Size {
		if !(extent >= .05 && extent <= 120) {
			return fmt.Errorf("each size must be between 0.05 and 120 metres")
		}
	}
	if !(element.At[2] >= 0 && element.At[2]+element.Size[2] <= 70 && element.Turn >= 0 && element.Turn < 360) {
		return fmt.Errorf("keep base and top between 0 and 70 metres and turn between 0 and 360 degrees")
	}
	if element.Repeat < 0 || element.Repeat == 1 || element.Repeat > 8 || (element.Repeat == 0 && element.Step != [2]float64{}) ||
		(element.Repeat > 1 && math.Hypot(element.Step[0], element.Step[1]) < .05) {
		return fmt.Errorf("use repeat 2 to 8 with a step of at least 0.05 m, or omit both")
	}
	for axis := range 2 {
		if !(math.Abs(element.At[axis]) <= 180 && math.Abs(element.At[axis]+float64(max(element.Repeat-1, 0))*element.Step[axis]) <= 180) {
			return fmt.Errorf("keep repeated centres within 180 metres of origin")
		}
	}
	if element.Kind == "arbor" && (min(element.Size[0], element.Size[1]) < 1.15 || element.Size[2] < 1.8) {
		return fmt.Errorf("an arbor needs at least 1.15 m width and depth and 1.8 m height for its opening")
	}
	return nil
}

// sceneryPaletteColor reports whether a finish colour is defined in the scenery palette.
func sceneryPaletteColor(name string) bool {
	_, ok := sceneryColors[name]
	return ok && !slices.Contains([]string{"water", "glass", "soil", "green-light"}, name)
}

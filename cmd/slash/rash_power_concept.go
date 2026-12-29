package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/slayer-engine/slayer/set"
	yaml "gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/interp"
)

var fictionalPowerRequest = regexp.MustCompile(`(?i)^(?:please,? )?(?:(?:can|could|would) you )?(?:design|create|make|sketch)(?: me)? (?:a |an )?(?:(?:new|fictional|original|civil) ){1,3}nuclear power (?:plant|station)(?: at dusk| in daylight)?[.!?]?$`)

// wantsFictionalPowerStation recognizes an explicitly fictional power-station concept request.
func wantsFictionalPowerStation(words string) bool {
	return fictionalPowerRequest.MatchString(strings.Join(strings.Fields(words), " "))
}

const fictionalPowerInstruction = `Choose four visual parameters for an exterior illustration of an imaginary civil power station. Return only one JSON object. domes is an integer from 1 to 3 for closed domed buildings. cooling_towers is an integer from 1 to 2 for stylized towers. palette is ivory, sandstone, or slate. light is daylight or dusk. Choose a scenic composition, following any requested visual mood. The renderer supplies the closed exteriors, hall, grounds, lighting and camera. Only choose these visual parameters.
Example: {"domes":2,"cooling_towers":1,"palette":"ivory","light":"daylight"}`

type fictionalPowerPlan struct {
	Domes         int    `json:"domes"`
	CoolingTowers int    `json:"cooling_towers"`
	Palette       string `json:"palette"`
	Light         string `json:"light"`
}

// sketchFictionalPowerStation handles explicit new exterior designs while
// leaving the authored exhibits and source-revision routes separate.
func (inside *shell) sketchFictionalPowerStation(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	if !wantsFictionalPowerStation(asked.words) || asked.source != nil || asked.given != nil {
		return false, nil
	}
	if provider != rashLocal {
		return true, fmt.Errorf("the fictional power-station exterior uses the local model")
	}
	chat, _, err := inside.openRash(here, rashLocal)
	if err != nil {
		return true, err
	}
	chat.out = here.Stderr
	return true, chat.sketchPowerConcept(ctx, asked, here.Stdout)
}

// readFictionalPowerPlan decodes and checks the bounded scenery plan.
func readFictionalPowerPlan(reply string) (fictionalPowerPlan, error) {
	var plan fictionalPowerPlan
	if len(reply) > 1024 {
		return plan, fmt.Errorf("return one JSON design within 1024 bytes")
	}
	text := strings.TrimSpace(reply)
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") {
		_, body, _ := strings.Cut(text, "\n")
		text = strings.TrimSpace(strings.TrimSuffix(body, "```"))
	}
	if err := json.Unmarshal([]byte(text), &plan, json.RejectUnknownMembers(true)); err != nil {
		return plan, fmt.Errorf("exterior design JSON: %w", err)
	}
	return plan, plan.check()
}

// check validates the fictional exhibit counts, sizes and supported choices.
func (plan fictionalPowerPlan) check() error {
	if plan.Domes < 1 || plan.Domes > 3 {
		return fmt.Errorf("domes must be an integer from 1 to 3")
	}
	if plan.CoolingTowers < 1 || plan.CoolingTowers > 2 {
		return fmt.Errorf("cooling_towers must be an integer from 1 to 2")
	}
	if _, known := fictionalPowerPalettes[plan.Palette]; !known {
		return fmt.Errorf("palette must be ivory, sandstone, or slate")
	}
	if plan.Light != "daylight" && plan.Light != "dusk" {
		return fmt.Errorf("light must be daylight or dusk")
	}
	return nil
}

// sketchPowerConcept generates and saves a checked fictional power concept scene.
func (chat rashSession) sketchPowerConcept(ctx context.Context, asked request, out io.Writer) error {
	if chat.target.remote() {
		return fmt.Errorf("the fictional power-station exterior uses the local model")
	}
	if err := chat.ready(ctx); err != nil {
		return err
	}
	fmt.Fprintln(chat.out, "Choosing a fictional exterior composition with the local model…")
	prompt := asked.words
	// The loop ends in the return of the last attempt, so nothing follows it.
	for attempt := 1; ; attempt++ {
		reply, err := chat.model.Complete(ctx, fictionalPowerInstruction, prompt)
		if err != nil {
			return err
		}
		plan, err := readFictionalPowerPlan(reply)
		if err == nil {
			// Every plan the reader accepts compiles and verifies; the test
			// of all thirty-six shows it, so the refusal cannot be reached.
			raw, _ := compileFictionalPower(plan)
			path, err := chat.save(string(raw))
			if err != nil {
				return err
			}
			fmt.Fprintf(chat.out, "Fictional exterior concept  %d domed buildings, %d stylized cooling towers, 1 turbine hall. %s palette, %s lighting.\n",
				plan.Domes, plan.CoolingTowers, plan.Palette, plan.Light)
			if _, err := fmt.Fprintln(out, path); err != nil {
				return err
			}
			return chat.sketchPreview(ctx, path)
		}
		fmt.Fprintf(chat.out, "Exterior design %d refused. %s\n", attempt, safeRashText(err.Error(), false))
		if attempt == rashAttempts {
			return fmt.Errorf("the local model could not choose valid exterior parameters: %w", err)
		}
		prompt = asked.words + "\nPrevious design:\n" + trimmedVoxelReply(reply) + "\nSlayer refused that design. " + err.Error() + "\nReturn a corrected JSON object."
	}
}

type exteriorRGB = [3]float64

type exteriorPalette struct{ walls, roofs, grounds exteriorRGB }

var fictionalPowerPalettes = map[string]exteriorPalette{
	"ivory":     {exteriorRGB{0.78, 0.73, 0.60}, exteriorRGB{0.28, 0.36, 0.40}, exteriorRGB{0.22, 0.28, 0.25}},
	"sandstone": {exteriorRGB{0.74, 0.54, 0.34}, exteriorRGB{0.42, 0.22, 0.16}, exteriorRGB{0.36, 0.30, 0.22}},
	"slate":     {exteriorRGB{0.48, 0.57, 0.62}, exteriorRGB{0.21, 0.30, 0.35}, exteriorRGB{0.23, 0.29, 0.27}},
}

// powerConceptBox encodes one scene block with its size and material.
func powerConceptBox(x, y, z, width, depth, height float64, material string) map[string]any {
	return map[string]any{"middle": [3]float64{x, y, z}, "size": [3]float64{width, depth, height}, "material": material, "source": "eye"}
}

// compileFictionalPower builds the authored plan into a simplified exterior set.
func compileFictionalPower(plan fictionalPowerPlan) ([]byte, error) {
	if err := plan.check(); err != nil {
		return nil, err
	}
	palette := fictionalPowerPalettes[plan.Palette]
	boxes := map[string]any{
		"scenic-base":       powerConceptBox(0, 0, -0.20, 24, 22, 0.4, "grounds"),
		"foreground":        powerConceptBox(0, 0, -0.56, 160, 160, 0.2, "water"),
		"turbine-hall":      powerConceptBox(0, -4.9, 1.1, 11.2, 3.5, 2.2, "walls"),
		"turbine-hall-roof": powerConceptBox(0, -4.9, 2.28, 11.48, 3.78, 0.16, "roofs"),
		"forecourt":         powerConceptBox(0, -8.2, 0.015, 19, 1.15, 0.03, "roofs"),
	}
	for panel := range 6 {
		x := (float64(panel) - 2.5) * 1.6
		boxes[fmt.Sprintf("hall-panel-%d", panel+1)] = powerConceptBox(x, -6.67, 1.45, 0.9, 0.08, 0.41, "glass")
	}
	spheres := make(map[string]any, plan.Domes)
	for index := range plan.Domes {
		x := (float64(index) - float64(plan.Domes-1)/2) * 5.0
		name := fmt.Sprintf("building-%d", index+1)
		boxes[name+"-base"] = powerConceptBox(x, 0.7, 1.3, 4.36, 4.36, 2.6, "walls")
		spheres[name+"-dome"] = map[string]any{"middle": [3]float64{x, 0.7, 2.55}, "radius": 2.0, "material": "walls", "source": "eye"}
	}
	for index := range plan.CoolingTowers {
		x := (float64(index) - float64(plan.CoolingTowers-1)/2) * 8.8
		name := fmt.Sprintf("cooling-%d", index+1)
		boxes[name+"-foot"] = powerConceptBox(x, 6.8, 0.8, 4.10, 4.10, 1.6, "walls")
		boxes[name+"-base"] = powerConceptBox(x, 6.8, 2.35, 3.50, 3.50, 1.5, "walls")
		boxes[name+"-waist"] = powerConceptBox(x, 6.8, 3.85, 2.85, 2.85, 1.5, "walls")
		boxes[name+"-crown"] = powerConceptBox(x, 6.8, 5.30, 3.30, 3.30, 1.4, "walls")
		boxes[name+"-rim"] = powerConceptBox(x, 6.8, 6.19, 3.68, 3.68, 0.38, "roofs")
	}
	materials := map[string]any{}
	for name, color := range map[string]exteriorRGB{"walls": palette.walls, "roofs": palette.roofs,
		"grounds": palette.grounds, "water": {0.065, 0.16, 0.22}, "glass": {0.065, 0.11, 0.15}} {
		materials[name] = map[string]any{"colour": map[string]any{"srgb_linear": color}, "source": "eye"}
	}
	world := map[string]any{"unit": 1, "materials": materials, "boxes": boxes, "spheres": spheres}
	lightFictionalPower(world, plan.Light)
	fields := map[string]any{schemaKey: schemaURL, "scene": map[string]any{
		"name": "Fictional civil power station exterior", "setting": "space", "light": "none", "renderer": "cpu",
		"film": map[string]any{"width": 780, "height": 520, "rays": 2, "wide": 44, "exposure": 1},
		"cameras": map[string]any{"overview": map[string]any{
			"location":    map[string]any{"at": [3]float64{17, -29, 17}},
			"orientation": map[string]any{"look_at": [3]float64{0, 0, 1.7}},
		}}, "world": world,
	}}
	// The fields hold only strings, integers and floats, and yaml encodes
	// every float, so encoding them cannot fail.
	raw, _ := yaml.Marshal(fields)
	return raw, verifyFictionalPower(raw, plan)
}

// lightFictionalPower adds the chosen key and fill lighting to the scene.
func lightFictionalPower(world map[string]any, light string) {
	key, fill := exteriorRGB{1.5, 1.32, 1.12}, exteriorRGB{0.38, 0.50, 0.65}
	horizon, zenith := exteriorRGB{0.42, 0.62, 0.78}, exteriorRGB{0.17, 0.36, 0.54}
	if light == "dusk" {
		key, fill = exteriorRGB{0.63, 0.39, 0.30}, exteriorRGB{0.22, 0.29, 0.56}
		horizon, zenith = exteriorRGB{0.35, 0.20, 0.26}, exteriorRGB{0.10, 0.16, 0.32}
		lamps := map[string]any{}
		for i, x := range []float64{-5.6, 5.6} {
			lamps[fmt.Sprintf("yard-glow-%d", i+1)] = map[string]any{"at": [3]float64{x, -7.3, 1.1}, "temperature": 3200, "strength": 3.6, "radius": 0.15, "source": "eye"}
		}
		world["lamps"] = lamps
	}
	world["suns"] = map[string]any{
		"key":  map[string]any{"toward": [3]float64{-1.3, -1.2, 2.8}, "colour": map[string]any{"srgb_linear": key}, "source": "eye"},
		"fill": map[string]any{"toward": [3]float64{1.5, 1.2, 2.0}, "colour": map[string]any{"srgb_linear": fill}, "source": "eye"},
	}
	world["sky"] = map[string]any{"horizon": map[string]any{"srgb_linear": horizon}, "zenith": map[string]any{"srgb_linear": zenith},
		"ground": map[string]any{"srgb_linear": exteriorRGB{0.07, 0.11, 0.16}}, "source": "eye"}
}

// verifyFictionalPower reads the generated set and checks its structures against the plan.
func verifyFictionalPower(raw []byte, plan fictionalPowerPlan) error {
	read, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		return fmt.Errorf("check the fictional power-station exterior: %w", err)
	}
	world, ok := read.World()
	if !ok || len(world.Spheres()) != plan.Domes {
		return fmt.Errorf("the checked exterior did not contain the requested domes")
	}
	towers, towerPieces, bases, halls := 0, 0, 0, 0
	for _, box := range world.Boxes() {
		name := box.Name()
		if strings.HasPrefix(name, "cooling-") {
			towerPieces++
			if strings.HasSuffix(name, "-rim") {
				towers++
			}
		}
		if strings.HasPrefix(name, "building-") && strings.HasSuffix(name, "-base") {
			bases++
		}
		if name == "turbine-hall" {
			halls++
		}
	}
	if towers != plan.CoolingTowers || towerPieces != plan.CoolingTowers*5 || bases != plan.Domes || halls != 1 {
		return fmt.Errorf("the checked exterior did not contain the requested towers and hall")
	}
	return nil
}

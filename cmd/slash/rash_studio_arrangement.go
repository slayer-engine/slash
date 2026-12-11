package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	jsonv2 "encoding/json/v2"
	"github.com/slayer-engine/slayer/door/dispatch"
)

type studioArrangement struct {
	Name   string        `json:"name"`
	Groups []studioGroup `json:"groups"`
	Table  []float64     `json:"table_rgb"`
	Key    int           `json:"key_kelvin"`
	Cannot []string      `json:"cannot_express"`
}

type studioGroup struct {
	Name   string    `json:"name"`
	Shape  string    `json:"shape"`
	Size   []float64 `json:"size_mm"`
	Count  int       `json:"count"`
	Layout string    `json:"layout"`
	RGB    []float64 `json:"rgb"`
	Glass  bool      `json:"glass"`
	Pips   bool      `json:"pips"`
}

const studioArrangementAttempts = 2

const arrangeStudioInstruction = `Plan the artist's simple tabletop still. Reply with one flat JSON object. Slayer builds the stage, camera, lights and all named instances. Use this shape:
{"name":"ceramic samples","groups":[{"name":"sample","shape":"box","size_mm":[28,8,42],"count":3,"layout":"row","rgb":[0.32,0.6,0.75],"glass":false,"pips":false}],"table_rgb":[0.07,0.08,0.09],"key_kelvin":3200,"cannot_express":[]}
Use 1 to 4 groups, one for each distinct kind of object. A group name uses lower-case letters and hyphens. Both shape and layout are single strings. A box gives [width, depth, height] in millimetres and a sphere gives a one-number list [diameter]. A standing tile is taller than wide and thin in depth. For repeated subjects, preserve the exact count, use arc or row, and choose sensible dimensions. Use accent or center for a separate single centered object. Set pips=true for standing tiles or dice requiring contrasting dot markings. Set glass=true for transparent glass or a glass marble. RGB and table_rgb are linear triples from 0 to 1. The brief sets the palette, count, placement relationship and warm or cool key. Include only actual omissions in cannot_express. If a subject cannot be made from boxes or spheres, or if important instructions need an arrangement other than row, arc or accent, reply {"decline":true}.`

var studioGroupName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// studioArrangementFits recognizes the tabletop briefs handled by the arrangement planner.
func studioArrangementFits(asked request) bool {
	return tabletopStudy(asked) && dispatch.Mentions(asked.words, "tabletop", "table top") &&
		dispatch.Mentions(asked.words, "arc", "row", "lined up") &&
		!wantsInlineSchemaAuthoring(asked.words) &&
		!dispatch.Mentions(asked.words, "stack", "stacked", "floating", "suspended", "exactly", "fisheye", "animation", "rotate the camera")
}

// arrangeStudio requests a checked studio placement plan and builds the set.
func (chat rashSession) arrangeStudio(ctx context.Context, asked request) (string, []string, error) {
	model := chat.model
	unstructured := chat.model
	if httpModel, ok := model.(httpModeller); ok {
		httpModel.target.outputTokens = 640
		unstructured = httpModel
		httpModel.target.replySchema = studioArrangementFormat()
		model = httpModel
	}
	prompt := asked.words
	var problem error
	for range studioArrangementAttempts {
		reply, err := chat.authorCompletion(ctx, model, arrangeStudioInstruction, prompt)
		if errors.Is(err, errNativeStructuredUnavailable) {
			model = unstructured
			reply, err = chat.authorCompletion(ctx, model, arrangeStudioInstruction, prompt)
		}
		if err != nil {
			return "", nil, err
		}
		var scene string
		scene, problem = buildStudioArrangement(reply)
		if problem == nil {
			var cannot []string
			scene, cannot, problem = chat.check(scene, asked)
			if problem == nil {
				return scene, cannot, nil
			}
		}
		fmt.Fprintln(chat.out, "Tabletop plan:", safeRashText(problem.Error(), false))
		prompt = asked.words + "\nCorrect this exact problem: " + problem.Error() +
			"\nPrevious plan: " + nativeText(reply, 2400) +
			"\nUse one string for each shape and layout. Size_mm and rgb are numeric arrays. Output the corrected full plan only."
	}
	return "", nil, visualPlanRefusal{"tabletop", problem}
}

// readStudioArrangement decodes the proposed studio groups and checks their dimensions.
func readStudioArrangement(reply string) (studioArrangement, error) {
	var plan studioArrangement
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &plan, jsonv2.RejectUnknownMembers(true)); err != nil {
		return plan, err
	}
	if strings.TrimSpace(plan.Name) == "" || len(plan.Groups) < 1 || len(plan.Groups) > 4 ||
		!landscapeRGB(plan.Table) || plan.Key < 1600 || plan.Key > 9000 || plan.Cannot == nil {
		return plan, errors.New("give a title, one to four groups, table RGB, key temperature and omissions")
	}
	seen := map[string]bool{}
	for i := range plan.Groups {
		group := &plan.Groups[i]
		if group.Layout == "center" || group.Layout == "centre" {
			group.Layout = "accent"
		}
		if !studioGroupName.MatchString(group.Name) || seen[group.Name] || !landscapeRGB(group.RGB) ||
			group.Count < 1 || group.Count > 12 || group.Layout == "accent" && group.Count != 1 ||
			!slices.Contains([]string{"arc", "row", "accent"}, group.Layout) {
			return plan, fmt.Errorf("group %q needs a unique lower-case name, valid colour, count and layout", group.Name)
		}
		seen[group.Name] = true
		if group.Shape == "box" && len(group.Size) == 3 || group.Shape == "sphere" && len(group.Size) == 1 && !group.Pips {
			for _, size := range group.Size {
				if size < 2 || size > 300 {
					return plan, fmt.Errorf("group %q dimensions must be 2–300 mm", group.Name)
				}
			}
			continue
		}
		return plan, fmt.Errorf("group %q needs one sphere diameter or three box dimensions", group.Name)
	}
	return plan, nil
}

// buildStudioArrangement builds the tabletop materials, subjects and lighting from the accepted plan.
func buildStudioArrangement(reply string) (string, error) {
	plan, err := readStudioArrangement(reply)
	if err != nil {
		return "", err
	}
	slices.SortStableFunc(plan.Groups, func(a, b studioGroup) int { return b.Count - a.Count })
	materials := map[string]any{"studio-table": studioMaterial(plan.Table, false), "studio-pip": studioMaterial([]float64{.012, .012, .014}, false)}
	boxes, spheres := map[string]any{}, map[string]any{}
	span, height, north := .06, .03, 0.0
	for index, group := range plan.Groups {
		width, depth, tall := group.dimensions()
		rowWidth := width * (1 + 1.6*float64(group.Count-1))
		span, height = math.Max(span, rowWidth), math.Max(height, tall)
		material := fmt.Sprintf("group-%d", index+1)
		materials[material] = studioMaterial(group.RGB, group.Glass)
		if index > 0 {
			north -= math.Max(.04, depth*1.4)
		}
		for n := range group.Count {
			x, y := (float64(n)-float64(group.Count-1)/2)*width*1.6, north
			if group.Layout == "arc" {
				fraction := 2 * x / rowWidth
				y += tall * .9 * (1 - fraction*fraction)
			}
			name := fmt.Sprintf("subject-%d-%s-%d", index+1, group.Name, n+1)
			if group.Shape == "sphere" {
				spheres[name] = studioSphere(x, y, tall/2, tall/2, material)
			} else {
				boxes[name] = studioBox(x, y, tall/2, width, depth, tall, material)
				if group.Pips {
					studioBoxPips(spheres, name, x, y-depth/2, width, tall, n)
				}
			}
		}
	}
	boxes["studio-table"] = studioBox(0, 0, -.01, span*3, max(span*3, -north*3), .02, "studio-table")
	return studioScene(plan, materials, boxes, spheres, span, height, north)
}

// dimensions returns the placed extents of the group’s selected basic shape.
func (group studioGroup) dimensions() (float64, float64, float64) {
	if group.Shape == "sphere" {
		diameter := group.Size[0] / 1000
		return diameter, diameter, diameter
	}
	return group.Size[0] / 1000, group.Size[1] / 1000, group.Size[2] / 1000
}

// studioMaterial encodes the authored colour and the chosen optical response.
func studioMaterial(rgb []float64, glass bool) map[string]any {
	material := map[string]any{"colour": map[string]any{"srgb_linear": rgb}, "source": "eye"}
	if glass {
		material["clear"] = map[string]any{"through": .94, "index": 1.5, "gloss": .97}
	}
	return material
}

// studioBox encodes a positioned tabletop box.
func studioBox(east, north, up, width, depth, height float64, material string) any {
	return map[string]any{"middle": []float64{east, north, up}, "size": []float64{width, depth, height}, "material": material, "source": "eye"}
}

// studioSphere encodes a positioned tabletop sphere.
func studioSphere(east, north, up, radius float64, material string) any {
	return map[string]any{"middle": []float64{east, north, up}, "radius": radius, "material": material, "source": "eye"}
}

// Small dark spherical caps mark the native front surface. They read as
// pips from a low side view, and are embedded instead of floating.
func studioBoxPips(spheres map[string]any, name string, x, front, width, height float64, index int) {
	radius := math.Min(width*.105, height*.05)
	for n, p := range [][2]float64{{0, .24}, {-.22, .68}, {.22, .82}}[:2+index%2] {
		spheres[fmt.Sprintf("%s-pip-%d", name, n+1)] = studioSphere(x+p[0]*width, front, p[1]*height, radius, "studio-pip")
	}
}

// studioScene builds the final studio scene envelope and camera.
func studioScene(plan studioArrangement, materials, boxes, spheres map[string]any, span, tall, north float64) (string, error) {
	scale := max(span, 1.5*tall, 1.5*math.Abs(north))
	keyStrength := .46 * math.Pow(scale/.18, 2)
	lamps := map[string]any{
		"key":  map[string]any{"at": []float64{-.95 * scale, -.56 * scale, .45 * scale}, "temperature": plan.Key, "strength": keyStrength, "radius": .11 * scale, "source": "eye"},
		"fill": map[string]any{"at": []float64{.5 * scale, -.66 * scale, .70 * scale}, "temperature": 4700, "strength": .34 * keyStrength, "radius": .18 * scale, "source": "eye"},
	}
	draft := localWorldDraft{
		Name: plan.Name, Unit: 1, Wide: 35, Exposure: 1, Cannot: plan.Cannot,
		Eye:   []float64{.43 * scale, -2.12 * scale, .58 * scale},
		Aim:   []float64{0, north * .15, tall * .5},
		Set:   map[string]any{"things": map[string]any{}},
		World: map[string]any{"materials": materials, "boxes": boxes, "spheres": spheres, "lamps": lamps},
	}
	return draft.sceneEnvelope()
}

// studioArrangementFormat declares accepted tabletop arrangement fields for the model response.
func studioArrangementFormat() map[string]any {
	number := map[string]any{"type": "number"}
	array := func(items any, least, most int) map[string]any {
		return map[string]any{"type": "array", "items": items, "minItems": least, "maxItems": most}
	}
	rgb := array(number, 3, 3)
	boolean := map[string]any{"type": "boolean"}
	integer := map[string]any{"type": "integer"}
	group := nativeObject(map[string]any{
		"name": nativeString(nil), "shape": nativeString([]string{"box", "sphere"}),
		"size_mm": array(number, 1, 3), "count": integer, "layout": nativeString([]string{"row", "arc", "accent", "center", "centre"}),
		"rgb": rgb, "glass": boolean, "pips": boolean,
	}, "name", "shape", "size_mm", "count", "layout", "rgb", "glass", "pips")
	plan := nativeObject(map[string]any{
		"name": nativeString(nil), "groups": array(group, 1, 4), "table_rgb": rgb, "key_kelvin": integer,
		"cannot_express": map[string]any{"type": "array", "items": nativeString(nil)},
	}, "name", "groups", "table_rgb", "key_kelvin", "cannot_express")
	decline := nativeObject(map[string]any{"decline": boolean}, "decline")
	return map[string]any{"anyOf": []any{plan, decline}}
}

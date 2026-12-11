package main

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/scene/bodies/template"
)

type bodyArrangement struct {
	Name   string `json:"name"`
	Bodies []struct {
		Template string    `json:"template"`
		Middle   []float64 `json:"middle"`
		Radius   float64   `json:"radius"`
	} `json:"bodies"`
	Wide   float64  `json:"wide"`
	Stars  bool     `json:"stars"`
	Cannot []string `json:"cannot_express"`
}

const arrangeBodiesInstruction = `Compose a still portrait of native celestial bodies with the artist. Reply in exactly this JSON format:
{"name":"encounter","bodies":[{"template":"mars","middle":[-2,0,0],"radius":1},{"template":"charon","middle":[2,-0.5,0.3],"radius":0.5}],"wide":38,"stars":true,"cannot_express":[]}
Choose the actual subjects from the available templates. One entry for each visible subject. "sol" gives a star. "neptune" gives a deep blue giant. Each middle is [right,depth,up]; the camera faces into the scene along positive depth. Use the radii and placement to compose a clear picture with the requested relationship, keeping the bodies separate in the image. These are artistic sizes for the still. Native surfaces, lighting, camera distance and framing are supplied. Only true omissions belong in cannot_express. If the brief involves structures or another subject you cannot represent, return {"decline":true}. Allowed template names: `

// arrangeBodies asks for a planetary arrangement and compiles the checked reply into a set.
func (chat rashSession) arrangeBodies(ctx context.Context, asked request) (string, []string, error) {
	instruction := arrangeBodiesInstruction + strings.Join(template.Names(), ", ")
	for _, subject := range planetaryDraftSubjects {
		if planetarySubjectRequested(asked.words, inlineAuthorFeature{words: subject.words}) {
			instruction += "\nRequested native subject: " + subject.name + "."
		}
	}
	model := chat.model
	if httpModel, ok := model.(httpModeller); ok {
		httpModel.target.replySchema = bodyArrangementFormat()
		httpModel.target.outputTokens = 720
		model = httpModel
	}
	prompt := asked.words
	var problem error
	for range 2 {
		reply, err := chat.authorCompletion(ctx, model, instruction, prompt)
		if errors.Is(err, errNativeStructuredUnavailable) {
			model = chat.model
			reply, err = chat.authorCompletion(ctx, model, instruction, prompt)
		}
		if err != nil {
			return "", nil, err
		}
		var scene string
		scene, problem = bodyArrangementScene(reply)
		if problem == nil {
			var cannot []string
			scene, cannot, problem = chat.check(scene, asked)
			if problem == nil {
				problem = checkPlanetaryDraft(asked.words, []byte(scene), cannot)
			}
			if problem == nil {
				return scene, cannot, nil
			}
		}
		prompt = asked.words + "\nYour previous arrangement:\n" + nativeText(reply, 3200) + "\nSlayer checked it: " + problem.Error() + "\nInclude each requested body as its own entry, with distinct visible centres. Emit the complete corrected arrangement."
	}
	return "", nil, problem
}

// bodyArrangementFormat declares the fields accepted by the planetary arrangement planner.
func bodyArrangementFormat() map[string]any {
	number := map[string]any{"type": "number"}
	point := map[string]any{"type": "array", "minItems": 3, "maxItems": 3, "items": number}
	body := nativeObject(map[string]any{"template": nativeString(template.Names()), "middle": point, "radius": map[string]any{"type": "number", "exclusiveMinimum": 0}}, "template", "middle", "radius")
	return nativeObject(map[string]any{"name": nativeString(nil), "wide": map[string]any{"type": "number", "minimum": 5, "maximum": 120},
		"stars": map[string]any{"type": "boolean"}, "cannot_express": map[string]any{"type": "array", "items": nativeString(nil)},
		"bodies": map[string]any{"type": "array", "minItems": 1, "maxItems": 32, "items": body}},
		"name", "wide", "stars", "bodies", "cannot_express")
}

// bodyArrangementScene decodes the planetary positions and writes the corresponding world.
func bodyArrangementScene(reply string) (string, error) {
	var arrangement bodyArrangement
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &arrangement, jsonv2.RejectUnknownMembers(true)); err != nil {
		return "", err
	}
	if len(arrangement.Bodies) < 1 || len(arrangement.Bodies) > 32 || arrangement.Cannot == nil || arrangement.Wide < 5 || arrangement.Wide > 120 || strings.TrimSpace(arrangement.Name) == "" {
		return "", errors.New("planetary arrangement needs 1–32 bodies, an artistic title, a 5–120 degree lens and an omissions list")
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	bodies := map[string]any{}
	var star, subject []float64
	templates := template.Names()
	for i, b := range arrangement.Bodies {
		b.Template = strings.ToLower(strings.TrimSpace(b.Template))
		if b.Template == "sun" {
			b.Template = "sol"
		}
		if !slices.Contains(templates, b.Template) {
			return "", fmt.Errorf("body %d named an unknown template %q; use one of %s", i+1, b.Template, strings.Join(templates, ", "))
		}
		if len(b.Middle) != 3 || b.Radius <= 0 || b.Radius > 1e13 {
			return "", fmt.Errorf("body %d (%s) needs three middle coordinates and a radius in (0, 1e13]", i+1, b.Template)
		}
		for c, centre := range b.Middle {
			lo[c] = min(lo[c], centre-b.Radius)
			hi[c] = max(hi[c], centre+b.Radius)
		}
		name := b.Template
		if _, exists := bodies[name]; exists {
			name = fmt.Sprintf("%s-%d", name, i+1)
		}
		bodies[name] = map[string]any{"template": b.Template, "middle": b.Middle, "radius": b.Radius, "detail": 3}
		if b.Template == "sol" {
			star = b.Middle
		} else if subject == nil {
			subject = b.Middle
		}
	}
	aim := []float64{(hi[0] + lo[0]) / 2, (hi[1] + lo[1]) / 2, (hi[2] + lo[2]) / 2}
	distance := .5 * max(hi[0]-lo[0], (hi[2]-lo[2])*1.6) / (.83 * math.Tan(arrangement.Wide*math.Pi/360))
	eye := []float64{aim[0], lo[1] - distance, aim[2]}
	key := maths.V(-.75, -.55, .4)
	if star != nil && subject != nil {
		key = maths.V(star[0]-subject[0], star[1]-subject[1], star[2]-subject[2]).Unit()
	}
	world := map[string]any{"bodies": bodies, "suns": map[string]any{"key": map[string]any{"toward": []float64{key.X, key.Y, key.Z}, "colour": map[string]any{"srgb_linear": []float64{1.4, 1.25, 1.15}}, "source": "eye"}}}
	if arrangement.Stars {
		world["sky"] = map[string]any{"stars": map[string]any{"seed": 29, "share": .025, "size": .35, "bright": .7}, "source": "eye"}
	}
	d := localWorldDraft{Name: arrangement.Name, Unit: 1e6, Eye: eye, Aim: aim, Wide: arrangement.Wide, Exposure: 1, Set: map[string]any{"things": map[string]any{}}, World: world, Cannot: arrangement.Cannot}
	return d.sceneEnvelope()
}

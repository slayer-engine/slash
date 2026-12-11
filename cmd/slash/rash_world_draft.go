package main

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"maps"
	"strings"
)

// A draft leaves the common camera and film wiring to Slash. The set and
// world maps are native data, checked against the checkout's entire schema.
type localWorldDraft struct {
	Name        string         `json:"name"`
	Unit        float64        `json:"unit"`
	Eye         []float64      `json:"eye"`
	Aim         []float64      `json:"aim"`
	Wide        float64        `json:"wide"`
	Exposure    float64        `json:"exposure"`
	Set         map[string]any `json:"set"`
	World       map[string]any `json:"world"`
	Cannot      []string       `json:"cannot_express"`
	SceneFields map[string]any `json:"scene_fields,omitempty"`
}

const worldDraftRules = `Design a self-contained Slayer still. Reply with one flat JSON draft. Slash supplies the camera, film and scene wrapper. Respond with EXACTLY these top-level keys:
{"name":"study","unit":1,"eye":[2,-6,2],"aim":[0,0,0],"wide":40,"exposure":1,"set":{"things":{}},"world":{},"cannot_express":[]}
Design the actual contents of set and world using native named maps. Supply useful light in world. The example above only shows the response shape. All triples use east, north, up. Unit is metres per world unit. Size the objects, choose the lens, and place the eye so the requested subjects are in frame together. Use native constructors for recognizable subjects. An optional scene_fields object can provide native scene options such as film, cameras, terrain, setting and light. Use it for requested film dimensions, exposures, extra views or specialised optics. In cannot_express, name requested details you could not depict.`

// draftWorld requests a local world draft with scoped authoring guidance.
func (chat rashSession) draftWorld(ctx context.Context, asked request, guidance string) (string, []string, error) {
	instruction := worldDraftRules + guidance + authorWorldKindHints(asked.words) + authorRecipeHints(asked.words) + inlineAuthorInstruction(asked)
	reply, err := chat.authorCompletion(ctx, chat.model, instruction, asked.words)
	if err != nil {
		return "", nil, err
	}
	text, err := compileWorldDraft(reply)
	if err != nil {
		return "", nil, err
	}
	text, cannot, err := chat.check(text, asked)
	if err == nil {
		err = checkCompactWorldEye([]byte(text))
	}
	return text, cannot, err
}

// compileWorldDraft decodes the structured world draft and wraps it as a scene.
func compileWorldDraft(reply string) (string, error) {
	var d localWorldDraft
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &d, jsonv2.RejectUnknownMembers(true)); err != nil {
		return "", err
	}
	return d.sceneEnvelope()
}

// sceneEnvelope writes the checked world and its authored scene settings in set form.
func (d localWorldDraft) sceneEnvelope() (string, error) {
	if strings.TrimSpace(d.Name) == "" || d.Unit <= 0 || d.Wide <= 0 || d.Wide >= 180 || d.Exposure <= 0 || len(d.Eye) != 3 || len(d.Aim) != 3 ||
		d.Set == nil || d.World == nil || d.Cannot == nil {
		return "", errors.New("draft needs a name, positive scale and exposure, eye and aim triples, lens, set and world maps, and omissions")
	}
	if d.Eye[0] == d.Aim[0] && d.Eye[1] == d.Aim[1] && d.Eye[2] == d.Aim[2] {
		return "", errors.New("draft camera is looking at its own eye")
	}
	if unit, found := d.World["unit"]; found && unit != d.Unit {
		return "", errors.New("world.unit disagrees with the draft's unit")
	}
	d.World["unit"] = d.Unit
	view := map[string]any{"location": map[string]any{"at": d.Eye}, "orientation": map[string]any{"look_at": d.Aim}}
	scene := map[string]any{"name": d.Name, "setting": "space", "light": "none", "film": map[string]any{"width": 640, "height": 400, "rays": 2, "wide": d.Wide, "exposure": d.Exposure},
		"cameras": map[string]any{"view": view}, "set": d.Set, "world": d.World}
	for key, value := range d.SceneFields {
		switch key {
		case "set", "world", "name":
			return "", errors.New("scene_fields duplicates a required field")
		case "film":
			film, ok := value.(map[string]any)
			if !ok {
				return "", errors.New("scene_fields.film must be an object")
			}
			maps.Copy(scene["film"].(map[string]any), film)
		default:
			scene[key] = value
		}
	}
	raw, err := json.Marshal(rashReply{Set: map[string]any{"scene": scene}, Cannot: d.Cannot})
	return string(raw), err
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
	yaml "gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/interp"
)

const inlineEngineInstruction = `Design a new inline reciprocating engine cutaway for the user's visual brief. Return only one raw JSON object without Markdown.
cylinders is 2 to 6. bore_mm is 40 to 110 and stroke_mm is 30 to 95. rod_mm is 65 to 220 and at least 1.4 and at most 2.8 times stroke_mm. pitch_mm is the cylinder center spacing, at least 14 more than bore_mm and at most 155. All dimensions are integer millimetres.
phase_degrees gives one integer crank angle from 0 to 359 for each cylinder, with at least two different phases. This is display phasing, without firing or balance claims. sleeve_finish is one of brass, copper, steel, casting, dark or fin. Match the explicit cylinder count, visual proportions and finish in the request. Use a wider bore than stroke for an oversquare design.
The object has this shape: {"cylinders":2,"bore_mm":62,"stroke_mm":49,"rod_mm":91,"pitch_mm":82,"phase_degrees":[22,211],"sleeve_finish":"steel"}.
Choose your own numbers for this design. Slayer supplies the joint geometry and camera.`

var inlineEngineCount = regexp.MustCompile(`\b(?:([0-9]+|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)[ -]+cylinders?|inline[ -]+([0-9]+|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve))\b`)
var inlineEngineReadout = regexp.MustCompile(
	`^(?:please[ ,]+)?(?:(?:can|could|would) +you +)?(?:please[ ,]+)?(?:open|load|find|look up|describe|explain|what|which|how)\b`,
)
var alternateEngineLayout = regexp.MustCompile(
	`\b(?:[vwhx][0-9]+|flat[ -]+(?:[0-9]+|two|three|four|five|six|eight|ten|twelve))\b`,
)

type inlineEngineDesign struct {
	Cylinders int    `json:"cylinders"`
	Bore      int    `json:"bore_mm"`
	Stroke    int    `json:"stroke_mm"`
	Rod       int    `json:"rod_mm"`
	Pitch     int    `json:"pitch_mm"`
	Phases    []int  `json:"phase_degrees"`
	Finish    string `json:"sleeve_finish"`
}

type inlineEngineOrigin struct {
	Request  string             `json:"request"`
	Model    string             `json:"model"`
	RawReply string             `json:"raw_model_reply"`
	Design   inlineEngineDesign `json:"design"`
	Checks   inlineEngineChecks `json:"native_checks"`
}

// wantsGeneratedInlineEngine recognizes an authoring request for a generated inline engine.
func wantsGeneratedInlineEngine(words string) bool {
	name := strings.ToLower(strings.TrimSpace(words))
	if !dispatch.Mentions(name, "engine") || inlineEngineReadout.MatchString(name) ||
		alternateEngineLayout.MatchString(name) ||
		dispatch.Mentions(name, "radial", "rotary", "wankel", "boxer", "flat engine", "opposed",
			"v", "vee", "w engine", "h engine", "x engine", "axial", "two banks",
			"turbine", "turbofan", "turbojet", "steam", "voxel", "voxels",
			"without an inline", "no inline", "do not", "don't") {
		return false
	}
	count := inlineRequestedCount(name)
	original := dispatch.Mentions(name, "design", "invent", "new", "original", "custom", "generate", "from scratch")
	create := dispatch.Mentions(name, "make", "build") && count != 0
	return (original || create) && (explicitInlineLayout(name) || count != 0)
}

// explicitInlineLayout checks if the brief expressly asks for an inline arrangement.
func explicitInlineLayout(words string) bool {
	return dispatch.Mentions(words, "inline", "in line")
}

// inlineRequestedCount extracts the requested inline engine cylinder count.
func inlineRequestedCount(words string) int {
	name := strings.ReplaceAll(strings.ToLower(words), "in-line", "inline")
	part := inlineEngineCount.FindStringSubmatch(name)
	if part == nil {
		return 0
	}
	word := part[1] + part[2]
	if count, err := strconv.Atoi(word); err == nil {
		return count
	}
	names := strings.Fields("zero one two three four five six seven eight nine ten eleven twelve")
	return max(0, slices.Index(names, word))
}

// readInlineEngine decodes a structured engine reply and checks its requested cylinder count.
func readInlineEngine(reply string, requested int) (inlineEngineDesign, error) {
	var design inlineEngineDesign
	if len(reply) > 4096 {
		return design, fmt.Errorf("return one compact JSON design")
	}
	decoder := json.NewDecoder(strings.NewReader(inlineEngineJSON(reply)))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return design, fmt.Errorf("return one JSON object with the seven named engine fields")
	}
	fields, err := authorFields(decoder)
	if err != nil || len(fields) != 7 {
		return design, fmt.Errorf("give each of the seven engine fields once")
	}
	for _, field := range []struct {
		name string
		ptr  *int
	}{
		{"cylinders", &design.Cylinders}, {"bore_mm", &design.Bore}, {"stroke_mm", &design.Stroke},
		{"rod_mm", &design.Rod}, {"pitch_mm", &design.Pitch},
	} {
		if err := json.Unmarshal(fields[field.name], field.ptr); err != nil {
			return design, fmt.Errorf("%s must be an integer", field.name)
		}
	}
	var phases []*int
	if err := json.Unmarshal(fields["phase_degrees"], &phases); err != nil {
		return design, fmt.Errorf("phase_degrees must list one integer for each cylinder")
	}
	for _, value := range phases {
		if value == nil || *value < 0 || *value > 359 {
			return design, fmt.Errorf("every phase must be an integer from 0 to 359")
		}
		design.Phases = append(design.Phases, *value)
	}
	if err := json.Unmarshal(fields["sleeve_finish"], &design.Finish); err != nil {
		return design, fmt.Errorf("sleeve_finish must be a named display finish")
	}
	return design, design.check(requested)
}

// inlineEngineJSON also allows one fence wrapping the entire model answer.
func inlineEngineJSON(reply string) string {
	raw := strings.TrimSpace(reply)
	header, body, multiline := strings.Cut(raw, "\n")
	if multiline && (strings.EqualFold(strings.TrimSpace(header), "```json") || strings.TrimSpace(header) == "```") &&
		strings.HasSuffix(body, "\n```") {
		return strings.TrimSpace(strings.TrimSuffix(body, "\n```"))
	}
	return raw
}

// check validates the authored display engine dimensions and supported part choices.
func (design inlineEngineDesign) check(requested int) error {
	switch {
	case design.Cylinders < 2 || design.Cylinders > 6:
		return fmt.Errorf("choose between two and six cylinders")
	case requested > 0 && design.Cylinders != requested:
		return fmt.Errorf("the brief requests %d cylinders", requested)
	case design.Bore < 40 || design.Bore > 110 || design.Stroke < 30 || design.Stroke > 95:
		return fmt.Errorf("use a bore of 40 to 110 mm and stroke of 30 to 95 mm")
	case design.Rod < 65 || design.Rod > 220 || 10*design.Rod < 14*design.Stroke || 10*design.Rod > 28*design.Stroke:
		return fmt.Errorf("use a rod of 65 to 220 mm and 1.4 to 2.8 times the stroke")
	case design.Pitch < design.Bore+14 || design.Pitch > 155:
		return fmt.Errorf("space cylinders at least 14 mm more than the bore and at most 155 mm apart")
	case len(design.Phases) != design.Cylinders || !slices.ContainsFunc(design.Phases, func(phase int) bool {
		return phase != design.Phases[0]
	}):
		return fmt.Errorf("give one crank phase per cylinder and use at least two different phases")
	case !slices.Contains([]string{"brass", "copper", "steel", "casting", "dark", "fin"}, design.Finish):
		return fmt.Errorf("choose brass, copper, steel, casting, dark or fin for the sleeve finish")
	}
	return nil
}

// sketchGeneratedEngine opens the existing local author only for a new
// inline engine. Sources and constructor stanzas stay on their own route.
func (inside *shell) sketchGeneratedEngine(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	if provider != rashLocal || asked.source != nil || asked.given != nil || !wantsGeneratedInlineEngine(asked.words) {
		return false, nil
	}
	count := inlineRequestedCount(asked.words)
	if count != 0 && (count < 2 || count > 6) {
		return true, fmt.Errorf("the inline engine constructor supports two to six cylinders")
	}
	chat, model, err := inside.openRash(here, provider)
	if err != nil {
		return true, err
	}
	chat.out = here.Stderr
	if err := chat.ready(ctx); err != nil {
		return true, err
	}
	if !explicitInlineLayout(asked.words) {
		fmt.Fprintf(chat.out, "Using an inline layout for the requested %d cylinders.\n", count)
	}
	fmt.Fprintf(chat.out, "Choosing dimensions and crank phases for a new inline engine with %s…\n", safeRashText(model, false))
	prompt := asked.words
	// The loop ends in the return of the last attempt, so nothing follows it.
	for attempt := 1; ; attempt++ {
		reply, err := chat.model.Complete(ctx, inlineEngineInstruction, prompt)
		if err != nil {
			return true, err
		}
		design, err := readInlineEngine(reply, count)
		if err == nil && dispatch.Mentions(asked.words, "oversquare") && design.Bore <= design.Stroke {
			err = fmt.Errorf("an oversquare design has a bore wider than its stroke")
		}
		if err == nil {
			return true, chat.finishInlineEngine(ctx, here, inlineEngineOrigin{
				Request: asked.words, Model: model, RawReply: reply, Design: design,
			})
		}
		fmt.Fprintf(chat.out, "Inline engine design %d refused. %s\n", attempt, safeRashText(err.Error(), false))
		if attempt == rashAttempts {
			return true, fmt.Errorf("the local model could not choose valid inline engine parameters: %w", err)
		}
		prompt = asked.words + "\nPrevious design:\n" + trimmedVoxelReply(reply) +
			"\nSlayer refused that design. " + err.Error() + "\nReturn a corrected JSON object."
	}
}

// finishInlineEngine builds, saves and stages the checked inline engine design.
func (chat rashSession) finishInlineEngine(ctx context.Context, here interp.HandlerContext,
	origin inlineEngineOrigin) error {
	design := origin.Design
	// The assembly holds only strings, booleans, integers and floats made
	// from integers, so encoding it cannot fail.
	mechanism, _ := yaml.Marshal(inlineEngineAssembly(design))
	var err error
	origin.Checks, err = verifyInlineEngine(mechanism, design)
	if err != nil {
		return err
	}
	// The camera sits at least .6 m from a focus of finite integer sizes, so
	// the scene cannot be refused.
	scene, _ := inlineEngineScene(design)
	provenance, err := receiptDisk.MarshalIndent(origin, "", "  ")
	if err != nil {
		return err
	}
	choices := []byte(inlineEngineJSON(origin.RawReply))
	path, err := saveGeneratedEngine(chat.renders, mechanism, scene, choices, append(provenance, '\n'))
	if err != nil {
		return err
	}
	fmt.Fprintf(chat.out, "Model design  %d cylinders, %d mm bore, %d mm stroke, %d mm rods, %d mm spacing, crank phases %v°, %s sleeves.\n",
		design.Cylinders, design.Bore, design.Stroke, design.Rod, design.Pitch, design.Phases, design.Finish)
	fmt.Fprintf(chat.out, "Slayer checked the assembled crankpin and wrist-pin connections, cylinder count, and piston travel at %d sampled crank positions. This is a kinematic display.\n", origin.Checks.Samples)
	if _, err := fmt.Fprintln(here.Stdout, path); err != nil {
		return err
	}
	return chat.sketchPreview(ctx, path)
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/door/dispatch"
	"mvdan.cc/sh/v3/interp"
)

type machineStudySpec struct {
	family, unit, layout string
	minimum, maximum     int
	description, checked string
	build                func(int) ([]byte, []byte, error)
}

var wankelMachineStudy = machineStudySpec{
	family: "wankel", unit: "rotor", layout: "axial-cutaway",
	minimum: 1, maximum: manufacture.MaxRotaryStudyRotors,
	description: "Built a Wankel cutaway with %d rotors on one shared shaft. The eccentric motion is for display.",
	checked:     "native rotor and housing count, shared shaft through every eccentric journal and both end supports, native display bounds and readable portable set",
	build:       buildRotaryStudy,
}

var delticMachineStudy = machineStudySpec{
	family: "deltic", unit: "side", layout: "polygonal-cutaway",
	minimum: manufacture.MinDelticStudySides, maximum: manufacture.MaxDelticStudySides,
	description: "Built a %d-sided Deltic-inspired opposed-piston cutaway. It shows the assembly in a fixed pose.",
	checked:     "native bank and vertex count, closed placement with each bank between its pair of journals, and readable portable set",
	build:       buildDelticStudy,
}

type machineStudyPlan struct {
	Family string `json:"family"`
	Layout string `json:"layout"`
	Unit   string `json:"unit"`
	Count  int    `json:"count"`
}

type machineStudyReceipt struct {
	Request       string           `json:"request"`
	PlanSource    string           `json:"plan_source"`
	Plan          machineStudyPlan `json:"plan"`
	MechanismHash string           `json:"mechanism_sha256"`
	SceneHash     string           `json:"scene_sha256"`
	Verified      string           `json:"verified"`
}

var machineStudyReadout = regexp.MustCompile(
	`^(?:(?:please|(?:can|could|would) you) )*(?:open|load|find|list|identify|compare|describe|explain|what|which|how many|how does|tell me)\b`,
)

// requestedMachineStudy reports whether the brief resolves to a supported machine study.
func requestedMachineStudy(words string) bool {
	_, spec, _ := planMachineStudy(words)
	return spec != nil
}

// planMachineStudy maps a machinery brief to a checked model and view plan.
func planMachineStudy(words string) (machineStudyPlan, *machineStudySpec, error) {
	if id, _ := rotaryExhibit(words); id != "" {
		return machineStudyPlan{}, nil, nil
	}
	name := gadgetName(words)
	if machineStudyReadout.MatchString(name) || dispatch.Mentions(words,
		"don't", "do not", "rocket", "rockets", "drone", "electric motor", "rotary motor", "rotary dial") {
		return machineStudyPlan{}, nil, nil
	}
	wankel := dispatch.Mentions(name, "wankel", "rotary")
	deltic := dispatch.Mentions(name, "deltic", "opposed piston")
	var plan machineStudyPlan
	var chosen *machineStudySpec
	for _, match := range machineOperand.FindAllStringSubmatch(strings.ToLower(words), -1) {
		var spec *machineStudySpec
		switch match[2] {
		case "rotor", "rotors":
			if wankel {
				spec = &wankelMachineStudy
			}
		case "side", "sides", "sided":
			if deltic {
				spec = &delticMachineStudy
			}
		}
		if spec == nil {
			continue
		}
		count, exact := parseMachineCount(match[1])
		if !exact || count < spec.minimum || count > spec.maximum {
			return machineStudyPlan{}, spec,
				fmt.Errorf("choose one whole number from %d to %d for %s %ss", spec.minimum, spec.maximum, spec.family, spec.unit)
		}
		if chosen != nil && (chosen != spec || plan.Count != count) {
			return machineStudyPlan{}, chosen, fmt.Errorf("choose one machine study with one count")
		}
		plan = machineStudyPlan{Family: spec.family, Layout: spec.layout, Unit: spec.unit, Count: count}
		chosen = spec
	}
	return plan, chosen, nil
}

// sketchMachineStudy writes and stages a machine study from the parsed request.
func (inside *shell) sketchMachineStudy(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	if provider != rashLocal || asked.source != nil || asked.given != nil {
		return false, nil
	}
	plan, spec, err := planMachineStudy(asked.words)
	if spec == nil || err != nil {
		return spec != nil, err
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return true, err
	}
	path, err := saveMachineStudy(setting(renderHomeVariable, settings.Renders), asked.words, plan, *spec)
	if err != nil {
		return true, err
	}
	fmt.Fprintf(here.Stderr, spec.description+"\n", plan.Count)
	if _, err := fmt.Fprintln(here.Stdout, path); err != nil {
		return true, err
	}
	chat := rashSession{out: here.Stderr, drawer: queueDrawer{root: inside.root, settings: settings}}
	return true, chat.sketchPreview(ctx, path)
}

// saveMachineStudy saves the machine study scene and its selected model inputs.
func saveMachineStudy(renders, words string, plan machineStudyPlan, spec machineStudySpec) (string, error) {
	mechanism, scene, err := spec.build(plan.Count)
	if err != nil {
		return "", err
	}
	choices, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "", err
	}
	mechanismHash, sceneHash := sha256.Sum256(mechanism), sha256.Sum256(scene)
	receipt, err := json.MarshalIndent(machineStudyReceipt{
		Request: words, PlanSource: "explicit-request", Plan: plan,
		MechanismHash: hex.EncodeToString(mechanismHash[:]), SceneHash: hex.EncodeToString(sceneHash[:]),
		Verified: spec.checked,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	return saveEnginePacket(renders, mechanism, scene, "machine-plan.json", append(choices, '\n'), append(receipt, '\n'))
}

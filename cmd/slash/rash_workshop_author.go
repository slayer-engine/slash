package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
	"mvdan.cc/sh/v3/interp"
)

var workshopSubject = regexp.MustCompile(`\b(machine|mechanism|winch|winder|winding drum|capstan|hoist|transmission|gear train|flywheels?|pulleys|pulley|shafts?|cranks?|spool|drums?|bearings?)\b`)

// wantsWorkshopStudy recognizes a brief asking for a supported workshop mechanism.
func wantsWorkshopStudy(line string) bool {
	words := strings.ToLower(strings.Join(strings.Fields(line), " "))
	if !workshopSubject.MatchString(words) || dispatch.Mentions(words, "rocket", "nuclear", "voxel", "engine", "turbine", "existing", "catalog", "list") {
		return false
	}
	if scenicSetting.MatchString(words) && sceneryRelation.MatchString(words) {
		return false
	}
	return sceneryOpening.MatchString(words) || strings.HasPrefix(words, "invent ") || sceneryRelation.MatchString(words)
}

// sketchWorkshop requests and stages a checked workshop composition.
func (inside *shell) sketchWorkshop(ctx context.Context, here interp.HandlerContext, provider rashProvider, asked request) (bool, error) {
	if asked.source != nil || asked.given != nil || !wantsWorkshopStudy(asked.words) {
		return false, nil
	}
	chat, modelName, err := inside.openRash(here, provider)
	if err != nil {
		return true, err
	}
	chat.out = here.Stderr
	type assembly struct {
		plan             workshopPlan
		reply            string
		mechanism, scene []byte
	}
	created, err := draftVisualPlan(ctx, chat, modelName, "a workshop assembly", asked.words, workshopInstructions, func(reply string) (assembly, error) {
		plan, err := readWorkshopPlan(reply)
		if err != nil {
			return assembly{}, err
		}
		mechanism, scene, err := buildWorkshopStudy(plan)
		if err != nil {
			return assembly{}, err
		}
		return assembly{plan, reply, mechanism, scene}, nil
	})
	if err != nil {
		return true, err
	}
	choices, err := json.MarshalIndent(created.plan, "", "  ")
	if err != nil {
		return true, err
	}
	receipt, err := json.MarshalIndent(struct {
		Brief string `json:"brief"`
		Model string `json:"model"`
		Reply string `json:"raw_model_reply"`
	}{asked.words, modelName, created.reply}, "", "  ")
	if err != nil {
		return true, err
	}
	path, err := saveEnginePacket(chat.renders, created.mechanism, created.scene, "workshop-plan.json", append(choices, '\n'), append(receipt, '\n'))
	if err != nil {
		return true, err
	}
	names := make([]string, 0, len(created.plan.Parts))
	for _, part := range created.plan.Parts {
		names = append(names, part.Name)
	}
	fmt.Fprintf(chat.out, "%s — %s.\n", safeRashText(created.plan.Title, false), strings.Join(names, ", "))
	if _, err = fmt.Fprintln(here.Stdout, path); err != nil {
		return true, err
	}
	return true, chat.sketchPreview(ctx, path)
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
	"mvdan.cc/sh/v3/interp"
)

// A whole-scene brief can begin at the editor even when the current set
// depends on sidecars. Edits to an existing prop stay with the edit loop.
var sceneryOpening = regexp.MustCompile(`^(?:(?:ok(?:ay)?|please)[ ,]+)*(?:(?:let['’]?s|let us|can (?:you|we)|could (?:you|we)|would you) )?(?:build|compose|stage|create|design|draw|make|sketch|paint|imagine|i(?:['’]d like| want))(?: me)? `)
var sceneryEdit = regexp.MustCompile(`^(?:my|this|that|the) (?:current |existing )?(?:light|lighting|sky|scene|set|film|camera|view|model|building|tree|water|rocket|spaceship|spacecraft|shuttle|airship|capsule|sculpture|monument|museum prop)\b`)
var scenicSetting = regexp.MustCompile(`\b(?:island|harbou?r|coast|courtyard|garden|beach|village|landscape|scenery|diorama|plaza|waterfront|plateau|meadow|woodland|snowfield)\b`)
var sceneryRelation = regexp.MustCompile(`\b(?:on|beside|between|around|near|overlooking|surrounded by|in front of|next to|behind|with) (?:a |an |the |two |three |four )`)

// wantsSceneryStudy checks whether the brief is suited to a structural scenery study.
func wantsSceneryStudy(line string) bool {
	words := strings.ToLower(strings.Join(strings.Fields(line), " "))
	opening := sceneryOpening.FindString(words)
	subject := strings.TrimPrefix(words, opening)
	if sceneryEdit.MatchString(subject) || strings.Contains(words, "voxel") {
		return false
	}
	if strings.Contains(opening, "compose ") || strings.Contains(opening, "stage ") || strings.Contains(opening, "build ") {
		return true
	}
	if strings.Contains(subject, "nuclear") && strings.Contains(subject, "rocket") {
		return true
	}
	if asksForSceneryExhibit(subject) {
		return true
	}
	return scenicSetting.MatchString(subject) && (opening != "" || sceneryRelation.MatchString(subject)) ||
		sceneryRelation.MatchString(subject) && (strings.Contains(subject, " with ") || strings.Contains(subject, " and "))
}

// startsSceneryStudy checks the opening words for a request to create a scenery study.
func startsSceneryStudy(line string) bool {
	words := strings.ToLower(strings.Join(strings.Fields(line), " "))
	return sceneryOpening.MatchString(words) && wantsSceneryStudy(words)
}

// tabletopStudy leaves new studio arrangements to inline shapes and materials.
func tabletopStudy(asked request) bool {
	return asked.source == nil && asked.given == nil &&
		dispatch.Mentions(asked.words, "tabletop still life", "table top still life", "tabletop study", "tabletop scene", "on a tabletop", "still life", "product photograph", "product photography")
}

// sketchSceneryStudy handles a scenery request using the configured author and draw provider.
func (inside *shell) sketchSceneryStudy(ctx context.Context, here interp.HandlerContext, provider rashProvider, asked request) (bool, error) {
	if asked.source != nil || asked.given != nil || !wantsSceneryStudy(asked.words) {
		return false, nil
	}
	chat, name, err := inside.openRash(here, provider)
	if err != nil {
		return true, err
	}
	chat.out = here.Stderr
	err = chat.composeScenery(ctx, name, asked.words, here.Stdout)
	if canFallBackToWholeScene(ctx, provider, err) {
		fmt.Fprintln(chat.out, safeRashText(err.Error(), false))
		if saveErr := chat.saveRejectedTurns(asked.words, err); saveErr != nil {
			return true, errors.Join(err, saveErr)
		}
		fmt.Fprintln(chat.out, "Continuing with local whole-set authoring using the original brief.")
		return false, nil
	}
	return true, err
}

type sceneryDraft struct {
	Brief     string      `json:"brief"`
	Model     string      `json:"model"`
	Reply     string      `json:"raw_model_reply"`
	Plan      sceneryPlan `json:"plan"`
	Settled   bool        `json:"fitted_island,omitempty"`
	Spaced    []string    `json:"spaced_groups,omitempty"`
	SceneHash string      `json:"scene_sha256,omitempty"`
}

type plannedScene struct {
	draft sceneryDraft
	scene []byte
}

const sceneryPlanFile = "scenery-plan.json"

// composeScenery generates and validates a scenery plan before passing it to staging.
func (chat rashSession) composeScenery(ctx context.Context, modelName, brief string, out io.Writer) error {
	instruction := sceneryInstructions + "\nFor imaginary vehicles or industrial subjects, represent their visible exterior as an art exhibit. Name the parts the viewer can see."
	if asksForSceneryExhibit(brief) {
		instruction = sceneryExhibitInstructions
	}
	if asksForIsland(brief) {
		instruction += "\nYour scene must contain water ground and an actual landform with visible water around it. Place the buildings and garden structures on top of that landform. Make it wide enough for separate footprints. An island in the title alone does not create land."
	}
	compiled, err := draftVisualPlan(ctx, chat, modelName, "scenery", brief, instruction, func(reply string) (plannedScene, error) {
		plan, err := readSceneryPlan(reply)
		settled := false
		var spaced []string
		if err == nil {
			if !fixedSceneryPlacement.MatchString(brief) {
				settled = settleIsland(brief, &plan)
				spaced = spaceSceneryGroups(&plan)
				settled = settleIsland(brief, &plan) || settled
			}
			err = checkSceneryBrief(brief, plan)
		}
		if err == nil {
			var scene []byte
			scene, err = buildSceneryStudy(plan)
			if err == nil {
				return plannedScene{sceneryDraft{Brief: brief, Model: modelName, Reply: reply, Plan: plan, Settled: settled, Spaced: spaced}, scene}, nil
			}
		}
		return plannedScene{}, err
	})
	if err != nil {
		return err
	}
	return chat.saveSceneryDraft(ctx, compiled.draft, compiled.scene, out)
}

// visualPlanRefusal describes exhausted format or compiler checks.
// Readiness, inference, save and queue errors have their own meaning.
type visualPlanRefusal struct {
	kind    string
	problem error
}

// Error reports the refused plan and the underlying failure.
func (refusal visualPlanRefusal) Error() string {
	return fmt.Sprintf("could not build the %s plan: %v", refusal.kind, refusal.problem)
}

// Unwrap exposes the cause of the plan refusal.
func (refusal visualPlanRefusal) Unwrap() error { return refusal.problem }

// canFallBackToWholeScene checks whether a refused plan may retry using whole-scene authoring.
func canFallBackToWholeScene(ctx context.Context, provider rashProvider, err error) bool {
	var refusal visualPlanRefusal
	return provider == rashLocal && ctx.Err() == nil && errors.As(err, &refusal)
}

// draftVisualPlan requests and validates a structured plan for the selected study type.
func draftVisualPlan[T any](ctx context.Context, chat rashSession, modelName, kind, brief, instruction string, compile func(string) (T, error)) (T, error) {
	var empty T
	if err := chat.ready(ctx); err != nil {
		return empty, err
	}
	fmt.Fprintf(chat.out, "Composing %s with %s…\n", kind, safeRashText(modelName, false))
	attempts := chat.attemptLimit(request{words: brief})
	prompt := brief
	for attempt := 1; attempt <= attempts; attempt++ {
		reply, err := chat.authorCompletion(ctx, chat.model, instruction, prompt)
		if err != nil {
			return empty, err
		}
		result, err := compile(reply)
		if err == nil {
			return result, nil
		}
		fmt.Fprintf(chat.out, "%s draft %d: %s\n", kind, attempt, safeRashText(err.Error(), false))
		if attempt == attempts {
			return empty, visualPlanRefusal{kind, err}
		}
		prompt = brief + "\nYour previous plan:\n" + reply + "\nSlayer's check: " + err.Error() + "\nCorrect the plan, preserving the artist's requested subjects."
	}
	return empty, fmt.Errorf("no %s draft was generated", kind)
}

// saveSceneryDraft writes the checked scenery draft and its recorded inputs.
func (chat rashSession) saveSceneryDraft(ctx context.Context, draft sceneryDraft, scene []byte, out io.Writer) error {
	path, err := chat.save(string(scene))
	if err != nil {
		return err
	}
	draft.SceneHash = fmt.Sprintf("%x", sha256.Sum256(scene))
	raw, err := json.MarshalIndent(draft, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(filepath.Dir(path), sceneryPlanFile), append(raw, '\n'), fileMode)
	}
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(path))
		return err
	}
	names := make([]string, 0, len(draft.Plan.Elements))
	for _, element := range draft.Plan.Elements {
		names = append(names, element.Name)
	}
	fmt.Fprintf(chat.out, "%s — %s.\n", safeRashText(draft.Plan.Title, false), strings.Join(names, ", "))
	if draft.Settled {
		fmt.Fprintln(chat.out, "Fitted the island terrain to support the placed scenery.")
	}
	if len(draft.Spaced) > 0 {
		fmt.Fprintln(chat.out, "Spaced apart overlapping groups:", strings.Join(draft.Spaced, ", ")+".")
	}
	if _, err := fmt.Fprintln(out, path); err != nil {
		return err
	}
	return chat.sketchPreview(ctx, path)
}

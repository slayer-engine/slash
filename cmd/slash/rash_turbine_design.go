package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/door/dispatch"
	"mvdan.cc/sh/v3/interp"
)

const turbineDesignInstruction = `Design an original turbine inspection exhibit for Slayer. Return only one JSON object with exactly four fields:
rotor_blades and stator_vanes are integer arrays, each with one count per stage. Honour the requested stage count, from one to four. Choose 5 to 32 blades or vanes per row. Example counts for one stage: [12] and [9].
finish is "copper", "steel", or "fin" for the rotating blades. row_spacing_mm is an integer from 120 to 300 that sets the stage spacing on the display. Choose the counts, finish and spacing for the requested appearance. A local geometry builder will place your rows on a slow inspection shaft.`

var turbineStageWords = regexp.MustCompile(`(?i)\b(one|two|three|four|five|six|seven|eight|nine|ten|[0-9]+)[ -]+stages?\b`)

// wantsTurbineDesign recognizes a request for a turbine display study.
func wantsTurbineDesign(words string) bool {
	return dispatch.Mentions(words, "turbine", "turbines") &&
		dispatch.Mentions(words, "new", "original", "invent", "invented", "custom") &&
		!dispatch.Mentions(words, "power station", "nuclear", "replica", "open", "existing")
}

// readTurbineChoice decodes the chosen turbine exhibit and resolves its authored settings.
func readTurbineChoice(reply, words string) (manufacture.TurbineExhibit, []byte, error) {
	var d manufacture.TurbineExhibit
	if err := jsonv2.Unmarshal([]byte(strings.TrimSpace(reply)), &d, jsonv2.RejectUnknownMembers(true)); err != nil {
		return d, nil, fmt.Errorf("return the four fields in one JSON object: %w", err)
	}
	if term := turbineStageWords.FindStringSubmatch(strings.ToLower(words)); term != nil {
		count, err := strconv.Atoi(term[1])
		if err != nil {
			count = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10}[term[1]]
		}
		if count != len(d.RotorBlades) {
			return d, nil, fmt.Errorf("the request specifies %d stages; return that number of rotor and stator counts", count)
		}
	}
	copper, steel := dispatch.Mentions(words, "copper"), dispatch.Mentions(words, "steel")
	if copper != steel && !dispatch.Mentions(words, "without", "except", "avoid", "no", "not") {
		if (copper && d.Finish != "copper") || (steel && d.Finish != "steel") {
			return d, nil, fmt.Errorf("use the single named blade finish in the request")
		}
	}
	raw, err := d.Mechanism()
	return d, raw, err
}

// sketchTurbineDesign writes and stages the turbine display using a checked design.
func (inside *shell) sketchTurbineDesign(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	if provider != rashLocal || asked.source != nil || asked.given != nil || !wantsTurbineDesign(asked.words) {
		return false, nil
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return true, err
	}
	target, err := authorTarget(here.Dir, provider, settings)
	if err != nil {
		return true, err
	}
	chat := turbineChat.Open(here, inside.root, target, settings)
	if err := chat.ready(ctx); err != nil {
		return true, err
	}
	prompt := asked.words
	// Every pass returns or ends in the last attempt's refusal, so the
	// loop has no way out but a return.
	for attempt := 1; ; attempt++ {
		reply, err := chat.model.Complete(ctx, turbineDesignInstruction, prompt)
		if err != nil {
			return true, err
		}
		design, mechanism, err := readTurbineChoice(reply, asked.words)
		if err != nil {
			problem := trimmed(err.Error())
			fmt.Fprintln(here.Stderr, "Turbine design needs a revision.", safeRashText(problem, false))
			if attempt == rashAttempts {
				return true, err
			}
			prompt = asked.words + "\nPrevious reply: " + trimmedVoxelReply(reply) + "\nCorrection: " + err.Error()
			continue
		}
		length := float64(len(design.RotorBlades)*design.RowSpacingMM) / 1000
		distance := 1 + max(0.0, length-0.5)
		// The title, placement and camera are fixed and finite, since a
		// design that read has at most four stages, so the scene is
		// always made; the provenance is strings and integers, which
		// always marshal.
		scene, _ := generatedEngineScene("Original turbine inspection exhibit", "turbine",
			[3]float64{1.65 * distance, 1.35 * distance, 0.86 * distance}, [3]float64{0, 0, 0.045})
		provenance, _ := json.MarshalIndent(map[string]any{"request": asked.words, "model": chat.target.model,
			"family": "turbine-inspection", "model_attempt": attempt, "mechanism_sha256": fmt.Sprintf("%x", sha256.Sum256(mechanism)),
			"verified": "native row counts, blade roots at their hubs, vane tips at their carriers, rotor motion and stationary vanes at two inspection poses"}, "", "  ")
		path, err := saveGeneratedEngine(setting(renderHomeVariable, settings.Renders), mechanism, scene, []byte(reply), provenance)
		if err != nil {
			return true, err
		}
		fmt.Fprintf(here.Stderr, "%s designed %d turbine stages. Rotor blades %v. Stationary vanes %v. Finish %s. Stage spacing %d mm. Slayer checked both inspection poses.\n",
			safeRashText(chat.target.model, false), len(design.RotorBlades), design.RotorBlades, design.StatorVanes, design.Finish, design.RowSpacingMM)
		fmt.Fprintln(here.Stdout, path)
		return true, chat.sketchPreview(ctx, path)
	}
}

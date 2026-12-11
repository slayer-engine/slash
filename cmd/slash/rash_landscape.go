package main

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/slayer-engine/slayer/door/dispatch"
)

const landscapeInstruction = `Plan an original landscape using only the offered native subject kind IDs. Write a single JSON object with these fields:
{"title":"short name","ground":[0.65,0.59,0.48],"sky":{"horizon":[0.64,0.5,0.39],"zenith":[0.2,0.4,0.7]},
"sun":{"bearing":-70,"elevation":14,"rgb":[1,0.76,0.47]},
"clouds":[{"elevation":8,"rgb":[0.85,0.82,0.8],"coverage":0.55}],
"camera":{"bearing":0,"height":"low","wide":64},
"subjects":[{"name":"example-one","kind":"USE-OFFERED-ID","seed":17,"at":[-2,0],"scale":1,"heading":0}],
"cannot_express":[]}
Choose every value to fit the exact brief. RGB triples are linear values from 0 to 1. The named subjects have unique names, seeds and positions. Each at is [east,north] in relative subject-size units on the flat ground. For several foreground subjects, spread them across the frame with modest differences in depth. Use a scale from 0.1 to 10 and a heading from 0 to 360. Camera bearing is clockwise from north, height is low, eye or high, and wide is horizontal degrees from 38 to 90. The sun bearing is relative to the camera: -90 is left, 90 right, zero ahead. Choose elevation 2 to 60 degrees. A low sun around 6 degrees casts long shadows. For coloured cloud bands choose their RGB, coverage 0.2 to 0.9 and elevation 2 to 20 degrees above the horizon. Use [] for no cloud bands. Draw each requested count as its own native instance. Do not put full scene YAML or camera coordinates in the plan.`

type landscapePlan struct {
	Title    string             `json:"title"`
	Ground   []float64          `json:"ground"`
	Sky      landscapeSky       `json:"sky"`
	Sun      landscapeSun       `json:"sun"`
	Clouds   []landscapeCloud   `json:"clouds"`
	Camera   landscapeCamera    `json:"camera"`
	Subjects []landscapeSubject `json:"subjects"`
	Cannot   []string           `json:"cannot_express"`
}

type landscapeSky struct {
	Horizon []float64 `json:"horizon"`
	Zenith  []float64 `json:"zenith"`
}

type landscapeSun struct {
	Bearing   float64   `json:"bearing"`
	Elevation float64   `json:"elevation"`
	RGB       []float64 `json:"rgb"`
}

type landscapeCloud struct {
	Elevation float64   `json:"elevation"`
	RGB       []float64 `json:"rgb"`
	Coverage  float64   `json:"coverage"`
}

type landscapeCamera struct {
	Bearing float64 `json:"bearing"`
	Height  string  `json:"height"`
	Wide    float64 `json:"wide"`
}

type landscapeSubject struct {
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Seed    int       `json:"seed"`
	At      []float64 `json:"at"`
	Scale   float64   `json:"scale"`
	Heading float64   `json:"heading"`
}

// landscapeOffer selects the installed constructors the local landscape planner may use.
func (chat rashSession) landscapeOffer(asked request) []string {
	if chat.target.remote() || asked.source != nil || asked.given != nil ||
		dispatch.Mentions(asked.words, "lettering", "spotlight", "text", "caption", "HUD") {
		return nil
	}
	deck := authorSchemaGuidance(chat.authorSchema, asked)
	if !strings.Contains(deck, "\n\nscene.world.suns\n") || !eligibleCompactWorld(asked, deck) {
		return nil
	}
	return authorWorldMentionedKinds(asked.words, 12)
}

// readLandscapePlan checks the reply’s layout, offered kinds and requested cloud settings.
func readLandscapePlan(reply string, offered []string, wantsClouds bool) (landscapePlan, error) {
	var plan landscapePlan
	if len(reply) > 12<<10 {
		return plan, fmt.Errorf("keep the landscape plan under 12 KiB")
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &plan, jsonv2.RejectUnknownMembers(true)); err != nil {
		return plan, fmt.Errorf("return the plan's single JSON object: %w", err)
	}
	if len(plan.Title) == 0 || len(plan.Title) > 80 || !landscapeRGB(plan.Ground) ||
		!landscapeRGB(plan.Sky.Horizon) || !landscapeRGB(plan.Sky.Zenith) {
		return plan, fmt.Errorf("give a short title and ground, horizon and zenith RGB triples from 0 to 1")
	}
	if !landscapeRGB(plan.Sun.RGB) || !landscapeRange(plan.Sun.Bearing, -180, 180) ||
		!landscapeRange(plan.Sun.Elevation, 2, 60) {
		return plan, fmt.Errorf("sun needs RGB, a relative bearing from -180 to 180, and elevation 2 to 60")
	}
	if (wantsClouds && len(plan.Clouds) == 0) || len(plan.Clouds) > 3 {
		return plan, fmt.Errorf("supply the requested one to three cloud bands as clouds")
	}
	for _, cloud := range plan.Clouds {
		if !landscapeRGB(cloud.RGB) || !landscapeRange(cloud.Elevation, 2, 20) ||
			!landscapeRange(cloud.Coverage, .2, .9) {
			return plan, fmt.Errorf("each cloud needs RGB, elevation 2 to 20 degrees, and coverage 0.2 to 0.9")
		}
	}
	if !slices.Contains([]string{"low", "eye", "high"}, plan.Camera.Height) ||
		!landscapeRange(plan.Camera.Bearing, 0, 360) || !landscapeRange(plan.Camera.Wide, 38, 90) {
		return plan, fmt.Errorf("camera needs low, eye or high height, bearing 0 to 360, and wide 38 to 90")
	}
	if len(plan.Subjects) == 0 || len(plan.Subjects) > 16 {
		return plan, fmt.Errorf("supply one to sixteen native subjects")
	}
	names := map[string]bool{}
	for _, subject := range plan.Subjects {
		if names[subject.Name] || !sceneryName.MatchString(subject.Name) || !slices.Contains(offered, subject.Kind) ||
			subject.Seed < 1 || subject.Seed > 1000000000 || len(subject.At) != 2 ||
			!landscapeRange(subject.At[0], -20, 20) || !landscapeRange(subject.At[1], -20, 20) ||
			!landscapeRange(subject.Scale, .1, 10) || !landscapeRange(subject.Heading, 0, 360) {
			return plan, fmt.Errorf("invalid subject %q; use an offered kind, unique name, bounded seed, position, scale and heading", subject.Name)
		}
		names[subject.Name] = true
	}
	return plan, nil
}

// landscapeRGB requires a three-channel colour in the normalized range.
func landscapeRGB(values []float64) bool {
	return len(values) == 3 && landscapeRange(values[0], 0, 1) &&
		landscapeRange(values[1], 0, 1) && landscapeRange(values[2], 0, 1)
}

// landscapeRange checks whether a landscape parameter lies inside the given interval.
func landscapeRange(value, low, high float64) bool { return value >= low && value <= high }

// sketchLandscape requests a checked landscape plan and compiles the scene.
func (chat rashSession) sketchLandscape(ctx context.Context, asked request, kinds []string, out io.Writer) error {
	if err := chat.ready(ctx); err != nil {
		return err
	}
	wantsClouds := dispatch.Mentions(asked.words, "cloud", "clouds", "cloud deck", "cloud bank") &&
		!dispatch.Mentions(asked.words, "no clouds", "without clouds", "cloudless")
	prompt := requestText(asked) + "\nExact offered native subject kinds: " + strings.Join(kinds, ", ")
	if wantsClouds {
		prompt += "\nInclude the requested visible cloud band or bands."
	}
	fmt.Fprintf(chat.out, "Planning a native landscape with %s.\n", safeRashText(chat.target.model, false))
	instruction := strings.Replace(landscapeInstruction, "USE-OFFERED-ID", kinds[0], 1)
	var problem error
	for attempt := 1; attempt <= 3; attempt++ {
		input := prompt
		if problem != nil {
			input += "\nCorrect the preceding plan: " + nativeText(problem.Error(), 250)
		}
		reply, err := chat.model.Complete(ctx, instruction, input)
		if err != nil {
			return err
		}
		plan, err := readLandscapePlan(reply, kinds, wantsClouds)
		if err == nil {
			var scene []byte
			scene, err = buildLandscape(plan)
			if err == nil {
				return chat.saveLandscape(asked.words, scene, plan, reply, ctx, out)
			}
		}
		problem = err
		fmt.Fprintf(chat.out, "Landscape attempt %d: %s\n", attempt, safeRashText(err.Error(), false))
	}
	return fmt.Errorf("landscape plan refused: %w", problem)
}

// saveLandscape records the generated set, model plan and original reply.
func (chat rashSession) saveLandscape(brief string, scene []byte, plan landscapePlan, reply string, ctx context.Context, out io.Writer) error {
	path, err := chat.saveArtistScene(brief, string(scene), plan.Cannot)
	if err != nil {
		return err
	}
	receipt := struct {
		Model string        `json:"model"`
		Reply string        `json:"raw_reply"`
		Plan  landscapePlan `json:"plan"`
	}{chat.target.model, reply, plan}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "landscape-plan.json"), append(raw, '\n'), fileMode); err != nil {
		return err
	}
	chat.say(plan.Cannot)
	if _, err := fmt.Fprintln(out, path); err != nil {
		return err
	}
	return chat.sketchPreview(ctx, path)
}

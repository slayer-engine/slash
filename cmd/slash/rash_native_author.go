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
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
	"mvdan.cc/sh/v3/interp"
)

const (
	nativeReceiptFile   = "native-plan.json"
	nativeBriefLimit    = 4096
	nativeReplyLimit    = 12 << 10
	nativeMaxPlacements = 32
	nativeLayoutBatch   = 4
)

// sketchNativeStudy handles a native composition request through selection, layout and checked scene output.
func (inside *shell) sketchNativeStudy(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	if provider != rashLocal || asked.source != nil || asked.given != nil {
		return false, nil
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return true, err
	}
	settings, err = slayerconfig.ReadNative(settings)
	if err != nil {
		return true, err
	}
	mode := nativePlannerMode(settings)
	switch mode {
	case "off":
		return false, nil
	case "auto", "always":
	default:
		return true, fmt.Errorf("rash-planner-mode must be auto, always or off")
	}
	if len(asked.words) > nativeBriefLimit {
		return true, fmt.Errorf("describe the scene in at most %d bytes for native planning", nativeBriefLimit)
	}
	evidence, err := discoverNativeEvidence(ctx, inside.root, inside.manufactory, setting("SLAYER_SETS", settings.Sets))
	if err != nil {
		return true, err
	}
	shortlist := shortlistNative(asked.words, evidence)
	if mode == "auto" && !shortlist.canPlan() {
		return false, nil
	}
	if len(shortlist.Evidence) == 0 {
		return true, fmt.Errorf("no matching native set or constructor; configure the authored sets collection")
	}
	if mode == "auto" {
		planner, err := nativePlannerTarget(settings)
		if err != nil {
			return true, err
		}
		probe, cancel := context.WithTimeout(ctx, answerTimeout)
		if planner.ollama {
			err = newModeller(planner).installedOllama(probe)
		} else {
			err = checkNativeModel(probe, planner)
		}
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return true, ctx.Err()
			}
			fmt.Fprintf(here.Stderr, "Optional local planner %s is unavailable. Continuing with local scene authoring.\n",
				safeRashText(planner.model, false))
			return false, nil
		}
	}
	return true, inside.prepareNativeSketch(ctx, here, settings, mode, asked.words, shortlist)
}

// canPlan leaves unconstrained scene authoring available when a long
// request has no relevant catalogue evidence or no compatible world.
func (list nativeShortlist) canPlan() bool {
	if !list.Load.High || list.Load.MatchedClauses == 0 {
		return false
	}
	for _, card := range list.Evidence {
		if card.Kind == nativeSet {
			return true
		}
	}
	return false
}

type nativeSketchReceipt struct {
	Brief           string                 `json:"brief"`
	Mode            string                 `json:"mode"`
	Load            nativeLoad             `json:"load"`
	Clauses         []string               `json:"clauses"`
	Planner         string                 `json:"planner"`
	DesignTransport string                 `json:"design_transport,omitempty"`
	Layout          string                 `json:"layout,omitempty"`
	DesignRaw       string                 `json:"design_reply"`
	DesignRejected  []nativeRejectedReply  `json:"rejected_design_replies,omitempty"`
	LayoutJobs      []nativeLayoutJob      `json:"layout_jobs,omitempty"`
	Framing         []nativeFramePosition  `json:"projected_origins,omitempty"`
	Plan            nativePlan             `json:"plan"`
	Offered         []nativeModelEvidence  `json:"offered"`
	Requests        []json.RawMessage      `json:"local_chat_requests,omitempty"`
	ViewedCamera    *nativeCoverageReceipt `json:"coverage_camera,omitempty"`
	Registry        *nativeRegistry        `json:"scientific_source_manifest,omitempty"`
	Evidence        []nativeEvidence       `json:"evidence"`
	SceneHash       string                 `json:"scene_sha256"`
}

// prepareNativeSketch gathers the checked local scene evidence and model targets for the request.
func (inside *shell) prepareNativeSketch(ctx context.Context, here interp.HandlerContext,
	settings slayerconfig.Settings, mode, brief string, shortlist nativeShortlist) (err error) {
	planner, err := nativePlannerTarget(settings)
	if err != nil {
		return err
	}
	schema, err := nativePlacementSchema(inside.root)
	if err != nil {
		return err
	}
	foundSet := false
	for _, card := range shortlist.Evidence {
		foundSet = foundSet || card.Kind == nativeSet
	}
	if !foundSet {
		if needs := shortlist.Environment.requirements(); len(needs) > 0 {
			return fmt.Errorf("no checked native environment provides %s", strings.Join(needs, " and "))
		}
		return fmt.Errorf("no usable native environment was discovered for the plan")
	}
	prompt := nativePlanningPrompt{brief, shortlist.Clauses, schema, nativePromptEvidence(shortlist.Evidence, false)}
	planner.replySchema = nativeSelectionFormat(prompt.Evidence)
	receipt := nativeSketchReceipt{
		Brief: brief, Mode: mode, Load: shortlist.Load, Clauses: shortlist.Clauses,
		Planner: planner.model, Offered: prompt.Evidence,
	}
	rememberRequest := func(body []byte) {
		receipt.Requests = append(receipt.Requests, json.RawMessage(body))
	}
	planner.rememberLocalRequest = rememberRequest
	renders := setting(renderHomeVariable, settings.Renders)
	defer func() {
		if err == nil || receipt.SceneHash != "" ||
			(receipt.DesignRaw == "" && len(receipt.DesignRejected) == 0 && len(receipt.LayoutJobs) == 0) {
			return
		}
		path, refusalErr := saveNativeRefusal(renders, receipt, err)
		if refusalErr != nil {
			err = errors.Join(err, fmt.Errorf("record the native refusal: %w", refusalErr))
			return
		}
		fmt.Fprintln(here.Stderr, "Native plan diagnostic", path)
	}()
	repairUsed := false
	modelCall := inside.nativeAsk(here.Stderr)
	plannerCapability := nativeReplyCapability{}
	fmt.Fprintf(here.Stderr, "Native planning with %s (%d matching phrases across %d domains).\n",
		safeRashText(planner.model, false), shortlist.Load.MatchedClauses, shortlist.Load.Domains)
	receipt.DesignRaw, receipt.DesignRejected, err = checkedNativeReply(ctx, planner, nativePlanInstructions, prompt,
		&repairUsed, &plannerCapability, nil, modelCall, func(reply string) error {
			var issue error
			receipt.Plan, receipt.Evidence, issue = readNativeSelection(reply, shortlist.Evidence)
			return issue
		})
	receipt.DesignTransport = plannerCapability.accepted
	if err != nil {
		return fmt.Errorf("native planning: %w", err)
	}
	receipt.Plan.requirements = shortlist.Environment
	receipt.Plan.coverage, receipt.ViewedCamera, err = checkNativeCoverageCamera(ctx, brief,
		&receipt.Plan, receipt.Evidence, planner, modelCall)
	if err != nil {
		return err
	}
	if receipt.ViewedCamera != nil && receipt.ViewedCamera.Unverified != "" {
		fmt.Fprintln(here.Stderr, "Framing note:", receipt.ViewedCamera.Unverified)
	}
	for _, item := range receipt.Plan.Kept {
		fmt.Fprintf(here.Stderr, "Keeping existing %s.\n", safeRashText(item.Name, false))
	}
	if len(receipt.Plan.Placements) > 0 {
		layout, err := nativeLayoutTarget(settings)
		if err != nil {
			return err
		}
		receipt.Layout = layout.model
		layout.rememberLocalRequest = rememberRequest
		capability := nativeReplyCapability{}
		layoutRepairUsed := false
		fmt.Fprintf(here.Stderr, "Placing %d selected subject(s) with %s in groups of at most %d.\n",
			len(receipt.Plan.Placements), safeRashText(layout.model, false), nativeLayoutBatch)
		laidOut, jobs, err := layoutNativeGroups(brief, receipt.Plan, receipt.Evidence,
			func(prompt any, names []string, check func(string) error) (nativeLayoutJob, error) {
				layout.replySchema = nativeLayoutFormat(names)
				answer, rejected, err := checkedNativeReply(ctx, layout, nativeLayoutInstructions, prompt,
					&layoutRepairUsed, &capability, nativeLayoutExample(names), modelCall, check)
				return nativeLayoutJob{Names: names, Reply: answer, Rejected: rejected, Transport: capability.accepted}, err
			})
		receipt.LayoutJobs = jobs
		if err != nil {
			return err
		}
		receipt.Plan = laidOut
	}
	draw := rashSession{out: here.Stderr, drawer: queueDrawer{root: inside.root, settings: settings}}
	return saveNativeSketch(ctx, draw, renders, here.Stdout, &receipt, inside.root, setting("SLAYER_SETS", settings.Sets))
}

type nativeLayoutJob struct {
	Split     bool                  `json:"split_into_smaller_jobs,omitempty"`
	Frame     *nativeLayoutFrame    `json:"layout_frame,omitempty"`
	Names     []string              `json:"names"`
	Reply     string                `json:"reply"`
	Transport string                `json:"transport,omitempty"`
	Rejected  []nativeRejectedReply `json:"rejected_replies,omitempty"`
}

type nativeRejectedReply struct {
	Reply   string `json:"reply"`
	Problem string `json:"problem"`
}

type nativeLayoutChoice struct {
	Name    string            `json:"name"`
	Asset   string            `json:"asset"`
	Options map[string]string `json:"constructor_options,omitempty"`
}

type nativeLayoutAnchor struct {
	Name    string  `json:"name"`
	East    float64 `json:"east"`
	North   float64 `json:"north"`
	Up      float64 `json:"up"`
	Heading float64 `json:"heading"`
}

// layoutNativeGroups preserves the planner's order. Later groups receive
// completed coordinates as anchors, never permission to amend them.
func layoutNativeGroups(brief string, plan nativePlan, evidence []nativeEvidence,
	ask func(any, []string, func(string) error) (nativeLayoutJob, error)) (nativePlan, []nativeLayoutJob, error) {
	var placed []nativePlacement
	var anchors []nativeLayoutAnchor
	var jobs []nativeLayoutJob
	environment, err := chosenNativeAssets(evidence, plan.Environment)
	if err != nil {
		return nativePlan{}, nil, err
	}
	frame := nativeFrameForLayout(plan, environment[0].CameraViews)
	fixed := make([]string, 0, len(plan.Kept))
	for _, instance := range plan.Kept {
		fixed = append(fixed, instance.Name)
	}
	groups := slices.Collect(slices.Chunk(plan.Placements, nativeLayoutBatch))
	splitUsed := false
	for len(groups) > 0 {
		group := groups[0]
		groups = groups[1:]
		ids, names, choices := []string{plan.Environment}, []string{}, []nativeLayoutChoice{}
		for _, place := range group {
			ids = append(ids, place.Asset)
			names = append(names, place.Name)
			choices = append(choices, nativeLayoutChoice{place.Name, place.Asset, place.Options})
		}
		cards, err := chosenNativeAssets(evidence, ids...)
		if err != nil {
			return nativePlan{}, jobs, err
		}
		for _, shot := range cards[0].CameraViews {
			if shot.Name == plan.Camera {
				cards[0].CameraViews = []nativeCameraView{shot}
				break
			}
		}
		guides := plan.coverage.guides(group, frame)
		prompt := struct {
			Brief       string                `json:"brief"`
			Environment string                `json:"environment"`
			Camera      string                `json:"camera"`
			Group       []nativeLayoutChoice  `json:"group"`
			Prior       []nativeLayoutAnchor  `json:"prior,omitempty"`
			Evidence    []nativeModelEvidence `json:"evidence"`
			Fixed       []string              `json:"fixed_existing,omitempty"`
			LocalFrame  string                `json:"local_frame,omitempty"`
			Coverage    []nativeCoverageGuide `json:"checked_origin_hints,omitempty"`
		}{brief, plan.Environment, plan.Camera, choices, anchors,
			frame.relativeEvidence(nativePromptEvidence(cards, true)), fixed, frame.label(),
			guides}
		var current nativePlan
		var absolute []nativePlacement
		job, err := ask(prompt, names, func(reply string) error {
			var issue error
			current, issue = applyNativeLayout(reply, nativePlan{Placements: group})
			if issue != nil {
				return issue
			}
			absolute, issue = frame.absolutePlacements(current.Placements)
			if issue != nil {
				return issue
			}
			issue = plan.coverage.check(absolute, placed, frame)
			if issue != nil && len(absolute) == 1 && len(guides) == 1 {
				return nativePointChoiceFor(issue, brief, choices[0], guides[0], frame,
					func(positions []nativePlacement) error { return plan.coverage.check(positions, placed, frame) })
			}
			return issue
		})
		job.Frame = frame
		// A rejected multi-subject answer can be retried as two bounded jobs.
		// Only completed jobs become anchors. Transport failures are terminal.
		if !splitUsed && len(group) > 1 && errors.Is(err, errNativeWire) {
			splitUsed = true
			job.Split = true
			jobs = append(jobs, job)
			middle := (len(group) + 1) / 2
			groups = append([][]nativePlacement{group[:middle], group[middle:]}, groups...)
			continue
		}
		jobs = append(jobs, job)
		if err != nil {
			return nativePlan{}, jobs, fmt.Errorf("native placement group %d: %w", len(jobs), err)
		}
		placed = append(placed, absolute...)
		for _, p := range current.Placements {
			anchors = append(anchors, nativeLayoutAnchor{p.Name, p.East, p.North, p.Up, p.Heading})
		}
	}
	plan.Placements = placed
	return plan, jobs, nil
}

type nativeReplyCapability struct {
	noFormat bool
	accepted string
}

// checkedNativeReply validates the model reply and uses the shared repair allowance if needed.
func checkedNativeReply(ctx context.Context, target rashTarget, instruction string,
	prompt any, repairUsed *bool, capability *nativeReplyCapability, example any,
	call nativeRequestCall, check func(string) error) (string, []nativeRejectedReply, error) {
	capability.accepted = ""
	var rejected []nativeRejectedReply
	reject := func(text string, err error) {
		rejected = append(rejected, nativeRejectedReply{Reply: text, Problem: nativeText(err.Error(), 900)})
	}
	ask := func(input any) (string, error) {
		explicit := target
		transport := "llama-json-schema"
		if target.ollama {
			transport = "ollama-format"
		}
		if capability.noFormat {
			explicit.replySchema = nil
			transport = "ollama-chat"
			if example != nil {
				input = struct {
					Request any `json:"request"`
					Example any `json:"json_example_with_exact_group_names"`
				}{input, example}
			}
		}
		answer, err := call(ctx, explicit, instruction, input)
		if err == nil {
			err = check(answer)
		}
		if err == nil {
			capability.accepted = transport
		}
		return answer, err
	}
	answer, err := ask(prompt)
	if errors.Is(err, errNativeStructuredUnavailable) && example != nil {
		reject(answer, err)
		capability.noFormat = true
		answer, err = ask(prompt)
	}
	if err == nil {
		return answer, rejected, nil
	}
	reject(answer, err)
	if *repairUsed || !errors.Is(err, errNativeWire) {
		return answer, rejected, err
	}
	*repairUsed = true
	target.outputTokens = min(target.outputTokens, 1536)
	var pointChoice *nativePointChoice
	if errors.As(err, &pointChoice) {
		instruction = nativePointChoiceInstructions
		target.replySchema = pointChoice.format()
		target.outputTokens = min(target.outputTokens, 256)
		example = nil
		checkReply := check
		check = func(reply string) error { return pointChoice.apply(reply, checkReply) }
		answer, err = ask(pointChoice.prompt)
		if err != nil {
			reject(answer, err)
		}
		return answer, rejected, err
	}
	var collision *nativeSelectionCollision
	if selection, ok := prompt.(nativePlanningPrompt); ok && errors.As(err, &collision) {
		if keep, ok := nativeKeepFor(selection.Brief, collision); ok {
			instruction = nativeKeepInstructions
			target.replySchema = keep.format()
			checkReply := check
			check = func(reply string) error {
				return keep.apply(reply, checkReply)
			}
			answer, err = ask(keep.prompt)
			if err != nil {
				reject(answer, err)
			}
			return answer, rejected, err
		}
	}
	answer, err = ask(struct {
		Original any    `json:"original"`
		Previous string `json:"previous_reply"`
		Problem  string `json:"exact_schema_problem"`
	}{prompt, clip(answer, 3072), rejected[len(rejected)-1].Problem})
	if err != nil {
		reject(answer, err)
	}
	return answer, rejected, err
}

// nativeLayoutExample builds a sample layout keyed by the selected placement names.
func nativeLayoutExample(names []string) map[string]any {
	placements := make(map[string]any, len(names))
	for _, name := range names {
		placements[name] = map[string]int{"east": 0, "north": 0, "up": 0, "heading": 0}
	}
	return map[string]any{"placements": placements}
}

// askNativeModel sends a structured prompt to the selected native model target.
func askNativeModel(ctx context.Context, target rashTarget, instruction string, prompt any) (string, error) {
	raw, err := json.Marshal(prompt)
	if err != nil {
		return "", err
	}
	if len(raw) > cloudRequestBytes {
		return "", fmt.Errorf("native model context exceeds %d bytes", cloudRequestBytes)
	}
	if err := checkNativeModel(ctx, target); err != nil {
		return "", err
	}
	reply, err := newModeller(target).Complete(ctx, instruction, string(raw))
	if len(reply) > nativeReplyLimit {
		return reply[:nativeReplyLimit], fmt.Errorf("native model reply exceeds %d bytes", nativeReplyLimit)
	}
	return reply, err
}

// saveNativeRefusal records the rejected composition and its cause in the render area.
func saveNativeRefusal(renders string, receipt nativeSketchReceipt, problem error) (string, error) {
	if !filepath.IsAbs(renders) {
		return "", fmt.Errorf("set an absolute renders path")
	}
	root := filepath.Join(renders, "native-attempts")
	if err := os.MkdirAll(root, folderMode); err != nil {
		return "", err
	}
	folder, err := os.MkdirTemp(root, time.Now().Format(dateLayout)+"-native-")
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(struct {
		nativeSketchReceipt
		Problem string `json:"problem"`
	}{receipt, nativeText(problem.Error(), 900)}, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, "native-attempt.json")
	return path, os.WriteFile(path, append(data, '\n'), fileMode)
}

// saveNativeSketch writes the accepted source and receipt and hands off the requested draw.
func saveNativeSketch(ctx context.Context, draw rashSession, renders string, out io.Writer,
	receipt *nativeSketchReceipt, checkout, collection string) (err error) {
	folder, err := newRenderFolder(renders, true, "native")
	if err != nil {
		return err
	}
	accepted := false
	defer func() {
		if !accepted {
			_ = sketchFiles.RemoveAll(folder)
		}
	}()
	scene, err := executeNativePlan(ctx, receipt.Plan, receipt.Evidence, folder)
	if err != nil {
		return err
	}
	for _, card := range receipt.Evidence {
		if card.ID == receipt.Plan.Environment {
			receipt.Registry, err = preserveNativeRegistry(card.Source, collection, checkout, folder)
			if err != nil {
				return err
			}
			break
		}
	}
	name := filepath.Join(folder, setFileName)
	if err := sketchFiles.WriteFile(name, scene, fileMode); err != nil {
		return err
	}
	checked, err := readRenderSource(name)
	if err != nil {
		return fmt.Errorf("check the composed native set: %w", err)
	}
	receipt.Framing = nativeFramePositions(checked.scene, receipt.Plan)
	for _, origin := range receipt.Framing {
		if origin.Location != "inside frame" {
			fmt.Fprintf(draw.out, "Framing note: %s has its placement origin %s. Check the preview.\n",
				safeRashText(origin.Name, false), origin.Location)
		}
	}
	receipt.SceneHash = fmt.Sprintf("%x", sha256.Sum256(scene))
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	if err := sketchFiles.WriteFile(filepath.Join(folder, nativeReceiptFile), append(raw, '\n'), fileMode); err != nil {
		return err
	}
	accepted = true
	if _, err := fmt.Fprintln(out, name); err != nil {
		return err
	}
	return draw.sketchPreview(ctx, name)
}

// nativeNewBrief distinguishes an explicit new subject at refine from a
// request to change something in the active set.
func nativeNewBrief(line string) bool {
	words := strings.ToLower(strings.Join(strings.Fields(line), " "))
	words = nativeGreeting.ReplaceAllString(words, "")
	opening := sceneryOpening.FindString(words)
	if opening == "" {
		return false
	}
	subject := strings.TrimPrefix(words, opening)
	if sceneryEdit.MatchString(subject) {
		return false
	}
	for _, prefix := range []string{"a ", "an ", "another ", "new ", "some "} {
		if strings.HasPrefix(subject, prefix) {
			return true
		}
	}
	return strings.Contains(opening, "compose ") || strings.Contains(opening, "stage ") || strings.Contains(opening, "sketch ")
}

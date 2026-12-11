package main

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
)

const nativeCoverageInstructions = `Choose one of the offered actual cameras for the stated frame requirement. These candidates were checked against the kept subject origins and camera angle. The current view did not qualify. Reply only {"camera":"exact offered name"}. Use an empty camera if the offered shots do not match. Do not alter placements or choose a different set.`

var (
	nativeVisibleCue    = regexp.MustCompile(`\b(?:both|each|all|every)\b[^.!?]{0,70}\b(?:visible|in (?:the )?(?:shot|frame))\b`)
	nativeSeparationCue = regexp.MustCompile(`\b(?:separation|separate(?:d|ly)?|apart|space between|without overlap)\b`)
	nativeQuarterCue    = regexp.MustCompile(`\b(?:side[- ]quarter|three[- ]quarter|bow[- ]quarter|stern[- ]quarter|quarter view)\b`)
	nativeSurfaceCue    = regexp.MustCompile(`\b(?:surfaced|surfacing|afloat|floating|breaking the surface|at the waterline)\b`)
)

type nativeCoverageReceipt struct {
	Initial    string   `json:"initial_camera"`
	Unverified string   `json:"unverified,omitempty"`
	Offered    []string `json:"checked_alternatives,omitempty"`
	Reply      string   `json:"local_reselection_reply,omitempty"`
}

type nativeLayoutCoverage struct {
	raster      *nativeRaster
	fixed       [][2]float64
	waterline   *float64
	atSurface   map[string]bool
	suggestions [][3]float64
	separation  float64
}

type nativeCoverageGuide struct {
	Name         string       `json:"name"`
	SuggestedENU [][3]float64 `json:"suggested_origin_points_enu_m,omitempty"`
	WaterUpRange *[2]float64  `json:"allowed_origin_up_range_m,omitempty"`
}

// checkNativeCoverageCamera checks the selected view against the brief’s layout coverage requirements.
func checkNativeCoverageCamera(ctx context.Context, brief string, plan *nativePlan, evidence []nativeEvidence,
	target rashTarget, call nativeRequestCall) (*nativeLayoutCoverage, *nativeCoverageReceipt, error) {
	line := strings.ToLower(brief)
	if !hasNativeEnvironmentCue(line, nativeVisibleCue) {
		return nil, nil, nil
	}
	cards, err := chosenNativeAssets(evidence, plan.Environment)
	if err != nil {
		return nil, nil, err
	}
	card := cards[0]
	raw, err := os.ReadFile(card.Source)
	if err != nil {
		return nil, nil, err
	}
	scene, err := set.Read(card.Source, raw)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range plan.Kept {
		if item.Position == nil {
			return nil, &nativeCoverageReceipt{Initial: plan.Camera,
				Unverified: "existing subject has no explicit world position; inspect the preview"}, nil
		}
	}
	surface := map[string]bool{}
	for _, placement := range plan.Placements {
		asset, _, _ := strings.Cut(strings.TrimPrefix(placement.Asset, "constructor/"), "/")
		for _, clause := range nativeClauses.Split(line, -1) {
			if hasNativeEnvironmentCue(clause, nativeSurfaceCue) && nativeWords(clause)[asset] {
				surface[placement.Name] = true
			}
		}
	}
	quarter := hasNativeEnvironmentCue(line, nativeQuarterCue)
	checked := map[string]*nativeLayoutCoverage{}
	var offered []nativeCameraView
	staticViews := 0
	for _, view := range card.CameraViews {
		raster := nativeRasterAt(scene, view.Name)
		if raster == nil {
			continue
		}
		staticViews++
		if quarter && !nativeCameraIsQuarter(view, plan.Kept) {
			continue
		}
		coverage := &nativeLayoutCoverage{raster: raster, waterline: card.Waterline, atSurface: surface}
		if hasNativeEnvironmentCue(line, nativeSeparationCue) {
			count := max(1, len(plan.Kept)+len(plan.Placements))
			spacing := .4 / math.Sqrt(float64(count))
			coverage.separation = min(.2, spacing)
		}
		if !coverage.checkKept(plan.Kept) {
			continue
		}
		if len(plan.Placements) > 0 {
			coverage.suggestions = nativeCoveragePoints(coverage, view, plan.Kept)
			if len(coverage.suggestions) == 0 {
				continue
			}
		}
		checked[view.Name] = coverage
		offered = append(offered, nativeCameraView{Name: view.Name, Title: view.Title})
	}
	start := plan.Camera
	if start == "" && len(scene.Cameras()) > 0 {
		start = scene.Cameras()[0]
	}
	if selected := checked[start]; selected != nil {
		return selected, nil, nil
	}
	receipt := &nativeCoverageReceipt{Initial: start}
	if staticViews == 0 {
		receipt.Unverified = "no static rectilinear projection available; inspect the preview"
		return nil, receipt, nil
	}
	for _, item := range offered {
		receipt.Offered = append(receipt.Offered, item.Name)
	}
	if len(offered) == 0 {
		return nil, receipt, fmt.Errorf("no authored camera in the selected set fits the requested framing and fixed subject positions")
	}
	target.outputTokens = min(target.outputTokens, 256)
	target.replySchema = nativeObject(map[string]any{"camera": nativeString(append([]string{""}, receipt.Offered...))}, "camera")
	prompt := struct {
		Brief   string             `json:"brief"`
		Current string             `json:"unqualified_camera"`
		Cameras []nativeCameraView `json:"checked_alternatives"`
	}{brief, start, offered}
	reply, err := call(ctx, target, nativeCoverageInstructions, prompt)
	receipt.Reply = reply
	if err != nil {
		return nil, receipt, err
	}
	var answer struct {
		Camera string `json:"camera"`
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &answer, jsonv2.RejectUnknownMembers(true)); err != nil {
		return nil, receipt, fmt.Errorf("read local camera reselection: %w", err)
	}
	coverage := checked[answer.Camera]
	if coverage == nil {
		return nil, receipt, fmt.Errorf("the local planner found no qualifying authored camera for the requested framing")
	}
	plan.Camera = answer.Camera
	return coverage, receipt, nil
}

// nativeCameraIsQuarter tests whether the eye offers an oblique view of the retained placements.
func nativeCameraIsQuarter(view nativeCameraView, kept []nativeInstance) bool {
	if len(view.Eye) != 3 {
		return false
	}
	for _, instance := range kept {
		if instance.Position == nil || instance.Heading == nil {
			continue
		}
		base := *instance.Position
		east, north := view.Eye[0]-base[0], view.Eye[1]-base[1]
		distance := math.Hypot(east, north)
		elevation := math.Atan2(math.Abs(view.Eye[2]-base[2]), distance) * 180 / math.Pi
		turn := math.Abs(math.Remainder(math.Atan2(east, north)*180/math.Pi-*instance.Heading, 180))
		return elevation <= 30 && turn >= 25 && turn <= 65
	}
	return nativeWords(view.Title)["quarter"]
}

// checkKept checks retained authored instances against the requested coverage.
func (coverage *nativeLayoutCoverage) checkKept(kept []nativeInstance) bool {
	for _, item := range kept {
		if item.Position == nil {
			return false
		}
		projected := coverage.raster.project(item.Name, *item.Position)
		if !nativeCoveredOrigin(projected) {
			return false
		}
		coverage.fixed = append(coverage.fixed, *projected.Fraction)
	}
	return true
}

// Protect only origin visibility and origin separation. The final PNG
// still determines silhouette visibility and occlusion.
func nativeCoveredOrigin(point nativeFramePosition) bool {
	if point.Fraction == nil {
		return false
	}
	u, v := (*point.Fraction)[0], (*point.Fraction)[1]
	return u >= .06 && u <= .94 && v >= .06 && v <= .94
}

// separated checks that a proposed point respects the minimum spacing from fixed placements.
func (coverage *nativeLayoutCoverage) separated(p [2]float64, fixed [][2]float64) bool {
	for _, point := range fixed {
		if math.Hypot(p[0]-point[0], p[1]-point[1]) < coverage.separation {
			return false
		}
	}
	return true
}

// nativeCoveragePoints collects the world points used for coverage checks and camera hints.
func nativeCoveragePoints(coverage *nativeLayoutCoverage, view nativeCameraView, kept []nativeInstance) [][3]float64 {
	var center [3]float64
	if len(kept) > 0 {
		center = *kept[0].Position
	} else if len(view.Target) == 3 {
		center = [3]float64(view.Target)
	} else {
		return nil
	}
	if coverage.waterline != nil && len(coverage.atSurface) != 0 {
		center[2] = *coverage.waterline
	}
	depth := -coverage.raster.eye.In(maths.V(center[0], center[2], -center[1])).Z
	halfWidth := depth * coverage.raster.horizontal
	if halfWidth <= 0 || math.IsInf(halfWidth, 0) || math.IsNaN(halfWidth) {
		return nil
	}
	type located struct {
		point [3]float64
		score float64
	}
	var best []located
	for _, fraction := range []float64{.35, .6, .85, 1.15, 1.6, 2.2, 3.2} {
		radius := fraction * halfWidth
		for direction := range 16 {
			turn := float64(direction) * math.Pi / 8
			east, north := radius*math.Cos(turn), radius*math.Sin(turn)
			point := [3]float64{center[0] + east, center[1] + north, center[2]}
			p := coverage.raster.project("", point)
			if nativeCoveredOrigin(p) && coverage.separated(*p.Fraction, coverage.fixed) {
				u, v := (*p.Fraction)[0], (*p.Fraction)[1]
				spread := max(0, .8-fraction) * coverage.separation
				best = append(best, located{point, math.Hypot(u-.5, v-.5) + .04*fraction + spread})
			}
		}
	}
	slices.SortStableFunc(best, func(a, b located) int {
		if a.score < b.score {
			return -1
		}
		if a.score > b.score {
			return 1
		}
		return 0
	})
	points := make([][3]float64, 0, min(3, len(best)))
	for _, candidate := range best[:min(3, len(best))] {
		points = append(points, candidate.point)
	}
	return points
}

// guides emits candidate layout guides expressed in the planner frame.
func (coverage *nativeLayoutCoverage) guides(placements []nativePlacement, frame *nativeLayoutFrame) []nativeCoverageGuide {
	if coverage == nil {
		return nil
	}
	var result []nativeCoverageGuide
	for _, place := range placements {
		guide := nativeCoverageGuide{Name: place.Name}
		for _, point := range coverage.suggestions {
			if frame != nil {
				point = frame.relative(point)
			}
			guide.SuggestedENU = append(guide.SuggestedENU, point)
		}
		if coverage.waterline != nil && coverage.atSurface[place.Name] {
			level := *coverage.waterline
			if frame != nil {
				level -= frame.WorldOrigin[2]
			}
			guide.WaterUpRange = &[2]float64{level - 1.5, level + .35}
		}
		result = append(result, guide)
	}
	return result
}

// check checks coverage of the accepted placements together with any retained ones.
func (coverage *nativeLayoutCoverage) check(placements, prior []nativePlacement, frame *nativeLayoutFrame) error {
	if coverage == nil {
		return nil
	}
	otherOrigins := slices.Clone(coverage.fixed)
	for _, place := range prior {
		p := coverage.raster.project(place.Name, [3]float64{place.East, place.North, place.Up})
		if p.Fraction != nil {
			otherOrigins = append(otherOrigins, *p.Fraction)
		}
	}
	guides := coverage.guides(placements, frame)
	for i, place := range placements {
		p := coverage.raster.project(place.Name, [3]float64{place.East, place.North, place.Up})
		badHeight := coverage.waterline != nil && coverage.atSurface[place.Name] &&
			(place.Up < *coverage.waterline-1.5 || place.Up > *coverage.waterline+.35)
		if !nativeCoveredOrigin(p) || !coverage.separated(*p.Fraction, otherOrigins) || badHeight {
			hint, _ := json.Marshal(guides[i])
			return fmt.Errorf("%w: place %q within the actual shot, separated and at a valid height. Local guide %s",
				errNativeWire, place.Name, hint)
		}
		otherOrigins = append(otherOrigins, *p.Fraction)
	}
	return nil
}

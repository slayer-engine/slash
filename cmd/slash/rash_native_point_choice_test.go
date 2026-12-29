package main

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// TestNativePointChoiceUsesOnlyTheCheckedCandidatesAndRevalidates
//
//	tests: nativePointChoiceFor, nativePointChoice.apply, nativePointChoice.format, checkedNativeReply
//	behaviour: a failed origin is repaired by choosing among checked points, which are checked again
//	added: 2026-12-09
func TestNativePointChoiceUsesOnlyTheCheckedCandidatesAndRevalidates(t *testing.T) {
	cause := fmt.Errorf("%w: origin outside the selected shot", errNativeWire)
	frame := &nativeLayoutFrame{"fixed boat", [3]float64{-1500, 0, 0}}
	asset := nativeLayoutChoice{Name: "orca", Asset: "constructor/orca"}
	guide := nativeCoverageGuide{Name: asset.Name, SuggestedENU: [][3]float64{{5.10, -2.1, 0}, {15, 0, 0}, {4, 0, 0}}}
	checkWorld := func(points []nativePlacement) error {
		if points[0].East > -1490 {
			return cause
		}
		return nil
	}
	first := `{"placements":{"orca":{"east":15,"north":0,"up":0,"heading":160}}}`
	var accepted nativePlacement
	check := func(answer string) error {
		plan, err := applyNativeLayout(answer, nativePlan{Placements: []nativePlacement{{Name: asset.Name, Asset: asset.Asset}}})
		if err != nil {
			return err
		}
		world, err := frame.absolutePlacements(plan.Placements)
		if err != nil {
			return err
		}
		if err := checkWorld(world); err != nil {
			return nativePointChoiceFor(err, openWaterDayBrief, asset, guide, frame, checkWorld)
		}
		accepted = world[0]
		return nil
	}
	calls := []string{}
	call := func(_ context.Context, target rashTarget, instruction string, input any) (string, error) {
		calls = append(calls, instruction)
		if len(calls) == 1 {
			return first, nil
		}
		prompt, ok := input.(nativePointPrompt)
		expected := []nativePointOption{{"p1", [3]float64{5.1, -2.1, 0}}, {"p2", [3]float64{4, 0, 0}}}
		if !ok || !slices.Equal(prompt.Points, expected) || target.replySchema != nil {
			t.Fatalf("expected only checked points over plain chat: %#v", input)
		}
		return `{"point":"p2","heading":175}`, nil
	}
	used := false
	capability := nativeReplyCapability{noFormat: true}
	reply, rejected, err := checkedNativeReply(t.Context(), rashTarget{ollama: true, outputTokens: 2500},
		nativeLayoutInstructions, struct{}{}, &used, &capability, nativeLayoutExample([]string{asset.Name}), call, check)
	if err != nil || !used || len(calls) != 2 || calls[1] != nativePointChoiceInstructions ||
		len(rejected) != 1 || rejected[0].Reply != first || reply != `{"point":"p2","heading":175}` ||
		accepted.East != -1496 || accepted.Up != 0 || accepted.Heading != 175 || accepted.Asset != asset.Asset {
		t.Fatalf("unexpected recovery %+v, %q, rejected %#v, %v", accepted, reply, rejected, err)
	}
}

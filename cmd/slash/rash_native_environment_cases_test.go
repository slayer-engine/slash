package main

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// scalarNode is a YAML scalar with the given text.
func scalarNode(text string) yaml.Node {
	return yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
}

// TestNativeEnvironmentFactsFollowTheSceneAndNotTheBrief
//
//	tests: authoredNativeEnvironment, nativeEnvironmentNeed.requirements, nativeEnvironmentNeed.fits, checkNativeEnvironment
//	behaviour: light facts come from the scene's own moon and sun settings, and the needs list their names
//	added: 2026-12-11
//	anti-test of: TestNativeEnvironmentCues
func TestNativeEnvironmentFactsFollowTheSceneAndNotTheBrief(t *testing.T) {
	// A broken implementation that takes its facts from the brief, as
	// the cue test does, reads no light from a scene and fails here.
	light := func(setting string, altitude *float64) string {
		var meta nativeSceneMetadata
		meta.Scene.Light, meta.Scene.Sun.Altitude = setting, altitude
		return authoredNativeEnvironment(meta).Light
	}
	high, low, deep, impossible := 30.0, -1.0, -80.0, 200.0
	for want, got := range map[string]string{
		nativeLightNight: light("moon", nil),
		nativeLightDay:   light("sun", &high),
		nativeLightDusk:  light("sun", &low),
		"":               light("sun", &impossible),
	} {
		if got != want {
			t.Errorf("light %q, want %q", got, want)
		}
	}
	if got := light("sun", &deep); got != nativeLightNight {
		t.Errorf("a deep sun gave %q", got)
	}
	need := nativeEnvironmentNeed{OpenWater: true, DryStudio: true, Day: true, Night: true}
	if got := need.requirements(); !slices.Equal(got, []string{"open water", "dry studio", nativeLightDay, nativeLightNight}) {
		t.Errorf("requirements %v", got)
	}
	if need.fits(nil) || !(nativeEnvironmentNeed{}).fits(nil) {
		t.Error("a need was met by no facts, or an empty need was not")
	}
	scalar := scalarNode("not a scene")
	if err := checkNativeEnvironment(nativePlan{}, &scalar); err == nil {
		t.Error("a scalar was read as environment metadata")
	}
}

// TestNativeInstancesNameTheirKindFromRecipesAndOrderByName
//
//	tests: authoredNativeInstances, checkNativeInstanceName
//	behaviour: a recipe supplies a missing kind, equal names order by kind, and reused names are refused
//	added: 2026-12-11
func TestNativeInstancesNameTheirKindFromRecipesAndOrderByName(t *testing.T) {
	var meta nativeSceneMetadata
	meta.Scene.Recipes = map[string]map[string]yaml.Node{"plain": {"other": scalarNode("x")}}
	meta.Scene.Set.Things = map[string]map[string]yaml.Node{"same": {"recipe": scalarNode("plain")}}
	meta.Scene.Set.Stands = map[string]map[string]yaml.Node{"same": {"kind": scalarNode("boat")}}
	got := authoredNativeInstances(meta)
	if len(got) != 2 || got[0].Kind != "boat" || got[1].Kind != "plain" {
		t.Fatalf("instances %+v", got)
	}
	if err := checkNativeInstanceName("SAME", got, nil); err == nil {
		t.Error("a staged name was reused")
	}
	if err := checkNativeInstanceName("plain", nil, []string{"Plain"}); err == nil {
		t.Error("a recipe key was reused")
	}
}

// TestNativeInstanceNamesAcceptFreshNames
//
//	tests: checkNativeInstanceName
//	behaviour: a name that no instance or recipe uses is accepted
//	added: 2026-12-11
//	anti-test of: TestNativeInstancesNameTheirKindFromRecipesAndOrderByName
func TestNativeInstanceNamesAcceptFreshNames(t *testing.T) {
	// A broken implementation that refuses every name passes the
	// positive test and fails here.
	if err := checkNativeInstanceName("fresh", []nativeInstance{{Name: "old"}}, []string{"recipe"}); err != nil {
		t.Fatalf("a fresh name was refused: %v", err)
	}
}

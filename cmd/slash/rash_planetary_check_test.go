package main

import (
	"strings"
	"testing"
)

const planetaryTrialBrief = "hey can you create a scene with a blue gas giant orbiting very close to a star"

const planetaryTrialSet = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: planetary draft
  setting: space
  light: none
  film: {width: 640, height: 400, wide: 45, rays: 2, exposure: 1}
  cameras:
    view:
      location: {at: [0, -12, 0]}
      orientation: {look_at: [0, 0, 0]}
  set:
    things: {}
  world:
    unit: 1000000
    bodies:
      giant: {template: neptune, middle: [1.6, 0, 0], radius: 0.9, detail: 3}
      key-star: {template: sol, middle: [-2, 0, 0], radius: 1.4, detail: 3}
    suns:
      key: {toward: [-1, 0, 0], colour: {srgb_linear: [1.4, 1.27, 1.12]}, source: eye}
`

func TestPlanetaryDraftChecksVisibleNativeSubjects(t *testing.T) {
	if err := checkPlanetaryDraft(planetaryTrialBrief, []byte(planetaryTrialSet), nil); err != nil {
		t.Fatal(err)
	}
	const giant = "      giant: {template: neptune, middle: [1.6, 0, 0], radius: 0.9, detail: 3}\n"
	const star = "      key-star: {template: sol, middle: [-2, 0, 0], radius: 1.4, detail: 3}\n"
	for _, trial := range []struct {
		name, old, new, problem string
		cannot                  []string
	}{
		{name: "light alone is not a visible star", old: star, problem: "needs a native star"},
		{name: "a disclosed star omission is allowed", old: star, cannot: []string{"the visible star"}},
		{name: "empty scene even with omissions", old: "bodies:\n" + giant + star, new: "bodies: {}\n", problem: "is empty", cannot: []string{"the gas giant", "the visible star"}},
		{name: "a rock with a gas giant title is not a gas giant", old: "template: neptune", new: "template: charon", problem: "needs a native gas or ice giant"},
		{name: "camera inside effective radius", old: "radius: 0.9", new: "radius: 30", problem: "camera is inside"},
		{name: "centre in frame with clipped limb", old: "[1.6, 0, 0]", new: "[4.5, 0, 0]", problem: "outside or clipped"},
		{name: "surfaces intersect", old: "[-2, 0, 0]", new: "[0, 0, 0]", problem: "intersect or touch"},
		{name: "disc disappears behind the star", old: "[1.6, 0, 0]", new: "[-2.5, 3, 0]", problem: "hides"},
		{name: "natural giant radius in a million-metre unit", old: "radius: 0.9, ", new: "", problem: "camera is inside"},
		{name: "unbounded ground detail", old: "detail: 3", new: "detail: 10000000", problem: "detail exceeds"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			raw := []byte(strings.Replace(planetaryTrialSet, trial.old, trial.new, 1))
			err := checkPlanetaryDraft(planetaryTrialBrief, raw, trial.cannot)
			if trial.problem == "" && err != nil {
				t.Fatal(err)
			}
			if trial.problem != "" && (err == nil || !strings.Contains(err.Error(), trial.problem)) {
				t.Fatalf("expected %q, got %v", trial.problem, err)
			}
		})
	}
}

func TestPlanetaryDraftPermitsRequestedCropAndChecksNamedTemplate(t *testing.T) {
	cropped := []byte(strings.Replace(planetaryTrialSet, "[1.6, 0, 0]", "[4.5, 0, 0]", 1))
	if err := checkPlanetaryDraft("A close-up of Neptune with a star", cropped, nil); err != nil {
		t.Fatal(err)
	}
	err := checkPlanetaryDraft("Saturn with a star", []byte(planetaryTrialSet), nil)
	if err == nil || !strings.Contains(err.Error(), "saturn template") {
		t.Fatalf("expected requested Saturn template, got %v", err)
	}
}

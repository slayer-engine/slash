package main

import (
	"math"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/scene/bodies/template"
	"github.com/slayer-engine/slayer/set"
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

// The lines of the trial set that the planetary tests change, and the
// brief of a scene with one planet and one star.
const (
	planetaryGiantLine = "      giant: {template: neptune, middle: [1.6, 0, 0], radius: 0.9, detail: 3}\n"
	planetaryFilmLine  = "  film: {width: 640, height: 400, wide: 45, rays: 2, exposure: 1}\n"
	planetaryViewLine  = "      orientation: {look_at: [0, 0, 0]}\n"
	planetaryPlanet    = "a planet beside a star"
)

// planetaryTerra is a generated rocky planet where the trial's giant
// stands.
const planetaryTerra = `      terra:
        generate:
          mass: 1
          makeup: {metal: 0.32, rock: 0.68, ice: 0, gas: 0}
          tilt: 0
          distance: 1
          sun: {mass: 1, luminosity: 1}
          day: 1
          age: 4.5e9
          seed: 1
        middle: [1.6, 0, 0]
        radius: 0.9
        detail: 3
`

// planetaryGasbag is a generated gas giant that says an air look, which
// only a rocky planet may have, where the trial's giant stands.
const planetaryGasbag = `      gasbag:
        generate:
          mass: 300
          makeup: {metal: 0.02, rock: 0.03, ice: 0.05, gas: 0.9}
          tilt: 0
          distance: 5
          sun: {mass: 1, luminosity: 1}
          day: 0.4
          age: 4.5e9
          seed: 2
          air_look: {height_km: 20, loss_per_km: 0.01, colour: [0.3, 0.5, 1], made_up: true}
        middle: [1.6, 0, 0]
        radius: 0.9
        detail: 3
`

// planetaryCirclesSet is a set whose one body goes round a lava drop.
const planetaryCirclesSet = `"$schema": https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: a drop
  film: {width: 64, height: 36, rays: 1, exposure: 1}
  cameras:
    view:
      title: view
      orientation: {look_at: [0, 0, 0]}
      location: {at: [0, -5, 2]}
  world:
    unit: 1
    binaries:
      pair:
        generate:
          primary: {mass: 2.45, age: 1.2e7}
          companion: {mass: 0.62, temperature: 25000, radius: 0.0122}
          separation: 9.2
          eccentricity: 0.16
          drop: {mass: 0.1, temperature: 3000, age: 1.0e9, distance: 48, made_up: true}
        drop_at: [-9.3e8, 0, 0]
        time: 4
    bodies:
      caprica:
        generate:
          mass: 1
          makeup: {metal: 0.32, rock: 0.6798, ice: 0.0002, gas: 0}
          tilt: 0
          distance: 0.0062167
          age: 4.5e9
          seed: 1
          locked: true
        circles: pair
        phase: 0
        detail: 5
`

// planetaryWith is the trial set with one change.
func planetaryWith(old, replacement string) []byte {
	return []byte(strings.Replace(planetaryTrialSet, old, replacement, 1))
}

// planetaryRead reads a set the way the check does, and gives the set,
// its world and the world's bodies.
func planetaryRead(t *testing.T, raw []byte) (set.Set, set.World, []set.Body) {
	t.Helper()
	scene, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		t.Fatal(err)
	}
	world, _ := scene.World()
	return scene, world, world.Bodies()
}

// TestPlanetaryDraftChecksVisibleNativeSubjects
//
//	tests: checkPlanetaryDraft, checkPlanetarySubjects, checkPlanetaryDiscLayout, planetaryDraftDisc
//	behaviour: a gas giant and a star in frame pass, and each flaw in the draft is refused with its problem
//	added: 2026-12-09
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

// TestPlanetaryDraftPermitsRequestedCropAndChecksNamedTemplate
//
//	tests: checkPlanetaryDraft, checkPlanetaryDiscLayout, checkPlanetarySubjects
//	behaviour: a requested close-up may clip a limb, and a named template the scene lacks is refused
//	added: 2026-12-09
//	anti-test of: TestPlanetaryDraftChecksVisibleNativeSubjects
func TestPlanetaryDraftPermitsRequestedCropAndChecksNamedTemplate(t *testing.T) {
	// A checker that refuses every clipped limb, or never looks for a
	// named template, passes the positive and fails here.
	cropped := []byte(strings.Replace(planetaryTrialSet, "[1.6, 0, 0]", "[4.5, 0, 0]", 1))
	if err := checkPlanetaryDraft("A close-up of Neptune with a star", cropped, nil); err != nil {
		t.Fatal(err)
	}
	err := checkPlanetaryDraft("Saturn with a star", []byte(planetaryTrialSet), nil)
	if err == nil || !strings.Contains(err.Error(), "saturn template") {
		t.Fatalf("expected requested Saturn template, got %v", err)
	}
}

// TestAnUnreadableDraftIsRefusedWithTheReadersMessage
//
//	tests: checkPlanetaryDraft
//	behaviour: text that is not a set is refused with the reader's own error before anything is measured
//	added: 2026-12-11
func TestAnUnreadableDraftIsRefusedWithTheReadersMessage(t *testing.T) {
	err := checkPlanetaryDraft(planetaryPlanet, []byte("scene: [unclosed"), nil)
	if err == nil || strings.Contains(err.Error(), "scene.world.bodies") {
		t.Errorf("got %v, want the reader's error", err)
	}
}

// TestADraftThatReadsGoesOnToBeMeasured
//
//	tests: checkPlanetaryDraft
//	behaviour: a draft that reads is measured, so its first refusal comes from the measuring
//	added: 2026-12-11
//	anti-test of: TestAnUnreadableDraftIsRefusedWithTheReadersMessage
func TestADraftThatReadsGoesOnToBeMeasured(t *testing.T) {
	// A checker that refuses every draft with the reader's wording passes
	// the positive and fails here, where the refusal is about bodies.
	raw := planetaryWith("bodies:\n"+planetaryGiantLine+
		"      key-star: {template: sol, middle: [-2, 0, 0], radius: 1.4, detail: 3}\n",
		"bodies: {}\n")
	failWith(t, checkPlanetaryDraft(planetaryPlanet, raw, nil), "scene.world.bodies is empty")
}

// TestABodyThatGoesRoundADropIsRefusedForNeedingFixedCoordinates
//
//	tests: planetaryDraftDisc, checkPlanetaryDraft
//	behaviour: a body that circles a lava drop has no fixed middle and is refused for that
//	added: 2026-12-11
func TestABodyThatGoesRoundADropIsRefusedForNeedingFixedCoordinates(t *testing.T) {
	err := checkPlanetaryDraft(planetaryPlanet, []byte(planetaryCirclesSet), nil)
	failWith(t, err, "needs fixed middle coordinates")
}

// TestABodyWithAFixedMiddleAndARadiusOfItsOwnIsMeasuredAtThatRadius
//
//	tests: planetaryDraftDisc
//	behaviour: a body with a fixed middle and its own radius gives a disc of that radius and kind
//	added: 2026-12-11
//	anti-test of: TestABodyThatGoesRoundADropIsRefusedForNeedingFixedCoordinates
func TestABodyWithAFixedMiddleAndARadiusOfItsOwnIsMeasuredAtThatRadius(t *testing.T) {
	// A measure that refuses every body, or ignores a stated radius,
	// passes the positive and fails here.
	_, world, bodies := planetaryRead(t, []byte(planetaryTrialSet))
	disc, err := planetaryDraftDisc(world, bodies[0])
	if err != nil || disc.name != "giant" || disc.template != "neptune" ||
		disc.radius != 0.9 {
		t.Errorf("got %+v, %v", disc, err)
	}
}

// TestAGeneratedRockyPlanetIsMeasuredByItsDerivedKind
//
//	tests: planetaryDraftDisc, checkPlanetaryDraft
//	behaviour: a generated rocky planet counts as a planet, and a draft with it and a star passes
//	added: 2026-12-11
func TestAGeneratedRockyPlanetIsMeasuredByItsDerivedKind(t *testing.T) {
	raw := planetaryWith(planetaryGiantLine, planetaryTerra)
	if err := checkPlanetaryDraft(planetaryPlanet, raw, nil); err != nil {
		t.Fatal(err)
	}
}

// TestAGeneratedGiantThatCannotBeMadeIsRefusedWithItsBodyName
//
//	tests: planetaryDraftDisc, checkPlanetaryDraft
//	behaviour: a generated body the generator refuses is refused and names the body
//	added: 2026-12-11
//	anti-test of: TestAGeneratedRockyPlanetIsMeasuredByItsDerivedKind
func TestAGeneratedGiantThatCannotBeMadeIsRefusedWithItsBodyName(t *testing.T) {
	// A measure that skips the generator's refusal passes the positive
	// and fails here.
	raw := planetaryWith(planetaryGiantLine, planetaryGasbag)
	err := checkPlanetaryDraft(planetaryPlanet, raw, nil)
	failWith(t, err, `body "gasbag"`)
}

// TestAHoleOrAnUnknownTemplateHasNoDiscToMeasure
//
//	tests: planetaryDraftDisc
//	behaviour: a quasar has no spherical limb, and a body with no known template is refused by name
//	added: 2026-12-11
func TestAHoleOrAnUnknownTemplateHasNoDiscToMeasure(t *testing.T) {
	raw := planetaryWith("template: neptune", "template: quasar")
	failWith(t, checkPlanetaryDraft(planetaryPlanet, raw, nil), "no spherical limb")
	_, err := planetaryDraftDisc(set.World{}, set.Body{})
	failWith(t, err, "no body is named")
}

// TestATemplateWithNoRadiusOfItsOwnIsMeasuredByTheTemplate
//
//	tests: planetaryDraftDisc
//	behaviour: a body that states no radius gets its template's radius in the world's units
//	added: 2026-12-11
//	anti-test of: TestAHoleOrAnUnknownTemplateHasNoDiscToMeasure
func TestATemplateWithNoRadiusOfItsOwnIsMeasuredByTheTemplate(t *testing.T) {
	// A measure that refuses every template body, or always uses the
	// stated radius, passes the positive and fails here.
	_, world, bodies := planetaryRead(t, planetaryWith("radius: 0.9, ", ""))
	disc, err := planetaryDraftDisc(world, bodies[0])
	model, _ := template.Named("neptune")
	want := model.Radius() * 1000 / world.Unit()
	if err != nil || math.Abs(disc.radius-want) > 1e-9*want {
		t.Errorf("got %+v, %v, want radius %v", disc, err, want)
	}
}

// TestAWorldWithNoUnitGivesNoFiniteRadius
//
//	tests: planetaryDraftDisc
//	behaviour: a body whose staged radius is not finite is refused as needing a finite positive one
//	added: 2026-12-11
func TestAWorldWithNoUnitGivesNoFiniteRadius(t *testing.T) {
	_, _, bodies := planetaryRead(t, planetaryWith("radius: 0.9, ", ""))
	_, err := planetaryDraftDisc(set.World{}, bodies[0])
	failWith(t, err, "finite positive staged radius")
}

// TestAWorldWithAUnitGivesAFinitePositiveRadius
//
//	tests: planetaryDraftDisc
//	behaviour: the same body in the world that holds it has a finite positive staged radius
//	added: 2026-12-11
//	anti-test of: TestAWorldWithNoUnitGivesNoFiniteRadius
func TestAWorldWithAUnitGivesAFinitePositiveRadius(t *testing.T) {
	// A measure that refuses every template body passes the positive and
	// fails here.
	_, world, bodies := planetaryRead(t, planetaryWith("radius: 0.9, ", ""))
	disc, err := planetaryDraftDisc(world, bodies[0])
	if err != nil || !(disc.radius > 0) || math.IsInf(disc.radius, 0) {
		t.Errorf("got %+v, %v", disc, err)
	}
}

// TestAStillThatCannotBeFramedFromOneCameraAndAPinholeIsRefused
//
//	tests: planetaryStillRaster, checkPlanetaryDraft
//	behaviour: two cameras, a rigged film, a film with no raster size or a camera that cannot be shot are refused
//	added: 2026-12-11
func TestAStillThatCannotBeFramedFromOneCameraAndAPinholeIsRefused(t *testing.T) {
	rigged := "  film: {width: 640, rays: 2, frame: {width: 36, height: 24}, " +
		"lens: {focal: 50, stop: 8, focus: lettering}, shutter: 0.01, glimpses: 1}\n"
	const things = "    things: {}\n"
	const texts = things + "    texts:\n      lettering: {words: GLOW, font: go-bold, size: 1, " +
		"depth: 0.2, bevel: 0.014, gloss: 0.24, up: 0, facing: 180, " +
		"colour: {red: 0.75, green: 0.55, blue: 0.25}}\n"
	for _, trial := range []struct{ name, old, new, problem string }{
		{"two cameras", planetaryViewLine,
			planetaryViewLine + "    second:\n      location: {at: [0, -9, 0]}\n      orientation: {look_at: [0, 0, 0]}\n",
			"one fixed camera"},
		{"a rigged film on a text", planetaryFilmLine, rigged, "pinhole film"},
		{"a camera placed in a body's frame", "      location: {at: [0, -12, 0]}\n",
			"      location: {at: [0, -12, 0], body: giant}\n", "world-frame staging"},
		{"a film with no height", planetaryFilmLine,
			"  film: {width: 640, wide: 45, rays: 2, exposure: 1}\n", "raster size"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			raw := planetaryWith(trial.old, trial.new)
			if strings.HasSuffix(trial.name, "a text") {
				raw = []byte(strings.Replace(string(raw), things, texts, 1))
			}
			failWith(t, checkPlanetaryDraft(planetaryPlanet, raw, nil), trial.problem)
		})
	}
}

// TestAStillWithOneCameraAndAPlainFilmGivesItsRaster
//
//	tests: planetaryStillRaster
//	behaviour: one fixed camera and a pinhole film with a size give the eye and the half-frame slopes
//	added: 2026-12-11
//	anti-test of: TestAStillThatCannotBeFramedFromOneCameraAndAPinholeIsRefused
func TestAStillWithOneCameraAndAPlainFilmGivesItsRaster(t *testing.T) {
	// A framer that refuses every still passes the positive and fails
	// here.
	scene, _, _ := planetaryRead(t, []byte(planetaryTrialSet))
	view, err := planetaryStillRaster(scene)
	if err != nil || math.Abs(view.eye.Origin.Len()-12) > 1e-9 || !(view.horizontal > 0) ||
		!(view.vertical > 0) {
		t.Errorf("got %+v, %v", view, err)
	}
}

// TestAFisheyeLensIsRefusedForTheStillCheck
//
//	tests: planetaryStillRaster
//	behaviour: a camera with equidistant optics is refused as not rectilinear
//	added: 2026-12-11
func TestAFisheyeLensIsRefusedForTheStillCheck(t *testing.T) {
	raw := planetaryWith(planetaryFilmLine, "  film: {width: 640, height: 400, rays: 2, exposure: 1}\n")
	raw = []byte(strings.Replace(string(raw), planetaryViewLine,
		planetaryViewLine+"      optics: {projection: equidistant, gauge: imax, focal_mm: 20}\n", 1))
	failWith(t, checkPlanetaryDraft(planetaryPlanet, raw, nil), "rectilinear lens")
}

// TestARectilinearLensTakesItsFieldOfViewFromTheOptics
//
//	tests: planetaryStillRaster
//	behaviour: a camera with rectilinear optics is framed by the lens those optics give
//	added: 2026-12-11
//	anti-test of: TestAFisheyeLensIsRefusedForTheStillCheck
func TestARectilinearLensTakesItsFieldOfViewFromTheOptics(t *testing.T) {
	// A framer that refuses every authored lens passes the positive and
	// fails here.
	raw := planetaryWith(planetaryFilmLine, "  film: {width: 640, height: 400, rays: 2, exposure: 1}\n")
	raw = []byte(strings.Replace(string(raw), planetaryViewLine,
		planetaryViewLine+"      optics: {projection: rectilinear, gauge: imax, focal_mm: 55}\n", 1))
	scene, _, _ := planetaryRead(t, raw)
	view, err := planetaryStillRaster(scene)
	if err != nil || !(view.horizontal > 0) {
		t.Errorf("got %+v, %v", view, err)
	}
}

// TestAnEclipseWordLetsOneDiscHideAnother
//
//	tests: checkPlanetaryDiscPair, checkPlanetaryDiscLayout
//	behaviour: a brief that says eclipse lets one disc hide another, though it still may not touch
//	added: 2026-12-11
func TestAnEclipseWordLetsOneDiscHideAnother(t *testing.T) {
	raw := planetaryWith("[1.6, 0, 0]", "[-2.5, 3, 0]")
	if err := checkPlanetaryDraft("a gas giant in eclipse behind a star", raw, nil); err != nil {
		t.Errorf("an allowed eclipse was refused: %v", err)
	}
}

// TestTheSameDiscsWithoutAnEclipseWordAreRefusedAsHidden
//
//	tests: checkPlanetaryDiscPair, checkPlanetaryDiscLayout
//	behaviour: the same discs in a brief with no eclipse word are refused as one hiding the other
//	added: 2026-12-11
//	anti-test of: TestAnEclipseWordLetsOneDiscHideAnother
func TestTheSameDiscsWithoutAnEclipseWordAreRefusedAsHidden(t *testing.T) {
	// A checker that always allows hiding passes the positive and fails
	// here.
	raw := planetaryWith("[1.6, 0, 0]", "[-2.5, 3, 0]")
	failWith(t, checkPlanetaryDraft(planetaryTrialBrief, raw, nil), "hides")
}

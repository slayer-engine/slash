package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/scene/bodies"
	"github.com/slayer-engine/slayer/scene/bodies/template"
	"github.com/slayer-engine/slayer/scene/generate"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/stage"
)

// A preview keeps the model away from the reader's much larger mesh range.
const planetaryDraftDetail = 24

var planetaryDraftSubjects = []struct {
	name  string
	words *regexp.Regexp
	kinds []bodies.Kind
}{
	{"gas or ice giant", regexp.MustCompile(`(?i)\b(?:gas|ice)[ -]giants?\b`), []bodies.Kind{bodies.Giant}},
	{"planet", regexp.MustCompile(`(?i)\bplanets?\b`), []bodies.Kind{bodies.Giant, bodies.Rock}},
	{"star", regexp.MustCompile(`(?i)\b(?:star|sun|pulsar)\b`), []bodies.Kind{bodies.Star}},
}

type planetaryDisc struct {
	name, template string
	kind           bodies.Kind
	middle         maths.Vec
	radius         float64
}

// checkPlanetaryDraft checks the primary spherical bodies in a fixed
// world-only still against the renderer's effective radius and pinhole.
func checkPlanetaryDraft(brief string, raw []byte, cannot []string) error {
	scene, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		return err
	}
	world, _ := scene.World()
	items := world.Bodies()
	discs := make([]planetaryDisc, 0, len(items))
	for _, body := range items {
		disc, err := planetaryDraftDisc(world, body)
		if err != nil {
			return err
		}
		discs = append(discs, disc)
	}
	if err := checkPlanetarySubjects(brief, discs, cannot); err != nil {
		return err
	}
	view, err := planetaryStillRaster(scene)
	if err != nil {
		return err
	}
	return checkPlanetaryDiscLayout(brief, view, discs)
}

// planetaryDraftDisc measures the authored body’s projected disc in the proposed world.
func planetaryDraftDisc(world set.World, body set.Body) (planetaryDisc, error) {
	disc := planetaryDisc{name: body.Name(), template: body.Template(), middle: body.Middle()}
	if body.Detail() > planetaryDraftDetail {
		return disc, fmt.Errorf("body %q detail exceeds the planetary draft limit of %d", disc.name, planetaryDraftDetail)
	}
	if _, flowing := body.Flowing(); flowing || body.Circles() != "" {
		return disc, fmt.Errorf("body %q needs fixed middle coordinates for a planetary still", disc.name)
	}
	var kilometres float64
	if planet, generated := body.Generated(); generated {
		model, err := generate.Make(planet)
		if err != nil {
			return disc, fmt.Errorf("body %q: %w", disc.name, err)
		}
		disc.kind, kilometres = model.Kind(), model.Radius()
	} else {
		model, err := template.Named(body.Template())
		if err != nil {
			return disc, fmt.Errorf("body %q: %w", disc.name, err)
		}
		disc.kind, kilometres = model.Kind(), model.Radius()
	}
	if disc.kind == bodies.Hole {
		return disc, fmt.Errorf("body %q has no spherical limb for this still check", disc.name)
	}
	// Stage applies an explicit radius directly in authored world units.
	disc.radius = kilometres * 1000 / world.Unit()
	if radius, specified := body.Radius(); specified {
		disc.radius = radius
	}
	if !(disc.radius > 0) || math.IsInf(disc.radius, 0) {
		return disc, fmt.Errorf("body %q needs a finite positive staged radius", disc.name)
	}
	return disc, nil
}

// checkPlanetarySubjects verifies that recognized planetary subjects from the brief are represented.
func checkPlanetarySubjects(brief string, discs []planetaryDisc, cannot []string) error {
	if len(discs) == 0 {
		return fmt.Errorf("scene.world.bodies is empty. Add a native body for the planetary still")
	}
	for _, subject := range planetaryDraftSubjects {
		feature := inlineAuthorFeature{name: subject.name, path: "scene.world.bodies." + subject.name, words: subject.words}
		if !planetarySubjectRequested(brief, feature) {
			continue
		}
		found := false
		for _, disc := range discs {
			for _, kind := range subject.kinds {
				found = found || disc.kind == kind
			}
		}
		if !found && !feature.omitted(cannot) {
			return fmt.Errorf("scene.world.bodies needs a native %s for this brief. Add the body or disclose that omission", subject.name)
		}
	}
	for _, name := range template.Names() {
		query := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(strings.ReplaceAll(name, "-", " ")) + `\b`)
		feature := inlineAuthorFeature{name: name, path: "scene.world.bodies." + name, words: query}
		if !planetarySubjectRequested(strings.ReplaceAll(brief, "-", " "), feature) {
			continue
		}
		found := false
		for _, disc := range discs {
			found = found || disc.template == name || strings.HasSuffix(disc.template, "-"+name)
		}
		if !found && !feature.omitted(cannot) {
			return fmt.Errorf("scene.world.bodies needs the requested native %s template", name)
		}
	}
	return nil
}

// planetarySubjectRequested matches a supported subject in the affirmative wording of the brief.
func planetarySubjectRequested(brief string, feature inlineAuthorFeature) bool {
	brief = inlinePositiveQualifications.Replace(strings.ToLower(brief))
	brief = inlineContinuation.ReplaceAllString(brief, "; ${1}")
	for _, clause := range inlineClauses.Split(brief, -1) {
		if feature.inClause(clause) {
			return true
		}
	}
	return false
}

// planetaryStillRaster resolves the authored film and camera for checking planetary composition.
func planetaryStillRaster(scene set.Set) (nativeRaster, error) {
	filmSettings, hasFilm := scene.Film()
	names := scene.Cameras()
	if !hasFilm || len(names) != 1 || !stage.WorldOnly(scene) {
		return nativeRaster{}, fmt.Errorf("checked planetary framing needs a world-only still with one fixed camera and film")
	}
	_, rigged := filmSettings.Rig()
	width, height, _ := filmSettings.Size()
	if rigged || width < 1 || height < 1 {
		return nativeRaster{}, fmt.Errorf("checked planetary framing needs a pinhole film with a raster size")
	}
	// A camera that stands off a named asset is a schema one camera, and a
	// world is not: the lookup of a named asset is never asked for here.
	shot, err := scene.Shot(names[0], nil)
	if err != nil {
		return nativeRaster{}, err
	}
	lens := stage.Lens(filmSettings)
	if optics, exists := shot.Optics(); exists {
		if optics.Projection() != "rectilinear" {
			return nativeRaster{}, fmt.Errorf("checked planetary framing needs a rectilinear lens")
		}
		lens.Wide = optics.Wide(width, height)
	}
	corner := lens.RayThrough(0, 0, -.5, -.5, width, height, maths.Band{}).Dir
	return nativeRaster{eye: shot.Eye(), horizontal: corner.X / corner.Z, vertical: -corner.Y / corner.Z}, nil
}

// checkPlanetaryDiscLayout checks disc visibility, crop and separation against the brief.
func checkPlanetaryDiscLayout(brief string, view nativeRaster, discs []planetaryDisc) error {
	allowCrop := dispatch.Mentions(brief, "close up", "closeup", "cropped", "partial disc", "limb")
	allowOccultation := dispatch.Mentions(brief, "eclipse", "eclipses", "occultation", "occults", "transit", "transits")
	for i, disc := range discs {
		local := view.eye.In(disc.middle)
		front := -local.Z
		side := (front*view.horizontal - math.Abs(local.X)) / math.Hypot(1, view.horizontal)
		top := (front*view.vertical - math.Abs(local.Y)) / math.Hypot(1, view.vertical)
		if local.Len() <= disc.radius {
			return fmt.Errorf("camera is inside or on the surface of body %q", disc.name)
		}
		clearance := min(front, side, top)
		if clearance <= -disc.radius || (!allowCrop && clearance < disc.radius) {
			return fmt.Errorf("the disc of %q is outside or clipped by the camera frame. Move the camera back or change its aim and lens", disc.name)
		}
		for _, other := range discs[:i] {
			if err := checkPlanetaryDiscPair(view.eye.Origin, disc, other, allowOccultation); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkPlanetaryDiscPair checks two apparent discs for overlap and allowed occultation.
func checkPlanetaryDiscPair(eye maths.Vec, first, second planetaryDisc, allowOccultation bool) error {
	if first.middle.Sub(second.middle).Len() <= first.radius+second.radius {
		return fmt.Errorf("the surfaces of %q and %q intersect or touch. Separate the centres by more than their staged radii combined", first.name, second.name)
	}
	if allowOccultation {
		return nil
	}
	towardFirst, towardSecond := first.middle.Sub(eye), second.middle.Sub(eye)
	angle := math.Atan2(towardFirst.Cross(towardSecond).Len(), towardFirst.Dot(towardSecond))
	firstHalf := math.Asin(min(1, first.radius/towardFirst.Len()))
	secondHalf := math.Asin(min(1, second.radius/towardSecond.Len()))
	if angle <= math.Abs(firstHalf-secondHalf) {
		return fmt.Errorf("one of %q and %q completely hides the other's disc from this camera. Move the bodies apart in the image", first.name, second.name)
	}
	return nil
}

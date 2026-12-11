package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

var sceneryExhibitSubject = regexp.MustCompile(`\b(?:rocket|spaceship|spacecraft|shuttle|airship|capsule|sculpture|monument|museum prop|fictional vehicle|imaginary vehicle|retro-futurist vehicle)\b`)

const sceneryExhibitInstructions = `Return one JSON object for an original fictional museum prop or sculpture seen from the outside. Use exactly title, ground, light and elements. Ground is stone, sand, snow, grass or water. Light is daylight, dusk or overcast.
Choose one body element for the complete exterior. Its kind is capsule for a rounded crown or spire for a tapered crown. The body form already includes the crown. If you want a pedestal, add one box element for it. These are the only element entries. Treat motion and energy as cues for appearance.
Every element has name (lowercase slug), kind, at [east, north, base], size [width, depth, height] and color. All values in size are positive and at least 0.05. Use a broad width and depth for a retro-futurist silhouette. Body base is zero without a plinth, otherwise put both at the same east and north and set the body base equal to the plinth height.
Pick body and optional accent colors from ivory, steel, copper, blue, teal, red, slate, violet and gold. Use steel for a silver look. The optional accent paints bands and surface trim on the body.
Example structure for an unrelated glazed sculpture. Choose your own title, form, proportions and colors for the brief.
{"title":"Glazed gallery ornament","ground":"stone","light":"daylight","elements":[{"name":"base","kind":"box","at":[0,0,0],"size":[4,4,0.4],"color":"slate"},{"name":"form","kind":"capsule","at":[0,0,0.4],"size":[3,3,5],"color":"teal","accent":"ivory"}]}`

// asksForSceneryExhibit recognizes exhibit wording suited to a plinth-based scene.
func asksForSceneryExhibit(brief string) bool {
	brief = strings.ToLower(brief)
	return sceneryExhibitSubject.MatchString(brief) && !scenicSetting.MatchString(brief)
}

// checkSceneryExhibit checks the exhibit and plinth placement against the plan.
func checkSceneryExhibit(plan sceneryPlan) error {
	var body, plinth *sceneryElement
	for index := range plan.Elements {
		element := &plan.Elements[index]
		switch {
		case isScenerySilhouette(element.Kind) && body == nil && element.Repeat == 0:
			body = element
		case element.Kind == "box" && plinth == nil && element.Repeat == 0:
			plinth = element
		default:
			return fmt.Errorf("use one capsule or spire for the exhibit and at most one box plinth")
		}
	}
	if body == nil {
		return fmt.Errorf("give the exhibit a complete outline using the capsule or spire form")
	}
	const contact = .01
	if plinth == nil {
		if body.At[2] > contact {
			return fmt.Errorf("place the exhibit base at ground height zero or on a box plinth")
		}
		return nil
	}
	if plinth.At[2] > contact || math.Abs(body.At[2]-plinth.At[2]-plinth.Size[2]) > contact ||
		math.Hypot(body.At[0]-plinth.At[0], body.At[1]-plinth.At[1]) > contact {
		return fmt.Errorf("center the exhibit and plinth on the same east and north; set the exhibit base at the top of the ground-level plinth")
	}
	if min(plinth.Size[0], plinth.Size[1]) < .7*max(body.Size[0], body.Size[1]) {
		return fmt.Errorf("widen the plinth so the visible exhibit base is supported")
	}
	return nil
}

package main

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
)

const nativePointChoiceInstructions = `Place the one named subject in the picture. The offered locations are already measured in the selected camera and pass the spatial checks. Choose one offered point ID and decide its clockwise heading from north in degrees. Nearby subjects and the camera stay fixed. Reply with exactly two JSON fields: point, a string containing an offered ID, and heading, a number from 0 to below 360. Do not return coordinates, other objects, or text.`

type nativePointOption struct {
	ID  string     `json:"id"`
	ENU [3]float64 `json:"enu_m"`
}

type nativePointPrompt struct {
	Brief   string              `json:"brief"`
	Subject nativeLayoutChoice  `json:"subject"`
	Frame   string              `json:"coordinate_frame,omitempty"`
	Points  []nativePointOption `json:"checked_points"`
}

type nativePointChoice struct {
	cause  error
	prompt nativePointPrompt
}

// nativePointChoiceFor offers checked candidate positions when a layout fails the coverage rule.
func nativePointChoiceFor(cause error, brief string, subject nativeLayoutChoice, guide nativeCoverageGuide,
	frame *nativeLayoutFrame, validate func([]nativePlacement) error) error {
	prompt := nativePointPrompt{Brief: brief, Subject: subject, Frame: frame.label()}
	for _, point := range guide.SuggestedENU {
		for axis, value := range point {
			point[axis] = math.Round(value*1000) / 1000
		}
		placed := []nativePlacement{{Name: subject.Name, Asset: subject.Asset,
			East: point[0], North: point[1], Up: point[2]}}
		absolute, err := frame.absolutePlacements(placed)
		if err != nil || validate(absolute) != nil {
			continue
		}
		id := fmt.Sprintf("p%d", len(prompt.Points)+1)
		prompt.Points = append(prompt.Points, nativePointOption{ID: id, ENU: point})
	}
	if len(prompt.Points) == 0 {
		return cause
	}
	return &nativePointChoice{cause: cause, prompt: prompt}
}

// Error returns the original layout refusal.
func (choice *nativePointChoice) Error() string { return choice.cause.Error() }

// Unwrap exposes the layout refusal that prompted a point choice.
func (choice *nativePointChoice) Unwrap() error { return choice.cause }

// format constrains the repair response to the candidate point identifiers.
func (choice *nativePointChoice) format() map[string]any {
	var ids []string
	for _, point := range choice.prompt.Points {
		ids = append(ids, point.ID)
	}
	return nativeObject(map[string]any{
		"point":   nativeString(ids),
		"heading": map[string]any{"type": "number", "minimum": 0, "exclusiveMaximum": 360},
	}, "point", "heading")
}

// apply checks the selected candidate point and retries the layout.
func (choice *nativePointChoice) apply(reply string, check func(string) error) error {
	var answer struct {
		Point   string   `json:"point"`
		Heading *float64 `json:"heading"`
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &answer, jsonv2.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%w in checked point choice: %v", errNativeWire, err)
	}
	if answer.Heading == nil || *answer.Heading < 0 || *answer.Heading >= 360 {
		return fmt.Errorf("%w: checked point requires a heading from 0 to below 360 degrees", errNativeWire)
	}
	for _, point := range choice.prompt.Points {
		if answer.Point == point.ID {
			set := point.ENU
			wired, err := json.Marshal(map[string]map[string]nativeLayoutCoordinates{"placements": {
				choice.prompt.Subject.Name: {East: &set[0], North: &set[1], Up: &set[2], Heading: answer.Heading},
			}})
			if err != nil {
				return err
			}
			return check(string(wired))
		}
	}
	return fmt.Errorf("%w: local model must select an offered checked point ID", errNativeWire)
}

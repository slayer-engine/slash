package main

import "regexp"

const rotaryCount = `([0-9]+|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)`
const rotaryEngine = `(?:rotary(?: combustion)?|wankel(?: rotary)?) engine`

var rotaryExhibitRequest = regexp.MustCompile(
	`^(?:(?:please|(?:can|could|would) you) )*(?:(?:show|open|load|view|draw|render)(?: me)? )?(?:(?:a|an|the) )?` +
		`(?:` + rotaryCount + ` rotor ` + rotaryEngine + `|` + rotaryEngine +
		` with ` + rotaryCount + ` rotors?)(?: please)?$`,
)

// rotaryExhibit maps an exhibit request to an authored model with that count.
func rotaryExhibit(words string) (id string, requested bool) {
	matches := rotaryExhibitRequest.FindStringSubmatch(gadgetName(words))
	if matches == nil {
		return "", false
	}
	switch matches[1] + matches[2] {
	case "2", "two":
		return "mazda-13b-power-unit", true
	case "3", "three":
		return "mazda-20b-power-unit", true
	}
	return "", true
}

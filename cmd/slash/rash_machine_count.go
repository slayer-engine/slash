package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	machineDigits  = `one|two|three|four|five|six|seven|eight|nine`
	machineUnits   = `zero|` + machineDigits + `|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen`
	machineTens    = `twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety`
	machineSmall   = `(?:(?:` + machineTens + `)(?:[ -]+(?:` + machineDigits + `))?|` + machineUnits + `)`
	machineSpelled = `(?:(?:minus|negative|plus)[ -]+)?` +
		`(?:(?:` + machineSmall + `)[ -]+(?:hundred|thousand)(?:[ -]+(?:and[ -]+)?` + machineSmall + `)?|` + machineSmall + `)`
	machineNumber = `(?:[+−-]?(?:[0-9]+(?:[.,][0-9]+)?|[.,][0-9]+)|` + machineSpelled + `)`
)

// Keep an unsupported decimal or range intact, so its final digit or
// endpoint cannot be chosen as if it were the user's exact count.
var machineOperand = regexp.MustCompile(
	`(?:^|[^\pL\pN.,+−-])(` + machineNumber +
		`(?:(?:[–—-]|[ \t]+(?:or|to|through)[ \t]+)` + machineNumber + `)?)[\t \p{Pd}]+(rotors?|sided|sides?)\b`,
)

var (
	machineUnitValues = strings.Split(machineUnits, "|")
	machineTenValues  = strings.Split(machineTens, "|")
)

// parseMachineCount accepts a supported numeric or spelled-out count for a machinery request.
func parseMachineCount(raw string) (int, bool) {
	if count, err := strconv.Atoi(strings.Replace(raw, "−", "-", 1)); err == nil {
		return count, true
	}
	words := strings.Fields(strings.ReplaceAll(raw, "-", " "))
	if len(words) == 0 {
		return 0, false
	}
	sign := 1
	switch words[0] {
	case "minus", "negative":
		sign = -1
		fallthrough
	case "plus":
		words = words[1:]
	}
	switch len(words) {
	case 1:
		if single := slices.Index(machineUnitValues, words[0]); single >= 0 {
			return sign * single, true
		}
		if tens := slices.Index(machineTenValues, words[0]); tens >= 0 {
			return sign * (tens + 2) * 10, true
		}
	case 2:
		ones := slices.Index(machineUnitValues, words[1])
		if ones < 1 || ones > 9 {
			return 0, false
		}
		if tens := slices.Index(machineTenValues, words[0]); tens >= 0 {
			return sign * ((tens+2)*10 + ones), true
		}
	}
	return 0, false
}

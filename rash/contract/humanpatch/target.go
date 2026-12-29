package humanpatch

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
)

var (
	clauseBreak    = regexp.MustCompile(`(?:[;\n]|[.!]\s+|\s+and\s+)`)
	literalValue   = regexp.MustCompile(`[+-]?[0-9]+(?:[.][0-9]+)?`)
	literalUnit    = regexp.MustCompile(`^(millimet(?:er|re)s?|centimet(?:er|re)s?|met(?:er|re)s?|mm|cm|m|feet|ft|inch(?:es)?|in|yd|yards?)\b`)
	ambiguousWords = regexp.MustCompile(`\b(?:if|unless|otherwise|example|quoted|instead|percent|percentage|by|not|never|neither|increase|decrease)\b`)
	sideLeft       = regexp.MustCompile(`\bleft\b`)
	sideRight      = regexp.MustCompile(`\bright\b`)
	sharedChart    = regexp.MustCompile(`\b(?:shared|common|both)\b`)
	chartType      = regexp.MustCompile(`\b(?:chart|areola|areolar)\b`)
	chartSize      = regexp.MustCompile(`\b(?:diameter|diameters)\b`)
	breadthNames   = regexp.MustCompile(`\b(?:breadth|width|wide)\b`)
)

// literalNames maps explicitly named dimensions to the extractor's fields.
var literalNames = []struct {
	field string
	words *regexp.Regexp
}{
	{"stature_m", regexp.MustCompile(`\b(?:stature|adult height|human height|tall|sole(?:s)? to crown)\b`)},
	{"shoulder_breadth_ratio", regexp.MustCompile(`\bshoulders?\b`)},
	{"hip_breadth_ratio", regexp.MustCompile(`\bhips?\b`)},
	{"nasal_breadth_ratio", regexp.MustCompile(`\b(?:nasal|nose)\b`)},
}

// CheckTarget independently checks the resulting constructor controls
// against supported literal requests. Ambiguous wording cannot authorize
// a changed control, and a request naming one side cannot authorize the other.
func (editor Editor) CheckTarget(words string, before, after *setdoc.Document) error {
	changed, err := before.Changed(after)
	if err != nil {
		return err
	}
	targets, err := askedTargets(words)
	if err != nil || len(changed) == 0 && len(targets) == 0 {
		return err
	}
	slots, err := locate(after, editor.reader())
	if err != nil {
		return err
	}
	return compareTargets(targets, slots, changed)
}

// askedTargets admits one named dimension and one literal value per clause.
func askedTargets(words string) (map[string]float64, error) {
	words = strings.ToLower(words)
	if strings.ContainsAny(words, "?%") || ambiguousWords.MatchString(words) {
		return nil, fmt.Errorf("give literal absolute human dimensions, one per clause")
	}
	targets := map[string]float64{}
	for _, clause := range clauseBreak.Split(words, -1) {
		field := literalField(clause)
		if field == "" {
			continue
		}
		value, ok := literalTarget(clause, field)
		if !ok {
			return nil, fmt.Errorf("give one explicit value in the units for %s", field)
		}
		if seen, exists := targets[field]; exists && seen != value {
			return nil, fmt.Errorf("the request gives conflicting values for %s", field)
		}
		targets[field] = value
	}
	return targets, nil
}

// literalField requires a single dimension and a clear chart side.
func literalField(clause string) string {
	var field string
	if chartType.MatchString(clause) && chartSize.MatchString(clause) {
		field = literalChart(clause)
		if field == "" {
			return ""
		}
	}
	for _, one := range literalNames {
		if one.words.MatchString(clause) {
			if one.field != "stature_m" && !breadthNames.MatchString(clause) {
				continue
			}
			if field != "" {
				return ""
			}
			field = one.field
		}
	}
	return field
}

// literalChart keeps anatomical sides distinct from the shared diameter.
func literalChart(clause string) string {
	left, right := sideLeft.MatchString(clause), sideRight.MatchString(clause)
	shared := sharedChart.MatchString(clause)
	switch {
	case left && right || shared && (left || right):
		return ""
	case left:
		return chartLeft
	case right:
		return chartRight
	default:
		return chartCommon
	}
}

// literalTarget converts a named metric value into the field's wire unit.
func literalTarget(clause, field string) (float64, bool) {
	matches := literalValue.FindAllStringIndex(clause, -1)
	if len(matches) != 1 {
		return 0, false
	}
	span := matches[0]
	value, err := strconv.ParseFloat(clause[span[0]:span[1]], 64)
	if err != nil {
		return 0, false
	}
	unit := literalUnit.FindString(strings.TrimSpace(clause[span[1]:]))
	scale, metric := metricScale(unit)
	switch field {
	case "stature_m":
		return value * scale, metric
	case chartCommon, chartLeft, chartRight:
		const millimetresPerMetre = 1000
		return value * scale * millimetresPerMetre, metric
	default:
		return value, unit == ""
	}
}

// metricScale maps supported spellings to metres per unit.
func metricScale(unit string) (float64, bool) {
	switch {
	case unit == "mm" || strings.HasPrefix(unit, "milli"):
		return .001, true
	case unit == "cm" || strings.HasPrefix(unit, "centi"):
		return .01, true
	case unit == "m" || strings.HasPrefix(unit, "met"):
		return 1, true
	default:
		return 0, false
	}
}

// compareTargets checks omissions and changes outside a requested field.
func compareTargets(targets map[string]float64, slots map[string]location, changed []string) error {
	permitted := make([]string, 0, len(targets))
	for _, entry := range controls {
		want, requested := targets[entry.name]
		if !requested {
			continue
		}
		slot, found := slots[entry.name]
		if !found || slot.current == nil {
			return fmt.Errorf("cannot confirm the requested %s in the working set", entry.name)
		}
		got := *slot.current * entry.scale
		const roundingTolerance = 1e-9
		if math.Abs(got-want) > roundingTolerance {
			return fmt.Errorf("requested %s %g, proposed scene has %g", entry.name, want, got)
		}
		permitted = append(permitted, slot.path.String())
	}
	for _, path := range changed {
		if !literalChange(path, permitted) {
			return fmt.Errorf("the proposal changes %s without a matching literal request", path)
		}
	}
	return nil
}

// literalChange also recognizes an empty ancestor that gains its first key.
func literalChange(path string, allowed []string) bool {
	for _, target := range allowed {
		if path == target || strings.HasPrefix(target, path+".") {
			return true
		}
	}
	return false
}

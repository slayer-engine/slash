package camerafilm

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// Match entire requests only. A conditional or a second clause cannot
// accidentally supply a target for the wrong field.
const number = "([0-9]+(?:[.][0-9]+)?)"

// Exposure factors use the authored value from before the turn.
const exposureCommand = `(halve|double) (?:the )?exposure`

var (
	exposureMention = regexp.MustCompile(`\b` + exposureCommand + `\b`)
	exposureRequest = regexp.MustCompile(`^(?:please )?` + exposureCommand +
		`(?: for this image)?` +
		`(?: and (?:preserve the film dimensions|keep the film dimensions unchanged))?[.!]?$`)
)

var literalTargets = []struct {
	field   string
	pattern *regexp.Regexp
}{
	{"wide", regexp.MustCompile("^(?:use|give me) (?:a |an )?" + number + "[ -]degrees? field of view[.!]?$")},
	{"wide", regexp.MustCompile("^(?:set|change) (?:the )?(?:field of view|fov) to " + number + "(?: degrees?)?[.!]?$")},
	{"width", regexp.MustCompile("^set (?:the )?frame width to " + number + "(?: pixels)?[.!]?$")},
	{"height", regexp.MustCompile("^set (?:the )?frame height to " + number + "(?: pixels)?[.!]?$")},
	{"rays", regexp.MustCompile("^use " + number + " rays (?:along each pixel side|per pixel side)[.!]?$")},
	{"exposure", regexp.MustCompile("^set (?:the )?exposure to " + number + "[.!]?$")},
}

// CheckTarget compares supported literal and relative requests to the
// achieved setting. Other phrasings keep the usual meaning verdict.
func (Editor) CheckTarget(words string, before, after *setdoc.Document) error {
	words = strings.Join(strings.Fields(strings.ToLower(words)), " ")
	if exposureMention.MatchString(words) {
		return checkRelativeExposure(words, before, after)
	}
	for _, target := range literalTargets {
		match := target.pattern.FindStringSubmatch(words)
		if match == nil {
			continue
		}
		want, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			return err
		}
		return checkFieldTarget(target.field, want, before, after)
	}
	return nil
}

// checkRelativeExposure authorizes a change only for a full direct
// request. Conditional and negated mentions can leave the scene alone.
func checkRelativeExposure(words string, before, after *setdoc.Document) error {
	match := exposureRequest.FindStringSubmatch(words)
	if match == nil {
		changed, err := before.Changed(after)
		if err != nil {
			return err
		}
		if len(changed) > 0 {
			return fmt.Errorf("a relative exposure edit needs a direct request to halve or double exposure")
		}
		return nil
	}
	prior, err := before.Number(fieldPath("exposure"))
	if err != nil {
		return err
	}
	factor := 0.5
	if match[1] == "double" {
		factor = 2
	}
	return checkFieldTarget("exposure", prior*factor, before, after)
}

// checkFieldTarget compares the achieved field and all unaffected fields.
func checkFieldTarget(field string, want float64, before, after *setdoc.Document) error {
	path := fieldPath(field)
	got, err := after.Number(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("requested %s %g; proposed scene has %g", field, want, got)
	}
	changes, err := before.Changed(after)
	if err != nil {
		return err
	}
	for _, changed := range changes {
		if changed != path.String() {
			return fmt.Errorf("requested %s alone; proposed scene changes %s", field, changed)
		}
	}
	return nil
}

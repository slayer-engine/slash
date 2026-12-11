package main

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/slayer-engine/slayer/door/dispatch"
)

const gadgetViewWords = "assembled|exploded|cutaway"

var (
	gadgetInspection = regexp.MustCompile(`^what (parts|views|poses) does (.+) have$`)
	gadgetNamedView  = regexp.MustCompile(`^show (.+?)(?: in(?: a| an| the)?)? (` + gadgetViewWords + `)(?: view)?$`)
	gadgetViewOf     = regexp.MustCompile(`^show (?:the )?(` + gadgetViewWords + `) view of (.+)$`)
	gadgetReturnView = regexp.MustCompile(`^(?:return to|go back to|switch to|show) (?:the )?(` + gadgetViewWords + `) view$`)
	gadgetOnlyPart   = regexp.MustCompile(`^show only (.+?)(?: of (.+))?$`)
)

// gadgetWords names only a gadget-directed inspection or native view request.
type gadgetWords struct {
	action string
	target string
	part   string
}

// readGadgetWords parses the supported gadget commands into an action and target.
func readGadgetWords(line string) gadgetWords {
	line = strings.Trim(strings.ToLower(line), " \r\n\t.!?")
	line = strings.TrimPrefix(line, "please ")
	line = strings.TrimSuffix(line, " please")
	if dispatch.Mentions(line, "voxel", "voxels") {
		return gadgetWords{}
	}
	switch line {
	case "list gadgets", "what gadgets are here", "what gadgets are in this scene", "which gadgets are in this scene":
		return gadgetWords{action: "list"}
	case "what parts", "list parts":
		return gadgetWords{action: "parts"}
	}
	if found := gadgetOnlyPart.FindStringSubmatch(line); found != nil {
		return gadgetWords{action: "part", target: gadgetName(found[2]),
			part: strings.TrimPrefix(strings.TrimSpace(found[1]), "the ")}
	}
	if found := gadgetInspection.FindStringSubmatch(line); found != nil {
		return gadgetWords{action: found[1], target: gadgetName(found[2])}
	}
	if found := gadgetReturnView.FindStringSubmatch(line); found != nil {
		return gadgetWords{action: found[1]}
	}
	if found := gadgetViewOf.FindStringSubmatch(line); found != nil {
		return gadgetWords{action: found[1], target: gadgetName(found[2])}
	}
	if found := gadgetNamedView.FindStringSubmatch(line); found != nil {
		return gadgetWords{action: found[2], target: gadgetName(found[1])}
	}
	return gadgetWords{}
}

// gadgetName normalizes a gadget name for command and catalogue matching.
func gadgetName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(strings.ToLower(name)), "the ")
	split := func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }
	return strings.Join(strings.FieldsFunc(name, split), " ")
}

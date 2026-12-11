package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Keep these narrower than retrieval cues. An incidental word can use a
// schema fragment without making that branch mandatory in the answer.
type inlineAuthorFeature struct {
	name, path, example string
	words               *regexp.Regexp
}

var inlineAuthorFeatures = []inlineAuthorFeature{
	{
		name: "extruded lettering", path: "scene.set.texts",
		words: regexp.MustCompile(`(?i)\b(?:lettering|typography|extruded (?:letters?|words?|text)|(?:3[- ]?d|three[- ]dimensional) (?:letters?|words?|text)|(?:sign|label|letters?|inscription) (?:reading|spelling|that (?:reads|says)))\b`),
		// set/text_test.go, TestATextSaysWhatItLeavesOut.
		example: `{"lettering":{"words":"hi","font":"go","size":1,"depth":0.2}}`,
	},
	{
		name: "spotlight", path: "scene.world.spots",
		words: regexp.MustCompile(`(?i)\b(?:spotlights?|spot lights?)\b`),
		// set/testdata/widow.yaml, scene.world.spots.wind.
		example: `{"wind":{"at":[0,0,0],"aim":[1,0,0],"cone":12,"soft":3,"temperature":9000,"strength":9000,"source":"eye"}}`,
	},
	{
		name: "cloud deck", path: "scene.world.cloud-decks",
		words: regexp.MustCompile(`(?i)\b(?:cloud[- ](?:decks?|banks?|layers?)|(?:band|banks?|layers?) of (?:[\pL-]+ ){0,4}clouds?)\b`),
		// doc/examples/local-cloud-deck/study.yaml, scene.world.cloud-decks.cloud-bank.
		example: `{"cloud-bank":{"base":[0,0,0],"size":[260,260,60],"colour":{"srgb_linear":[0.83,0.9,1]},"coverage":0.65,"extinction":0.05,"scale":35,"seed":315,"source":"eye"}}`,
	},
	{
		name: "screen overlay", path: "scene.hud.elements",
		words: regexp.MustCompile(`(?i)\b(?:hud|screen overlay|on[- ]screen (?:overlay|caption)|lower third|title card)\b`),
		// Slayer reads the HUD theme from a separate stylesheet.
	},
}

var (
	inlineClauses       = regexp.MustCompile(`(?i)[.!?;\n]+|\b(?:but|however)\b`)
	inlineContinuation  = regexp.MustCompile(`(?i)(?:\band\b|,)\s+(add|include|introduce|place|create|with|using)\b`)
	inlineNegative      = regexp.MustCompile(`(?i)\b(?:no|without|omit|exclude|remove|avoid|skip|leave out|never|not|don['’]t|do not|rather than|instead of|except|free of|absent of)\b`)
	inlineAddOpening    = regexp.MustCompile(`(?i)^\s*(?:(?:please|also|can you|could you|would you)\s+)*(?:add|include|introduce|place|put|create|replace (?:it|them) with)\b`)
	inlineUnrelatedEdit = regexp.MustCompile(`(?i)^\s*(?:(?:please|also|can you|could you|would you)\s+)*(?:change|adjust|increase|decrease|update|shift|move|keep|preserve|leave|rename|brighten|darken|dim|reframe|crop|zoom|rotate)\b`)
	inlineComparison    = regexp.MustCompile(`(?i)\b(?:about|named|called|like|same as|as if)\s+(?:(?:a|an|the)\s+)?$`)
	inlineVerbSpot      = regexp.MustCompile(`(?i)^\s*(?:the|this|that|my|it|them|her|him)\b`)
	omissionAboutDetail = regexp.MustCompile(`(?i)\b(?:of|on|from|around|cast by)\b|['’]s\b`)
)

var inlinePositiveQualifications = strings.NewReplacer(
	"not only", "only", "no more than", "at most", "no fewer than", "at least",
)

// requestedInlineFeatures extracts the supported engine features explicitly requested in the brief.
func requestedInlineFeatures(asked request) []inlineAuthorFeature {
	words := strings.ToLower(strings.TrimSpace(asked.words))
	words = inlinePositiveQualifications.Replace(words)
	words = inlineContinuation.ReplaceAllString(words, "; ${1}")
	clauses := inlineClauses.Split(words, -1)
	var found []inlineAuthorFeature
	for _, feature := range inlineAuthorFeatures {
		for _, clause := range clauses {
			if (asked.source != nil && !inlineAddOpening.MatchString(clause)) || inlineUnrelatedEdit.MatchString(clause) {
				continue
			}
			if feature.inClause(clause) {
				found = append(found, feature)
				break
			}
		}
	}
	return found
}

// inClause matches the feature’s terms in a brief clause.
func (feature inlineAuthorFeature) inClause(clause string) bool {
	for _, hit := range feature.words.FindAllStringIndex(clause, -1) {
		before, after := clause[:hit[0]], clause[hit[1]:]
		if inlineNegative.MatchString(before) || inlineComparison.MatchString(before) {
			continue
		}
		if feature.path == "scene.world.spots" && strings.TrimSpace(before) == "" && inlineVerbSpot.MatchString(after) {
			continue
		}
		return true
	}
	return false
}

// omitted checks whether the model reported this feature among its omissions.
func (feature inlineAuthorFeature) omitted(cannot []string) bool {
	for _, omission := range cannot {
		if strings.Contains(strings.ToLower(omission), feature.path) {
			return true
		}
		if hit := feature.words.FindStringIndex(omission); hit != nil &&
			!omissionAboutDetail.MatchString(omission[:hit[0]]) &&
			!strings.HasPrefix(strings.ToLower(omission[hit[1]:]), "'s") &&
			!strings.HasPrefix(strings.ToLower(omission[hit[1]:]), "’s") {
			return true
		}
	}
	return false
}

// guidance formats the feature guidance and its optional authoring example.
func (feature inlineAuthorFeature) guidance() string {
	if feature.example == "" {
		return "Screen overlays use scene.hud.elements and require a separate theme file. " +
			"Omit the HUD from a self-contained set and name the screen overlay in cannot_express."
	}
	return fmt.Sprintf("Use a populated %s mapping for %s. Example value %s. "+
		"Adapt the example to the artist's words, position, material and light. "+
		"If the feature cannot be expressed, name %s itself in cannot_express.",
		feature.path, feature.name, feature.example, feature.name)
}

// inlineAuthorInstruction combines selected feature guidance into the engine authoring prompt.
func inlineAuthorInstruction(asked request) string {
	var guidance strings.Builder
	for _, feature := range requestedInlineFeatures(asked) {
		guidance.WriteString("\n\n")
		guidance.WriteString(feature.guidance())
	}
	return guidance.String()
}

// The ordinary set reader still validates every entry. Here an empty
// collection or an unrelated entity kind cannot fulfill a requested feature.
func checkInlineAuthorIntent(scene map[string]any, asked request, cannot []string) error {
	var missing []string
	for _, feature := range requestedInlineFeatures(asked) {
		node := scene
		for _, key := range strings.Split(feature.path, ".") {
			node, _ = node[key].(map[string]any)
		}
		if len(node) == 0 && !feature.omitted(cannot) {
			missing = append(missing, feature.guidance())
		}
	}
	if len(missing) != 0 {
		return fmt.Errorf("the set is missing requested inline features\n%s", strings.Join(missing, "\n"))
	}
	return nil
}

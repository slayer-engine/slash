package main

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode"

	yaml "gopkg.in/yaml.v3"
)

const nativeKeepInstructions = `Decide only whether each named existing candidate already fulfills its own requested subject in this brief. Other additions are already planned and will be staged separately. The existing candidates are real authored instances of the stated kind. Reply only {"keep":["exact existing instance name"]}. List a candidate if it fulfills its own requested subject. Use an empty list to decline. Do not judge other subjects or change the scene.`

type nativePlanningPrompt struct {
	Brief    string                `json:"brief"`
	Clauses  []string              `json:"clauses"`
	Schema   map[string]any        `json:"native_placement_schema"`
	Evidence []nativeModelEvidence `json:"evidence"`
}

type nativeSelectionCollision struct {
	selection   nativePlanSelection
	environment nativeEvidence
	cause       error
}

// Error reports the selection collision and its cause.
func (collision *nativeSelectionCollision) Error() string {
	return fmt.Sprintf("%v: %v", errNativeWire, collision.cause)
}

// Unwrap identifies the collision as a native response error.
func (collision *nativeSelectionCollision) Unwrap() error { return errNativeWire }

type nativeKeepPrompt struct {
	Brief       string               `json:"brief"`
	Environment string               `json:"fixed_environment"`
	Camera      string               `json:"fixed_camera"`
	Candidates  []nativeInstance     `json:"existing_candidates"`
	Additions   []nativeKeepAddition `json:"other_additions,omitempty"`
}

type nativeKeepAddition struct {
	Name string `json:"name"`
	ID   string `json:"asset"`
}

type nativeKeepRepair struct {
	prompt    nativeKeepPrompt
	selection nativePlanSelection
	names     []string
}

// nativeKeepFor proposes a repair when the brief can use an already-authored placement.
func nativeKeepFor(brief string, collision *nativeSelectionCollision) (nativeKeepRepair, bool) {
	selected, env := collision.selection, collision.environment
	if len(selected.Keep) != 0 {
		return nativeKeepRepair{}, false
	}
	repair := nativeKeepRepair{
		prompt:    nativeKeepPrompt{Brief: brief, Environment: env.ID, Camera: selected.Camera},
		selection: selected,
	}
	repair.selection.Placements = selected.Placements[:0:0]
	for _, row := range selected.Placements {
		if checkNativeInstanceName(row.Name, env.Instances, env.RecipeKeys) == nil {
			repair.selection.Placements = append(repair.selection.Placements, row)
			repair.prompt.Additions = append(repair.prompt.Additions, nativeKeepAddition{Name: row.Name, ID: row.Asset})
			continue
		}
		if len(row.Options) != 0 || row.Complexity != "" || slices.Contains(repair.names, row.Name) {
			return nativeKeepRepair{}, false
		}
		index := slices.IndexFunc(env.Instances, func(item nativeInstance) bool {
			return item.Name == row.Name && item.Kind != "" && row.Asset == "constructor/"+item.Kind
		})
		if index < 0 {
			return nativeKeepRepair{}, false
		}
		item := env.Instances[index]
		if nativeKindCount(item.Kind, env.Instances) != 1 || !nativeExplicitlyOne(brief, item.Kind) {
			return nativeKeepRepair{}, false
		}
		for _, other := range selected.Placements {
			if other.Name != row.Name && other.Asset == row.Asset {
				return nativeKeepRepair{}, false
			}
		}
		repair.names = append(repair.names, row.Name)
		repair.prompt.Candidates = append(repair.prompt.Candidates, item)
	}
	return repair, len(repair.names) != 0
}

// nativeKindCount counts retained instances of the specified kind.
func nativeKindCount(kind string, instances []nativeInstance) int {
	count := 0
	for _, item := range instances {
		if item.Kind == kind {
			count++
		}
	}
	return count
}

// nativeExplicitlyOne checks for an explicit singular request for the named kind.
func nativeExplicitlyOne(brief, kind string) bool {
	tokens := func(line string) []string {
		return strings.FieldsFunc(strings.ToLower(line), func(char rune) bool {
			return !unicode.IsLetter(char) && !unicode.IsNumber(char)
		})
	}
	subject := tokens(kind)
	if len(subject) == 0 || slices.Contains(tokens(brief), "seed") {
		return false
	}
	last := subject[len(subject)-1]
	mentions, singular := 0, false
	for _, clause := range nativeClauses.Split(brief, -1) {
		words := tokens(clause)
		for at := 0; at+len(subject) <= len(words); at++ {
			actual := words[at : at+len(subject)]
			noun := actual[len(actual)-1]
			if !slices.Equal(actual[:len(actual)-1], subject[:len(subject)-1]) ||
				(noun != last && noun != last+"s" && noun != last+"es") {
				continue
			}
			mentions++
			if noun != last {
				continue
			}
			singular = nativeSingleCount(words[max(0, at-4):at])
		}
	}
	return mentions == 1 && singular
}

// nativeSingleCount recognizes a single-item count in the words before a subject.
func nativeSingleCount(leading []string) bool {
	countAt := -1
	for i, word := range leading {
		switch word {
		case "new", "another", "extra", "additional", "second", "no", "not", "without",
			"or", "least", "most", "between", "hundred", "thousand", "half",
			"up", "to", "through", "minus", "negative":
			return false
		}
		if count, known := parseMachineCount(word); known {
			if countAt != -1 || count != 1 {
				return false
			}
			countAt = i
		}
	}
	if countAt == -1 {
		return false
	}
	for _, word := range leading[countAt+1:] {
		switch word {
		case "of", "a", "an", "the":
			return false
		}
	}
	return true
}

// format restricts the repair response to the documented keep choices.
func (repair nativeKeepRepair) format() map[string]any {
	return nativeObject(map[string]any{
		"keep": map[string]any{"type": "array", "minItems": 0, "maxItems": len(repair.names), "items": nativeString(repair.names)},
	}, "keep")
}

// apply checks a keep decision before applying it to the composition.
func (repair nativeKeepRepair) apply(answer string, check func(string) error) error {
	var decision struct {
		Keep []string `json:"keep"`
	}
	if err := jsonv2.Unmarshal([]byte(inlineEngineJSON(answer)), &decision, jsonv2.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%w in existing subject decision: %v", errNativeWire, err)
	}
	if !slices.Equal(slices.Sorted(slices.Values(decision.Keep)), slices.Sorted(slices.Values(repair.names))) {
		return fmt.Errorf("the local planner did not confirm each matching existing subject")
	}
	selected := repair.selection
	selected.Keep = decision.Keep
	// The selection holds only strings and integers, which always marshal.
	raw, _ := json.Marshal(selected)
	return check(string(raw))
}

// checkNativeKeptInstances verifies that the retained placements are present in the resulting YAML.
func checkNativeKeptInstances(kept []nativeInstance, source *yaml.Node) error {
	if len(kept) == 0 {
		return nil
	}
	var meta nativeSceneMetadata
	if err := source.Decode(&meta); err != nil {
		return err
	}
	instances := authoredNativeInstances(meta)
	for _, keep := range kept {
		if nativeKindCount(keep.Kind, instances) != 1 ||
			!slices.ContainsFunc(instances, func(item nativeInstance) bool {
				return item.Name == keep.Name && item.Kind == keep.Kind
			}) {
			return fmt.Errorf("the selected environment no longer stages the same sole %q instance %q", keep.Kind, keep.Name)
		}
	}
	return nil
}

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/set"
	"gopkg.in/yaml.v3"
)

// Species that are available through Slayer's embedded books can require a
// named scene recipe even when their ordinary English name is unambiguous.
var authorSpecies = sync.OnceValue(func() []string {
	return slices.Sorted(maps.Keys(set.SpeciesOwners()))
})

type constructorHint struct {
	Scene struct {
		Recipes map[string]any
		Set     struct{ Things map[string]map[string]any }
	}
}

// readConstructorHint reads the author-facing schema hint from a registered constructor.
func readConstructorHint(constructor set.Constructor) (constructorHint, error) {
	stanza, err := constructor.Stanza("1", nil)
	var sample constructorHint
	if err == nil {
		err = yaml.Unmarshal([]byte(stanza), &sample)
	}
	return sample, err
}

// authorRecipeHints collects constructor hints relevant to the composition brief.
func authorRecipeHints(brief string) string {
	brief = nativeSubjectWords(brief)
	const budget = 2800
	var hints strings.Builder
	for _, name := range authorSpecies() {
		words := strings.ReplaceAll(name, "-", " ")
		if !dispatch.Mentions(brief, name, words, words+"s", words+"es") {
			continue
		}
		constructor := set.ConstructorOf(name)
		sample, err := readConstructorHint(constructor)
		if err != nil || sample.Scene.Recipes[name] == nil {
			continue
		}
		// The recipes were read from a registered constructor's own
		// stanza, so they marshal; nothing a caller gives can change that.
		recipe, _ := json.Marshal(sample.Scene.Recipes)
		part := fmt.Sprintf("\nFor %s, merge %s into scene.recipes. Place each instance in scene.set.things with \"recipe\":%q, its own seed and position.", name, recipe, name)
		for _, option := range constructor.Params {
			if dispatch.Mentions(brief, option.Name) || dispatch.Mentions(brief, option.Words...) {
				location := "inside the species block"
				if option.Beside {
					location = "beside the species block in its recipe"
				}
				part += fmt.Sprintf(" The %s option goes %s. Declared range: %s. The reader checks the family.", option.Name, location, option.Range())
			}
		}
		if hints.Len()+len(part) > budget {
			break
		}
		hints.WriteString(part)
	}
	if hints.Len() == 0 {
		return ""
	}
	return "\n\nNative species recipes from Slayer's embedded registry (omit file; name family and species)." + hints.String()
}

// The taxa command's eight-pixel diagnostic scene uses quick geometry.
// Send only the placement and recipe as evidence for an artist's new scene.
func constructorPlacementHint(constructor set.Constructor) (string, []string) {
	sample, err := readConstructorHint(constructor)
	if err != nil {
		return "", nil
	}
	thing := sample.Scene.Set.Things[constructor.Kind]
	if len(thing) == 0 {
		return "", nil
	}
	delete(thing, "complexity")
	snippet := map[string]any{"set": sample.Scene.Set}
	var levels []string
	if sample.Scene.Recipes != nil {
		snippet["recipes"] = sample.Scene.Recipes
		if _, scene, err := constructor.Place("1", nil); err == nil {
			if recipe, ok := scene.Recipe(constructor.Kind); ok {
				if kind, err := recipe.Construction(); err == nil && kind != nil {
					levels = manufacture.RungsOf(*kind)
				}
			}
		}
	} else if kind, err := manufacture.KindNamed(constructor.Kind); err == nil {
		levels = manufacture.RungsOf(kind)
	}
	// The snippet was read from YAML a moment ago, so it marshals back.
	raw, _ := yaml.Marshal(snippet)
	return string(raw), levels
}

package main

import (
	"maps"
	"slices"
	"strings"
)

// discoverAuthorTopics exposes inline schema sections under their own names.
// Authored vocabulary stays first when several matching sections tie.
func discoverAuthorTopics(root, definitions map[string]any) []authorSchemaTopic {
	topics := slices.Clone(authorSchemaTopics)
	seen := make(map[string]bool, len(topics))
	for _, topic := range topics {
		seen[topic.path] = true
	}
	for _, parent := range []string{"scene", "scene.set", "scene.world"} {
		node := authorSchemaAt(root, definitions, strings.Split(parent, "."))
		if ref, ok := node["$ref"].(string); ok {
			node, _ = definitions[strings.TrimPrefix(ref, definitionPrefix)].(map[string]any)
		}
		properties, _ := node["properties"].(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(properties)) {
			path := parent + "." + key
			switch path {
			case "scene.set", "scene.world", "scene.world.imports", "scene.set.assets":
				continue
			}
			if seen[path] {
				continue
			}
			words := strings.NewReplacer("-", " ", "_", " ").Replace(key)
			cues := key
			if words != key {
				cues += "|" + words
			}
			if strings.HasSuffix(words, "s") && !strings.HasSuffix(words, "ss") {
				cues += "|" + strings.TrimSuffix(words, "s")
			}
			topics = append(topics, authorSchemaTopic{path: path, cues: cues})
		}
	}
	return topics
}

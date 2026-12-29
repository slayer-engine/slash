package main

import (
	"strings"
	"testing"
)

// TestRenderInstructionSeparatesWorldAndManufacturedGeometry
//
//	tests: instructionFor
//	behaviour: the rules name where inline and manufactured geometry go and keep them apart
//	added: 2026-12-09
func TestRenderInstructionSeparatesWorldAndManufacturedGeometry(t *testing.T) {
	instruction := instructionFor([]byte("schema"), []string{"some-kind"}, "golden")
	for _, phrase := range []string{
		"scene.set, scene.terrain and scene.world are siblings",
		"scene.world.boxes", "scene.world.spheres", "scene.world.materials",
		"scene.set.things", "middle, size, material and source",
	} {
		if !strings.Contains(instruction, phrase) {
			t.Errorf("prompt lacks %q", phrase)
		}
	}
	if strings.Contains(instruction, "Use inline geometry or listed procedural kinds under scene.set.things") {
		t.Error("the prompt puts inline and manufactured geometry in the same place")
	}
}

// TestPlinthExamplePassesTheIsolatedSetReader
//
//	tests: rashSession.check
//	behaviour: the plinth example in the instruction is a reply the reader accepts
//	added: 2026-12-09
func TestPlinthExamplePassesTheIsolatedSetReader(t *testing.T) {
	chat, _, _, _ := opened(t)
	chat.target.service = rashAnthropic
	if _, _, err := chat.check(plinthExample, request{}); err != nil {
		t.Fatal(err)
	}
}

// TestPlinthExampleRejectsSetOrTerrainNestedInWorld
//
//	tests: rashSession.check
//	behaviour: the example with set or terrain moved into world is refused by name
//	added: 2026-12-09
//	anti-test of: TestPlinthExamplePassesTheIsolatedSetReader
func TestPlinthExampleRejectsSetOrTerrainNestedInWorld(t *testing.T) {
	chat, _, _, _ := opened(t)
	for _, field := range []string{"set", "terrain"} {
		answer, found := exactAuthorAnswer(plinthExample)
		if !found {
			t.Fatal("the worked example is not one complete reply")
		}
		scene := answer.Set["scene"].(map[string]any)
		world := scene["world"].(map[string]any)
		value := scene[field]
		if value == nil {
			value = map[string]any{}
		}
		world[field] = value
		delete(scene, field)
		_, _, err := chat.check(answerJSON(t, answer.Set, answer.Cannot), request{})
		if err == nil || !strings.Contains(err.Error(), "additional properties '"+field+"' not allowed") {
			t.Errorf("nested scene.world.%s produced %v", field, err)
		}
	}
}

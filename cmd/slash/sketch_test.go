package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/scene/thing"
	"github.com/slayer-engine/slayer/set"
)

// TestSketchOfListsThePartsAKindMakes
//
//	tests: sketchOf
//	behaviour: a kind named without a recipe gives the seed line, the header and its parts
//	added: 2026-12-11
func TestSketchOfListsThePartsAKindMakes(t *testing.T) {
	lines, err := sketchOf(set.Set{}, "boulder", "7")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 3 || lines[0] != "# makes, from seed 7" ||
		lines[1] != sketchHeader {
		t.Fatalf("sketch lines are %q", lines)
	}
	if !strings.HasPrefix(lines[2], "# ") || !strings.Contains(lines[2], " x") {
		t.Errorf("first part line is %q", lines[2])
	}
}

// TestSketchOfRefusesAnUnknownKindAndABadSeed
//
//	tests: sketchOf
//	behaviour: a kind the manufactory lacks and a seed that is no number are each refused
//	added: 2026-12-11
//	anti-test of: TestSketchOfListsThePartsAKindMakes
func TestSketchOfRefusesAnUnknownKindAndABadSeed(t *testing.T) {
	if lines, err := sketchOf(set.Set{}, "no-such-kind", "7"); err == nil ||
		lines != nil {
		t.Errorf("an unknown kind gave %q, %v", lines, err)
	}
	if lines, err := sketchOf(set.Set{}, "boulder", "seven"); err == nil ||
		lines != nil {
		t.Errorf("a bad seed gave %q, %v", lines, err)
	}
}

// TestPartsOfJoinsThingsThatShareAShapeAndMaterial
//
//	tests: partsOf, boundsOf, shapeName, materialName, joined
//	behaviour: things with no shape and no material count as one part named none
//	added: 2026-12-11
func TestPartsOfJoinsThingsThatShareAShapeAndMaterial(t *testing.T) {
	parts := partsOf([]thing.Thing{{}, {}})
	if len(parts) != 1 || parts[0].count != 2 ||
		parts[0].shape != noShapeName || parts[0].material != noMaterialName {
		t.Fatalf("parts are %+v", parts)
	}
}

// TestPartsOfKeepsDifferentMaterialsApart
//
//	tests: partsOf, materialName
//	behaviour: things of different material names make separate parts of one each
//	added: 2026-12-11
//	anti-test of: TestPartsOfJoinsThingsThatShareAShapeAndMaterial
func TestPartsOfKeepsDifferentMaterialsApart(t *testing.T) {
	parts := partsOf([]thing.Thing{
		{Material: &thing.Material{Name: "brass"}},
		{Material: &thing.Material{Name: "glass"}}})
	if len(parts) != 2 || parts[0].count != 1 || parts[1].count != 1 ||
		parts[0].material != "brass" || parts[1].material != "glass" {
		t.Fatalf("parts are %+v", parts)
	}
}

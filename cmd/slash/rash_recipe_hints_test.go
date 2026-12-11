package main

import (
	"strings"
	"testing"
)

func TestLocalAuthorUsesTheEmbeddedSpeciesRecipes(t *testing.T) {
	help := authorRecipeHints("Show an orca in a spy-hop pose beside a valley oak in autumn.")
	wants(t, help, `"species":"orca"`, `"species":"valley-oak"`, `"family":"whale"`, `"family":"seasonal"`, `"recipe":"orca"`, `"recipe":"valley-oak"`,
		"pose option goes inside", "season option goes beside")
	if strings.Contains(help, "complexity: quick") || strings.Contains(help, "giant-sequoia") || authorRecipeHints("a stainless-steel bowl") != "" {
		t.Fatal(help)
	}
}

func TestNativeEvidenceSeparatesGeometryFromThePreviewFilm(t *testing.T) {
	rows := nativePromptEvidence([]nativeEvidence{{ID: "constructor/spruce", Name: "spruce", Kind: nativeConstructor}}, true)
	if len(rows) != 1 || len(rows[0].Detail) == 0 || rows[0].Detail[len(rows[0].Detail)-1] != "demo" {
		t.Fatalf("missing detailed foliage option: %+v", rows)
	}
	if !strings.Contains(rows[0].Example, "things:") || strings.Contains(rows[0].Example, "quick") || strings.Contains(rows[0].Example, "film:") {
		t.Fatal(rows[0].Example)
	}
}

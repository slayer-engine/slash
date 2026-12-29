package main

import (
	"strings"
	"testing"
)

// TestOriginalTurbineKeepsTheArtistsStageCountAndFinish
//
//	tests: wantsTurbineDesign, readTurbineChoice
//	behaviour: an original turbine request keeps its stage count and finish and leaves existing machines
//	added: 2026-12-09
func TestOriginalTurbineKeepsTheArtistsStageCountAndFinish(t *testing.T) {
	brief := "design a new two-stage turbine with copper blades"
	if !wantsTurbineDesign(brief) || wantsTurbineDesign("open the existing LM2500 turbine") ||
		wantsTurbineDesign("show the turbine hall in a new nuclear power station") {
		t.Fatal("mixed up original exhibits and existing machines")
	}
	choice := `{"rotor_blades":[11,17],"stator_vanes":[8,12],"finish":"copper","row_spacing_mm":165}`
	if _, _, err := readTurbineChoice(choice, brief); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(choice, "11,17", "11", 1), strings.Replace(choice, "copper", "steel", 1)} {
		if _, _, err := readTurbineChoice(bad, brief); err == nil {
			t.Fatalf("accepted a different design than requested: %s", bad)
		}
	}
}

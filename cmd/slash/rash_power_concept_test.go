package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

const fictionalPowerTestPlan = `{"domes":2,"cooling_towers":2,"palette":"sandstone","light":"dusk"}`

func TestFictionalPowerRequestKeepsAuthoredExhibitsSeparate(t *testing.T) {
	for _, words := range []string{"design a new nuclear power plant", "Can you design an original nuclear power station?", "sketch a new nuclear power plant at dusk"} {
		if !wantsFictionalPowerStation(words) {
			t.Errorf("unrecognized fictional exterior request: %s", words)
		}
	}
	for _, words := range []string{"show me a nuclear power station", "show me a turbine-generator exhibit", "design a nuclear reactor", "design a new nuclear power plant near my home"} {
		if wantsFictionalPowerStation(words) {
			t.Errorf("wrongly picked the generic exterior for %s", words)
		}
	}
}

func TestFictionalPowerSceneContainsActualExteriorGeometry(t *testing.T) {
	plan, err := readFictionalPowerPlan(fictionalPowerTestPlan)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := compileFictionalPower(plan)
	if err != nil {
		t.Fatal(err)
	}
	read, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		t.Fatal(err)
	}
	world, _ := read.World()
	domes, towers, halls := 0, 0, 0
	for _, sphere := range world.Spheres() {
		if strings.HasSuffix(sphere.Name(), "-dome") {
			domes++
		}
	}
	for _, box := range world.Boxes() {
		if strings.HasSuffix(box.Name(), "-rim") && strings.HasPrefix(box.Name(), "cooling-") {
			towers++
		}
		if box.Name() == "turbine-hall" {
			halls++
		}
	}
	if domes != 2 || towers != 2 || halls != 1 || len(world.Lamps()) != 2 || len(read.Things()) != 0 {
		t.Fatalf("wrong exterior counts: %d domes, %d towers, %d halls, %d lights", domes, towers, halls, len(world.Lamps()))
	}
}

func TestFictionalPowerRejectsMalformedAndNonvisualChoices(t *testing.T) {
	for _, each := range []string{
		strings.Replace(fictionalPowerTestPlan, `"domes":2`, `"domes":8`, 1),
		strings.Replace(fictionalPowerTestPlan, `"cooling_towers":2`, `"cooling_towers":0`, 1),
		strings.Replace(fictionalPowerTestPlan, `"domes":2`, `"domes":2.0`, 1),
		strings.Replace(fictionalPowerTestPlan, `"domes":2`, `"domes":2,"domes":3`, 1),
		strings.Replace(fictionalPowerTestPlan, `"palette":"sandstone"`, `"palette":"arbitrary"`, 1),
		strings.Replace(fictionalPowerTestPlan, `"light":"dusk"`, `"light":"dusk","file":"asset.yaml"`, 1),
		fictionalPowerTestPlan + `{}`,
	} {
		if _, err := readFictionalPowerPlan(each); err == nil {
			t.Errorf("accepted %s", each)
		}
	}
}

func TestFictionalPowerSketchUsesLocalBoundedPlanAndPreviewsNativeSet(t *testing.T) {
	chat, model, drawer, messages := opened(t)
	const words = "design a new nuclear power plant"
	model.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, words).Return(`{"domes":7}`, nil)
	model.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, prompt string) (string, error) {
			wants(t, prompt, words, "domes must be")
			return fictionalPowerTestPlan, nil
		})
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	var stdout bytes.Buffer
	if err := chat.sketchPowerConcept(t.Context(), request{words: words}, &stdout); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(stdout.String())
	if !filepath.IsAbs(path) {
		t.Fatalf("sketch did not return an absolute scene path: %q", path)
	}
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 || files[0].Name() != setFileName {
		t.Fatalf("the new sketch needs outside files: %v, %v", files, err)
	}
	wants(t, messages.String(), "Fictional exterior concept", "2 domed buildings", "2 stylized cooling towers", "1 turbine hall")
}

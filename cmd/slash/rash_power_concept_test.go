package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

const fictionalPowerTestPlan = `{"domes":2,"cooling_towers":2,"palette":"sandstone","light":"dusk"}`

// TestARemoteProviderIsRefusedTheFictionalExterior
//
//	tests: shell.sketchFictionalPowerStation
//	behaviour: a remote provider asking for a new power station is told it needs the local model
//	added: 2026-12-11
//	anti-test of: TestFictionalPowerRequestKeepsAuthoredExhibitsSeparate
func TestARemoteProviderIsRefusedTheFictionalExterior(t *testing.T) {
	// A route that took only the words, ignoring the provider, passes the
	// request test and fails here.
	found, err := (&shell{}).sketchFictionalPowerStation(t.Context(), interp.HandlerContext{}, rashAnthropic,
		request{words: "design a new nuclear power plant"})
	if !found || err == nil || !strings.Contains(err.Error(), "uses the local model") {
		t.Fatalf("got %v, %v", found, err)
	}
	if found, err := (&shell{}).sketchFictionalPowerStation(t.Context(), interp.HandlerContext{}, rashLocal,
		request{words: "show me a nuclear power station"}); found || err != nil {
		t.Fatalf("an authored exhibit was taken: %v, %v", found, err)
	}
}

// TestFictionalPowerRequestKeepsAuthoredExhibitsSeparate
//
//	tests: wantsFictionalPowerStation
//	behaviour: new design asks are taken, and shows, reactors and nearby sites are left alone
//	added: 2026-12-11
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

// TestAnExteriorThatDoesNotMatchItsPlanOrReadIsRefused
//
//	tests: verifyFictionalPower, compileFictionalPower
//	behaviour: unreadable text, other dome or tower counts and an invalid plan are each refused
//	added: 2026-12-11
//	anti-test of: TestFictionalPowerSceneContainsActualExteriorGeometry
func TestAnExteriorThatDoesNotMatchItsPlanOrReadIsRefused(t *testing.T) {
	// A verifier that trusted the plan passes the geometry test and fails here.
	plan, err := readFictionalPowerPlan(fictionalPowerTestPlan)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := compileFictionalPower(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyFictionalPower([]byte("scene: ["), plan); err == nil {
		t.Error("unreadable text was verified")
	}
	moreDomes := plan
	moreDomes.Domes = 3
	if err := verifyFictionalPower(raw, moreDomes); err == nil || !strings.Contains(err.Error(), "requested domes") {
		t.Errorf("other domes gave %v", err)
	}
	oneTower := plan
	oneTower.CoolingTowers = 1
	if err := verifyFictionalPower(raw, oneTower); err == nil || !strings.Contains(err.Error(), "towers and hall") {
		t.Errorf("other towers gave %v", err)
	}
	noon := plan
	noon.Light = "noon"
	if _, err := compileFictionalPower(noon); err == nil || !strings.Contains(err.Error(), "daylight or dusk") {
		t.Errorf("an invalid plan compiled: %v", err)
	}
}

// TestFictionalPowerSceneContainsActualExteriorGeometry
//
//	tests: compileFictionalPower, verifyFictionalPower
//	behaviour: a plan compiles to the domes, cooling towers, hall and two lamps it asked for
//	added: 2026-12-11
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

// TestAFencedOrDaylightPlanIsAcceptedAsAskedFor
//
//	tests: readFictionalPowerPlan
//	behaviour: a plan inside a code fence, or lit by daylight, is read as written
//	added: 2026-12-11
//	anti-test of: TestFictionalPowerRejectsMalformedAndNonvisualChoices
func TestAFencedOrDaylightPlanIsAcceptedAsAskedFor(t *testing.T) {
	// A reader that refused every plan passes the refusal test and fails here.
	fenced := "```json\n" + strings.Replace(fictionalPowerTestPlan, "dusk", "daylight", 1) + "\n```"
	plan, err := readFictionalPowerPlan(fenced)
	if err != nil || plan.Light != "daylight" || plan.Domes != 2 {
		t.Fatalf("got %+v, %v", plan, err)
	}
}

// TestFictionalPowerRejectsMalformedAndNonvisualChoices
//
//	tests: readFictionalPowerPlan, fictionalPowerPlan.check
//	behaviour: bad counts, palettes, lights, extra members, repeats and oversize replies are refused
//	added: 2026-12-11
func TestFictionalPowerRejectsMalformedAndNonvisualChoices(t *testing.T) {
	for _, each := range []string{
		strings.Replace(fictionalPowerTestPlan, `"light":"dusk"`, `"light":"noon"`, 1),
		strings.Repeat(" ", 1100) + fictionalPowerTestPlan,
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

// TestThePowerSketchGivesBackARemoteTargetAModelFailureThreeRefusalsAndEachWrite
//
//	tests: rashSession.sketchPowerConcept
//	behaviour: a remote target, a model failure, three bad plans, a bad renders folder and closed output stop it
//	added: 2026-12-11
//	anti-test of: TestFictionalPowerSketchUsesLocalBoundedPlanAndPreviewsNativeSet
func TestThePowerSketchGivesBackARemoteTargetAModelFailureThreeRefusalsAndEachWrite(t *testing.T) {
	// A sketch that went on past any of these passes the preview test and
	// fails here.
	const words = "design a new nuclear power plant"
	remote, _, _, _ := opened(t)
	remote.target = rashTarget{service: rashAnthropic}
	if err := remote.sketchPowerConcept(t.Context(), request{words: words}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "uses the local model") {
		t.Errorf("a remote target gave %v", err)
	}
	down, downModel, _, _ := opened(t)
	downModel.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, words).Return("", errors.New("model down"))
	if err := down.sketchPowerConcept(t.Context(), request{words: words}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "model down") {
		t.Errorf("a model failure gave %v", err)
	}
	refused, refusedModel, _, out := opened(t)
	refusedModel.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, gomock.Any()).Return(`{"domes":7}`, nil).Times(rashAttempts)
	if err := refused.sketchPowerConcept(t.Context(), request{words: words}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "could not choose valid exterior parameters") {
		t.Errorf("bad plans gave %v", err)
	}
	wants(t, out.String(), "Exterior design 1 refused")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	unwritable, unwritableModel, _, _ := opened(t)
	unwritable.renders = file
	unwritableModel.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, words).Return(fictionalPowerTestPlan, nil)
	if err := unwritable.sketchPowerConcept(t.Context(), request{words: words}, &bytes.Buffer{}); err == nil {
		t.Error("a renders folder under a file was accepted")
	}
	closed, closedModel, _, _ := opened(t)
	closedModel.EXPECT().Complete(gomock.Any(), fictionalPowerInstruction, words).Return(fictionalPowerTestPlan, nil)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	if err := closed.sketchPowerConcept(t.Context(), request{words: words}, writer); err == nil {
		t.Error("a closed output was accepted")
	}
}

// TestFictionalPowerSketchUsesLocalBoundedPlanAndPreviewsNativeSet
//
//	tests: rashSession.sketchPowerConcept
//	behaviour: a bad first plan is corrected from its refusal, then saved as one file and previewed
//	added: 2026-12-11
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

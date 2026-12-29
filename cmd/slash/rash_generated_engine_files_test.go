package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The points and sizes the engine scene tests use.
const (
	// engineTestLarge is a finite point far outside any real study.
	engineTestLarge = 1e12 // chosen: finite, so only a NaN or infinity is refused
	// engineTestShort and engineTestLong are two engine lengths.
	engineTestShort = 2 // chosen: the shortest inline engine
	engineTestLong  = 8 // chosen: a long engine that needs a wider shot
)

// engineDesign is an inline engine design of cylinders cylinders.
func engineDesign(cylinders int) inlineEngineDesign {
	return inlineEngineDesign{Cylinders: cylinders, Bore: 80, Stroke: 90,
		Rod: 150, Pitch: 100}
}

// TestGeneratedEngineSceneAimsTheStudioCamera
//
//	tests: generatedEngineScene
//	behaviour: a finite camera and aim, a title and a placement make a studio that names them
//	added: 2026-12-11
func TestGeneratedEngineSceneAimsTheStudioCamera(t *testing.T) {
	scene, err := generatedEngineScene("A test title", "test-placement",
		[3]float64{1, 2, 3}, [3]float64{4, 5, 6})
	if err != nil {
		t.Fatal(err)
	}
	wants(t, string(scene), `name: "A test title"`, "at: [1, 2, 3]",
		"look_at: [4, 5, 6]", `"test-placement"`, generatedMechanismFile)
}

// TestGeneratedEngineSceneRefusesAStudioWithNoSubject
//
//	tests: generatedEngineScene
//	behaviour: a blank title, a blank placement or a camera on its own aim give no scene
//	added: 2026-12-11
//	anti-test of: TestGeneratedEngineSceneAimsTheStudioCamera
func TestGeneratedEngineSceneRefusesAStudioWithNoSubject(t *testing.T) {
	// A builder that never refuses passes the positive and fails this.
	here, there := [3]float64{1, 2, 3}, [3]float64{4, 5, 6}
	for name, call := range map[string]func() ([]byte, error){
		"blank title": func() ([]byte, error) {
			return generatedEngineScene(" ", "p", here, there)
		},
		"blank placement": func() ([]byte, error) {
			return generatedEngineScene("t", "", here, there)
		},
		"camera on its aim": func() ([]byte, error) {
			return generatedEngineScene("t", "p", here, here)
		},
	} {
		if scene, err := call(); err == nil || scene != nil {
			t.Errorf("%s: %v, %d bytes", name, err, len(scene))
		}
	}
}

// TestGeneratedEngineSceneTakesLargeFinitePoints
//
//	tests: generatedEngineScene
//	behaviour: a very large but finite camera point is still a scene
//	added: 2026-12-11
func TestGeneratedEngineSceneTakesLargeFinitePoints(t *testing.T) {
	scene, err := generatedEngineScene("t", "p",
		[3]float64{engineTestLarge, 0, 0}, [3]float64{})
	if err != nil || len(scene) == 0 {
		t.Fatalf("%v, %d bytes", err, len(scene))
	}
}

// TestGeneratedEngineSceneRefusesPointsThatAreNotFinite
//
//	tests: generatedEngineScene
//	behaviour: a NaN or an infinity in the camera or the aim gives no scene
//	added: 2026-12-11
//	anti-test of: TestGeneratedEngineSceneTakesLargeFinitePoints
func TestGeneratedEngineSceneRefusesPointsThatAreNotFinite(t *testing.T) {
	// A builder that never looks at the numbers passes the positive and
	// fails this.
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, camera := range []bool{true, false} {
			point := [3]float64{0, bad, 0}
			other := [3]float64{1, 1, 1}
			from, to := point, other
			if !camera {
				from, to = other, point
			}
			if scene, err := generatedEngineScene("t", "p", from,
				to); err == nil || scene != nil {
				t.Errorf("%v: %v, %d bytes", bad, err, len(scene))
			}
		}
	}
}

// TestInlineEngineSceneNamesTheStudyAndItsRecipe
//
//	tests: inlineEngineScene
//	behaviour: an inline engine design gets a studio that names the study and the inline recipe
//	added: 2026-12-11
func TestInlineEngineSceneNamesTheStudyAndItsRecipe(t *testing.T) {
	scene, err := inlineEngineScene(engineDesign(engineTestShort))
	if err != nil {
		t.Fatal(err)
	}
	wants(t, string(scene), "Generated inline piston engine study",
		`"inline-engine"`)
}

// TestInlineEngineSceneStepsBackForALongerEngine
//
//	tests: inlineEngineScene
//	behaviour: a longer engine gives a different camera from a shorter one
//	added: 2026-12-11
//	anti-test of: TestInlineEngineSceneNamesTheStudyAndItsRecipe
func TestInlineEngineSceneStepsBackForALongerEngine(t *testing.T) {
	// A scene with one fixed camera passes the positive and fails this.
	short, err := inlineEngineScene(engineDesign(engineTestShort))
	if err != nil {
		t.Fatal(err)
	}
	long, err := inlineEngineScene(engineDesign(engineTestLong))
	if err != nil {
		t.Fatal(err)
	}
	if string(short) == string(long) {
		t.Error("a short and a long engine were framed alike")
	}
}

// savedStudy is a delta study's mechanism and scene.
func savedStudy(t *testing.T) (mechanism, scene []byte) {
	t.Helper()
	const sides = 4 // chosen: inside the supported range of three to twelve
	mechanism, scene, err := buildDelticStudy(sides)
	if err != nil {
		t.Fatal(err)
	}
	return mechanism, scene
}

// TestSaveEnginePacketWritesTheFourFilesAndChecksTheSet
//
//	tests: saveEnginePacket, saveGeneratedEngine
//	behaviour: a good study is saved as four files in a new folder and the set path is given
//	added: 2026-12-11
func TestSaveEnginePacketWritesTheFourFilesAndChecksTheSet(t *testing.T) {
	mechanism, scene := savedStudy(t)
	path, err := saveEnginePacket(t.TempDir(), mechanism, scene,
		"choice.json", []byte("{}"), []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{generatedMechanismFile, "engine.set.yaml",
		"choice.json", "engine-provenance.json"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Errorf("not saved: %v", err)
		}
	}
}

// TestSaveEnginePacketRemovesTheFolderItCouldNotFill
//
//	tests: saveEnginePacket
//	behaviour: a file that cannot be written gives an error and leaves no folder behind
//	added: 2026-12-11
//	anti-test of: TestSaveEnginePacketWritesTheFourFilesAndChecksTheSet
func TestSaveEnginePacketRemovesTheFolderItCouldNotFill(t *testing.T) {
	// A saver that leaves its half-made folder passes the positive and
	// fails this.
	mechanism, scene := savedStudy(t)
	renders := t.TempDir()
	_, err := saveEnginePacket(renders, mechanism, scene,
		filepath.Join("no", "such", "folder.json"), nil, nil)
	if err == nil {
		t.Fatal("a file in a folder that is not there was written")
	}
	left, _ := os.ReadDir(filepath.Join(renders, stillsName))
	if len(left) != 0 {
		t.Errorf("left %d entries", len(left))
	}
}

// TestSaveEnginePacketRefusesARelativeRendersPath
//
//	tests: saveEnginePacket
//	behaviour: a renders path that is not absolute is refused before any file is written
//	added: 2026-12-11
func TestSaveEnginePacketRefusesARelativeRendersPath(t *testing.T) {
	mechanism, scene := savedStudy(t)
	path, err := saveEnginePacket("relative", mechanism, scene, "c.json",
		nil, nil)
	if err == nil || path != "" {
		t.Errorf("%q, %v", path, err)
	}
}

// TestSaveEnginePacketRefusesASetTheReaderRefuses
//
//	tests: saveEnginePacket
//	behaviour: a scene the set reader will not read is refused and its folder is removed
//	added: 2026-12-11
//	anti-test of: TestSaveEnginePacketRefusesARelativeRendersPath
func TestSaveEnginePacketRefusesASetTheReaderRefuses(t *testing.T) {
	// A saver that checks only the renders path passes the positive and
	// fails this.
	mechanism, _ := savedStudy(t)
	renders := t.TempDir()
	_, err := saveEnginePacket(renders, mechanism, []byte("not: [a set"),
		"c.json", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "check the generated engine set") {
		t.Fatalf("got %v", err)
	}
	left, _ := os.ReadDir(filepath.Join(renders, stillsName))
	if len(left) != 0 {
		t.Errorf("left %d entries", len(left))
	}
}

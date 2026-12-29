package edits

import (
	"strings"
	"testing"
)

const cameraSource = `scene:
  cameras:
    high: {height: 8}
    low: {height: 2}
    offside: {height: 5}
  film: {wide: 44, exposure: 1}
`

const cameraPromoted = `scene:
  cameras:
    low: {height: 2}
    high: {height: 8}
    offside: {height: 5}
  film: {wide: 44, exposure: 1}
`

// cameraLastPromoted is cameraSource with its last camera made first.
const cameraLastPromoted = `scene:
  cameras:
    offside: {height: 5}
    high: {height: 8}
    low: {height: 2}
  film: {wide: 44, exposure: 1}
`

// The sources that checkCameraSelection cannot promote a camera in.
const (
	// cameraBroken is text that is not YAML.
	cameraBroken = "a: [\n"
	// cameraWithoutScene has no scene member.
	cameraWithoutScene = "film: {wide: 44}\n"
	// cameraSceneList has a scene that is a list.
	cameraSceneList = "scene: []\n"
	// cameraList has cameras that are a list and not a mapping.
	cameraList = "scene:\n  cameras: [low, high]\n"
	// cameraTwice names one camera twice.
	cameraTwice = "scene:\n  cameras:\n    low: {height: 2}\n" +
		"    low: {height: 3}\n"
)

// TestCameraSelectionAcceptsOnlyTheRequestedPromotion
//
//	tests: checkCameraSelection
//	behaviour: moving the named camera to the front and changing nothing else is accepted
//	added: 2026-12-09
func TestCameraSelectionAcceptsOnlyTheRequestedPromotion(t *testing.T) {
	if err := checkCameraSelection([]byte(cameraSource), []byte(cameraPromoted), "low"); err != nil {
		t.Fatal(err)
	}
}

// TestCameraSelectionRefusesEveryChangeBeyondThePromotion
//
//	tests: checkCameraSelection
//	behaviour: no move, an edited value or a reordered other camera is refused, and so is an unknown name
//	added: 2026-12-11
//	anti-test of: TestCameraSelectionAcceptsOnlyTheRequestedPromotion
func TestCameraSelectionRefusesEveryChangeBeyondThePromotion(t *testing.T) {
	for _, example := range []string{
		cameraSource,
		strings.Replace(cameraPromoted, "height: 2", "height: 3", 1),
		strings.Replace(cameraPromoted, "wide: 44, exposure: 1", "exposure: 1, wide: 44", 1),
		strings.Replace(cameraPromoted, "wide: 44", "wide: 48", 1),
		strings.Replace(cameraPromoted, "    high: {height: 8}\n    offside: {height: 5}", "    offside: {height: 5}\n    high: {height: 8}", 1),
	} {
		if err := checkCameraSelection([]byte(cameraSource), []byte(example), "low"); err == nil {
			t.Errorf("accepted changes beyond the required camera promotion: %s", example)
		}
	}
	if err := checkCameraSelection([]byte(cameraSource), []byte(cameraPromoted), "not-authored"); err == nil {
		t.Fatal("accepted a camera that has no authored geometry")
	}
}

// TestCameraSelectionMovesTheLastCameraToFirst
//
//	tests: checkCameraSelection
//	behaviour: the last of three cameras may be moved to the front, the others keeping their order
//	added: 2026-12-11
func TestCameraSelectionMovesTheLastCameraToFirst(t *testing.T) {
	err := checkCameraSelection([]byte(cameraSource), []byte(cameraLastPromoted), "offside")
	if err != nil {
		t.Fatal(err)
	}
}

// TestCameraSelectionRefusesASourceItCannotPromoteIn
//
//	tests: checkCameraSelection
//	behaviour: text that is not a scene with named cameras, or a camera already first, is refused with its reason
//	added: 2026-12-11
//	anti-test of: TestCameraSelectionMovesTheLastCameraToFirst
func TestCameraSelectionRefusesASourceItCannotPromoteIn(t *testing.T) {
	for _, one := range []struct{ name, before, after, camera, want string }{
		{"empty source", "", cameraPromoted, "low", "one scene document"},
		{"empty result", cameraSource, "", "low", "one scene document"},
		{"source not YAML", cameraBroken, cameraPromoted, "low", "yaml:"},
		{"result not YAML", cameraSource, cameraBroken, "low", "yaml:"},
		{"no scene", cameraWithoutScene, cameraPromoted, "low", "no authored cameras"},
		{"scene a list", cameraSceneList, cameraPromoted, "low", "no authored cameras"},
		{"cameras a list", cameraList, cameraPromoted, "low", "no authored cameras"},
		{"a camera twice", cameraTwice, cameraPromoted, "low", "ambiguous"},
		{"already first", cameraSource, cameraSource, "high", "already first"},
	} {
		err := checkCameraSelection([]byte(one.before), []byte(one.after), one.camera)
		if err == nil || !strings.Contains(err.Error(), one.want) {
			t.Errorf("%s: got %v, want a refusal saying %q", one.name, err, one.want)
		}
	}
}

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

func TestCameraSelectionAcceptsOnlyTheRequestedPromotion(t *testing.T) {
	if err := checkCameraSelection([]byte(cameraSource), []byte(cameraPromoted), "low"); err != nil {
		t.Fatal(err)
	}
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

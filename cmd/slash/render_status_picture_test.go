package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRenderStatusUsesRecordedStillPath
//
//	tests: printRenderPictures, recordedRenderPictures
//	behaviour: a succeeded job prints its recorded still with a black warning, and no other job's
//	added: 2026-12-09
func TestRenderStatusUsesRecordedStillPath(t *testing.T) {
	folder := t.TempDir()
	imagePath := filepath.Join(folder, "final.png")
	writeStatusPicture(t, imagePath, image.NewNRGBA(image.Rect(0, 0, 4, 3)))
	receipt := renderReceipt{Sequence: 206, State: "succeeded"}
	receipt.Request.Key = renderJobKey(folder)
	receipt.Request.Args = []string{"draw", filepath.Join(folder, renderSnapshotFile), "--fresh"}
	raw, err := json.Marshal(map[string]any{
		"job": receipt, "outputs": []string{
			imagePath, filepath.Join(folder, "final.pfm"), filepath.Join(filepath.Dir(folder), "unrelated.png"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, renderReceiptFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	printRenderPictures(&out, receipt)
	if !strings.Contains(out.String(), "Picture "+imagePath+"\n") ||
		!strings.Contains(out.String(), "zero visible RGB") ||
		strings.Contains(out.String(), "unrelated") || strings.Contains(out.String(), ".pfm") {
		t.Fatalf("unexpected status %q", out.String())
	}
	out.Reset()
	receipt.Sequence++
	printRenderPictures(&out, receipt)
	if out.Len() != 0 {
		t.Fatalf("different job reused the recorded picture: %q", out.String())
	}
}

// TestRenderStatusOnlyWarnsForZeroVisibleRGB
//
//	tests: pictureHasNoVisibleRGB
//	behaviour: the black warning needs every pixel black or invisible, at a preview size
//	added: 2026-12-09
func TestRenderStatusOnlyWarnsForZeroVisibleRGB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.png")
	dark := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	dark.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 0})
	dark.SetNRGBA(11, 7, color.NRGBA{A: 255})
	writeStatusPicture(t, path, dark)
	if !pictureHasNoVisibleRGB(path) {
		t.Fatal("opaque black and invisible colour should give the warning")
	}
	dark.SetNRGBA(11, 7, color.NRGBA{B: 1, A: 255})
	writeStatusPicture(t, path, dark)
	if pictureHasNoVisibleRGB(path) {
		t.Fatal("one visible blue value must clear the warning")
	}
	writeStatusPicture(t, path, image.NewNRGBA(image.Rect(0, 0, previewBox+1, 1)))
	if pictureHasNoVisibleRGB(path) {
		t.Fatal("an image outside the preview limits should not be measured")
	}
}

func writeStatusPicture(t *testing.T, path string, picture image.Image) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(file, picture)
	closeErr := file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}

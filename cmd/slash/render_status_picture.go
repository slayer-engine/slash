package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	statusReceiptBytes = 64 << 10
	statusPictureBytes = 2 << 20
)

// printRenderPictures prints published image paths for a successful render receipt.
func printRenderPictures(out io.Writer, receipt renderReceipt) {
	if receipt.State != "succeeded" {
		return
	}
	for _, path := range recordedRenderPictures(receipt) {
		fmt.Fprintln(out, "Picture", safeRashText(path, false))
		if pictureHasNoVisibleRGB(path) {
			fmt.Fprintln(out, "Warning. The picture has zero visible RGB in every pixel.")
		}
	}
}

// recordedRenderPictures uses the same source directory and identity that
// Slash wrote when submitting. Relocated job files may have no --out flag.
func recordedRenderPictures(receipt renderReceipt) []string {
	args := receipt.Request.Args
	if len(args) < 2 || args[0] != "draw" || !filepath.IsAbs(args[1]) ||
		filepath.Base(args[1]) != renderSnapshotFile {
		return nil
	}
	folder := filepath.Dir(args[1])
	if receipt.Request.Key != renderJobKey(folder) {
		return nil
	}
	raw, err := readStatusFile(filepath.Join(folder, renderReceiptFile), statusReceiptBytes)
	if err != nil {
		return nil
	}
	var saved struct {
		Job     renderReceipt `json:"job"`
		Outputs []string      `json:"outputs"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil ||
		saved.Job.Sequence != receipt.Sequence || saved.Job.Request.Key != receipt.Request.Key {
		return nil
	}
	var pictures []string
	for _, path := range saved.Outputs {
		path = filepath.Clean(path)
		if filepath.Dir(path) == folder && strings.EqualFold(filepath.Ext(path), ".png") {
			pictures = append(pictures, path)
		}
	}
	return pictures
}

// readStatusFile refuses symlinks and nonregular files, with a hard limit
// even when a renderer or another process changes the file during status.
func readStatusFile(path string, limit int64) ([]byte, error) {
	file, err := files.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // The file is read-only.
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("not a regular file within the status limit")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("file grew beyond the status limit")
	}
	return raw, err
}

// pictureHasNoVisibleRGB checks every pixel of a preview-sized PNG. RGBA
// gives premultiplied colour, so invisible colours behind alpha zero do
// not suppress the advisory. One visible nonzero channel is enough.
func pictureHasNoVisibleRGB(path string) bool {
	raw, err := readStatusFile(path, statusPictureBytes)
	if err != nil {
		return false
	}
	size, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width > previewBox || size.Height > previewBox {
		return false
	}
	picture, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	for y := picture.Bounds().Min.Y; y < picture.Bounds().Max.Y; y++ {
		for x := picture.Bounds().Min.X; x < picture.Bounds().Max.X; x++ {
			if r, g, b, _ := picture.At(x, y).RGBA(); r|g|b != 0 {
				return false
			}
		}
	}
	return true
}

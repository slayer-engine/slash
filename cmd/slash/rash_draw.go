package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/bench"
)

// The preview's default dimensions and the most CLI output a refusal says.
const (
	previewWidth      = 320
	previewHeight     = 180
	previewRays       = 2
	longestDrawOutput = 600
)

// queueDrawer sends legacy Rash previews to the shared Azazel queue.
type queueDrawer struct {
	root     string
	settings slayerconfig.Settings
}

// Draw submits a preview. A queued receipt says where its picture will be.
func (drawer queueDrawer) Draw(ctx context.Context, setPath, picturePath string) error {
	return drawer.preview(ctx, setPath, picturePath, renderSize{})
}

// preview uses a new request folder for each scene snapshot, including a
// second preview of the same turn. The editing session stays independent.
func (drawer queueDrawer) preview(ctx context.Context, setPath,
	picturePath string, size renderSize) error {
	source, err := readRenderSource(setPath)
	if err != nil {
		return err
	}
	queue, err := renderQueueFrom(drawer.settings)
	if err != nil {
		return err
	}
	folder, err := os.MkdirTemp(filepath.Dir(picturePath), "preview-")
	if err != nil {
		return err
	}
	picture := filepath.Join(folder, filepath.Base(picturePath))
	plan, err := source.prepare(picture, previewRender, size)
	if err != nil {
		return err
	}
	receipt, err := queue.submit(ctx, drawer.root, source, plan, folder)
	if err != nil && receipt.Sequence == 0 {
		return err
	}
	if receipt.Sequence == 0 {
		return fmt.Errorf("no preview acknowledgement from Azazel")
	}
	return queuedPreview{receipt: receipt, path: picture, warning: err}
}

// queuedBench preserves Slayer's assessment and submits only draws.
type queuedBench struct {
	*bench.Slayer
	drawer queueDrawer
}

// Assess checks the candidate bytes with the authored set's source base.
func (held queuedBench) Assess(ctx context.Context, candidate string) error {
	original, err := workingSource(candidate)
	if err != nil {
		return err
	}
	return held.AssessFrom(ctx, candidate, original)
}

// Draw uses the preview size chosen by the editing session.
func (held queuedBench) Draw(ctx context.Context, setPath, picturePath string,
	size *bench.Size) error {
	if size == nil {
		return fmt.Errorf("a preview size is required")
	}
	width, height, rays := size.Dimensions()
	return held.drawer.preview(ctx, setPath, picturePath, renderSize{width, height, rays})
}

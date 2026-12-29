// The size of a picture of the rash loop: the shape of the scene's film,
// fitted inside a square box.

package main

import (
	"math"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/bench"
)

// The box a preview is fitted in, and the fewest pixels a side of one
// may have, which is the bench's own least.
const (
	previewBox     = 320
	smallestPixels = 16
)

// The paths of the scene's film, and the size a preview is drawn at when
// the film cannot say. The keys are constants and not empty, so NewPath
// cannot refuse them; a test holds each built.
var (
	filmWidthPath, _  = setdoc.NewPath("scene", "film", "width")
	filmHeightPath, _ = setdoc.NewPath("scene", "film", "height")
)

// usable says whether x is a number above zero that is not infinite.
func usable(x float64) bool {
	return x > 0 && !math.IsInf(x, 1)
}

// fitFilm is the width and height in pixels of a preview of a film of
// the given shape: the longer side is previewBox, the shorter keeps the
// film's aspect, both rounded to whole pixels and neither below
// smallestPixels. A film that is not above zero on both sides, or is
// infinite, gets the fixed preview size.
func fitFilm(width, height float64) (int, int) {
	if !usable(width) || !usable(height) {
		return previewWidth, previewHeight
	}
	scale := previewBox / math.Max(width, height)
	return max(smallestPixels, int(math.Round(width*scale))),
		max(smallestPixels, int(math.Round(height*scale)))
}

// previewSizeFor is the size to draw the scene at: its film's shape fitted
// by fitFilm, at previewRays. A scene with no film width or height, or one
// that is not a number, is drawn at the fixed size, and nothing is said.
// fitFilm keeps each side inside the bench's range, so NewSize cannot
// refuse what it gives; a property test holds that.
func previewSizeFor(document *setdoc.Document) *bench.Size {
	width, widthErr := document.Number(filmWidthPath)
	height, heightErr := document.Number(filmHeightPath)
	if widthErr != nil || heightErr != nil {
		width, height = 0, 0
	}
	wide, high := fitFilm(width, height)
	size, _ := bench.NewSize(wide, high, previewRays)
	return size
}

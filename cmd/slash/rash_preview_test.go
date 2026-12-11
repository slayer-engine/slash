package main

import (
	"math"
	"reflect"
	"testing"

	"github.com/slayer-engine/slash/rash/bench"
	"github.com/slayer-engine/slash/rash/setdoc"
	"pgregory.net/rapid"
)

// sizeOf is the bench size of this many pixels across and down, at the
// preview's rays.
func sizeOf(t *testing.T, wide, high int) *bench.Size {
	t.Helper()
	size, err := bench.NewSize(wide, high, previewRays)
	if err != nil {
		t.Fatal(err)
	}
	return size
}

// sceneWith is a scene document holding only the given text under scene.
func sceneWith(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument(sceneName, []byte("scene:\n"+text))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func TestFitFilmGivesThePortraitOfTheHumanScene(t *testing.T) {
	if wide, high := fitFilm(350, 450); wide != 249 || high != 320 {
		t.Errorf("350 by 450 gave %d by %d, want 249 by 320", wide, high)
	}
}

// anti-test of the one above: the film turned on its side.
func TestFitFilmGivesTheLandscapeOfAFilmTurnedOnItsSide(t *testing.T) {
	if wide, high := fitFilm(450, 350); wide != 320 || high != 249 {
		t.Errorf("450 by 350 gave %d by %d, want 320 by 249", wide, high)
	}
}

func TestFitFilmFitsAWideFilmInTheBox(t *testing.T) {
	if wide, high := fitFilm(1920, 1080); wide != 320 || high != 180 {
		t.Errorf("1920 by 1080 gave %d by %d, want 320 by 180", wide, high)
	}
	if wide, high := fitFilm(100, 100); wide != 320 || high != 320 {
		t.Errorf("100 by 100 gave %d by %d, want 320 by 320", wide, high)
	}
}

func TestFitFilmKeepsTheShorterSideAtTheBenchsLeast(t *testing.T) {
	if wide, high := fitFilm(3000, 10); wide != 320 || high != 16 {
		t.Errorf("3000 by 10 gave %d by %d, want 320 by 16", wide, high)
	}
	if wide, high := fitFilm(10, 3000); wide != 16 || high != 320 {
		t.Errorf("10 by 3000 gave %d by %d, want 16 by 320", wide, high)
	}
}

// anti-test of the two above: a film that is not above zero is not fitted.
func TestFitFilmGivesTheFixedSizeForAFilmItCannotFit(t *testing.T) {
	for _, film := range [][2]float64{{0, 450}, {350, 0}, {-350, 450},
		{350, -1}, {math.NaN(), 450}, {350, math.NaN()},
		{math.Inf(1), 450}, {350, math.Inf(1)}} {
		wide, high := fitFilm(film[0], film[1])
		if wide != previewWidth || high != previewHeight {
			t.Errorf("%v gave %d by %d, want %d by %d", film, wide, high,
				previewWidth, previewHeight)
		}
	}
}

func TestFilmPathsAreBuilt(t *testing.T) {
	if filmWidthPath == nil || filmWidthPath.String() != "scene.film.width" ||
		filmHeightPath == nil ||
		filmHeightPath.String() != "scene.film.height" {
		t.Errorf("paths %v and %v", filmWidthPath, filmHeightPath)
	}
}

func TestPreviewSizeForTakesTheShapeOfTheScenesFilm(t *testing.T) {
	document := sceneWith(t, "  film:\n    width: 350\n    height: 450\n")
	want := sizeOf(t, 249, 320)
	if got := previewSizeFor(document); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// anti-test of the one above: the same scene with another film.
func TestPreviewSizeForFollowsTheFilmAndNotAFixedShape(t *testing.T) {
	document := sceneWith(t, "  film:\n    width: 1920\n    height: 1080\n")
	want := sizeOf(t, 320, 180)
	if got := previewSizeFor(document); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	document = sceneWith(t, "  film:\n    width: 640\n    height: 640\n")
	want = sizeOf(t, 320, 320)
	if got := previewSizeFor(document); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestPreviewSizeForFallsBackWhenTheFilmCannotSay(t *testing.T) {
	want := sizeOf(t, previewWidth, previewHeight)
	for name, text := range map[string]string{
		"no film":      "  name: x\n",
		"no height":    "  film:\n    width: 350\n",
		"no width":     "  film:\n    height: 450\n",
		"zero width":   "  film:\n    width: 0\n    height: 450\n",
		"minus height": "  film:\n    width: 350\n    height: -450\n",
		"not a number": "  film:\n    width: wide\n    height: 450\n",
	} {
		if got := previewSizeFor(sceneWith(t, text)); !reflect.DeepEqual(got,
			want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

// filmSides draws the two sides of a film: from a thousandth to a million,
// which takes in every shape a scene can give.
func filmSides(t *rapid.T) (float64, float64) {
	wide := rapid.Float64Range(1e-3, 1e6).Draw(t, "width")
	high := rapid.Float64Range(1e-3, 1e6).Draw(t, "height")
	return wide, high
}

func TestPropertyAPreviewFitsTheBoxAndTheBenchAcceptsIt(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		film, filmHigh := filmSides(t)
		wide, high := fitFilm(film, filmHigh)
		if wide > previewBox || high > previewBox ||
			wide < smallestPixels || high < smallestPixels {
			t.Fatalf("%v by %v gave %d by %d", film, filmHigh, wide, high)
		}
		if _, err := bench.NewSize(wide, high, previewRays); err != nil {
			t.Fatalf("the bench refused %d by %d: %v", wide, high, err)
		}
	})
}

// TestPropertyAPreviewKeepsTheFilmsAspectToARoundedPixel holds the aspect
// where neither side is lifted to the least: the sides cross-multiplied
// against the film's differ by less than the film's longer side, which is
// one pixel of rounding on the longer side.
func TestPropertyAPreviewKeepsTheFilmsAspectToARoundedPixel(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		film := rapid.Float64Range(100, 5000).Draw(t, "width")
		filmHigh := rapid.Float64Range(film/15, film*15).Draw(t, "height")
		wide, high := fitFilm(film, filmHigh)
		off := math.Abs(float64(wide)*filmHigh - float64(high)*film)
		if off > math.Max(film, filmHigh) {
			t.Fatalf("%v by %v gave %d by %d, whose aspect is off by %v",
				film, filmHigh, wide, high, off)
		}
	})
}

package main

import (
	"math"
	"reflect"
	"testing"

	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/bench"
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

// TestFitFilmGivesThePortraitOfTheHumanScene
//
//	tests: fitFilm
//	behaviour: a 350 by 450 film is fitted as 249 by 320, the longer side filling the box
//	added: 2026-12-11
func TestFitFilmGivesThePortraitOfTheHumanScene(t *testing.T) {
	if wide, high := fitFilm(350, 450); wide != 249 || high != 320 {
		t.Errorf("350 by 450 gave %d by %d, want 249 by 320", wide, high)
	}
}

// TestFitFilmGivesTheLandscapeOfAFilmTurnedOnItsSide
//
//	tests: fitFilm
//	behaviour: a 450 by 350 film is fitted as 320 by 249, the sides swapped
//	added: 2026-12-11
//	anti-test of: TestFitFilmGivesThePortraitOfTheHumanScene
func TestFitFilmGivesTheLandscapeOfAFilmTurnedOnItsSide(t *testing.T) {
	// A broken fitFilm that always gives the portrait passes the
	// positive, and gives 249 by 320 here.
	if wide, high := fitFilm(450, 350); wide != 320 || high != 249 {
		t.Errorf("450 by 350 gave %d by %d, want 320 by 249", wide, high)
	}
}

// TestFitFilmFitsAFilmInTheBoxAndKeepsTheShorterSideAtTheLeast
//
//	tests: fitFilm
//	behaviour: the longer side fills the box, and the shorter side is never below 16 pixels
//	added: 2026-12-11
func TestFitFilmFitsAFilmInTheBoxAndKeepsTheShorterSideAtTheLeast(
	t *testing.T) {
	for _, each := range []struct {
		film, want [2]int
	}{
		{[2]int{1920, 1080}, [2]int{320, 180}},
		{[2]int{100, 100}, [2]int{320, 320}},
		{[2]int{3000, 10}, [2]int{320, 16}},
		{[2]int{10, 3000}, [2]int{16, 320}},
	} {
		wide, high := fitFilm(float64(each.film[0]), float64(each.film[1]))
		if wide != each.want[0] || high != each.want[1] {
			t.Errorf("%v gave %d by %d, want %v", each.film, wide, high,
				each.want)
		}
	}
}

// TestFitFilmGivesTheFixedSizeForAFilmItCannotFit
//
//	tests: fitFilm, usable
//	behaviour: a film that is zero, negative, not a number or infinite gets the fixed size
//	added: 2026-12-11
//	anti-test of: TestFitFilmFitsAFilmInTheBoxAndKeepsTheShorterSideAtTheLeast
func TestFitFilmGivesTheFixedSizeForAFilmItCannotFit(t *testing.T) {
	// A broken fitFilm that fits any film, dividing by zero or
	// infinity, passes the positive, and gives no fixed size here.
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

// TestPreviewSizeForTakesTheShapeOfTheScenesFilm
//
//	tests: previewSizeFor
//	behaviour: the preview takes the shape of the scene's film, whatever the film is
//	added: 2026-12-11
func TestPreviewSizeForTakesTheShapeOfTheScenesFilm(t *testing.T) {
	if filmWidthPath == nil || filmWidthPath.String() != "scene.film.width" ||
		filmHeightPath == nil ||
		filmHeightPath.String() != "scene.film.height" {
		t.Fatalf("paths %v and %v", filmWidthPath, filmHeightPath)
	}
	for text, want := range map[string]*bench.Size{
		"  film:\n    width: 350\n    height: 450\n":   sizeOf(t, 249, 320),
		"  film:\n    width: 1920\n    height: 1080\n": sizeOf(t, 320, 180),
		"  film:\n    width: 640\n    height: 640\n":   sizeOf(t, 320, 320),
	} {
		if got := previewSizeFor(sceneWith(t, text)); !reflect.DeepEqual(got,
			want) {
			t.Errorf("film %q: got %+v, want %+v", text, got, want)
		}
	}
}

// TestPreviewSizeForFallsBackWhenTheFilmCannotSay
//
//	tests: previewSizeFor
//	behaviour: a film that is missing, partial, zero, negative or not a number gets the fixed size
//	added: 2026-12-11
//	anti-test of: TestPreviewSizeForTakesTheShapeOfTheScenesFilm
func TestPreviewSizeForFallsBackWhenTheFilmCannotSay(t *testing.T) {
	// A broken previewSizeFor that gives the shape of the film whatever it
	// holds passes the positive, and gives no fixed size here.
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

// TestPropertyAPreviewFitsTheBoxAndTheBenchAcceptsIt
//
//	tests: fitFilm
//	behaviour: for every film each side is from 16 to 320 pixels, and the bench takes the size
//	added: 2026-12-11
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

// TestPropertyAPreviewKeepsTheFilmsAspectToARoundedPixel
//
//	tests: fitFilm
//	behaviour: for films not lifted to the least, the sides keep the film's aspect to a pixel
//	added: 2026-12-11
//	anti-test of: TestPropertyAPreviewFitsTheBoxAndTheBenchAcceptsIt
func TestPropertyAPreviewKeepsTheFilmsAspectToARoundedPixel(t *testing.T) {
	// A broken fitFilm that always gives the square box passes the
	// positive, which only bounds the sides, and loses the aspect here.
	// The sides cross-multiplied against the film's differ by less than
	// the film's longer side, one pixel of rounding on the longer side.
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

package main

import "io"

// letteringMeasurer measures a run of lettering. Production uses
// ownLetteringMeasure; the tests give a generated mock that measures
// nothing, since no ordinary word has no surface at all.
type letteringMeasurer interface {
	// Measure is the extent of the words in the font at the size, with the
	// extrusion depth and the bevel.
	Measure(words, font string, size, depth, bevel float64) (letteringExtent, error)
}

// ownLetteringMeasure is letteringMeasurer on the glyph outlines.
type ownLetteringMeasure struct{}

// Measure is letteringBounds.
func (ownLetteringMeasure) Measure(words, font string, size, depth, bevel float64) (letteringExtent, error) {
	return letteringBounds(words, font, size, depth, bevel)
}

// letteringMeasure is what the lettering rescue measures with.
var letteringMeasure letteringMeasurer = ownLetteringMeasure{}

// letteringLaner wraps a live lettering model so that its calls hold a Game
// GPU lane. The tests give a generated mock that returns a Modeller, so
// that no lane process is started.
type letteringLaner interface {
	// Lane is the model with every call made inside a lane, its notices
	// going to the writer.
	Lane(model Modeller, notices io.Writer) Modeller
}

// ownLetteringLane is letteringLaner on Game's own lanes.
type ownLetteringLane struct{}

// Lane wraps the model in a gameNativeModeller.
func (ownLetteringLane) Lane(model Modeller, notices io.Writer) Modeller {
	return gameNativeModeller{base: model, out: notices}
}

// letteringLane is what the lettering rescue puts a live model in.
var letteringLane letteringLaner = ownLetteringLane{}

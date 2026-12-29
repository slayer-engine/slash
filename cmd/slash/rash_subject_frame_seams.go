package main

import (
	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/session/placement"
)

// frameExtents measures the box a manufactured kind fills. Production uses
// manufactoryExtents; the tests give a generated mock to reach the refusal
// of a kind the manufactory cannot measure, which none it offers is.
type frameExtents interface {
	// Extent is the box, in the thing's own frame, that holds what row
	// makes for the seed of a scene and the seed of an object in it.
	Extent(row manufacture.Kind, scene uint64, object int) (maths.Box, error)
}

// manufactoryExtents is frameExtents on the manufactory.
type manufactoryExtents struct{}

// Extent sows the combined seed and gives manufacture.ExtentOf of the kind.
func (manufactoryExtents) Extent(row manufacture.Kind, scene uint64,
	object int) (maths.Box, error) {
	return manufacture.ExtentOf(row,
		manufacture.Sow(placement.Seed(scene, object)))
}

// kindExtents measures the kinds that framing places. A test swaps in a
// generated mock and puts this one back when it ends.
var kindExtents frameExtents = manufactoryExtents{}

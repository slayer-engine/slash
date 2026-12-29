package main

import (
	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/scrith/scene/thing"
)

// goods is what the manufactory made of a kind: the things it is made of.
type goods interface {
	// Things is the things the goods hold, in the given space.
	Things(space maths.Subspace) ([]thing.Thing, error)
}

// maker makes a kind from a seed. The manufactory refuses some kinds at
// the making and some at the things; a sketch says either as a refusal.
type maker interface {
	// Make is the goods the kind makes from the seed number.
	Make(row manufacture.Kind, number uint64) (goods, error)
}

// manufactoryMaker is maker on the manufactory itself.
type manufactoryMaker struct{}

// Make is manufacture.Make from the seed number. The goods come back
// with the error, and the caller reads the error first.
func (manufactoryMaker) Make(row manufacture.Kind, number uint64) (goods,
	error) {
	grown, err := manufacture.Make(row, manufacture.Sow(number))
	return grown, err
}

// kindMaker is the maker a sketch uses. Only a test replaces it.
var kindMaker maker = manufactoryMaker{}

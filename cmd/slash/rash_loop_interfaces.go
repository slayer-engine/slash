package main

import (
	"context"

	"github.com/slayer-engine/slash/rash/bench"
)

// Bench is the slayer a rash loop assesses and draws with. It has the
// methods of *bench.Slayer, and is an interface so tests start no
// process and need no graphics card.
type Bench interface {
	// Assess says whether the set file at setPath will draw.
	Assess(ctx context.Context, setPath string) error
	// Draw draws the set file at setPath into a PNG at picturePath, at
	// size.
	Draw(ctx context.Context, setPath, picturePath string,
		size *bench.Size) error
}

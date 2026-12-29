package main

import (
	"sync"

	"github.com/slayer-engine/manufactory/manufacture"
)

// gadgetSpecimens is where the gadget catalogue gets its specimens.
// Production uses packagedGadgets; the tests give a generated mock to
// reach the refusals the packaged assets never give.
type gadgetSpecimens interface {
	// Specimens is the list of native gadget profiles, or why it cannot be
	// read.
	Specimens() ([]gadgetSpecimen, error)
}

// packagedGadgets is gadgetSpecimens on the packaged assets, read once.
type packagedGadgets struct {
	once func() ([]gadgetSpecimen, error)
}

// newPackagedGadgets is the packaged specimens, to be read on first use.
func newPackagedGadgets() *packagedGadgets {
	return &packagedGadgets{once: sync.OnceValues(func() ([]gadgetSpecimen, error) {
		return readGadgetInventory(manufacture.GadgetAssemblyAssets())
	})}
}

// Specimens reads the packaged assets the first time and answers from that
// reading after.
func (packaged *packagedGadgets) Specimens() ([]gadgetSpecimen, error) {
	return packaged.once()
}

// gadgetInventory is the specimens the catalogue and the completions use.
var gadgetInventory gadgetSpecimens = newPackagedGadgets()

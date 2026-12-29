package main

import (
	"github.com/slayer-engine/manufactory/gadgets/assembly"
	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slayer/set"
)

// gadgetBook is the part of the manufactory the gadget, landscape and
// workshop commands build from. Production uses ownGadgets; the tests
// give a generated mock to reach the refusals a good constructor never
// gives.
type gadgetBook interface {
	// Construction is the kind a scene recipe builds.
	Construction(recipe set.Recipe) (*manufacture.Kind, error)
	// Provider is the native pose provider of an assembly kind.
	Provider(kind manufacture.Kind) (assembly.Provider, error)
	// WorkshopStudy is the mechanism and bounds of a workshop assembly.
	WorkshopStudy(title string, parts []manufacture.WorkshopPart) ([]byte, maths.Box, error)
	// Static is true when the named kind exists and keeps one shape.
	Static(name string) bool
	// Extent is the box of what the named kind makes from the number.
	Extent(name string, number uint64) (maths.Box, error)
}

// ownGadgets is gadgetBook on the manufactory's own constructors.
type ownGadgets struct{}

// Construction is the recipe's own Construction.
func (ownGadgets) Construction(recipe set.Recipe) (*manufacture.Kind, error) {
	return recipe.Construction()
}

// Provider is manufacture.GadgetAssemblyProvider.
func (ownGadgets) Provider(kind manufacture.Kind) (assembly.Provider, error) {
	return manufacture.GadgetAssemblyProvider(kind)
}

// WorkshopStudy is manufacture.WorkshopStudy.
func (ownGadgets) WorkshopStudy(title string, parts []manufacture.WorkshopPart) ([]byte, maths.Box, error) {
	return manufacture.WorkshopStudy(title, parts)
}

// Static looks the name up and asks whether the kind deforms.
func (ownGadgets) Static(name string) bool {
	kind, err := manufacture.KindNamed(name)
	return err == nil && !manufacture.Deforms(kind)
}

// Extent is manufacture.ExtentOf for the named kind sown from the number.
func (ownGadgets) Extent(name string, number uint64) (maths.Box, error) {
	kind, err := manufacture.KindNamed(name)
	if err != nil {
		return maths.Box{}, err
	}
	return manufacture.ExtentOf(kind, manufacture.Sow(number))
}

// gadgets is the book the gadget commands build from. Only a test
// replaces it.
var gadgets gadgetBook = ownGadgets{}

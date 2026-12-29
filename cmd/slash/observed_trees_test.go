package main

import "testing"

// TestObservedTreeConstructorsInTaxa
//
//	tests: newTaxaView, taxaView.run
//	behaviour: real observed-tree constructors are found and help in the real view
//	added: 2026-12-09
func TestObservedTreeConstructorsInTaxa(t *testing.T) {
	root := realRoot(t)
	out := inView(t, root, newTaxaView(root, realLookup(root)),
		"taxa\ncd seasonal\n./fagus-sylvatica --help\n"+
			"cd ..\ncd conifers\n./pinus-sylvestris --help\n")
	wants(t, out, "usage: ./fagus-sylvatica", "usage: ./pinus-sylvestris")
}

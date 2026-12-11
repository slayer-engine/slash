package main

import "testing"

func TestObservedTreeConstructorsInTaxa(t *testing.T) {
	root := realRoot(t)
	out := inView(t, root, newTaxaView(root),
		"taxa\ncd seasonal\n./fagus-sylvatica --help\n"+
			"cd ..\ncd conifers\n./pinus-sylvestris --help\n")
	wants(t, out, "usage: ./fagus-sylvatica", "usage: ./pinus-sylvestris")
}

package main

import "io"

// artistScreen says whether the artist's input and output are a live
// terminal. Production uses osScreen; the tests give a generated mock so
// the live paths of a session run with no terminal opened.
type artistScreen interface {
	// Live is true when both streams are terminals.
	Live(in io.Reader, out io.Writer) bool
}

// osScreen is artistScreen on the operating system's own terminals.
type osScreen struct{}

// Live is the second answer of terminalOf.
func (osScreen) Live(in io.Reader, out io.Writer) bool {
	_, live := terminalOf(in, out)
	return live
}

// artistTerminal is how the artist tells a terminal from a pipe. Only a
// test replaces it.
var artistTerminal artistScreen = osScreen{}

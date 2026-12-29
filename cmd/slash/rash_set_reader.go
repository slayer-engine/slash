package main

import "github.com/slayer-engine/slayer/set"

// setReader reads every set file the rash commands open. It is slayer's own
// reader; a test that needs a read to refuse swaps in a generated
// set/mocks.MockReader and puts this one back when it ends.
var setReader set.Reader = set.DefaultReader()

package main

// mlxLane holds a Game GPU lane while the native author runs. A test swaps
// in a function that runs the call at once, so that no lane process is
// started.
var mlxLane = inNativeGPULane

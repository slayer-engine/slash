package main

import (
	"os"

	"github.com/slayer-engine/scrith/scene/voxel/carve"
)

// sketchFileWriter writes and removes the files of a saved sketch. It is
// an interface so a test can make a write fail, which an ordinary folder
// does only when the disk is full or the folder has been taken away. The
// voxel and the native sketches both save through it.
type sketchFileWriter interface {
	// WriteFile writes the data to the named file with that mode.
	WriteFile(name string, data []byte, mode os.FileMode) error
	// RemoveAll removes the path and everything below it.
	RemoveAll(path string) error
}

// operatingFiles is the sketchFileWriter that writes to the disk.
type operatingFiles struct{}

// WriteFile writes the data to the named file with that mode.
func (operatingFiles) WriteFile(name string, data []byte, mode os.FileMode) error {
	return os.WriteFile(name, data, mode)
}

// RemoveAll removes the path and everything below it.
func (operatingFiles) RemoveAll(path string) error {
	return os.RemoveAll(path)
}

// sketchFiles is where a sketch is saved. A test swaps it for a generated
// mock and puts the real one back when it ends.
var sketchFiles sketchFileWriter = operatingFiles{}

// voxelSpecReader reads a carve specification. It is an interface so a
// test can give the arch compiler a reading that Slayer would not give.
type voxelSpecReader interface {
	// Read checks and reads the carve source.
	Read(source []byte) (carve.Spec, error)
}

// slayerSpecReader is the voxelSpecReader that asks Slayer's carver.
type slayerSpecReader struct{}

// Read checks and reads the carve source.
func (slayerSpecReader) Read(source []byte) (carve.Spec, error) {
	return carve.Read(source)
}

// voxelSpecs reads the specifications the arch compiler writes. A test
// swaps it for a generated mock and puts the real one back when it ends.
var voxelSpecs voxelSpecReader = slayerSpecReader{}

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// useSketchFiles installs a writer for the files of a saved sketch and
// puts the real one back when the test ends. A test that does this does
// not run in parallel.
func useSketchFiles(t *testing.T, writer sketchFileWriter) {
	t.Helper()
	restore := sketchFiles
	sketchFiles = writer
	t.Cleanup(func() { sketchFiles = restore })
}

// useVoxelSpecs installs a reader for the carve specifications the arch
// compiler writes and puts the real one back when the test ends. A test
// that does this does not run in parallel.
func useVoxelSpecs(t *testing.T, reader voxelSpecReader) {
	t.Helper()
	restore := voxelSpecs
	voxelSpecs = reader
	t.Cleanup(func() { voxelSpecs = restore })
}

// TestSketchFilesWriteAFileAndRemoveItsFolder
//
//	tests: operatingFiles.WriteFile, operatingFiles.RemoveAll
//	behaviour: a file written to the disk reads back, and removing its folder takes it away
//	added: 2026-12-11
func TestSketchFilesWriteAFileAndRemoveItsFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "sketch")
	if err := os.Mkdir(folder, folderMode); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(folder, "scene.yaml")
	if err := (operatingFiles{}).WriteFile(name, []byte("scene: {}\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(name); err != nil || string(raw) != "scene: {}\n" {
		t.Fatalf("read back %q, %v", raw, err)
	}
	if err := (operatingFiles{}).RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
}

// TestSketchFilesRefuseAFolderThatIsNotThere
//
//	tests: operatingFiles.WriteFile
//	behaviour: a file cannot be written into a folder that does not exist
//	added: 2026-12-11
//	anti-test of: TestSketchFilesWriteAFileAndRemoveItsFolder
func TestSketchFilesRefuseAFolderThatIsNotThere(t *testing.T) {
	// A broken implementation that ignores what the disk says passes
	// the positive test and fails here.
	name := filepath.Join(t.TempDir(), "missing", "scene.yaml")
	if err := (operatingFiles{}).WriteFile(name, []byte("x"), fileMode); err == nil {
		t.Fatal("a file was written into a folder that is not there")
	}
}

// TestSlayerSpecReaderReadsASoundSpec
//
//	tests: slayerSpecReader.Read
//	behaviour: a sound carve source is read with its grid
//	added: 2026-12-11
func TestSlayerSpecReaderReadsASoundSpec(t *testing.T) {
	spec, err := (slayerSpecReader{}).Read([]byte(testVoxelBlock))
	if err != nil || len(spec.Dims) != 3 || spec.Dims[0] != 12 {
		t.Fatalf("spec %+v, %v", spec, err)
	}
}

// TestSlayerSpecReaderRefusesAGridWithNoCells
//
//	tests: slayerSpecReader.Read
//	behaviour: a carve source whose grid has no cells along an axis is refused
//	added: 2026-12-11
//	anti-test of: TestSlayerSpecReaderReadsASoundSpec
func TestSlayerSpecReaderRefusesAGridWithNoCells(t *testing.T) {
	// A broken implementation that reads whatever it is given passes
	// the positive test and fails here.
	source := "dims: [0, 6, 12]\npalette: {1: [1, 2, 3]}\nops:\n  - fill: {box: {min: [0, 0, 0], max: [1, 1, 1]}, paint: 1}\n"
	if _, err := (slayerSpecReader{}).Read([]byte(source)); err == nil {
		t.Fatal("a grid with no cells was read")
	}
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
)

const sourceRecord = "source-origin.json"

// rememberSource records where the working set resolves relative inputs.
func rememberSource(folder, original string) error {
	if !filepath.IsAbs(original) {
		return fmt.Errorf("rash source path must be absolute")
	}
	// Marshal cannot fail on a string.
	raw, _ := json.Marshal(original)
	return os.WriteFile(filepath.Join(folder, sourceRecord), raw, 0o600)
}

// workingSource returns the original source of a Rash working set or
// candidate. An ordinary file uses its own directory.
func workingSource(file string) (string, error) {
	name := filepath.Base(file)
	if name != edits.SceneFile && name != candidateFile {
		return file, nil
	}
	path := filepath.Join(filepath.Dir(file), sourceRecord)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return "", err
	}
	var original string
	if err := json.Unmarshal(raw, &original); err != nil || !filepath.IsAbs(original) {
		return "", fmt.Errorf("rash source record %s needs an absolute authored path", path)
	}
	return original, nil
}

// sourcePaths makes a path absolute. It is an interface so a test can have
// the current folder fail, which a real one does only when it is removed
// from under the process.
type sourcePaths interface {
	// Abs is the absolute form of path.
	Abs(path string) (string, error)
}

// osSourcePaths makes paths absolute against the process's folder.
type osSourcePaths struct{}

// Abs is filepath.Abs.
func (osSourcePaths) Abs(path string) (string, error) {
	return filepath.Abs(path)
}

// workingPaths makes the paths of working documents absolute. A test swaps
// in a generated mock and puts this one back when it ends.
var workingPaths sourcePaths = osSourcePaths{}

// newWorkingDocument preserves the base of a source across editing copies.
func newWorkingDocument(file string, raw []byte) (*setdoc.Document, error) {
	file, err := workingPaths.Abs(file)
	if err != nil {
		return nil, err
	}
	original, err := workingSource(file)
	if err != nil {
		return nil, err
	}
	return setdoc.NewDocument(original, raw)
}

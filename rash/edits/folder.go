package edits

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// fileMode is the mode of every file a folder makes: the owner's alone.
const fileMode os.FileMode = 0o600

// folderMode is the mode of every folder a folder makes: the owner's
// alone.
const folderMode os.FileMode = 0o700

// lineEnd ends each line the record is given.
const lineEnd = '\n'

// appendOpener opens the file at path to add to, making it when it is
// not there.
type appendOpener func(path string) (io.WriteCloser, error)

// openAppend is the appendOpener that opens the file on disk, with the
// file mode when it makes the file.
func openAppend(path string) (io.WriteCloser, error) {
	flags := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	file, err := os.OpenFile(path, flags, fileMode)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// folder is a Store that is a folder on disk. Every name it is given is
// a slash-separated path below root. open is how Append opens a file;
// it is a field so that a test can give it a file that fails.
type folder struct {
	root string
	open appendOpener
}

// locate is the path on disk of the file called name. It refuses a name
// that is absolute, empty, or has a "." or ".." or empty element, so that
// no name can leave the folder.
func (place *folder) locate(name string) (string, error) {
	if !fs.ValidPath(name) {
		return "", fmt.Errorf("rash/edits: the name %q is absolute, empty "+
			"or leaves the folder, and a plain relative name was needed", name)
	}
	return filepath.Join(place.root, filepath.FromSlash(name)), nil
}

// prepare is locate, with the folders above the file made.
func (place *folder) prepare(name string) (string, error) {
	path, err := place.locate(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return "", fmt.Errorf("rash/edits: the folder for %s could not be "+
			"made, which was needed: %w", name, err)
	}
	return path, nil
}

// Read gives the bytes of the file called name.
func (place *folder) Read(name string) ([]byte, error) {
	path, err := place.locate(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: %s could not be read, which "+
			"was needed: %w", name, err)
	}
	return data, nil
}

// Write replaces the file called name, making its folders.
func (place *folder) Write(name string, data []byte) error {
	path, err := place.prepare(name)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, fileMode); err != nil {
		return fmt.Errorf("rash/edits: %s could not be written, which "+
			"was needed: %w", name, err)
	}
	return nil
}

// Append adds line and a newline to the file called name, in one write,
// making the file and its folders when they are not there.
func (place *folder) Append(name string, line []byte) error {
	path, err := place.prepare(name)
	if err != nil {
		return err
	}
	file, err := place.open(path)
	if err != nil {
		return fmt.Errorf("rash/edits: %s could not be opened to add to, "+
			"which was needed: %w", name, err)
	}
	_, err = file.Write(append(slices.Clone(line), lineEnd))
	if err = errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("rash/edits: %s could not be added to, which "+
			"was needed: %w", name, err)
	}
	return nil
}

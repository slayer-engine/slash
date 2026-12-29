package main

import (
	"io/fs"
	"os"
	"syscall"
)

// fileSystem is the operating system's file calls whose faults slash
// must refuse well: a read that fails halfway, a file that cannot be
// closed, a lock the system will not give. Production uses osFiles; the
// tests give a generated mock to reach what a healthy disk never does.
type fileSystem interface {
	// Open is os.Open.
	Open(name string) (openedFile, error)
	// OpenFile is os.OpenFile.
	OpenFile(name string, flag int, perm fs.FileMode) (openedFile, error)
	// OpenRoot is os.OpenRoot.
	OpenRoot(name string) (openedRoot, error)
	// Stat is os.Stat.
	Stat(name string) (fs.FileInfo, error)
	// CreateTemp is os.CreateTemp.
	CreateTemp(directory, pattern string) (openedFile, error)
	// Getwd is os.Getwd.
	Getwd() (string, error)
	// Flock is syscall.Flock on an open descriptor.
	Flock(descriptor, how int) error
	// MkdirAll is os.MkdirAll.
	MkdirAll(path string, perm fs.FileMode) error
	// MkdirTemp is os.MkdirTemp.
	MkdirTemp(directory, pattern string) (string, error)
	// WriteFile is os.WriteFile.
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// openedFile is the part of an open file slash uses.
type openedFile interface {
	// Read reads from the file.
	Read(buffer []byte) (int, error)
	// Write writes to the file.
	Write(buffer []byte) (int, error)
	// Seek moves the file's offset.
	Seek(offset int64, whence int) (int64, error)
	// Close closes the file.
	Close() error
	// Stat describes the open file.
	Stat() (fs.FileInfo, error)
	// Chmod sets the file's mode.
	Chmod(mode fs.FileMode) error
	// Sync commits the file to stable storage.
	Sync() error
	// Name is the name the file was opened by.
	Name() string
}

// openedRoot is the part of an open os.Root slash uses: a folder that
// names nothing outside itself.
type openedRoot interface {
	// Name is the folder's name.
	Name() string
	// Close closes the folder.
	Close() error
	// Mkdir makes a folder in the root.
	Mkdir(name string, perm fs.FileMode) error
	// Lstat describes a name in the root without following a link.
	Lstat(name string) (fs.FileInfo, error)
	// OpenRoot opens a folder of the root as a root of its own.
	OpenRoot(name string) (openedRoot, error)
	// Open opens a file of the root for reading.
	Open(name string) (openedFile, error)
	// OpenFile opens a file of the root.
	OpenFile(name string, flag int, perm fs.FileMode) (openedFile, error)
	// Remove removes a name of the root.
	Remove(name string) error
	// Link makes a hard link inside the root.
	Link(oldname, newname string) error
}

// osFiles is fileSystem on the operating system's own files.
type osFiles struct{}

// files is the file system slash works on. Only a test replaces it.
var files fileSystem = osFiles{}

// Open is os.Open.
func (osFiles) Open(name string) (openedFile, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// OpenFile is os.OpenFile.
func (osFiles) OpenFile(name string, flag int,
	perm fs.FileMode) (openedFile, error) {
	file, err := os.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// OpenRoot is os.OpenRoot.
func (osFiles) OpenRoot(name string) (openedRoot, error) {
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return osRoot{root}, nil
}

// Stat is os.Stat.
func (osFiles) Stat(name string) (fs.FileInfo, error) { return os.Stat(name) }

// CreateTemp is os.CreateTemp.
func (osFiles) CreateTemp(directory, pattern string) (openedFile, error) {
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// Getwd is os.Getwd.
func (osFiles) Getwd() (string, error) { return os.Getwd() }

// Flock is syscall.Flock.
func (osFiles) Flock(descriptor, how int) error {
	return syscall.Flock(descriptor, how)
}

// MkdirAll is os.MkdirAll.
func (osFiles) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

// MkdirTemp is os.MkdirTemp.
func (osFiles) MkdirTemp(directory, pattern string) (string, error) {
	return os.MkdirTemp(directory, pattern)
}

// WriteFile is os.WriteFile.
func (osFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(name, data, perm)
}

// osRoot is openedRoot on an os.Root. Its OpenRoot, Open and OpenFile
// give the interfaces, which os.Root does not.
type osRoot struct{ *os.Root }

// OpenRoot is os.Root.OpenRoot.
func (root osRoot) OpenRoot(name string) (openedRoot, error) {
	inner, err := root.Root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return osRoot{inner}, nil
}

// Open is os.Root.Open.
func (root osRoot) Open(name string) (openedFile, error) {
	file, err := root.Root.Open(name)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// OpenFile is os.Root.OpenFile.
func (root osRoot) OpenFile(name string, flag int,
	perm fs.FileMode) (openedFile, error) {
	file, err := root.Root.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return file, nil
}

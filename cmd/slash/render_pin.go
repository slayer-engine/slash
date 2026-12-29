package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const rendererPinStore = ".slash-renderers"

// pinQueuedRenderer preserves the renderer Azazel will fingerprint and run.
// The open source follows the old inode if a build replaces the live binary.
func pinQueuedRenderer(queue, source string) (string, error) {
	live, err := files.Open(source)
	if err != nil {
		return "", err
	}
	defer live.Close()
	before, err := live.Stat()
	if err != nil {
		return "", err
	}
	if !before.Mode().IsRegular() || before.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("renderer %s is not a regular executable", source)
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, live); err != nil {
		return "", err
	}
	after, err := live.Stat()
	if err != nil {
		return "", err
	}
	if before.Size() != after.Size() || before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
		return "", fmt.Errorf("renderer %s changed while reading it", source)
	}
	want := fmt.Sprintf("%x", digest.Sum(nil))
	queue, err = filepath.EvalSymlinks(queue)
	if err != nil {
		return "", err
	}
	root, err := files.OpenRoot(queue)
	if err != nil {
		return "", err
	}
	defer root.Close()
	dir := filepath.Join(rendererPinStore, want)
	if err := ensureRendererPinDirectory(root, rendererPinStore); err != nil {
		return "", err
	}
	if err := ensureRendererPinDirectory(root, dir); err != nil {
		return "", err
	}
	pins, err := root.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer pins.Close()

	path := filepath.Join(queue, dir, slayerCommand)
	if err := checkRendererPin(pins, want); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if _, err := live.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err := publishRendererPin(pins, live, want); err != nil {
		return "", err
	}
	return path, nil
}

// ensureRendererPinDirectory creates the renderer pin directory or validates the existing one.
func ensureRendererPinDirectory(root openedRoot, name string) error {
	if err := root.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("renderer pin directory %s is not a protected directory", name)
	}
	return nil
}

// checkRendererPin verifies the pinned executable against the expected digest.
func checkRendererPin(pins openedRoot, want string) error {
	info, err := pins.Lstat(slayerCommand)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o222 != 0 || info.Mode().Perm()&0o100 == 0 {
		return fmt.Errorf("renderer pin %s is not a read-only executable", pins.Name())
	}
	pin, err := pins.Open(slayerCommand)
	if err != nil {
		return err
	}
	defer pin.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, pin); err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", digest.Sum(nil)); got != want {
		return fmt.Errorf("renderer pin %s has SHA-256 %s, expected %s", pins.Name(), got, want)
	}
	return nil
}

// publishRendererPin copies the live binary under a temporary name and publishes the verified pin.
func publishRendererPin(pins openedRoot, live io.Reader, want string) error {
	name := ".pending-" + rand.Text()
	pin, err := pins.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer pins.Remove(name)
	defer pin.Close()
	digest := sha256.New()
	if _, err := io.Copy(io.MultiWriter(pin, digest), live); err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", digest.Sum(nil)); got != want {
		return fmt.Errorf("renderer changed while copying it, SHA-256 %s, expected %s", got, want)
	}
	if err := pin.Chmod(0o500); err != nil {
		return err
	}
	if err := pin.Sync(); err != nil {
		return err
	}
	if err := pin.Close(); err != nil {
		return err
	}
	// Publish the completed copy atomically without replacing a pin that a
	// concurrent submitter may already have given to Azazel.
	if err := pins.Link(name, slayerCommand); err != nil {
		if errors.Is(err, os.ErrExist) {
			return checkRendererPin(pins, want)
		}
		return err
	}
	return nil
}

package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const nativeRegistryFile = "sources.yaml"

type nativeRegistry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Slayer resolves scientific source pins from the scene's ancestors. A
// relocated set must carry that metadata beside it. The external data shelf
// stays in place. Prefer the artist's collection to the renderer checkout.
func preserveNativeRegistry(source, collection, checkout, destination string) (*nativeRegistry, error) {
	border := filepath.Dir(source)
	for _, candidate := range []string{collection, checkout} {
		if filepath.IsAbs(candidate) && nativeWithin(candidate, source) {
			border = candidate
			break
		}
	}
	var folders []string
	for dir := filepath.Dir(source); ; dir = filepath.Dir(dir) {
		folders = append(folders, dir)
		if dir == border || dir == filepath.Dir(dir) {
			break
		}
	}
	if folders[len(folders)-1] != checkout && checkout != "" {
		folders = append(folders, checkout)
	}
	for _, dir := range folders {
		record, err := copyNativeRegistry(dir, destination)
		if err != nil || record != nil {
			return record, err
		}
	}
	return nil, nil
}

// copyNativeRegistry copies the checked registry used by the native composition.
func copyNativeRegistry(dir, destination string) (*nativeRegistry, error) {
	path := filepath.Join(dir, nativeRegistryFile)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return nil, fmt.Errorf("expected regular source metadata under 8 MiB at %s", path)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	raw, ok := readNativeEvidenceFile(root, nativeRegistryFile, 8<<20)
	if !ok {
		return nil, fmt.Errorf("could not preserve source metadata from %s", path)
	}
	target := filepath.Join(destination, nativeRegistryFile)
	if existing, err := os.ReadFile(target); err == nil {
		if !bytes.Equal(existing, raw) {
			return nil, fmt.Errorf("native source manifests differ at %s", target)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else if err := os.WriteFile(target, raw, fileMode); err != nil {
		return nil, err
	}
	return &nativeRegistry{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
}

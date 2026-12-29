package main

import (
	"io"

	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/vaults/authoring"
	"github.com/slayer-engine/slayer/vaults/caprica"
)

// powerVault is the part of the vaults the authored power exhibits read
// through. Production uses ownVault; the tests give a generated mock to
// reach the refusals a good bundle never gives.
type powerVault interface {
	// RenderSource is the checked scene, its source bytes and its first
	// camera for a view of the bundle.
	RenderSource(doc authoring.Document, view string) (set.Set, []byte, string, error)
	// ProfileSources is the digest of each profile the scene reads.
	ProfileSources(checked set.Set) (map[string][32]byte, error)
	// ReadAll reads the reader to its end.
	ReadAll(reader io.Reader) ([]byte, error)
}

// ownVault is powerVault on slayer's own vaults and io.
type ownVault struct{}

// RenderSource is caprica.RenderSource.
func (ownVault) RenderSource(doc authoring.Document, view string) (set.Set, []byte, string, error) {
	return caprica.RenderSource(doc, view)
}

// ProfileSources is the scene's own ProfileSources.
func (ownVault) ProfileSources(checked set.Set) (map[string][32]byte, error) {
	return checked.ProfileSources()
}

// ReadAll is io.ReadAll.
func (ownVault) ReadAll(reader io.Reader) ([]byte, error) {
	return io.ReadAll(reader)
}

// vault is the vault the power exhibits read through. Only a test
// replaces it.
var vault powerVault = ownVault{}

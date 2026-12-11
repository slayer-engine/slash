package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/yamlfile"
)

// minimumVersion is the lowest version of a contract's action that a
// manifest may name.
const minimumVersion = 1

// digestDigits is the number of hex digits in a SHA-256.
const digestDigits = 64

// Manifest names everything that decides a checkpoint's answers: which
// contract and version it answers, the command that runs it, and the
// files it must be running with, each held to a SHA-256. It is a small
// YAML file:
//
//	name: qwen35-4b-body-ratio
//	contract: body-ratio
//	version: 1
//	command: [game, run, native-human-action]
//	directory: /absolute/path/of/the/checkout/the/command/runs/in
//	environment:
//	  NAME: value
//	pins:
//	  - file: /absolute/path/adapter.safetensors
//	    sha256: 64 hex digits
//	gate: where the result that qualified it is written
//
// A manifest with no gate is allowed, and is unqualified wherever it is
// used.
type Manifest struct {
	name        string
	contract    string
	version     int
	command     []string
	directory   string
	environment []string
	pins        []pin
	gate        string
	hash        string
}

// pin is one file a checkpoint must be running with, and its SHA-256
// in hex.
type pin struct {
	file   string
	sha256 string
}

// manifestFile is a manifest as it is written in its file.
type manifestFile struct {
	Name        string            `yaml:"name"`
	Contract    string            `yaml:"contract"`
	Version     int               `yaml:"version"`
	Command     []string          `yaml:"command"`
	Directory   string            `yaml:"directory"`
	Environment map[string]string `yaml:"environment"`
	Pins        []pinFile         `yaml:"pins"`
	Gate        string            `yaml:"gate"`
}

// pinFile is a pin as it is written in a manifest's file.
type pinFile struct {
	File   string `yaml:"file"`
	SHA256 string `yaml:"sha256"`
}

// NewManifest reads source as the manifest in the file called file. It
// refuses YAML that is not a manifest, any key it does not know, a
// missing name, contract, command or directory, a version below 1, a
// directory or pinned file that is not an absolute path, and a sha256
// that is not 64 hex digits. Each refusal names file.
func NewManifest(file string, source []byte) (*Manifest, error) {
	var written manifestFile
	if err := yamlfile.Read(file, source, &written); err != nil {
		return nil, fmt.Errorf("rash/model: %s is not a manifest: %w",
			file, err)
	}
	if err := checkWords(file, &written); err != nil {
		return nil, err
	}
	if err := checkDirectory(file, &written); err != nil {
		return nil, err
	}
	environment, err := environmentOf(file, written.Environment)
	if err != nil {
		return nil, err
	}
	pins, err := pinsOf(file, written.Pins)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(source)
	return &Manifest{name: written.Name, contract: written.Contract,
		version: written.Version, command: written.Command,
		directory: written.Directory, environment: environment, pins: pins,
		gate: written.Gate, hash: hex.EncodeToString(sum[:])}, nil
}

// checkWords refuses a written manifest that lacks a name, a contract,
// a version of 1 or more, or a command of whole words.
func checkWords(file string, written *manifestFile) error {
	if strings.TrimSpace(written.Name) == "" ||
		strings.TrimSpace(written.Contract) == "" {
		return fmt.Errorf("rash/model: %s has no name or no contract, and "+
			"needs both", file)
	}
	if written.Version < minimumVersion {
		return fmt.Errorf("rash/model: %s has version %d, but a version of "+
			"%d or more was needed", file, written.Version, minimumVersion)
	}
	if len(written.Command) == 0 || slices.Contains(written.Command, "") {
		return fmt.Errorf("rash/model: %s has a command that is empty or has "+
			"an empty word, and needs one or more words", file)
	}
	return nil
}

// checkDirectory refuses a written manifest whose directory is missing
// or not an absolute path.
func checkDirectory(file string, written *manifestFile) error {
	if !filepath.IsAbs(written.Directory) {
		return fmt.Errorf("rash/model: %s has the directory %q, but an "+
			"absolute path was needed", file, written.Directory)
	}
	return nil
}

// environmentOf holds the written environment as NAME=value strings
// sorted by name. It refuses a name that is empty or has an equals sign.
func environmentOf(file string, written map[string]string) ([]string, error) {
	held := make([]string, 0, len(written))
	for _, name := range slices.Sorted(maps.Keys(written)) {
		if name == "" || strings.Contains(name, "=") {
			return nil, fmt.Errorf("rash/model: %s has the environment name "+
				"%q, but a name that is not empty and has no equals sign "+
				"was needed", file, name)
		}
		held = append(held, name+"="+written[name])
	}
	return held, nil
}

// pinsOf holds the written pins. It refuses a file that is not an
// absolute path and a sha256 that is not 64 hex digits.
func pinsOf(file string, written []pinFile) ([]pin, error) {
	held := make([]pin, 0, len(written))
	for _, each := range written {
		if !filepath.IsAbs(each.File) {
			return nil, fmt.Errorf("rash/model: %s pins the file %q, but "+
				"an absolute path was needed", file, each.File)
		}
		if _, err := hex.DecodeString(each.SHA256); err != nil ||
			len(each.SHA256) != digestDigits {
			return nil, fmt.Errorf("rash/model: %s pins %s to %q, but %d "+
				"hex digits were needed", file, each.File, each.SHA256,
				digestDigits)
		}
		held = append(held, pin{file: each.File, sha256: each.SHA256})
	}
	return held, nil
}

// Name is the checkpoint's name.
func (manifest *Manifest) Name() string {
	return manifest.name
}

// Contract is the name of the contract the checkpoint answers.
func (manifest *Manifest) Contract() string {
	return manifest.contract
}

// Version is the version of that contract's action it answers.
func (manifest *Manifest) Version() int {
	return manifest.version
}

// Gate is where the result that qualified the checkpoint is written,
// and empty when it has none.
func (manifest *Manifest) Gate() string {
	return manifest.gate
}

// Qualified says the manifest names a gate.
func (manifest *Manifest) Qualified() bool {
	return manifest.gate != ""
}

// Hash is the SHA-256 of the manifest's own bytes, in hex. It is
// recorded with every answer the checkpoint gives.
func (manifest *Manifest) Hash() string {
	return manifest.hash
}

// Opener opens a file to be hashed.
type Opener interface {
	Open(name string) (io.ReadCloser, error)
}

// diskFiles is the Opener of files on disk.
type diskFiles struct{}

// NewFiles is the Opener that opens files on disk.
func NewFiles() Opener {
	return diskFiles{}
}

// Open opens the file called name on disk.
func (diskFiles) Open(name string) (io.ReadCloser, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// Verify hashes every pinned file through opener and compares. A file
// that will not open, will not read, or hashes to something else is a
// refusal that names the file, and for a mismatch the hash wanted and
// the hash found. It never warns and goes on.
func (manifest *Manifest) Verify(opener Opener) error {
	if opener == nil {
		return fmt.Errorf("rash/model: the files of %s were to be verified "+
			"with no way to open them, which was needed", manifest.name)
	}
	for _, held := range manifest.pins {
		found, err := hashOf(opener, held.file)
		if err != nil {
			return err
		}
		if !strings.EqualFold(found, held.sha256) {
			return fmt.Errorf("rash/model: %s hashes to %s, but %s wanted %s",
				held.file, found, manifest.name, held.sha256)
		}
	}
	return nil
}

// hashOf is the SHA-256 in hex of the file called name, read through
// opener a piece at a time and closed. A refusal names the file.
func hashOf(opener Opener, name string) (string, error) {
	stream, err := opener.Open(name)
	if err != nil {
		return "", fmt.Errorf("rash/model: %s would not open, and its hash "+
			"was needed: %w", name, err)
	}
	sum := sha256.New()
	_, readErr := io.Copy(sum, stream)
	closeErr := stream.Close()
	if readErr != nil {
		return "", fmt.Errorf("rash/model: %s would not read to its end, "+
			"and its hash was needed: %w", name, readErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("rash/model: %s would not close after it was "+
			"read: %w", name, closeErr)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

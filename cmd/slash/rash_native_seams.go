package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/set"
	"mvdan.cc/sh/v3/interp"
)

// profileAssetReader reads a set file whose profile references resolve
// only through the loader it is given. It is an interface so a test can
// make the read refuse a scene that passed every earlier check.
type profileAssetReader interface {
	// ReadWithProfileAssets reads the set file with only that loader.
	ReadWithProfileAssets(file string, source []byte,
		load func(string) (string, []byte, error)) (set.Set, error)
}

// slayerProfileReader is the profileAssetReader that asks Slayer.
type slayerProfileReader struct{}

// ReadWithProfileAssets reads the set file with only that loader.
func (slayerProfileReader) ReadWithProfileAssets(file string, source []byte,
	load func(string) (string, []byte, error)) (set.Set, error) {
	return set.ReadWithProfileAssets(file, source, load)
}

// sceneryProfiles reads the scenery studies. A test swaps it for a
// generated mock and puts the real one back when it ends.
var sceneryProfiles profileAssetReader = slayerProfileReader{}

// turbineSessions opens the session a turbine sketch talks through. It is
// an interface so a test gives the model, the readier and the drawer.
type turbineSessions interface {
	// Open is the session for this target, working in the shell's root.
	Open(here interp.HandlerContext, root string, target rashTarget,
		settings slayerconfig.Settings) rashSession
}

// localTurbineSessions is the turbineSessions that talks to the local model.
type localTurbineSessions struct{}

// Open is the session for this target, working in the shell's root.
func (localTurbineSessions) Open(here interp.HandlerContext, root string,
	target rashTarget, settings slayerconfig.Settings) rashSession {
	return rashSession{target: target, model: newModeller(target), out: here.Stderr,
		readier: localReadier{directory: here.Dir},
		drawer:  queueDrawer{root: root, settings: settings}}
}

// turbineChat opens the turbine sketch's session. A test swaps it for a
// generated mock and puts the real one back when it ends.
var turbineChat turbineSessions = localTurbineSessions{}

// nativeAsker is a model that answers native planning and layout prompts.
// A shell's nativeModelCall is one of its Ask methods. It is an interface
// so tests give the model's replies from a generated mock.
type nativeAsker interface {
	// Ask sends the instruction and the prompt to the target model and
	// gives the text of its reply.
	Ask(ctx context.Context, target rashTarget, instruction string, prompt any) (string, error)
}

// nativeSystem is what the native GPU lane asks of the operating system.
// It is an interface so a test can make the system refuse, which no
// ordinary environment does on demand.
type nativeSystem interface {
	// Executable is the path of the running Slash program.
	Executable() (string, error)
	// Pipe opens one operating system pipe and gives its two ends.
	Pipe() (*os.File, *os.File, error)
}

// operatingSystem is the nativeSystem that asks the real operating system.
type operatingSystem struct{}

// Executable is the path of the running Slash program.
func (operatingSystem) Executable() (string, error) {
	return os.Executable()
}

// Pipe opens one operating system pipe and gives its two ends.
func (operatingSystem) Pipe() (*os.File, *os.File, error) {
	return os.Pipe()
}

// nativeHost is the system the native GPU lane runs on. A test swaps it
// for a generated mock and puts the real one back when it ends.
var nativeHost nativeSystem = operatingSystem{}

// pathResolver makes a path absolute. It is an interface so a test can
// make the resolution refuse, which an ordinary working folder does only
// when it has been removed.
type pathResolver interface {
	// Absolute is the absolute form of the path.
	Absolute(path string) (string, error)
}

// operatingPaths is the pathResolver that asks the working folder.
type operatingPaths struct{}

// Absolute is the absolute form of the path.
func (operatingPaths) Absolute(path string) (string, error) {
	return filepath.Abs(path)
}

// nativePaths resolves the scene paths the native lane copies from. A
// test swaps it for a generated mock and puts the real one back when it
// ends.
var nativePaths pathResolver = operatingPaths{}

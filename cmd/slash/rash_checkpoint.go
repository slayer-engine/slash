// What answers the rash loop's turns: a replay file, or else the first
// qualified configured checkpoint that answers the loop's contract.

package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/bodyratio"
	"github.com/slayer-engine/slash/rash/model"
)

// What a turn's heading says of what answered it.
const (
	standingReplay      = "replay"
	standingQualified   = "qualified"
	standingUnqualified = "unqualified"
)

// noCheckpoint is what rash says when no configured checkpoint answers
// the loop's contract. It takes the contract's name.
const noCheckpoint = "rash: no checkpoint is configured for %s; name one " +
	"with `rash-checkpoint PATH` in slayer's config, or pass " +
	"`--replay FILE`"

// answerer is the model that answers a loop's turns, and the standing
// its heading gives it.
type answerer struct {
	source   model.Model
	standing string
}

// loopTools gives what a checkpoint's command is made with: the runner
// that starts its process and the opener that reads its pinned files. It
// is a function so that tests give mocks and start no process.
type loopTools func() (model.Runner, model.Opener)

// realTools is the runner that starts real processes and the opener that
// opens files on disk.
func realTools() (model.Runner, model.Opener) {
	return model.NewExecRunner(), model.NewFiles()
}

// loopContract is the contract the loop edits by. It is body-ratio, for
// now the only one.
func loopContract() contract.Contract {
	return bodyratio.NewEditor()
}

var errNoCheckpoint = errors.New("no matching checkpoint")

// replayAnswerer is the replay model over the recorded replies in the
// file at path. It refuses a file that will not read and text that is
// not a replay.
func replayAnswerer(path string) (*answerer, error) {
	recorded, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("rash: the replay file will not read: %w",
			err)
	}
	replay, err := model.NewReplay(recorded)
	if err != nil {
		return nil, err
	}
	return &answerer{source: replay, standing: standingReplay}, nil
}

// configuredAnswerer is the command model of the checkpoint that
// slayer's settings name for the loop's contract. The model package's
// own refusal is given for a manifest that will not read and for pinned
// files that do not verify.
func configuredAnswerer(agreement contract.Contract, settings slayerconfig.Settings,
	tools loopTools) (*answerer, error) {
	manifest, err := chosenManifest(agreement, settings.RashCheckpoints)
	if err != nil {
		return nil, err
	}
	runner, opener := tools()
	command, err := model.NewCommand(manifest, runner, opener, time.Now)
	if err != nil {
		return nil, err
	}
	return &answerer{source: command, standing: standingOf(manifest)}, nil
}

// chosenManifest reads every manifest named, and gives the first that
// answers the agreement's name and version and is qualified, else the
// first that answers them. It refuses a manifest that will not read,
// whether or not another would do, and no manifest that answers.
func chosenManifest(agreement contract.Contract,
	paths []slayerconfig.CheckpointPath) (*model.Manifest, error) {
	var chosen *model.Manifest
	for _, path := range paths {
		manifest, err := readManifest(path.Path)
		if err != nil {
			return nil, err
		}
		if manifest.Contract() != agreement.Name() ||
			manifest.Version() != agreement.Version() {
			continue
		}
		if chosen == nil || !chosen.Qualified() && manifest.Qualified() {
			chosen = manifest
		}
	}
	if chosen == nil {
		return nil, fmt.Errorf("%w: %s", errNoCheckpoint, fmt.Sprintf(noCheckpoint, agreement.Name()))
	}
	return chosen, nil
}

// readManifest reads the manifest file at path. The model package's
// refusal, which names the file, is given as it is.
func readManifest(path string) (*model.Manifest, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("rash: the manifest %s will not read: %w",
			path, err)
	}
	return model.NewManifest(path, source)
}

// standingOf is qualified for a manifest that names a gate, and
// unqualified for one that does not.
func standingOf(manifest *model.Manifest) string {
	if manifest.Qualified() {
		return standingQualified
	}
	return standingUnqualified
}

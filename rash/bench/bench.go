// Package bench runs the checkout's own slayer on a set file: to ask
// whether the set will draw, and to draw it small for a preview. It
// knows nothing of rash's contracts or sessions; it takes paths.
package bench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"unicode/utf8"
)

const (
	// nothing is zero, for a count of nothing.
	nothing = 0

	// one is one, for the word after the first.
	one = 1

	// lowestPixels is the fewest pixels a side of a preview may have:
	// smaller draws nothing a person can read.
	lowestPixels = 16

	// highestPixels is the most pixels a side of a preview may have:
	// larger is not a preview.
	highestPixels = 4096

	// lowestRays is the fewest rays along a side of a pixel.
	lowestRays = 1

	// highestRays is the most rays along a side of a pixel.
	highestRays = 16

	// longestTail is the most bytes of a failed run's output that a
	// refusal carries, taken from the end where the reason is.
	longestTail = 600
)

// Runner runs one command and gives what it printed.
type Runner interface {
	// Run runs argv in directory and gives everything it printed, both
	// streams together. A command that exits other than zero is an
	// error, and the output is still given.
	Run(ctx context.Context, directory string, argv []string) ([]byte, error)
}

// execRunner is the Runner that starts real processes.
type execRunner struct{}

// NewExecRunner is the Runner that starts real processes.
func NewExecRunner() Runner {
	return execRunner{}
}

// Run starts argv in directory under ctx and gives what it printed.
func (execRunner) Run(ctx context.Context, directory string,
	argv []string) ([]byte, error) {
	if len(argv) == nothing {
		return nil, fmt.Errorf("rash/bench: no command to run was given")
	}
	command := exec.CommandContext(ctx, argv[nothing], argv[one:]...)
	command.Dir = directory
	return command.CombinedOutput()
}

// Size is how large a preview is drawn: its width and height in pixels
// and the rays along each side of a pixel.
type Size struct {
	width, height, rays int
}

// Dimensions gives the preview's width, height and rays per side.
func (size *Size) Dimensions() (width, height, rays int) {
	return size.width, size.height, size.rays
}

// within says whether x is from low to high, both included.
func within(x, low, high int) bool {
	return x >= low && x <= high
}

// NewSize makes the size. It refuses a width or height outside 16 to
// 4096 pixels and rays outside 1 to 16: smaller draws nothing a person
// can read, and larger is not a preview.
func NewSize(width, height, rays int) (*Size, error) {
	if !within(width, lowestPixels, highestPixels) {
		return nil, fmt.Errorf("rash/bench: width %d is outside %d to %d "+
			"pixels", width, lowestPixels, highestPixels)
	}
	if !within(height, lowestPixels, highestPixels) {
		return nil, fmt.Errorf("rash/bench: height %d is outside %d to %d "+
			"pixels", height, lowestPixels, highestPixels)
	}
	if !within(rays, lowestRays, highestRays) {
		return nil, fmt.Errorf("rash/bench: rays %d is outside %d to %d",
			rays, lowestRays, highestRays)
	}
	return &Size{width: width, height: height, rays: rays}, nil
}

// Slayer is the slayer built in one checkout, at ROOT/bin/slayer.
type Slayer struct {
	root   string
	runner Runner
}

// NewSlayer is the slayer of the checkout at root. It refuses a nil
// runner, and a checkout with no bin/slayer, saying it has not been
// built.
func NewSlayer(root string, runner Runner) (*Slayer, error) {
	if runner == nil {
		return nil, fmt.Errorf("rash/bench: a runner is needed, got nil")
	}
	binary := filepath.Join(root, "bin", "slayer")
	if _, err := os.Stat(binary); err != nil {
		return nil, fmt.Errorf("rash/bench: no slayer at %s: the "+
			"checkout has not been built: %w", binary, err)
	}
	return &Slayer{root: root, runner: runner}, nil
}

// binary is the path of the checkout's slayer.
func (slayer *Slayer) binary() string {
	return filepath.Join(slayer.root, "bin", "slayer")
}

// clipEnd is the last longestTail bytes of output at most, cut on a
// rune boundary: where the cut falls inside a rune it moves on to the
// next one.
func clipEnd(output []byte) string {
	cut := len(output) - min(len(output), longestTail)
	for cut < len(output) && !utf8.RuneStart(output[cut]) {
		cut++
	}
	return string(output[cut:])
}

// assessArgv is the command that assesses the set file at setPath.
func (slayer *Slayer) assessArgv(setPath string) []string {
	return []string{slayer.binary(), "assess", setPath}
}

// drawArgv is the command that draws the set file at setPath into
// picturePath at size, through the gpu lane.
func (slayer *Slayer) drawArgv(setPath, picturePath string,
	size *Size) []string {
	return []string{"game", "lane", "gpu", "--", slayer.binary(), "draw",
		setPath, "--out", picturePath,
		"--width", strconv.Itoa(size.width),
		"--height", strconv.Itoa(size.height),
		"--rays", strconv.Itoa(size.rays)}
}

// Assess says whether the set file at setPath will draw, by slayer's
// own assess verb. A refusal carries the end of what slayer printed,
// at most 600 bytes of it.
func (slayer *Slayer) Assess(ctx context.Context, setPath string) error {
	return slayer.AssessFrom(ctx, setPath, setPath)
}

// AssessFrom reads a frozen set while resolving relative files from its
// original authored path.
func (slayer *Slayer) AssessFrom(ctx context.Context, setPath, original string) error {
	args := slayer.assessArgv(setPath)
	if original != setPath {
		args = append(args, "--source-path", original)
	}
	out, err := slayer.runner.Run(ctx, slayer.root, args)
	if err != nil {
		return fmt.Errorf("rash/bench: slayer assess %s failed: %w\n%s",
			setPath, err, clipEnd(out))
	}
	return nil
}

// Draw draws the set file at setPath into a PNG at picturePath, at size,
// through the gpu lane as every other draw goes, so it waits its turn.
// A refusal carries the end of what was printed, at most 600 bytes.
func (slayer *Slayer) Draw(ctx context.Context, setPath, picturePath string, size *Size) error {
	if size == nil {
		return fmt.Errorf("rash/bench: a size is needed to draw, got nil")
	}
	argv := slayer.drawArgv(setPath, picturePath, size)
	out, err := slayer.runner.Run(ctx, slayer.root, argv)
	if err != nil {
		return fmt.Errorf("rash/bench: slayer draw %s failed: %w\n%s",
			setPath, err, clipEnd(out))
	}
	return nil
}

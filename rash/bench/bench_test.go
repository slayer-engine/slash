package bench

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"

	"github.com/slayer-engine/slash/rash/bench/mocks"
)

const (
	// directoryMode is the mode of the directories tests make.
	directoryMode = 0o755

	// binaryMode is the mode of the files tests make.
	binaryMode = 0o755

	// prefix opens every refusal.
	prefix = "rash/bench: "

	// documentedLowestPixels and the three after it are the bounds as
	// the doc comment of NewSize states them, restated so a wrong
	// package constant is caught.
	documentedLowestPixels  = 16
	documentedHighestPixels = 4096
	documentedHighestRays   = 16
	documentedTail          = 600
)

// words gives its arguments as a list.
func words(given ...string) []string {
	return given
}

// sizes gives its arguments as a list.
func sizes(given ...*Size) []*Size {
	return given
}

// bytesOf gives the bytes of text.
func bytesOf(text string) []byte {
	return []byte(text)
}

// builtRoot makes a checkout that has an empty bin/slayer in it.
func builtRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "bin"), directoryMode); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(root, "bin", "slayer")
	if err := os.WriteFile(empty, nil, binaryMode); err != nil {
		t.Fatal(err)
	}
	return root
}

// newBench makes a Slayer over a built checkout and a mock Runner, and
// gives them with the checkout's root.
func newBench(t *testing.T) (*Slayer, *mocks.MockRunner, string) {
	t.Helper()
	mock := mocks.NewMockRunner(gomock.NewController(t))
	root := builtRoot(t)
	slayer, err := NewSlayer(root, mock)
	if err != nil {
		t.Fatal(err)
	}
	return slayer, mock, root
}

// sizeOf makes a size that must be valid.
func sizeOf(t *testing.T, width, height, rays int) *Size {
	t.Helper()
	size, err := NewSize(width, height, rays)
	if err != nil {
		t.Fatal(err)
	}
	return size
}

// requireRefusal fails the test unless err is a rash/bench refusal.
func requireRefusal(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("want a refusal, got nil")
	}
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("refusal %q does not open with %q", err, prefix)
	}
}

// longOutput is output far longer than the tail, with its two ends
// marked.
func longOutput() []byte {
	return bytesOf("HEAD" + strings.Repeat("x", 2*longestTail) + "TAIL")
}

// printedBoth says whether out holds the words out and err.
func printedBoth(out []byte) bool {
	return strings.Contains(string(out), "out") &&
		strings.Contains(string(out), "err")
}

// TestExecRunnerZeroExit: a command that exits zero is not an error.
func TestExecRunnerZeroExit(t *testing.T) {
	ctx := context.Background()
	out, err := NewExecRunner().Run(ctx, t.TempDir(), words("true"))
	if err != nil || len(out) != 0 {
		t.Fatalf("true gave %q, %v", out, err)
	}
}

// TestExecRunnerNonZeroExit is the anti-test: false is an error.
func TestExecRunnerNonZeroExit(t *testing.T) {
	ctx := context.Background()
	out, err := NewExecRunner().Run(ctx, t.TempDir(), words("false"))
	var exited *exec.ExitError
	if !errors.As(err, &exited) {
		t.Fatalf("false gave %v, want an exit error", err)
	}
	if len(out) != 0 {
		t.Fatalf("false printed %q", out)
	}
}

// TestExecRunnerBothStreams: standard output and error come together.
func TestExecRunnerBothStreams(t *testing.T) {
	script := words("sh", "-c", "echo out; echo err >&2")
	out, err := NewExecRunner().Run(context.Background(), t.TempDir(), script)
	if err != nil {
		t.Fatal(err)
	}
	if !printedBoth(out) {
		t.Fatalf("output %q lacks one stream", out)
	}
}

// TestExecRunnerFailureKeepsOutput is the anti-test: the same script
// exiting 3 is an error, and still gives what it printed.
func TestExecRunnerFailureKeepsOutput(t *testing.T) {
	script := words("sh", "-c", "echo out; echo err >&2; exit 3")
	out, err := NewExecRunner().Run(context.Background(), t.TempDir(), script)
	if err == nil {
		t.Fatal("want an error from exit 3")
	}
	if !printedBoth(out) {
		t.Fatalf("output %q lost on failure", out)
	}
}

// TestExecRunnerCancelled: a context already cancelled starts nothing.
func TestExecRunnerCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewExecRunner().Run(ctx, t.TempDir(), words("true"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled context gave %v", err)
	}
}

// TestExecRunnerLiveContext is the anti-test: the same command under a
// live context runs.
func TestExecRunnerLiveContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := NewExecRunner().Run(ctx, t.TempDir(), words("true")); err != nil {
		t.Fatal(err)
	}
}

// printedDirectory runs pwd in directory and gives where it says it is.
func printedDirectory(t *testing.T, directory string) string {
	t.Helper()
	out, err := NewExecRunner().Run(context.Background(), directory, words("pwd"))
	if err != nil {
		t.Fatal(err)
	}
	printed, err := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	return printed
}

// TestExecRunnerDirectory: the command runs in the directory given, and
// as the anti-test, a different directory prints a different place.
func TestExecRunnerDirectory(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	want, err := filepath.EvalSymlinks(first)
	if err != nil {
		t.Fatal(err)
	}
	if got := printedDirectory(t, first); got != want {
		t.Fatalf("ran in %q, want %q", got, want)
	}
	if printedDirectory(t, second) == want {
		t.Fatal("two directories printed the same place")
	}
}

// TestExecRunnerNoCommand: an empty argv is refused with no output.
func TestExecRunnerNoCommand(t *testing.T) {
	out, err := NewExecRunner().Run(context.Background(), t.TempDir(), nil)
	requireRefusal(t, err)
	if out != nil {
		t.Fatalf("refusal gave output %q", out)
	}
}

// sizeCase is one call of NewSize and whether it is accepted.
type sizeCase struct {
	name                string
	width, height, rays int
	accepted            bool
}

// sizeCases pairs every edge accepted with the step past it refused.
func sizeCases() []sizeCase {
	return []sizeCase{
		{"lowest width", lowestPixels, 64, 1, true},
		{"width one below", lowestPixels - 1, 64, 1, false},
		{"highest width", highestPixels, 64, 1, true},
		{"width one above", highestPixels + 1, 64, 1, false},
		{"lowest height", 64, lowestPixels, 1, true},
		{"height one below", 64, lowestPixels - 1, 1, false},
		{"highest height", 64, highestPixels, 1, true},
		{"height one above", 64, highestPixels + 1, 1, false},
		{"lowest rays", 64, 64, lowestRays, true},
		{"rays one below", 64, 64, lowestRays - 1, false},
		{"highest rays", 64, 64, highestRays, true},
		{"rays one above", 64, 64, highestRays + 1, false},
	}
}

// TestNewSize checks each edge, and the refusal beside it.
func TestNewSize(t *testing.T) {
	for _, each := range sizeCases() {
		size, err := NewSize(each.width, each.height, each.rays)
		if each.accepted {
			if err != nil || size == nil {
				t.Errorf("%s: refused: %v", each.name, err)
			}
			continue
		}
		requireRefusal(t, err)
		if size != nil {
			t.Errorf("%s: refusal gave a size", each.name)
		}
	}
}

// TestNewSizeDocumentedBounds: the package's bounds are the documented
// ones. The anti-tests are the steps one past each.
func TestNewSizeDocumentedBounds(t *testing.T) {
	sizeOf(t, documentedLowestPixels, documentedHighestPixels, 1)
	sizeOf(t, documentedHighestPixels, documentedLowestPixels,
		documentedHighestRays)
	_, err := NewSize(documentedLowestPixels-1, documentedLowestPixels, 1)
	requireRefusal(t, err)
	_, err = NewSize(documentedLowestPixels, documentedHighestPixels+1, 1)
	requireRefusal(t, err)
	_, err = NewSize(documentedLowestPixels, documentedLowestPixels,
		documentedHighestRays+1)
	requireRefusal(t, err)
	if longestTail != documentedTail {
		t.Fatalf("tail is %d, documented %d", longestTail, documentedTail)
	}
}

// TestNewSizeKeepsValues: what was asked is what is held.
func TestNewSizeKeepsValues(t *testing.T) {
	size := sizeOf(t, 320, 200, 3)
	if *size != (Size{width: 320, height: 200, rays: 3}) {
		t.Fatalf("size holds %+v", *size)
	}
}

// TestNewSlayerBuilt: a checkout with bin/slayer and a runner is taken.
func TestNewSlayerBuilt(t *testing.T) {
	mock := mocks.NewMockRunner(gomock.NewController(t))
	slayer, err := NewSlayer(builtRoot(t), mock)
	if err != nil || slayer == nil {
		t.Fatalf("built checkout refused: %v", err)
	}
}

// TestNewSlayerNotBuilt is the anti-test: the same call over a checkout
// with no bin/slayer is refused, and says it has not been built.
func TestNewSlayerNotBuilt(t *testing.T) {
	mock := mocks.NewMockRunner(gomock.NewController(t))
	slayer, err := NewSlayer(t.TempDir(), mock)
	requireRefusal(t, err)
	if slayer != nil {
		t.Fatal("refusal gave a slayer")
	}
	if !strings.Contains(err.Error(), "not been built") {
		t.Fatalf("refusal %q does not say it is not built", err)
	}
}

// TestNewSlayerNoRunner is the anti-test of TestNewSlayerBuilt: the same
// built checkout with a nil runner is refused.
func TestNewSlayerNoRunner(t *testing.T) {
	slayer, err := NewSlayer(builtRoot(t), nil)
	requireRefusal(t, err)
	if slayer != nil {
		t.Fatal("refusal gave a slayer")
	}
}

// TestAssessRuns: assess runs the checkout's binary in the checkout
// with the set file, and no error is no refusal.
func TestAssessRuns(t *testing.T) {
	slayer, mock, root := newBench(t)
	binary := filepath.Join(root, "bin", "slayer")
	mock.EXPECT().Run(context.Background(), root,
		words(binary, "assess", "scene.yaml")).Return(bytesOf("ok"), nil)
	if err := slayer.Assess(context.Background(), "scene.yaml"); err != nil {
		t.Fatal(err)
	}
}

func TestAssessFromPassesTheAuthoredSourceBesideTheCopy(t *testing.T) {
	slayer, mock, root := newBench(t)
	binary := filepath.Join(root, "bin", "slayer")
	ctx := t.Context()
	mock.EXPECT().Run(ctx, root, words(binary, "assess", "working.yaml",
		"--source-path", "authored.yaml")).Return(bytesOf("ok"), nil)
	if err := slayer.AssessFrom(ctx, "working.yaml", "authored.yaml"); err != nil {
		t.Fatal(err)
	}
}

// TestAssessFails is the anti-test: the same call with the runner
// failing is refused, carrying the end of the output and the cause.
func TestAssessFails(t *testing.T) {
	slayer, mock, _ := newBench(t)
	cause := errors.New("exit status 1")
	mock.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(longOutput(), cause)
	err := slayer.Assess(context.Background(), "scene.yaml")
	requireRefusal(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("refusal %v does not wrap its cause", err)
	}
	if !strings.HasSuffix(err.Error(), "TAIL") {
		t.Fatalf("refusal does not end with the end of the output")
	}
	if strings.Contains(err.Error(), "HEAD") {
		t.Fatal("refusal carries the start of the output")
	}
}

// TestAssessFailureShortOutput: output under the limit is carried whole.
func TestAssessFailureShortOutput(t *testing.T) {
	slayer, mock, _ := newBench(t)
	mock.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(bytesOf("HEAD short TAIL"), errors.New("exit status 1"))
	err := slayer.Assess(context.Background(), "scene.yaml")
	requireRefusal(t, err)
	if !strings.HasSuffix(err.Error(), "HEAD short TAIL") {
		t.Fatalf("refusal %q lost short output", err)
	}
}

// TestDrawRuns: draw goes through the gpu lane with every flag.
func TestDrawRuns(t *testing.T) {
	slayer, mock, root := newBench(t)
	binary := filepath.Join(root, "bin", "slayer")
	want := words("game", "lane", "gpu", "--", binary, "draw", "scene.yaml",
		"--out", "preview.png", "--width", "64", "--height", "48",
		"--rays", "4")
	mock.EXPECT().Run(context.Background(), root, want).Return(nil, nil)
	err := slayer.Draw(context.Background(), "scene.yaml", "preview.png",
		sizeOf(t, 64, 48, 4))
	if err != nil {
		t.Fatal(err)
	}
}

// drawnTwice gives the argv that draws at each of two sizes send to
// the runner, from one Slayer.
func drawnTwice(t *testing.T, narrow, wide *Size) ([]string, []string) {
	t.Helper()
	slayer, mock, _ := newBench(t)
	var sent [][]string
	mock.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, argv []string) ([]byte, error) {
			sent = append(sent, argv)
			return nil, nil
		}).Times(2)
	for _, size := range sizes(narrow, wide) {
		err := slayer.Draw(context.Background(), "a.yaml", "a.png", size)
		if err != nil {
			t.Fatal(err)
		}
	}
	return sent[0], sent[1]
}

// TestDrawSizeReachesArgv is the anti-test of TestDrawRuns: changing
// only the width changes only the width in the argv.
func TestDrawSizeReachesArgv(t *testing.T) {
	first, second := drawnTwice(t, sizeOf(t, 64, 48, 4), sizeOf(t, 65, 48, 4))
	if len(first) != len(second) {
		t.Fatalf("argv lengths differ: %v, %v", first, second)
	}
	differ := 0
	for i := range first {
		if first[i] != second[i] {
			differ++
		}
	}
	if differ != 1 {
		t.Fatalf("%d words differ, want 1: %v, %v", differ, first, second)
	}
}

// TestDrawFails: a failed draw is refused with the end of the output.
func TestDrawFails(t *testing.T) {
	slayer, mock, _ := newBench(t)
	cause := errors.New("exit status 2")
	mock.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(longOutput(), cause)
	err := slayer.Draw(context.Background(), "a.yaml", "a.png",
		sizeOf(t, 64, 48, 4))
	requireRefusal(t, err)
	if !errors.Is(err, cause) || !strings.HasSuffix(err.Error(), "TAIL") {
		t.Fatalf("refusal %v lacks its cause or the end of the output", err)
	}
	if strings.Contains(err.Error(), "HEAD") {
		t.Fatal("refusal carries the start of the output")
	}
}

// TestDrawNoSize is the anti-test of TestDrawRuns: with no size the
// draw is refused, and nothing is run (the mock has no expectation).
func TestDrawNoSize(t *testing.T) {
	slayer, _, _ := newBench(t)
	err := slayer.Draw(context.Background(), "a.yaml", "a.png", nil)
	requireRefusal(t, err)
}

// TestClipEndLimit: 600 bytes are kept whole, 601 lose the first.
func TestClipEndLimit(t *testing.T) {
	whole := strings.Repeat("x", longestTail)
	if got := clipEnd(bytesOf(whole)); got != whole {
		t.Fatalf("600 bytes were cut to %d", len(got))
	}
	over := "y" + whole
	if got := clipEnd(bytesOf(over)); got != whole {
		t.Fatalf("601 bytes gave %d bytes, want the last 600", len(got))
	}
}

// TestClipEndRuneBoundary: a cut that falls inside a rune moves on to
// the next rune, so the result stays valid.
func TestClipEndRuneBoundary(t *testing.T) {
	rest := strings.Repeat("x", longestTail-1)
	got := clipEnd(bytesOf("世" + rest))
	if got != rest {
		t.Fatalf("cut inside a rune gave %d bytes, want %d", len(got), len(rest))
	}
	whole := "世" + strings.Repeat("x", longestTail-3)
	if got := clipEnd(bytesOf(whole)); got != whole {
		t.Fatal("600 bytes starting with a rune were cut")
	}
}

// edges gives the numbers either side of the pixel bounds.
func edges() []int {
	return []int{lowestPixels - 1, lowestPixels, lowestPixels + 1,
		highestPixels - 1, highestPixels, highestPixels + 1}
}

// pixelsGenerator draws a width or height, near the bounds as often as
// not.
func pixelsGenerator() *rapid.Generator[int] {
	return rapid.OneOf(rapid.IntRange(-50, highestPixels+900),
		rapid.SampledFrom(edges()))
}

// raysGenerator draws a ray count around its bounds.
func raysGenerator() *rapid.Generator[int] {
	return rapid.IntRange(-5, highestRays+20)
}

// between says whether x is from low to high, both included.
func between(x, low, high int) bool {
	return x >= low && x <= high
}

// TestPropertyNewSize: NewSize accepts exactly the ranges.
func TestPropertyNewSize(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		width := pixelsGenerator().Draw(rt, "width")
		height := pixelsGenerator().Draw(rt, "height")
		rays := raysGenerator().Draw(rt, "rays")
		inside := between(width, lowestPixels, highestPixels) &&
			between(height, lowestPixels, highestPixels) &&
			between(rays, lowestRays, highestRays)
		size, err := NewSize(width, height, rays)
		if inside != (err == nil) {
			rt.Fatalf("%d x %d, %d rays: inside %v, error %v", width,
				height, rays, inside, err)
		}
		if inside != (size != nil) {
			rt.Fatalf("size and error disagree: %v, %v", size, err)
		}
	})
}

// piecesGenerator draws text made of one-, two-, three- and four-byte
// runes, from nothing to about three thousand bytes.
func piecesGenerator() *rapid.Generator[string] {
	pieces := rapid.SampledFrom(words("a", "é", "世", "\U0001f600"))
	return rapid.Map(rapid.SliceOfN(pieces, 0, 750), func(each []string) string {
		return strings.Join(each, "")
	})
}

// TestPropertyClipEndText: for valid text the clip is at most 600
// bytes, valid, a suffix, and loses no more than it must.
func TestPropertyClipEndText(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		text := piecesGenerator().Draw(rt, "text")
		got := clipEnd(bytesOf(text))
		if len(got) > longestTail || !utf8.ValidString(got) {
			rt.Fatalf("clip of %d bytes gave %d bytes, valid %v",
				len(text), len(got), utf8.ValidString(got))
		}
		if !strings.HasSuffix(text, got) {
			rt.Fatal("clip is not a suffix of its input")
		}
		if len(text) <= longestTail && got != text {
			rt.Fatal("short text was cut")
		}
		if len(text) > longestTail && len(got) < longestTail-utf8.UTFMax {
			rt.Fatalf("clip of %d bytes kept only %d", len(text), len(got))
		}
	})
}

// TestPropertyClipEndBytes: for any bytes the clip is at most 600 bytes
// and a suffix of its input.
func TestPropertyClipEndBytes(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		given := rapid.SliceOfN(rapid.Byte(), 0, 2000).Draw(rt, "bytes")
		got := clipEnd(given)
		if len(got) > longestTail || !strings.HasSuffix(string(given), got) {
			rt.Fatalf("clip of %d bytes gave %d bytes", len(given), len(got))
		}
	})
}

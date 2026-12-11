package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/bench"
	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/edits"
	editmocks "github.com/slayer-engine/slash/rash/edits/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// The fixtures: the real human scene, and replies recorded against it.
const (
	humanFixture  = "testdata/human.set.yaml"
	replayFixture = "testdata/rash-replay.jsonl"
)

// The words the replay fixture has a reply for. The hip words set the
// hip, the eyes words are declined, the shoulder words widen the
// shoulders, and the ten-times words are refused as out of bounds.
const (
	hipWords = "Set the hip breadth multiplier to 1.04, " +
		"keeping shoulder breadth unchanged."
	eyesWords     = "What colour are the eyes?"
	shoulderWords = "Make the shoulders two percent broader."
	tenTimesWords = "Make the hips ten times wider."
)

// What a turn prints, as the tests expect it.
const (
	okReport = "   shape ok, bounds ok, read ok, assess ok, preserved ok, " +
		"meaning not verified"
	declinedReport = "   shape ok, bounds not run, read not run, " +
		"assess not run, preserved not run, meaning not verified"
	hipLine      = "   hip_breadth_ratio set 1.04"
	shoulderLine = "   shoulder_breadth_ratio multiply 1.02"
	heading      = "body-ratio, replay, replay, 0.0s"
)

// plainSettings are settings that say nothing: no team, no checkpoint.
var plainSettings slayerconfig.Settings

// humanSize is the size a preview of the human scene is drawn at: its film
// is 350 by 450, which fits a 320 box as 249 by 320.
func humanSize() *bench.Size {
	size, err := bench.NewSize(humanWide, humanHigh, previewRays)
	if err != nil {
		panic(err)
	}
	return size
}

// The sides of humanSize.
const (
	humanWide = 249
	humanHigh = 320
)

// noSettings points SLAYER_CONFIG at a file that is not there, so that a
// test never reads the settings of the person running it.
func noSettings(t *testing.T) {
	t.Helper()
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "none"))
}

// acceptingReader is a check.Reader that reads every scene. The tests
// use it because slayer's own reader does not take the human recipe of
// the real scene, and what these tests hold is the loop and not that
// reader.
type acceptingReader struct{}

// Read reads the scene, and says nothing against it.
func (acceptingReader) Read(string, []byte) error {
	return nil
}

// loopRig is a loop over the real human scene, with a mock bench and its
// output in a buffer.
type loopRig struct {
	loop   *rashLoop
	bench  *MockBench
	out    *bytes.Buffer
	folder string
}

// testInputs is the human scene and the replay fixture, read.
func testInputs(t *testing.T) *loopInputs {
	t.Helper()
	inputs, err := readInputs(".", &loopOptions{scene: humanFixture,
		replay: replayFixture}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	return inputs
}

// newRig is a loop in a new temporary folder.
func newRig(t *testing.T) *loopRig {
	t.Helper()
	return newRigWith(t, testInputs(t))
}

// newRigWith is a loop over these inputs in a new temporary folder.
func newRigWith(t *testing.T, inputs *loopInputs) *loopRig {
	t.Helper()
	var out bytes.Buffer
	folder := t.TempDir()
	workbench := NewMockBench(gomock.NewController(t))
	loop, err := newRashLoop(t.Context(), workbench, acceptingReader{},
		inputs, folder, loopScreen{out: &out})
	if err != nil {
		t.Fatal(err)
	}
	return &loopRig{loop: loop, bench: workbench, out: &out, folder: folder}
}

// assesses expects one assess of the candidate file, which passes.
func (rig *loopRig) assesses() {
	rig.bench.EXPECT().Assess(gomock.Any(),
		filepath.Join(rig.folder, candidateFile)).Return(nil)
}

// draws expects the scene in hand to be drawn into the named picture, a
// number of times, and gives the call's result.
func (rig *loopRig) draws(name string, times int, result error) {
	rig.bench.EXPECT().Draw(gomock.Any(), filepath.Join(rig.folder,
		edits.SceneFile), filepath.Join(rig.folder, name),
		humanSize()).Return(result).Times(times)
}

// said is the lines printed since it was last asked, without the
// session folder's path, which is different in every run.
func (rig *loopRig) said() []string {
	text := strings.ReplaceAll(rig.out.String(), rig.folder, "FOLDER")
	rig.out.Reset()
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// take takes one turn on words, and fails the test on a refusal.
func (rig *loopRig) take(t *testing.T, words string) *edits.Turn {
	t.Helper()
	turn, err := rig.loop.turn(t.Context(), words)
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

// wantLines fails the test unless got is want.
func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("printed:\n%s\nwant:\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"))
	}
}

// failWith fails the test unless err says what.
func failWith(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), what) {
		t.Fatalf("got %v, want a refusal saying %q", err, what)
	}
}

func TestParseLoopOptionsTakesTheSceneTheReplayAndTheWords(t *testing.T) {
	got, err := parseLoopOptions([]string{"--scene", "a.yaml", "--replay",
		"b.jsonl", "make", "it", "wide"})
	if err != nil {
		t.Fatal(err)
	}
	want := loopOptions{scene: "a.yaml", replay: "b.jsonl",
		words: "make it wide"}
	if *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestParseLoopOptionsTakesTheOptionsInEitherOrderAndNoWords(t *testing.T) {
	got, err := parseLoopOptions([]string{"--replay", "b.jsonl", "--scene",
		"a.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if got.scene != "a.yaml" || got.replay != "b.jsonl" || got.words != "" {
		t.Errorf("got %+v", *got)
	}
}

func TestParseLoopOptionsLeavesTheReplayEmptyWhenNoneIsGiven(t *testing.T) {
	got, err := parseLoopOptions([]string{"--scene", "a.yaml", "words"})
	if err != nil || got.replay != "" || got.words != "words" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestParseLoopOptionsRefusesAnOptionWithNoValue(t *testing.T) {
	_, err := parseLoopOptions([]string{"--scene"})
	failWith(t, err, "--scene needs a file")
	_, err = parseLoopOptions([]string{"--scene", "a.yaml", "--replay"})
	failWith(t, err, "--replay needs a file")
	_, err = parseLoopOptions([]string{"--scene", ""})
	failWith(t, err, "--scene needs a file")
}

func TestParseLoopOptionsRefusesWordsThatBeginBeforeTheScene(t *testing.T) {
	_, err := parseLoopOptions([]string{"make", "--scene", "a.yaml"})
	failWith(t, err, noScene)
}

func TestReadInputsReadsTheSceneAndTheReplay(t *testing.T) {
	inputs := testInputs(t)
	want, err := filepath.Abs(humanFixture)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.document.Name() != want ||
		inputs.answerer.standing != standingReplay {
		t.Errorf("got %+v", inputs)
	}
}

func TestReadInputsTakesARelativeNameFromTheShellsPlace(t *testing.T) {
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	_, err = readInputs(dir, &loopOptions{scene: "human.set.yaml",
		replay: "rash-replay.jsonl"}, plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readInputs(t.TempDir(), &loopOptions{scene: "human.set.yaml",
		replay: "rash-replay.jsonl"}, plainSettings, realTools)
	failWith(t, err, "the scene file will not read")
}

func TestReadInputsRefusesAFileThatWillNotRead(t *testing.T) {
	_, err := readInputs(".", &loopOptions{scene: "testdata/none.yaml",
		replay: replayFixture}, plainSettings, realTools)
	failWith(t, err, "the scene file will not read")
	_, err = readInputs(".", &loopOptions{scene: humanFixture,
		replay: "testdata/none.jsonl"}, plainSettings, realTools)
	failWith(t, err, "the replay file will not read")
}

func TestReadInputsWithNoReplayAndNoCheckpointRefusesOneShot(t *testing.T) {
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "missing-config"))
	_, err := readInputs(".", &loopOptions{scene: humanFixture, words: shoulderWords},
		plainSettings, realTools)
	failWith(t, err, "no checkpoint is configured for body-ratio")
	failWith(t, err, "`rash-checkpoint PATH` in slayer's config")
	failWith(t, err, "`--replay FILE`")
	_, err = readInputs(".", &loopOptions{scene: "testdata/none.yaml"},
		plainSettings, realTools)
	failWith(t, err, "the scene file will not read")
}

func TestReadInputsRefusesTextThatIsNotASceneOrNotAReplay(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "bad.yaml", "a: [\n")
	put(t, dir, "bad.jsonl", "this is not json\n")
	replay, err := filepath.Abs(replayFixture)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readInputs(dir, &loopOptions{scene: "bad.yaml", replay: replay},
		plainSettings, realTools)
	if err == nil || strings.Contains(err.Error(), "will not read") {
		t.Errorf("a scene that is not YAML gave %v", err)
	}
	_, err = readInputs(".", &loopOptions{scene: humanFixture,
		replay: filepath.Join(dir, "bad.jsonl")}, plainSettings, realTools)
	failWith(t, err, "rash/model")
}

func TestOwnerNameIsLowerCaseWithHyphensForOtherCharacters(t *testing.T) {
	for team, want := range map[string]string{
		"Night Shift": "night-shift", "a/b_c.d": "a-b-c-d",
		"ok-1": "ok-1", "Über": "-ber",
	} {
		if got := ownerName(team); got != want {
			t.Errorf("ownerName(%q) = %q, want %q", team, got, want)
		}
	}
}

func TestFolderPrefixNamesTheTeamAndTheNoTeamPrefixDoesNot(t *testing.T) {
	if got := folderPrefix("2026-11-30", "Night Owls"); got !=
		"2026-11-30-night-owls-rash-" {
		t.Errorf("with a team: %q", got)
	}
	if got := folderPrefix("2026-11-30", ""); got != "2026-11-30-rash-" {
		t.Errorf("with none: %q", got)
	}
}

func TestNewSessionFolderMakesADatedPrivateFolderUnderTheStills(t *testing.T) {
	renders := t.TempDir()
	made, err := newSessionFolder(renders, "", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(made)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("stat %v, %v", info, err)
	}
	frames := filepath.Join(renders, stillsName)
	if filepath.Dir(made) != frames ||
		!strings.HasPrefix(filepath.Base(made), "2026-11-30-rash-") {
		t.Errorf("made %s, want a 2026-11-30-rash- folder in %s", made, frames)
	}
}

// anti-test of the one above: the same, with a team.
func TestNewSessionFolderNamesTheTeamWhenThereIsOne(t *testing.T) {
	renders := t.TempDir()
	made, err := newSessionFolder(renders, "Night Owls", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(made), "2026-11-30-night-owls-rash-") {
		t.Errorf("made %s", made)
	}
}

func TestNewSessionFolderMakesANewFolderEachTime(t *testing.T) {
	renders := t.TempDir()
	first, err := newSessionFolder(renders, "", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	second, err := newSessionFolder(renders, "", fixedNow)
	if err != nil || first == second {
		t.Errorf("first %s, second %s, %v", first, second, err)
	}
}

func TestNewSessionFolderRefusesAStillsFolderThatCannotBeMade(t *testing.T) {
	renders := t.TempDir()
	put(t, renders, stillsName, "a file where a folder goes")
	_, err := newSessionFolder(renders, "", fixedNow)
	failWith(t, err, "the stills folder could not be made")
}

func TestNewSessionFolderRefusesAFolderThatCannotBeMade(t *testing.T) {
	renders := t.TempDir()
	frames := filepath.Join(renders, stillsName)
	if err := os.Mkdir(frames, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(frames, 0o700) })
	_, err := newSessionFolder(renders, "", fixedNow)
	failWith(t, err, "the session folder could not be made")
}

func TestAssessorWritesTheCandidateAndAsksTheBenchAboutIt(t *testing.T) {
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	workbench := NewMockBench(gomock.NewController(t))
	workbench.EXPECT().Assess(gomock.Any(),
		filepath.Join(folder, candidateFile)).Return(nil)
	document, err := setdoc.NewDocument(sceneName, []byte("a: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	assessor := benchAssessor{ctx: t.Context(), store: store,
		workbench: workbench, folder: folder}
	if err := assessor.Assess(document); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(folder, candidateFile))
	if err != nil || string(written) != "a: 1\n" {
		t.Errorf("candidate %q, %v", written, err)
	}
}

func TestAssessorGivesTheBenchsRefusal(t *testing.T) {
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	workbench := NewMockBench(gomock.NewController(t))
	workbench.EXPECT().Assess(gomock.Any(), gomock.Any()).
		Return(errors.New("the camera is inside a thing"))
	document, err := setdoc.NewDocument(sceneName, []byte("a: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	assessor := benchAssessor{ctx: t.Context(), store: store,
		workbench: workbench, folder: folder}
	failWith(t, assessor.Assess(document), "the camera is inside a thing")
}

func TestAssessorAsksNothingWhenTheCandidateCannotBeWritten(t *testing.T) {
	store := editmocks.NewMockStore(gomock.NewController(t))
	store.EXPECT().Write(candidateFile, gomock.Any()).
		Return(errors.New("disk full"))
	workbench := NewMockBench(gomock.NewController(t))
	document, err := setdoc.NewDocument(sceneName, []byte("a: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	assessor := benchAssessor{ctx: t.Context(), store: store,
		workbench: workbench, folder: "unused"}
	failWith(t, assessor.Assess(document), "disk full")
}

func TestNewRashLoopRefusesAFolderThatIsNotThere(t *testing.T) {
	_, err := newRashLoop(t.Context(), NewMockBench(gomock.NewController(t)),
		check.NewSetReader(), testInputs(t),
		filepath.Join(t.TempDir(), "none"), loopScreen{})
	failWith(t, err, "could not be opened as a folder")
}

func TestNewRashLoopRefusesAReaderThatIsNotThere(t *testing.T) {
	_, err := newRashLoop(t.Context(), NewMockBench(gomock.NewController(t)),
		nil, testInputs(t), t.TempDir(), loopScreen{})
	failWith(t, err, "a reader was needed")
}

func TestNewRashLoopRefusesAFolderItCannotWriteTo(t *testing.T) {
	folder := t.TempDir()
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
	_, err := newRashLoop(t.Context(), NewMockBench(gomock.NewController(t)),
		check.NewSetReader(), testInputs(t), folder, loopScreen{})
	if err == nil {
		t.Fatal("a session was made in a folder that cannot be written to")
	}
}

func TestAnAppliedTurnPrintsItsLinesAndDrawsThePicture(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	wantLines(t, rig.said(), "1  "+heading, hipLine, okReport,
		"FOLDER/turn-1.png")
}

func TestADeclinedTurnPrintsThatNothingChangedAndDrawsNothing(t *testing.T) {
	rig := newRig(t)
	rig.take(t, eyesWords)
	wantLines(t, rig.said(), "1  "+heading, "   declined", declinedReport,
		"   no edit; the scene is unchanged")
}

func TestARefusedTurnPrintsItsThreeLinesAndDrawsNothing(t *testing.T) {
	rig := newRig(t)
	turn := rig.take(t, tenTimesWords)
	got := rig.said()
	if turn.Applied() || turn.Declined() || len(got) != 3 {
		t.Fatalf("applied %v, declined %v, printed %q", turn.Applied(),
			turn.Declined(), got)
	}
	if got[0] != "1  "+heading ||
		got[1] != "   hip_breadth_ratio multiply 10" ||
		!strings.HasPrefix(got[2], "   shape ok, bounds failed [") {
		t.Errorf("printed %q", got)
	}
}

func TestADrawThatFailsPrintsTheRefusalAndTheTurnStaysApplied(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, errors.New("slayer draw failed"))
	turn := rig.take(t, hipWords)
	wantLines(t, rig.said(), "1  "+heading, hipLine, okReport,
		"slayer draw failed")
	if !turn.Applied() {
		t.Error("the turn was not applied")
	}
}

func TestAPictureThatIsNotThereIsSaidWhereThereIsATerminal(t *testing.T) {
	rig := newRig(t)
	rig.loop.terminal = true
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	if !strings.Contains(rig.out.String(), "no such file") {
		t.Errorf("printed %q", rig.out.String())
	}
}

func TestAPictureThatIsThereIsShownInlineAtATerminal(t *testing.T) {
	rig := newRig(t)
	rig.loop.terminal = true
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(),
		humanSize()).DoAndReturn(func(_ context.Context, _, picture string,
		_ *bench.Size) error {
		return os.WriteFile(picture, tinyPicture, fileMode)
	})
	rig.take(t, hipWords)
	if !strings.Contains(rig.out.String(), "\x1b_Ga=T,f=100") {
		t.Errorf("printed %q", rig.out.String())
	}
}

func TestAHandEditIsSaidBeforeTheTurn(t *testing.T) {
	rig := newRig(t)
	path := filepath.Join(rig.folder, edits.SceneFile)
	scene, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(scene, '\n'), fileMode); err != nil {
		t.Fatal(err)
	}
	rig.take(t, eyesWords)
	got := rig.said()
	if got[0] != handEdited || got[1] != "1  "+heading {
		t.Errorf("printed %q", got)
	}
}

func TestNoHandEditIsSaidWhenTheSceneFileIsAsItWas(t *testing.T) {
	rig := newRig(t)
	rig.take(t, eyesWords)
	if got := rig.said(); got[0] != "1  "+heading {
		t.Errorf("printed %q", got)
	}
}

func TestATurnRefusesASceneFileThatIsGone(t *testing.T) {
	rig := newRig(t)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	_, err := rig.loop.turn(t.Context(), eyesWords)
	failWith(t, err, "the scene file could not be read")
}

func TestATurnRefusesWordsThatHaveNoRecordedReply(t *testing.T) {
	rig := newRig(t)
	_, err := rig.loop.turn(t.Context(), keepWord)
	failWith(t, err, "no recorded reply")
	if rig.out.Len() != 0 {
		t.Errorf("printed %q", rig.out.String())
	}
}

func TestKeepSaysWhichTurnWasKept(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.said()
	rig.loop.command(t.Context(), keepWord)
	wantLines(t, rig.said(), "   kept turn 1")
	if rig.loop.session.Turns()[0].Word() != edits.Kept {
		t.Error("the turn was not kept")
	}
}

func TestKeepRefusesWhenThereIsNothingToKeep(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), keepWord)
	if got := rig.said(); !strings.Contains(got[0], "keep was refused") {
		t.Errorf("printed %q", got)
	}
}

func TestUndoSaysWhichTurnWasUndoneAndDrawsTheSceneBeforeIt(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.draws("before-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.said()
	rig.loop.command(t.Context(), undoWord)
	wantLines(t, rig.said(),
		"   undid turn 1; the scene is as it was before it",
		"FOLDER/before-1.png")
}

func TestUndoRefusesWhenThereIsNothingToUndoAndDrawsNothing(t *testing.T) {
	rig := newRig(t)
	rig.take(t, eyesWords)
	rig.said()
	rig.loop.command(t.Context(), undoWord)
	if got := rig.said(); len(got) != 1 ||
		!strings.Contains(got[0], "undo was refused") {
		t.Errorf("printed %q", got)
	}
}

func TestRedoSaysWhichTurnIsBackAndDrawsTheScene(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 2, nil)
	rig.draws("before-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.loop.command(t.Context(), undoWord)
	rig.said()
	rig.loop.command(t.Context(), redoWord)
	wantLines(t, rig.said(), "   turn 1 is back", "FOLDER/turn-1.png")
}

func TestRedoRefusesWhenNothingWasUndone(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.said()
	rig.loop.command(t.Context(), redoWord)
	if got := rig.said(); len(got) != 1 ||
		!strings.Contains(got[0], "redo was refused") {
		t.Errorf("printed %q", got)
	}
}

func TestShowSaysWhereTheSceneIsAndDrawsItUnderANewNameEachTime(t *testing.T) {
	rig := newRig(t)
	rig.draws("show-1.png", 1, nil)
	rig.draws("show-2.png", 1, nil)
	rig.loop.command(t.Context(), showWord)
	wantLines(t, rig.said(), "FOLDER/scene.set.yaml", "FOLDER/show-1.png")
	rig.loop.command(t.Context(), showWord)
	wantLines(t, rig.said(), "FOLDER/scene.set.yaml", "FOLDER/show-2.png")
}

func TestLogPrintsNothingBeforeTheFirstTurn(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), logWord)
	if rig.out.Len() != 0 {
		t.Errorf("printed %q", rig.out.String())
	}
}

func TestLogPrintsANumberAWordAndTheLineForEachTurn(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	rig.take(t, eyesWords)
	rig.loop.command(t.Context(), keepWord)
	rig.said()
	rig.loop.command(t.Context(), logWord)
	wantLines(t, rig.said(), "1  keep  hip_breadth_ratio set 1.04",
		"2        declined")
}

func TestAPromptWordTakenOnlyAtThePromptIsAskedAsWordsElsewhere(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), "make it wider")
	if got := rig.said(); !strings.Contains(got[0], "no recorded reply") {
		t.Errorf("printed %q", got)
	}
}

func TestThePromptNamesTheContractOnceATurnHasBeenTaken(t *testing.T) {
	rig := newRig(t)
	if got := rig.loop.prompt(); got != "rash> " {
		t.Errorf("prompt %q", got)
	}
	rig.take(t, eyesWords)
	if got := rig.loop.prompt(); got != "rash (body-ratio)> " {
		t.Errorf("prompt %q", got)
	}
}

func TestThePromptIsInTheShellsStyle(t *testing.T) {
	rig := newRig(t)
	look := rolePainter(colorprofile.TrueColor, darkGround)
	rig.loop.paint = look
	want := look.paint(rolePlace, "rash") + look.paint(roleMarker, ">") + " "
	if got := rig.loop.prompt(); got != want {
		t.Errorf("prompt %q", got)
	}
}

// fed is a reader that gives lines in turn and then the end of the
// input, and the prompts it was shown.
func fed(lines ...string) (reader, *[]string) {
	var shown []string
	return func(prompt string) (string, error) {
		shown = append(shown, prompt)
		if len(shown) > len(lines) {
			return "", io.EOF
		}
		return lines[len(shown)-1], nil
	}, &shown
}

func TestPromptsTakeTurnsUntilExit(t *testing.T) {
	rig := newRig(t)
	read, shown := fed(eyesWords, logWord, exitWord, eyesWords)
	rig.loop.prompts(t.Context(), read)
	if len(*shown) != 3 || (*shown)[0] != "rash> " ||
		(*shown)[2] != "rash (body-ratio)> " {
		t.Errorf("prompts %q", *shown)
	}
	if got := rig.said(); got[0] != "1  "+heading {
		t.Errorf("printed %q", got)
	}
}

func TestPromptsStopAtAnEmptyLine(t *testing.T) {
	rig := newRig(t)
	read, shown := fed(eyesWords, "  ", logWord)
	rig.loop.prompts(t.Context(), read)
	if len(*shown) != 2 {
		t.Errorf("prompts %q", *shown)
	}
}

func TestPromptsStopAtTheEndOfTheInput(t *testing.T) {
	rig := newRig(t)
	read, shown := fed(eyesWords)
	rig.loop.prompts(t.Context(), read)
	if len(*shown) != 2 {
		t.Errorf("prompts %q", *shown)
	}
}

func TestASessionOfThreeTurnsThenKeepUndoAndRedo(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.draws("turn-3.png", 2, nil)
	rig.draws("before-3.png", 1, nil)
	read, _ := fed(hipWords, eyesWords, shoulderWords, keepWord, logWord,
		undoWord, redoWord, logWord)
	rig.loop.prompts(t.Context(), read)
	wantLines(t, rig.said(),
		"1  "+heading, hipLine, okReport, "FOLDER/turn-1.png",
		"2  "+heading, "   declined", declinedReport,
		"   no edit; the scene is unchanged",
		"3  "+heading, shoulderLine, okReport, "FOLDER/turn-3.png",
		"   kept turn 3",
		"1        hip_breadth_ratio set 1.04",
		"2        declined",
		"3  keep  shoulder_breadth_ratio multiply 1.02",
		"   undid turn 3; the scene is as it was before it",
		"FOLDER/before-3.png",
		"   turn 3 is back",
		"FOLDER/turn-3.png",
		"1        hip_breadth_ratio set 1.04",
		"2        declined",
		"3        shoulder_breadth_ratio multiply 1.02")
}

// shellRig is the shell, a checkout with a slayer binary that is never
// run, a scene and a replay in a folder of their own, and a renders home.
type shellRig struct {
	inside  *shell
	here    interp.HandlerContext
	out     *bytes.Buffer
	errs    *bytes.Buffer
	dir     string
	renders string
}

// copied writes the fixture into dir, and gives its path.
func copied(t *testing.T, fixture, dir string) string {
	t.Helper()
	text, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, filepath.Base(fixture), string(text))
	return filepath.Join(dir, filepath.Base(fixture))
}

// newShellRig is a shell set up to run the loop command from dir.
func newShellRig(t *testing.T) *shellRig {
	t.Helper()
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nexit 0\n")
	dir := t.TempDir()
	copied(t, humanFixture, dir)
	copied(t, replayFixture, dir)
	renders := t.TempDir()
	t.Setenv("SLAYER_RENDERS", renders)
	noSettings(t)
	var out, errs bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	here := interp.HandlerContext{Dir: dir, Stdout: &out, Stderr: &errs}
	return &shellRig{inside: inside, here: here, out: &out, errs: &errs,
		dir: dir, renders: renders}
}

// run is the loop command with these arguments.
func (rig *shellRig) run(t *testing.T, args ...string) error {
	t.Helper()
	return rig.inside.rashScene(t.Context(), rig.here, args)
}

// session is the one session folder the command made under the renders.
func (rig *shellRig) session(t *testing.T) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(rig.renders, stillsName,
		"*-rash-*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("session folders %q, %v", found, err)
	}
	return found[0]
}

func TestTheLoopTakesOneDeclinedTurnAndLeavesTheSceneAlone(t *testing.T) {
	rig := newShellRig(t)
	before, err := os.ReadFile(filepath.Join(rig.dir, "human.set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	err = rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", eyesWords)
	if err != nil {
		t.Fatal(err)
	}
	output := strings.TrimSuffix(rig.out.String(), "\n")
	wantLines(t, strings.Split(output, "\n"), "1  "+heading, "   declined", declinedReport,
		"   no edit; the scene is unchanged")
	after, err := os.ReadFile(filepath.Join(rig.dir, "human.set.yaml"))
	if err != nil || !bytes.Equal(before, after) {
		t.Errorf("the original scene was written: %v", err)
	}
	folder := rig.session(t)
	info, err := os.Stat(folder)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("session folder %v, %v", info, err)
	}
	for _, name := range []string{edits.SceneFile, edits.RecordFile} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Errorf("the session folder lacks %s: %v", name, err)
		}
	}
}

func TestTheLoopFailsATurnThatWasNotApplied(t *testing.T) {
	rig := newShellRig(t)
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", tenTimesWords)
	if err != interp.ExitStatus(statusFailed) {
		t.Errorf("got %v, want exit status %d", err, statusFailed)
	}
	if got := strings.Count(rig.out.String(), "\n"); got != 3 {
		t.Errorf("printed %d lines: %q", got, rig.out.String())
	}
}

func TestTheLoopTakesWordsThatAreASessionWordAsWordsForATurn(t *testing.T) {
	rig := newShellRig(t)
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", "keep")
	if err != interp.ExitStatus(statusFailed) {
		t.Errorf("got %v, want exit status %d", err, statusFailed)
	}
	if !strings.Contains(rig.errs.String(), "no recorded reply") {
		t.Errorf("stderr %q", rig.errs.String())
	}
}

func TestTheLoopOpensThePromptWhenGivenNoWords(t *testing.T) {
	rig := newShellRig(t)
	rig.inside.read = scripted(strings.NewReader(strings.Join(
		[]string{eyesWords, logWord, undoWord, redoWord, exitWord}, "\n")),
		rig.out)
	err := rig.run(t, "--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	text := rig.out.String()
	for _, want := range wantInPrompt() {
		if !strings.Contains(text, want) {
			t.Errorf("the transcript lacks %q:\n%s", want, text)
		}
	}
}

// wantInPrompt is what the transcript of the prompt test must hold.
func wantInPrompt() []string {
	return []string{"rash> " + eyesWords, "rash (body-ratio)> " + logWord,
		"1        declined", "undo was refused", "redo was refused"}
}

func TestTheLoopRefusesWhatCannotStart(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		change func(t *testing.T, rig *shellRig)
		want   string
	}{
		{"no scene value", []string{"--scene"}, nil,
			"--scene needs a file"},
		{"scene that will not read", []string{"--scene", "none.yaml"}, nil,
			"the scene file will not read"},
		{"one-shot with no specialist", []string{"--scene", "human.set.yaml", shoulderWords}, nil,
			"no checkpoint is configured for body-ratio"},
		{"replay that will not read", []string{"--scene", "human.set.yaml",
			"--replay", "none.jsonl"}, nil, "the replay file will not read"},
		{"no renders", goodArgs(), noRendersHome,
			"SLAYER_RENDERS is not set"},
		{"renders that are a file", goodArgs(), rendersAreAFile,
			"the stills folder could not be made"},
		{"checkout not built", goodArgs(), notBuiltHere,
			"the checkout has not been built"},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			rig := newShellRig(t)
			if each.change != nil {
				each.change(t, rig)
			}
			err := rig.run(t, each.args...)
			if err != interp.ExitStatus(statusFailed) ||
				!strings.Contains(rig.errs.String(), each.want) {
				t.Errorf("got %v, stderr %q, want %q", err,
					rig.errs.String(), each.want)
			}
		})
	}
}

// goodArgs is a command line the loop can start on.
func goodArgs() []string {
	return []string{"--scene", "human.set.yaml", "--replay",
		"rash-replay.jsonl", eyesWords}
}

// noRendersHome unsets the renders home.
func noRendersHome(t *testing.T, _ *shellRig) {
	t.Helper()
	t.Setenv("SLAYER_RENDERS", "")
}

// rendersAreAFile makes the renders home a file.
func rendersAreAFile(t *testing.T, rig *shellRig) {
	t.Helper()
	file := filepath.Join(rig.dir, "renders-file")
	put(t, rig.dir, "renders-file", "not a folder")
	t.Setenv("SLAYER_RENDERS", filepath.Join(file, "below"))
}

// notBuiltHere removes the checkout's slayer.
func notBuiltHere(t *testing.T, rig *shellRig) {
	t.Helper()
	if err := os.Remove(filepath.Join(rig.inside.root, "bin",
		"slayer")); err != nil {
		t.Fatal(err)
	}
}

// settingsText points SLAYER_CONFIG at a settings file holding text.
func settingsText(t *testing.T, text string) {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "config", text)
	t.Setenv("SLAYER_CONFIG", filepath.Join(dir, "config"))
}

func TestTheLoopNamesTheSessionFolderForTheTeamInTheSettings(t *testing.T) {
	rig := newShellRig(t)
	settingsText(t, "team Night_Owls\n")
	if err := rig.run(t, goodArgs()...); err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(rig.session(t)); !strings.Contains(got,
		"-night-owls-rash-") {
		t.Errorf("session folder %q", got)
	}
}

// anti-test of the one above: the same run with no team in the settings.
func TestTheLoopNamesTheSessionFolderWithNoOwnerWithNoTeam(t *testing.T) {
	rig := newShellRig(t)
	if err := rig.run(t, goodArgs()...); err != nil {
		t.Fatal(err)
	}
	got := filepath.Base(rig.session(t))
	date := time.Now().Format(dateLayout)
	if !strings.HasPrefix(got, date+"-rash-") {
		t.Errorf("session folder %q, want it to begin %s-rash-", got, date)
	}
}

func TestTheLoopStartsOnTheSameArgumentsThatTheRefusalsChange(t *testing.T) {
	rig := newShellRig(t)
	if err := rig.run(t, goodArgs()...); err != nil {
		t.Fatal(err)
	}
}

func TestShellReachesTheLoopByTheSceneOption(t *testing.T) {
	stderr := filepath.Join(t.TempDir(), "stderr")
	file, err := os.Create(stderr)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	t.Cleanup(func() {
		os.Stderr = previous
		file.Close()
	})
	var out bytes.Buffer
	root := smallCheckout(t)
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.execute(t.Context(), "rash --scene")
	text, err := os.ReadFile(stderr)
	if err != nil || !strings.Contains(string(text),
		"slash: rash: --scene needs a file") {
		t.Errorf("stderr %q, %v", text, err)
	}
}

func TestHasSceneIsTrueOnlyWhenASceneIsNamed(t *testing.T) {
	if !hasScene([]string{"--scene", "a"}) {
		t.Error("a scene was named and not seen")
	}
	if hasScene([]string{"off", "svalbard", "at", "dawn"}) {
		t.Error("a scene was seen in words that name none")
	}
}

func TestAtTerminalIsFalseForABufferAndAFile(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if atTerminal(&bytes.Buffer{}) || atTerminal(file) {
		t.Error("a buffer or a file was taken for a terminal")
	}
}

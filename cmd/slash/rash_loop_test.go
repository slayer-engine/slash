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
	"github.com/creack/pty"
	"github.com/slayer-engine/scrith/slayerconfig"
	checkmocks "github.com/slayer-engine/slash/rash/check/mocks"
	"github.com/slayer-engine/slash/rash/edits"
	editmocks "github.com/slayer-engine/slash/rash/edits/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/bench"
	benchmocks "github.com/slayer-engine/slayer/door/bench/mocks"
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

// readsEverything is a check.Reader that reads every scene. The tests
// use it because slayer's own reader does not take the human recipe of
// the real scene, and what these tests hold is the loop and not that
// reader.
func readsEverything(t *testing.T) *checkmocks.MockReader {
	t.Helper()
	reader := checkmocks.NewMockReader(gomock.NewController(t))
	reader.EXPECT().Read(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	return reader
}

// loopRig is a loop over the real human scene, with a mock bench and its
// output in a buffer.
type loopRig struct {
	loop   *rashLoop
	bench  *benchmocks.MockSlayer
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
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	loop, err := newRashLoop(t.Context(), workbench, readsEverything(t),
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

// TestParseLoopOptionsTakesTheSceneTheReplayAndTheWords
//
//	tests: parseLoopOptions
//	behaviour: the scene, the replay and the words after them are each taken
//	added: 2026-12-11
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

// TestParseLoopOptionsRefusesAnOptionWithNoValue
//
//	tests: parseLoopOptions, optionValue
//	behaviour: an option with nothing after it, or an empty value, is refused naming the option
//	added: 2026-12-11
//	anti-test of: TestParseLoopOptionsTakesTheSceneTheReplayAndTheWords
func TestParseLoopOptionsRefusesAnOptionWithNoValue(t *testing.T) {
	// A broken parser that gives a missing value as the empty string
	// takes the full command line of the positive, and fails here.
	_, err := parseLoopOptions([]string{"--scene"})
	failWith(t, err, "--scene needs a file")
	_, err = parseLoopOptions([]string{"--scene", "a.yaml", "--replay"})
	failWith(t, err, "--replay needs a file")
	_, err = parseLoopOptions([]string{"--scene", ""})
	failWith(t, err, "--scene needs a file")
}

// TestParseLoopOptionsTakesTheOptionsInEitherOrderAndNoWords
//
//	tests: parseLoopOptions
//	behaviour: the options come in either order, and with no replay or words both are empty
//	added: 2026-12-11
func TestParseLoopOptionsTakesTheOptionsInEitherOrderAndNoWords(t *testing.T) {
	got, err := parseLoopOptions([]string{"--replay", "b.jsonl", "--scene",
		"a.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if got.scene != "a.yaml" || got.replay != "b.jsonl" || got.words != "" {
		t.Errorf("got %+v", *got)
	}
	got, err = parseLoopOptions([]string{"--scene", "a.yaml", "words"})
	if err != nil || got.replay != "" || got.words != "words" {
		t.Errorf("got %+v, %v", got, err)
	}
}

// TestParseLoopOptionsRefusesWordsThatBeginBeforeTheScene
//
//	tests: parseLoopOptions
//	behaviour: words ahead of the options leave no scene named, and the command line is refused
//	added: 2026-12-11
//	anti-test of: TestParseLoopOptionsTakesTheOptionsInEitherOrderAndNoWords
func TestParseLoopOptionsRefusesWordsThatBeginBeforeTheScene(t *testing.T) {
	// A broken parser that looks for the options anywhere in the line
	// takes both orders of the positive, and takes this line too.
	_, err := parseLoopOptions([]string{"make", "--scene", "a.yaml"})
	failWith(t, err, noScene)
}

// TestReadInputsReadsTheSceneAndTheReplay
//
//	tests: readInputs
//	behaviour: the scene is read under its absolute name and the replay answers the turns
//	added: 2026-12-11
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

// TestReadInputsRefusesFilesThatWillNotReadOrParse
//
//	tests: readInputs
//	behaviour: a scene, replay or checkpoint folder that cannot be read or parsed is refused
//	added: 2026-12-11
//	anti-test of: TestReadInputsReadsTheSceneAndTheReplay
func TestReadInputsRefusesFilesThatWillNotReadOrParse(t *testing.T) {
	// A broken readInputs that ignores the read and parse errors reads
	// the good files of the positive, and gives no refusal here.
	dir := t.TempDir()
	put(t, dir, "bad.yaml", "a: [\n")
	put(t, dir, "bad.jsonl", "this is not json\n")
	replay, err := filepath.Abs(replayFixture)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readInputs(".", &loopOptions{scene: "testdata/none.yaml",
		replay: replayFixture}, plainSettings, realTools)
	failWith(t, err, "the scene file will not read")
	_, err = readInputs(".", &loopOptions{scene: humanFixture,
		replay: "testdata/none.jsonl"}, plainSettings, realTools)
	failWith(t, err, "the replay file will not read")
	_, err = readInputs(dir, &loopOptions{scene: "bad.yaml", replay: replay},
		plainSettings, realTools)
	if err == nil || strings.Contains(err.Error(), "will not read") {
		t.Errorf("a scene that is not YAML gave %v", err)
	}
	_, err = readInputs(".", &loopOptions{scene: humanFixture,
		replay: filepath.Join(dir, "bad.jsonl")}, plainSettings, realTools)
	failWith(t, err, "rash/model")
	put(t, dir, "models", "a file where the checkpoints' folder goes")
	t.Setenv("SLAYER_CONFIG", filepath.Join(dir, "config"))
	_, err = readInputs(".", &loopOptions{scene: humanFixture},
		plainSettings, realTools)
	failWith(t, err, "not a directory")
}

// TestReadInputsTakesARelativeNameFromTheShellsPlace
//
//	tests: readInputs
//	behaviour: a relative scene and replay name are read from the shell's own directory
//	added: 2026-12-11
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
}

// TestReadInputsDoesNotLookForARelativeNameInTheProcessPlace
//
//	tests: readInputs
//	behaviour: a name that is in the process's folder but not the shell's is not read
//	added: 2026-12-11
//	anti-test of: TestReadInputsTakesARelativeNameFromTheShellsPlace
func TestReadInputsDoesNotLookForARelativeNameInTheProcessPlace(t *testing.T) {
	// A broken readInputs that falls back to the process's folder reads
	// the file from the shell's place in the positive, and finds this
	// one, which is only in the process's folder.
	_, err := readInputs(t.TempDir(), &loopOptions{scene: humanFixture,
		replay: replayFixture}, plainSettings, realTools)
	failWith(t, err, "the scene file will not read")
}

// TestReadInputsWithNoReplayAndNoCheckpointRefusesOneShot
//
//	tests: readInputs
//	behaviour: words to take, with no replay and no checkpoint, are refused naming both remedies
//	added: 2026-12-11
func TestReadInputsWithNoReplayAndNoCheckpointRefusesOneShot(t *testing.T) {
	noSettings(t)
	_, err := readInputs(".", &loopOptions{scene: humanFixture,
		words: shoulderWords}, plainSettings, realTools)
	failWith(t, err, "no checkpoint is configured for body-ratio")
	failWith(t, err, "`rash-checkpoint PATH` in slayer's config")
	failWith(t, err, "`--replay FILE`")
}

// TestReadInputsOpensThePromptWithNoCheckpoint
//
//	tests: readInputs
//	behaviour: with no words, replay or checkpoint the prompt opens on a source that says so
//	added: 2026-12-11
//	anti-test of: TestReadInputsWithNoReplayAndNoCheckpointRefusesOneShot
func TestReadInputsOpensThePromptWithNoCheckpoint(t *testing.T) {
	// A broken readInputs that refuses every missing checkpoint passes
	// the positive, and refuses here.
	noSettings(t)
	inputs, err := readInputs(".", &loopOptions{scene: humanFixture},
		plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := inputs.answerer.source.(missingSpecialist); !kept {
		t.Errorf("answerer %+v, want the missing specialist", inputs.answerer)
	}
}

// TestOwnerNameMakesEachOtherCharacterAHyphen
//
//	tests: ownerName
//	behaviour: a character that is not a to z, 0 to 9 or a hyphen becomes a hyphen
//	added: 2026-12-11
func TestOwnerNameMakesEachOtherCharacterAHyphen(t *testing.T) {
	for team, want := range map[string]string{
		"a/b_c.d": "a-b-c-d", "über": "-ber", "ok-1 x": "ok-1-x",
	} {
		if got := ownerName(team); got != want {
			t.Errorf("ownerName(%q) = %q, want %q", team, got, want)
		}
	}
}

// TestOwnerNameLowerCasesAndKeepsLettersDigitsAndHyphens
//
//	tests: ownerName
//	behaviour: capitals are lower-cased, and letters, digits and hyphens are kept
//	added: 2026-12-11
//	anti-test of: TestOwnerNameMakesEachOtherCharacterAHyphen
func TestOwnerNameLowerCasesAndKeepsLettersDigitsAndHyphens(t *testing.T) {
	// A broken ownerName that makes a capital a hyphen passes the
	// positive, which has none, and fails here.
	for team, want := range map[string]string{
		"Night Shift": "night-shift", "ok-1": "ok-1", "ABC9": "abc9",
	} {
		if got := ownerName(team); got != want {
			t.Errorf("ownerName(%q) = %q, want %q", team, got, want)
		}
	}
}

// TestFolderPrefixNamesTheTeam
//
//	tests: folderPrefix
//	behaviour: with a team the prefix is date, the team's name, rash and a hyphen
//	added: 2026-12-11
func TestFolderPrefixNamesTheTeam(t *testing.T) {
	if got := folderPrefix("2026-11-30", "Night Owls"); got !=
		"2026-11-30-night-owls-rash-" {
		t.Errorf("with a team: %q", got)
	}
}

// TestFolderPrefixHasNoOwnerPartWithNoTeam
//
//	tests: folderPrefix
//	behaviour: with no team the prefix is date, rash and a hyphen, with no empty owner
//	added: 2026-12-11
//	anti-test of: TestFolderPrefixNamesTheTeam
func TestFolderPrefixHasNoOwnerPartWithNoTeam(t *testing.T) {
	// A broken folderPrefix that always joins the owner passes the
	// positive, and gives a doubled hyphen here.
	if got := folderPrefix("2026-11-30", ""); got != "2026-11-30-rash-" {
		t.Errorf("with none: %q", got)
	}
}

// TestNewSessionFolderMakesADatedPrivateFolderUnderTheStills
//
//	tests: newSessionFolder
//	behaviour: the folder is made private, dated and rash-named inside the stills folder
//	added: 2026-12-11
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

// TestNewSessionFolderNamesTheTeamWhenThereIsOne
//
//	tests: newSessionFolder
//	behaviour: with a team the folder's name carries the team's name
//	added: 2026-12-11
//	anti-test of: TestNewSessionFolderMakesADatedPrivateFolderUnderTheStills
func TestNewSessionFolderNamesTheTeamWhenThereIsOne(t *testing.T) {
	// A broken newSessionFolder that ignores the team passes the
	// positive, which names none, and fails here.
	renders := t.TempDir()
	made, err := newSessionFolder(renders, "Night Owls", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(made), "2026-11-30-night-owls-rash-") {
		t.Errorf("made %s", made)
	}
}

// TestNewSessionFolderMakesANewFolderEachTime
//
//	tests: newSessionFolder
//	behaviour: two sessions on the same day and team get two folders
//	added: 2026-12-11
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

// TestNewSessionFolderRefusesWhatCannotBeMade
//
//	tests: newSessionFolder
//	behaviour: a stills folder or a session folder that cannot be made is refused, saying which
//	added: 2026-12-11
//	anti-test of: TestNewSessionFolderMakesANewFolderEachTime
func TestNewSessionFolderRefusesWhatCannotBeMade(t *testing.T) {
	// A broken newSessionFolder that counts folders up from a fixed name
	// and ignores each error gives two folders in the positive, and no
	// refusal here.
	renders := t.TempDir()
	put(t, renders, stillsName, "a file where a folder goes")
	_, err := newSessionFolder(renders, "", fixedNow)
	failWith(t, err, "the stills folder could not be made")
	renders = t.TempDir()
	frames := filepath.Join(renders, stillsName)
	if err := os.Mkdir(frames, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(frames, 0o700) })
	_, err = newSessionFolder(renders, "", fixedNow)
	failWith(t, err, "the session folder could not be made")
}

// candidateDocument is a scene document of one line, to be assessed.
func candidateDocument(t *testing.T) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument(sceneName, []byte("a: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestAssessorWritesTheCandidateAndAsksTheBenchAboutIt
//
//	tests: benchAssessor.Assess
//	behaviour: the scene is written as the candidate file, and the bench is asked about that file
//	added: 2026-12-11
func TestAssessorWritesTheCandidateAndAsksTheBenchAboutIt(t *testing.T) {
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	workbench.EXPECT().Assess(gomock.Any(),
		filepath.Join(folder, candidateFile)).Return(nil)
	assessor := benchAssessor{ctx: t.Context(), store: store,
		workbench: workbench, folder: folder}
	if err := assessor.Assess(candidateDocument(t)); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(folder, candidateFile))
	if err != nil || string(written) != "a: 1\n" {
		t.Errorf("candidate %q, %v", written, err)
	}
}

// TestAssessorGivesTheBenchsRefusalAndAsksNothingWhenTheWriteFails
//
//	tests: benchAssessor.Assess
//	behaviour: the bench's refusal is given back, and a failed write asks the bench nothing
//	added: 2026-12-11
//	anti-test of: TestAssessorWritesTheCandidateAndAsksTheBenchAboutIt
func TestAssessorGivesTheBenchsRefusalAndAsksNothingWhenTheWriteFails(
	t *testing.T) {
	// A broken Assess that drops the bench's answer passes the positive,
	// where it is nil, and fails here.
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	workbench.EXPECT().Assess(gomock.Any(), gomock.Any()).
		Return(errors.New("the camera is inside a thing"))
	assessor := benchAssessor{ctx: t.Context(), store: store,
		workbench: workbench, folder: folder}
	failWith(t, assessor.Assess(candidateDocument(t)),
		"the camera is inside a thing")
	full := editmocks.NewMockStore(gomock.NewController(t))
	full.EXPECT().Write(candidateFile, gomock.Any()).
		Return(errors.New("disk full"))
	silent := benchmocks.NewMockSlayer(gomock.NewController(t))
	assessor = benchAssessor{ctx: t.Context(), store: full,
		workbench: silent, folder: "unused"}
	failWith(t, assessor.Assess(candidateDocument(t)), "disk full")
}

// TestNewRashLoopKeepsItsFolderAndNamesItsContract
//
//	tests: newRashLoop
//	behaviour: a loop over good inputs keeps its folder, contract and standing, and has the scene
//	added: 2026-12-11
func TestNewRashLoopKeepsItsFolderAndNamesItsContract(t *testing.T) {
	folder := t.TempDir()
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	loop, err := newRashLoop(t.Context(), workbench, readsEverything(t),
		testInputs(t), folder, loopScreen{})
	if err != nil {
		t.Fatal(err)
	}
	if loop.folder != folder || loop.contract != "body-ratio" ||
		loop.standing != standingReplay {
		t.Errorf("folder %q, contract %q, standing %q", loop.folder,
			loop.contract, loop.standing)
	}
	if _, err := os.Stat(filepath.Join(folder, edits.SceneFile)); err != nil {
		t.Errorf("the session folder has no scene: %v", err)
	}
	bare := testInputs(t)
	bare.agreement = nil
	loop, err = newRashLoop(t.Context(), workbench, readsEverything(t),
		bare, t.TempDir(), loopScreen{})
	if err != nil || loop.contract != loopContract().Name() {
		t.Errorf("with no agreement: contract %q, %v, want %q",
			loop.contract, err, loopContract().Name())
	}
}

// TestNewRashLoopRefusesWhatCannotOpen
//
//	tests: newRashLoop
//	behaviour: a folder that is gone or unwritable, and a missing reader, are each refused
//	added: 2026-12-11
//	anti-test of: TestNewRashLoopKeepsItsFolderAndNamesItsContract
func TestNewRashLoopRefusesWhatCannotOpen(t *testing.T) {
	// A broken newRashLoop that opens whatever it is given passes the
	// positive, and gives a loop for each of these.
	workbench := benchmocks.NewMockSlayer(gomock.NewController(t))
	_, err := newRashLoop(t.Context(), workbench, readsEverything(t),
		testInputs(t), filepath.Join(t.TempDir(), "none"), loopScreen{})
	failWith(t, err, "could not be opened as a folder")
	_, err = newRashLoop(t.Context(), workbench, nil, testInputs(t),
		t.TempDir(), loopScreen{})
	failWith(t, err, "a reader was needed")
	folder := t.TempDir()
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
	_, err = newRashLoop(t.Context(), workbench, readsEverything(t),
		testInputs(t), folder, loopScreen{})
	if err == nil {
		t.Fatal("a session was made in a folder that cannot be written to")
	}
}

// TestAnAppliedTurnPrintsItsLinesAndDrawsThePicture
//
//	tests: rashLoop.turn, rashLoop.heading, rashLoop.outcome, rashLoop.draw
//	behaviour: an applied turn prints its heading, action and report, then draws and shows a picture
//	added: 2026-12-11
func TestAnAppliedTurnPrintsItsLinesAndDrawsThePicture(t *testing.T) {
	rig := newRig(t)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	wantLines(t, rig.said(), "1  "+heading, hipLine, okReport,
		"FOLDER/turn-1.png")
}

// TestADeclinedOrARefusedTurnDrawsNothing
//
//	tests: rashLoop.turn, rashLoop.outcome
//	behaviour: a declined turn says nothing changed and a refused one prints three lines, neither drawn
//	added: 2026-12-11
//	anti-test of: TestAnAppliedTurnPrintsItsLinesAndDrawsThePicture
func TestADeclinedOrARefusedTurnDrawsNothing(t *testing.T) {
	// A broken outcome that draws every turn passes the positive, and
	// asks the mock here, which has no expectation, so it fails.
	rig := newRig(t)
	rig.take(t, eyesWords)
	wantLines(t, rig.said(), "1  "+heading, "   declined", declinedReport,
		"   no edit; the scene is unchanged")
	turn := rig.take(t, tenTimesWords)
	got := rig.said()
	if turn.Applied() || turn.Declined() || len(got) != 3 {
		t.Fatalf("applied %v, declined %v, printed %q", turn.Applied(),
			turn.Declined(), got)
	}
	if got[0] != "2  "+heading ||
		got[1] != "   hip_breadth_ratio multiply 10" ||
		!strings.HasPrefix(got[2], "   shape ok, bounds failed [") {
		t.Errorf("printed %q", got)
	}
}

// TestAPictureThatIsThereIsShownInlineAtATerminal
//
//	tests: rashLoop.draw
//	behaviour: at a terminal a picture that was drawn is shown inline
//	added: 2026-12-11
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

// TestAPictureThatIsNotThereIsSaidWhereThereIsATerminal
//
//	tests: rashLoop.draw
//	behaviour: at a terminal a picture that was not made is reported missing, not shown
//	added: 2026-12-11
//	anti-test of: TestAPictureThatIsThereIsShownInlineAtATerminal
func TestAPictureThatIsNotThereIsSaidWhereThereIsATerminal(t *testing.T) {
	// A broken draw that shows the path without reading the picture
	// passes the positive, and prints no refusal here.
	rig := newRig(t)
	rig.loop.terminal = true
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	got := rig.out.String()
	if !strings.Contains(got, "no such file") ||
		strings.Contains(got, "\x1b_Ga=T") {
		t.Errorf("printed %q", got)
	}
}

// TestADrawThatFailsPrintsTheRefusalAndTheTurnStaysApplied
//
//	tests: rashLoop.draw, rashLoop.outcome
//	behaviour: a draw's refusal is printed and the turn it followed is still applied
//	added: 2026-12-11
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

// TestAQueuedPreviewIsSaidAsAStatusWithItsReceipt
//
//	tests: rashLoop.draw
//	behaviour: a draw that was queued prints the queue's receipt as a status, not as a refusal
//	added: 2026-12-11
//	anti-test of: TestADrawThatFailsPrintsTheRefusalAndTheTurnStaysApplied
func TestAQueuedPreviewIsSaidAsAStatusWithItsReceipt(t *testing.T) {
	// A draw that prints every error alike passes the positive, whose
	// error is a plain one, and prints the receipt as a refusal here.
	rig := newRig(t)
	rig.assesses()
	queued := queuedPreview{receipt: renderReceipt{Sequence: queuedSequence,
		State: "queued"}, path: filepath.Join(rig.folder, "turn-1.png")}
	rig.draws("turn-1.png", 1, queued)
	turn := rig.take(t, hipWords)
	wantLines(t, rig.said(), "1  "+heading, hipLine, okReport,
		strings.ReplaceAll(queued.Error(), rig.folder, "FOLDER"))
	if !turn.Applied() {
		t.Error("the turn was not applied")
	}
}

// TestAHandEditIsSaidBeforeTheTurn
//
//	tests: rashLoop.turn
//	behaviour: a scene file edited by hand is taken and said before the turn's own lines
//	added: 2026-12-11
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

// TestNoHandEditIsSaidWhenTheSceneFileIsAsItWas
//
//	tests: rashLoop.turn
//	behaviour: a scene file nobody edited is not said to have been edited
//	added: 2026-12-11
//	anti-test of: TestAHandEditIsSaidBeforeTheTurn
func TestNoHandEditIsSaidWhenTheSceneFileIsAsItWas(t *testing.T) {
	// A broken turn that always says the scene was edited passes the
	// positive, and says it first here.
	rig := newRig(t)
	rig.take(t, eyesWords)
	if got := rig.said(); got[0] != "1  "+heading {
		t.Errorf("printed %q", got)
	}
}

// TestATurnRefusesASceneFileThatIsGone
//
//	tests: rashLoop.turn
//	behaviour: a scene file that cannot be read refuses the turn saying so
//	added: 2026-12-11
func TestATurnRefusesASceneFileThatIsGone(t *testing.T) {
	rig := newRig(t)
	if err := os.Remove(filepath.Join(rig.folder, edits.SceneFile)); err != nil {
		t.Fatal(err)
	}
	_, err := rig.loop.turn(t.Context(), eyesWords)
	failWith(t, err, "the scene file could not be read")
}

// TestATurnWithASceneFileThereIsRefusedForItsWordsAlone
//
//	tests: rashLoop.turn
//	behaviour: words with no recorded reply are refused as such, printing nothing
//	added: 2026-12-11
//	anti-test of: TestATurnRefusesASceneFileThatIsGone
func TestATurnWithASceneFileThereIsRefusedForItsWordsAlone(t *testing.T) {
	// A broken turn that says every refusal is an unreadable scene file
	// passes the positive, and says the wrong cause here.
	rig := newRig(t)
	_, err := rig.loop.turn(t.Context(), keepWord)
	failWith(t, err, "no recorded reply")
	if strings.Contains(err.Error(), "scene file") || rig.out.Len() != 0 {
		t.Errorf("got %v, printed %q", err, rig.out.String())
	}
}

// TestKeepSaysWhichTurnWasKept
//
//	tests: rashLoop.command, rashLoop.keep, rashLoop.moved, rashLoop.told
//	behaviour: keep marks the newest turn kept and says its number
//	added: 2026-12-11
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

// TestKeepRefusesWhenThereIsNothingToKeep
//
//	tests: rashLoop.command, rashLoop.keep, rashLoop.told
//	behaviour: keep before any turn prints the session's refusal
//	added: 2026-12-11
//	anti-test of: TestKeepSaysWhichTurnWasKept
func TestKeepRefusesWhenThereIsNothingToKeep(t *testing.T) {
	// A broken keep that always says a turn was kept passes the
	// positive, and says "kept turn 0" here.
	rig := newRig(t)
	rig.loop.command(t.Context(), keepWord)
	if got := rig.said(); !strings.Contains(got[0], "keep was refused") {
		t.Errorf("printed %q", got)
	}
}

// TestUndoSaysWhichTurnWasUndoneAndDrawsTheSceneBeforeIt
//
//	tests: rashLoop.undo, rashLoop.moved, rashLoop.told
//	behaviour: undo takes the newest turn back, says which, and draws the scene it leaves
//	added: 2026-12-11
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

// TestUndoRefusesWhenThereIsNothingToUndoAndDrawsNothing
//
//	tests: rashLoop.undo, rashLoop.told
//	behaviour: undo with no applied turn prints the refusal and asks the bench for nothing
//	added: 2026-12-11
//	anti-test of: TestUndoSaysWhichTurnWasUndoneAndDrawsTheSceneBeforeIt
func TestUndoRefusesWhenThereIsNothingToUndoAndDrawsNothing(t *testing.T) {
	// A broken undo that draws whatever the session said passes the
	// positive, and asks the mock here, which has no expectation.
	rig := newRig(t)
	rig.take(t, eyesWords)
	rig.said()
	rig.loop.command(t.Context(), undoWord)
	if got := rig.said(); len(got) != 1 ||
		!strings.Contains(got[0], "undo was refused") {
		t.Errorf("printed %q", got)
	}
}

// TestRedoSaysWhichTurnIsBackAndDrawsTheScene
//
//	tests: rashLoop.redo, rashLoop.moved, rashLoop.told
//	behaviour: redo brings the undone turn back, says which, and draws the scene it gives
//	added: 2026-12-11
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

// TestRedoRefusesWhenNothingWasUndone
//
//	tests: rashLoop.redo, rashLoop.told
//	behaviour: redo with nothing undone prints the refusal and draws nothing more
//	added: 2026-12-11
//	anti-test of: TestRedoSaysWhichTurnIsBackAndDrawsTheScene
func TestRedoRefusesWhenNothingWasUndone(t *testing.T) {
	// A broken redo that draws whatever the session said passes the
	// positive, and draws a second time here against the one expected.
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

// TestShowSaysWhereTheSceneIsAndDrawsItUnderANewNameEachTime
//
//	tests: rashLoop.show, rashLoop.command
//	behaviour: show prints the scene's path and draws it under a new name each time
//	added: 2026-12-11
func TestShowSaysWhereTheSceneIsAndDrawsItUnderANewNameEachTime(t *testing.T) {
	rig := newRig(t)
	rig.draws("show-1.png", 1, nil)
	rig.draws("show-2.png", 1, nil)
	rig.draws("show-3.png", 1, nil)
	rig.loop.command(t.Context(), showWord)
	wantLines(t, rig.said(), "FOLDER/scene.set.yaml", "FOLDER/show-1.png")
	rig.loop.command(t.Context(), showWord)
	wantLines(t, rig.said(), "FOLDER/scene.set.yaml", "FOLDER/show-2.png")
	rig.loop.command(t.Context(), "queue preview")
	wantLines(t, rig.said(), "FOLDER/scene.set.yaml", "FOLDER/show-3.png")
}

// TestAPromptWordTakenOnlyAtThePromptIsAskedAsWordsElsewhere
//
//	tests: rashLoop.command, rashLoop.ask
//	behaviour: a line that is not a session word is asked as words for a turn
//	added: 2026-12-11
//	anti-test of: TestShowSaysWhereTheSceneIsAndDrawsItUnderANewNameEachTime
func TestAPromptWordTakenOnlyAtThePromptIsAskedAsWordsElsewhere(t *testing.T) {
	// A broken command that takes every line for a session word passes
	// the positive, and draws or prints a path here instead of asking.
	rig := newRig(t)
	rig.loop.command(t.Context(), "make it wider")
	if got := rig.said(); !strings.Contains(got[0], "no recorded reply") {
		t.Errorf("printed %q", got)
	}
}

// TestLogPrintsANumberAWordAndTheLineForEachTurn
//
//	tests: rashLoop.history, rashLoop.command
//	behaviour: log prints each turn's number, word and line, aligned
//	added: 2026-12-11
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

// TestLogPrintsNothingBeforeTheFirstTurn
//
//	tests: rashLoop.history, rashLoop.command
//	behaviour: log before any turn prints nothing
//	added: 2026-12-11
//	anti-test of: TestLogPrintsANumberAWordAndTheLineForEachTurn
func TestLogPrintsNothingBeforeTheFirstTurn(t *testing.T) {
	// A broken history that prints a heading line passes the positive,
	// which compares whole lines only where turns exist, and fails here.
	rig := newRig(t)
	rig.loop.command(t.Context(), logWord)
	if rig.out.Len() != 0 {
		t.Errorf("printed %q", rig.out.String())
	}
}

// TestThePromptNamesTheContractOnceATurnHasBeenTaken
//
//	tests: rashLoop.prompt
//	behaviour: the prompt is plain until a turn is taken, then names the contract
//	added: 2026-12-11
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

// TestThePromptIsInTheShellsStyle
//
//	tests: rashLoop.prompt
//	behaviour: the prompt is painted by the loop's painter
//	added: 2026-12-11
//	anti-test of: TestThePromptNamesTheContractOnceATurnHasBeenTaken
func TestThePromptIsInTheShellsStyle(t *testing.T) {
	// A broken prompt that ignores the loop's painter passes the
	// positive, where the painter paints nothing, and fails here.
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

// TestPromptsTakeTurnsUntilExit
//
//	tests: rashLoop.prompts
//	behaviour: prompts takes lines as turns until exit, and reads nothing after it
//	added: 2026-12-11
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

// TestPromptsStopAtAnEmptyLineAndAtTheEndOfTheInput
//
//	tests: rashLoop.prompts
//	behaviour: a line of spaces ends a plain prompt, and so does the end of the input
//	added: 2026-12-11
//	anti-test of: TestPromptsTakeTurnsUntilExit
func TestPromptsStopAtAnEmptyLineAndAtTheEndOfTheInput(t *testing.T) {
	// A broken prompts that reads on past anything but exit passes the
	// positive, which ends on exit, and reads again here.
	rig := newRig(t)
	read, shown := fed(eyesWords, "  ", logWord)
	rig.loop.prompts(t.Context(), read)
	if len(*shown) != 2 {
		t.Errorf("prompts %q", *shown)
	}
	read, shown = fed(eyesWords)
	rig.loop.prompts(t.Context(), read)
	if len(*shown) != 2 {
		t.Errorf("prompts %q", *shown)
	}
}

// TestAnInteractivePromptGreetsAndGoesOnPastAnEmptyLine
//
//	tests: rashLoop.prompts
//	behaviour: an interactive prompt says its theme and how to leave, and an empty line goes on
//	added: 2026-12-11
func TestAnInteractivePromptGreetsAndGoesOnPastAnEmptyLine(t *testing.T) {
	rig := newRig(t)
	rig.loop.interactive = true
	rig.loop.paint = rolePainter(colorprofile.TrueColor, darkGround)
	read, shown := fed("  ", exitWord)
	rig.loop.prompts(t.Context(), read)
	text := rig.out.String()
	if len(*shown) != 2 || !strings.Contains(text, "Theme") ||
		!strings.Contains(text, "to leave.") {
		t.Errorf("prompts %q, printed %q", *shown, text)
	}
}

// TestASessionOfThreeTurnsThenKeepUndoAndRedo
//
//	tests: rashLoop.prompts, rashLoop.command, rashLoop.turn
//	behaviour: a plain session of turns and session words prints exactly its transcript
//	added: 2026-12-11
//	anti-test of: TestAnInteractivePromptGreetsAndGoesOnPastAnEmptyLine
func TestASessionOfThreeTurnsThenKeepUndoAndRedo(t *testing.T) {
	// A broken prompts that greets at every prompt passes the positive,
	// which is interactive, and adds lines to the exact transcript here.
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

// TestTheLoopTakesOneDeclinedTurnAndLeavesTheSceneAlone
//
//	tests: shell.rashScene, shell.openLoop, rendersAndBench
//	behaviour: one word-turn prints its lines, writes a private session folder, spares the original
//	added: 2026-12-11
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
	wantLines(t, strings.Split(output, "\n"), "1  "+heading, "   declined",
		declinedReport, "   no edit; the scene is unchanged")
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

// TestTheLoopFailsATurnThatWasNotApplied
//
//	tests: shell.rashScene
//	behaviour: a turn that was neither applied nor declined fails the command after three lines
//	added: 2026-12-11
//	anti-test of: TestTheLoopTakesOneDeclinedTurnAndLeavesTheSceneAlone
func TestTheLoopFailsATurnThatWasNotApplied(t *testing.T) {
	// A broken rashScene that succeeds whatever the turn came to passes
	// the positive, and gives no failure status here.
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

// TestTheLoopOpensThePromptWhenGivenNoWords
//
//	tests: shell.rashScene
//	behaviour: with no words the loop opens the prompt and takes turns and session words from it
//	added: 2026-12-11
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

// TestTheLoopTakesWordsThatAreASessionWordAsWordsForATurn
//
//	tests: shell.rashScene
//	behaviour: with words given, even a session word is the words of one turn, with no prompt
//	added: 2026-12-11
//	anti-test of: TestTheLoopOpensThePromptWhenGivenNoWords
func TestTheLoopTakesWordsThatAreASessionWordAsWordsForATurn(t *testing.T) {
	// A broken rashScene that opens the prompt whenever it is given
	// anything passes the positive, and takes the word as a command here.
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

// TestTheLoopStartsOnTheSameArgumentsThatTheRefusalsChange
//
//	tests: shell.rashScene, shell.openLoop
//	behaviour: the command line the refusal cases start from runs clean
//	added: 2026-12-11
func TestTheLoopStartsOnTheSameArgumentsThatTheRefusalsChange(t *testing.T) {
	rig := newShellRig(t)
	if err := rig.run(t, goodArgs()...); err != nil {
		t.Fatal(err)
	}
}

// TestTheLoopRefusesWhatCannotStart
//
//	tests: shell.rashScene, shell.openLoop, rendersAndBench
//	behaviour: each start-up failure is one refusal line on standard error and a failed status
//	added: 2026-12-11
//	anti-test of: TestTheLoopStartsOnTheSameArgumentsThatTheRefusalsChange
func TestTheLoopRefusesWhatCannotStart(t *testing.T) {
	// A broken rashScene that never refuses passes the positive, and
	// starts on every one of these.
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
		{"one-shot with no specialist", []string{"--scene", "human.set.yaml",
			shoulderWords}, nil,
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

// TestTheLoopNamesTheSessionFolderForTheTeamInTheSettings
//
//	tests: shell.openLoop
//	behaviour: the team in slayer's settings is in the session folder's name
//	added: 2026-12-11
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

// TestTheLoopNamesTheSessionFolderWithNoOwnerWithNoTeam
//
//	tests: shell.openLoop
//	behaviour: with no team the session folder is named for the date and rash alone
//	added: 2026-12-11
//	anti-test of: TestTheLoopNamesTheSessionFolderForTheTeamInTheSettings
func TestTheLoopNamesTheSessionFolderWithNoOwnerWithNoTeam(t *testing.T) {
	// A broken openLoop that invents an owner passes the positive, which
	// has one, and gives one here.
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

// TestShellReachesTheLoopByTheSceneOption
//
//	tests: shell.rash, shell.rashScene, hasScene
//	behaviour: a rash line that names a scene goes to the loop, which says what it lacks
//	added: 2026-12-11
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
	if !hasScene([]string{"--scene", "a"}) {
		t.Error("a scene was named and not seen")
	}
}

// TestHasSceneIsFalseForWordsThatNameNoScene
//
//	tests: hasScene
//	behaviour: words that name no scene are not a request for the loop
//	added: 2026-12-11
//	anti-test of: TestShellReachesTheLoopByTheSceneOption
func TestHasSceneIsFalseForWordsThatNameNoScene(t *testing.T) {
	// A broken hasScene that is true for any arguments passes the
	// positive, and is true here.
	if hasScene([]string{"off", "svalbard", "at", "dawn"}) {
		t.Error("a scene was seen in words that name none")
	}
}

// TestAtTerminalIsTrueForATerminal
//
//	tests: atTerminal
//	behaviour: a terminal's file is a terminal
//	added: 2026-12-11
func TestAtTerminalIsTrueForATerminal(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no terminal to open: %v", err)
	}
	defer master.Close()
	defer slave.Close()
	if !atTerminal(slave) {
		t.Error("a terminal was not taken for one")
	}
}

// TestAtTerminalIsFalseForABufferAndAFile
//
//	tests: atTerminal
//	behaviour: a buffer and an ordinary file are not terminals
//	added: 2026-12-11
//	anti-test of: TestAtTerminalIsTrueForATerminal
func TestAtTerminalIsFalseForABufferAndAFile(t *testing.T) {
	// A broken atTerminal that is true for any file passes the positive,
	// and is true for the file here.
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if atTerminal(&bytes.Buffer{}) || atTerminal(file) {
		t.Error("a buffer or a file was taken for a terminal")
	}
}

// TestOneTurnTakesADeclinedTurnWithoutFault
//
//	tests: rashLoop.oneTurn
//	behaviour: a turn that is declined is not a fault
//	added: 2026-12-11
func TestOneTurnTakesADeclinedTurnWithoutFault(t *testing.T) {
	rig := newRig(t)
	if err := rig.loop.oneTurn(t.Context(), eyesWords); err != nil {
		t.Errorf("a declined turn gave %v", err)
	}
}

// TestOneTurnRefusesATurnThatWasNotAppliedAndWordsWithNoReply
//
//	tests: rashLoop.oneTurn
//	behaviour: a turn the checks refused, and words with no recorded reply, are each a fault
//	added: 2026-12-11
//	anti-test of: TestOneTurnTakesADeclinedTurnWithoutFault
func TestOneTurnRefusesATurnThatWasNotAppliedAndWordsWithNoReply(
	t *testing.T) {
	// A broken oneTurn that gives nil whatever the turn came to passes
	// the positive, and gives no fault here.
	rig := newRig(t)
	failWith(t, rig.loop.oneTurn(t.Context(), tenTimesWords),
		"the edit was refused")
	failWith(t, rig.loop.oneTurn(t.Context(), keepWord), "no recorded reply")
}

// TestALoopWithNoRoutesAsksItsSessionDirectly
//
//	tests: rashLoop.turn
//	behaviour: with no routes the words go straight to the session, and an applied turn is drawn
//	added: 2026-12-11
func TestALoopWithNoRoutesAsksItsSessionDirectly(t *testing.T) {
	rig := newRig(t)
	rig.loop.routes = nil
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	rig.take(t, hipWords)
	wantLines(t, rig.said(), "1  "+heading, hipLine, okReport,
		"FOLDER/turn-1.png")
}

// TestWithRoutesButNoReplayWordsNoContractTakesAreRefused
//
//	tests: rashLoop.turn
//	behaviour: with routes and no replay, words that name no edit are refused as an unknown edit
//	added: 2026-12-11
//	anti-test of: TestALoopWithNoRoutesAsksItsSessionDirectly
func TestWithRoutesButNoReplayWordsNoContractTakesAreRefused(t *testing.T) {
	// A broken turn that ignores the routes passes the positive, which
	// has none, and asks the session here, which has no reply for it.
	rig := newRig(t)
	rig.loop.routes.replay = nil
	_, err := rig.loop.turn(t.Context(), "make it wider")
	if !errors.Is(err, errUnknownEdit) {
		t.Errorf("got %v, want an unknown edit", err)
	}
	if rig.out.Len() != 0 {
		t.Errorf("printed %q", rig.out.String())
	}
}

// TestToolsAtThePromptListsTheConfiguredServers
//
//	tests: rashLoop.command
//	behaviour: the tools word at the prompt is the tool command, and says when none is configured
//	added: 2026-12-11
func TestToolsAtThePromptListsTheConfiguredServers(t *testing.T) {
	noSettings(t)
	rig := newRig(t)
	rig.loop.command(t.Context(), "tools")
	if got := rig.said(); !strings.Contains(got[0],
		"No MCP servers configured") {
		t.Errorf("printed %q", got)
	}
}

// TestALineThatOnlyBeginsLikeToolsIsAskedAsWords
//
//	tests: rashLoop.command
//	behaviour: a line whose first word is not tool or tools is asked as words for a turn
//	added: 2026-12-11
//	anti-test of: TestToolsAtThePromptListsTheConfiguredServers
func TestALineThatOnlyBeginsLikeToolsIsAskedAsWords(t *testing.T) {
	// A broken command that takes any line starting with tool for the
	// tool command passes the positive, and prints no refusal here.
	noSettings(t)
	rig := newRig(t)
	rig.loop.command(t.Context(), "toolbox please")
	if got := rig.said(); !strings.Contains(got[0], "no recorded reply") {
		t.Errorf("printed %q", got)
	}
}

// previewCall is what a recording runPreview was given.
type previewCall struct {
	path, label, emoji string
	calls              int
}

// recordPreview makes the loop's runPreview keep what it is given.
func recordPreview(loop *rashLoop) *previewCall {
	got := new(previewCall)
	loop.runPreview = func(_ context.Context, path, label,
		emoji string) error {
		*got = previewCall{path, label, emoji, got.calls + 1}
		return nil
	}
	return got
}

// TestPreviewWithAWordOpensTheConsolePreviewWithThatLabel
//
//	tests: rashLoop.command, rashLoop.consolePreview
//	behaviour: preview and a word opens the console preview of the scene in hand with that label
//	added: 2026-12-11
func TestPreviewWithAWordOpensTheConsolePreviewWithThatLabel(t *testing.T) {
	rig := newRig(t)
	got := recordPreview(rig.loop)
	rig.loop.command(t.Context(), "preview glow")
	want := previewCall{filepath.Join(rig.folder, edits.SceneFile), "glow", "",
		1}
	if *got != want {
		t.Errorf("preview was given %+v, want %+v", *got, want)
	}
}

// TestPreviewWithNoTerminalSaysSoAndOpensNothing
//
//	tests: rashLoop.command, rashLoop.consolePreview
//	behaviour: with no console to preview in, preview and a word says so
//	added: 2026-12-11
//	anti-test of: TestPreviewWithAWordOpensTheConsolePreviewWithThatLabel
func TestPreviewWithNoTerminalSaysSoAndOpensNothing(t *testing.T) {
	// A broken command that calls the preview whether or not there is
	// one passes the positive, and stops on a nil function here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "preview glow")
	if got := rig.said(); !strings.Contains(got[0], "needs a terminal") {
		t.Errorf("printed %q", got)
	}
}

// TestThePromptWordsSayWhenNoSketchPromptWasRecorded
//
//	tests: rashLoop.command, rashLoop.showArtistPrompt
//	behaviour: asking what the prompt was says there is none recorded beside a scene with none
//	added: 2026-12-11
func TestThePromptWordsSayWhenNoSketchPromptWasRecorded(t *testing.T) {
	rig := newRig(t)
	rig.loop.command(t.Context(), "what was the prompt?")
	if got := rig.said(); !strings.Contains(got[0],
		"no recorded sketch prompt") {
		t.Errorf("printed %q", got)
	}
}

// TestALineThatOnlyMentionsThePromptIsAskedAsWords
//
//	tests: rashLoop.command
//	behaviour: a line that has the word prompt in it, and is not a request for it, is asked as words
//	added: 2026-12-11
//	anti-test of: TestThePromptWordsSayWhenNoSketchPromptWasRecorded
func TestALineThatOnlyMentionsThePromptIsAskedAsWords(t *testing.T) {
	// A broken command that shows the prompt for any line holding the
	// word passes the positive, and says no prompt was recorded here.
	rig := newRig(t)
	rig.loop.command(t.Context(), "promptly make it wider")
	if got := rig.said(); !strings.Contains(got[0], "no recorded reply") {
		t.Errorf("printed %q", got)
	}
}

// TestASceneryBriefStartsANewSketchWithItsWords
//
//	tests: rashLoop.command, rashLoop.startNewSketch
//	behaviour: a brief for a new scenery set is given to the sketch hook as words, and its refusal said
//	added: 2026-12-11
func TestASceneryBriefStartsANewSketchWithItsWords(t *testing.T) {
	rig := newRig(t)
	var given string
	rig.loop.startSketch = func(_ context.Context, words string) (*rashLoop,
		error) {
		given = words
		return nil, errors.New("no sketch here")
	}
	rig.loop.command(t.Context(), "compose a signal yard")
	if got := rig.said(); given != "compose a signal yard" ||
		!strings.Contains(got[0], "no sketch here") {
		t.Errorf("sketch given %q, printed %q", given, got)
	}
}

// TestAnEditOfTheSceneStartsNoSketch
//
//	tests: rashLoop.command, rashLoop.startNewSketch
//	behaviour: words that edit the scene in hand are asked as a turn and start no sketch
//	added: 2026-12-11
//	anti-test of: TestASceneryBriefStartsANewSketchWithItsWords
func TestAnEditOfTheSceneStartsNoSketch(t *testing.T) {
	// A broken command that starts a sketch for every line passes the
	// positive, and calls the hook here, which counts the calls.
	rig := newRig(t)
	calls := 0
	rig.loop.startSketch = func(context.Context, string) (*rashLoop, error) {
		calls++
		return nil, errors.New("no sketch here")
	}
	rig.loop.command(t.Context(), "make it wider")
	if got := rig.said(); calls != 0 ||
		!strings.Contains(got[0], "no recorded reply") {
		t.Errorf("sketch calls %d, printed %q", calls, got)
	}
}

// openedLoop is the loop the shell opens for these options, or stops
// the test.
func (rig *shellRig) openedLoop(t *testing.T,
	options *loopOptions) *rashLoop {
	t.Helper()
	loop, err := rig.inside.openLoop(t.Context(), rig.here, options)
	if err != nil {
		t.Fatal(err)
	}
	return loop
}

// TestOpenLoopWithNoWordsAndNoReplayHasTheSketchHooks
//
//	tests: shell.openLoop
//	behaviour: a prompt over a scene, with no replay, can start a sketch, and each hook runs
//	added: 2026-12-11
func TestOpenLoopWithNoWordsAndNoReplayHasTheSketchHooks(t *testing.T) {
	rig := newShellRig(t)
	loop := rig.openedLoop(t, &loopOptions{scene: "human.set.yaml"})
	if loop.localSketch == nil || loop.localCamera == nil ||
		loop.startSketch == nil {
		t.Fatal("a prompt with no replay has no sketch hooks")
	}
	// No local model is configured here, so the sketch hooks run as far
	// as their refusal, and the camera hook gives the default target.
	if _, _, err := loop.localSketch(); err == nil {
		t.Error("localSketch gave no refusal with no local model")
	}
	if _, name, err := loop.localCamera(); err != nil || name == "" {
		t.Errorf("localCamera gave %q, %v, want the default target", name,
			err)
	}
	if _, err := loop.startSketch(t.Context(), "a clay ball"); err == nil {
		t.Error("startSketch gave no refusal with no local model")
	}
}

// TestOpenLoopWithAReplayHasNoSketchHooks
//
//	tests: shell.openLoop
//	behaviour: a loop over a replay has no hook to start a sketch
//	added: 2026-12-11
//	anti-test of: TestOpenLoopWithNoWordsAndNoReplayHasTheSketchHooks
func TestOpenLoopWithAReplayHasNoSketchHooks(t *testing.T) {
	// A broken openLoop that always sets the hooks passes the positive,
	// and sets them here.
	rig := newShellRig(t)
	loop := rig.openedLoop(t, &loopOptions{scene: "human.set.yaml",
		replay: "rash-replay.jsonl"})
	if loop.localSketch != nil || loop.localCamera != nil ||
		loop.startSketch != nil {
		t.Error("a loop over a replay has sketch hooks")
	}
}

// TestOpenLoopTellsTheSessionFolderWhereTheSceneCameFrom
//
//	tests: shell.openLoop, loopOptions.sourceKeeper
//	behaviour: the session folder is given the scene's own absolute path to keep
//	added: 2026-12-11
func TestOpenLoopTellsTheSessionFolderWhereTheSceneCameFrom(t *testing.T) {
	rig := newShellRig(t)
	keeper := NewMocksourceKeeper(gomock.NewController(t))
	keeper.EXPECT().keep(gomock.Any(),
		filepath.Join(rig.dir, "human.set.yaml")).Return(nil)
	rig.openedLoop(t, &loopOptions{scene: "human.set.yaml",
		replay: "rash-replay.jsonl", keeper: keeper})
}

// TestOpenLoopRefusesWhenTheSessionCannotBeSetUp
//
//	tests: shell.openLoop, loopOptions.sourceKeeper
//	behaviour: a source that cannot be kept, or a session folder that cannot be written, stops the loop
//	added: 2026-12-11
//	anti-test of: TestOpenLoopTellsTheSessionFolderWhereTheSceneCameFrom
func TestOpenLoopRefusesWhenTheSessionCannotBeSetUp(t *testing.T) {
	// A broken openLoop that drops the keeper's refusal, or the new
	// session's, passes the positive, where there is none, and opens a
	// loop here.
	rig := newShellRig(t)
	keeper := NewMocksourceKeeper(gomock.NewController(t))
	keeper.EXPECT().keep(gomock.Any(), gomock.Any()).
		Return(errors.New("disk full"))
	options := &loopOptions{scene: "human.set.yaml",
		replay: "rash-replay.jsonl", keeper: keeper}
	_, err := rig.inside.openLoop(t.Context(), rig.here, options)
	failWith(t, err, "disk full")
	// The keeper is where the test reaches the new session folder: it
	// puts a folder where the scene file goes, so the session's first
	// write is refused.
	blocking := NewMocksourceKeeper(gomock.NewController(t))
	blocking.EXPECT().keep(gomock.Any(), gomock.Any()).DoAndReturn(
		func(folder, _ string) error {
			return os.Mkdir(filepath.Join(folder, edits.SceneFile), 0o700)
		})
	options.keeper = blocking
	_, err = rig.inside.openLoop(t.Context(), rig.here, options)
	failWith(t, err, "rash/edits:")
}

// TestPreviewArgsNameTheSceneWithItsLabelAndEmoji
//
//	tests: previewArgs
//	behaviour: the preview command's words hold the scene's path, then the label and the emoji
//	added: 2026-12-11
func TestPreviewArgsNameTheSceneWithItsLabelAndEmoji(t *testing.T) {
	got := previewArgs("/s/scene.set.yaml", "glow", "1F30A")
	want := []string{previewCommand, "/s/scene.set.yaml", "--label=glow",
		"--emoji=1F30A"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestPreviewArgsHoldOnlyTheSceneWhenThereIsNoLabelOrEmoji
//
//	tests: previewArgs
//	behaviour: with no label and no emoji the words are the command and the path alone
//	added: 2026-12-11
//	anti-test of: TestPreviewArgsNameTheSceneWithItsLabelAndEmoji
func TestPreviewArgsHoldOnlyTheSceneWhenThereIsNoLabelOrEmoji(t *testing.T) {
	// A broken previewArgs that always adds both flags passes the
	// positive, and adds empty ones here.
	got := previewArgs("/s/scene.set.yaml", "", "")
	want := []string{previewCommand, "/s/scene.set.yaml"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

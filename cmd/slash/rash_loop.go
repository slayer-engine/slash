// The rash loop command: rash --scene FILE [--replay FILE] [words...].
//
// It edits a set file by turns. A copy of the scene goes into a new
// session folder under the renders home, and each turn asks the model
// (a replay file, or else a configured checkpoint) for one small edit of
// that copy, checks it, and draws the result.
//
// With words it takes one turn and returns. Otherwise it opens a prompt,
// where help, keep, undo, redo, show and log are the session's own words.
// The first-cut rash, with no --scene, is in rash.go.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/bench"
	"golang.org/x/term"
	"mvdan.cc/sh/v3/interp"
)

// The options of the loop command, and the words typed at its prompt.
const (
	sceneOption  = "--scene"
	replayOption = "--replay"
	keepWord     = "keep"
	undoWord     = "undo"
	redoWord     = "redo"
	showWord     = "show"
	logWord      = "log"
)

// The files a session keeps beside the scene, and the pictures it draws.
const (
	// candidateFile is the scene a check is being run on, written by the
	// assessor before slayer reads it.
	candidateFile = "candidate.set.yaml"
	// turnPicture is the picture of the scene a turn gave or gave back.
	turnPicture = "turn-%d.png"
	// beforePicture is the picture of the scene as it was before a turn
	// that was undone.
	beforePicture = "before-%d.png"
	// showPicture is the picture the show word draws, counted from 1.
	showPicture = "show-%d.png"
	// sceneName is the name the scene is read under.
	sceneName = edits.SceneFile
)

// What a turn and a session word print. The indent sets a line under
// the turn's heading.
const (
	indent     = "   "
	handEdited = indent + "the scene file was edited by hand; taken as " +
		"the scene in hand"
	notEdited   = indent + "no edit; the scene is unchanged"
	keptLine    = indent + "kept turn %d"
	undoneLine  = indent + "undid turn %d; the scene is as it was before it"
	redoneLine  = indent + "turn %d is back"
	headingLine = "%d  %s, %s, %s, %.1fs"
	logLine     = "%d  %-4s  %s"
	noRenders   = "rash: SLAYER_RENDERS is not set; it is where the " +
		"previews go"
	noScene = "rash: --scene needs a set file"
)

// loopOptions is what the command line of the loop said. The keeper is
// how the session folder is told where the scene came from; it is the
// disk's when it is nil.
type loopOptions struct {
	scene  string
	replay string
	words  string
	keeper sourceKeeper
}

// sourceKeeper records, in a session folder, the file its scene was
// copied from.
type sourceKeeper interface {
	// keep records original as the source of the scene in folder.
	keep(folder, original string) error
}

// diskKeeper is the sourceKeeper that writes the record to disk.
type diskKeeper struct{}

// keep writes the record of original into folder.
func (diskKeeper) keep(folder, original string) error {
	return rememberSource(folder, original)
}

// sourceKeeper is the options' keeper, or the disk's when it has none.
func (options *loopOptions) sourceKeeper() sourceKeeper {
	if options.keeper == nil {
		return diskKeeper{}
	}
	return options.keeper
}

// previewArgs is the words of the preview command for the scene at path,
// with the label and the emoji when they are given.
func previewArgs(path, label, emoji string) []string {
	args := []string{previewCommand, path}
	if label != "" {
		args = append(args, "--label="+label)
	}
	if emoji != "" {
		args = append(args, "--emoji="+emoji)
	}
	return args
}

// loopInputs is the scene, read and parsed, and what answers the turns.
type loopInputs struct {
	agreement contract.Contract
	routes    *editRoutes
	document  *setdoc.Document
	answerer  *answerer
}

// benchAssessor is the check.Assessor that has slayer assess a scene: it
// writes the scene into the session folder, through the store, and asks
// the bench about that file.
type benchAssessor struct {
	ctx       context.Context
	store     edits.Store
	workbench bench.Slayer
	folder    string
}

// loopScreen tracks the output terminal, interactive input, tmux and
// the style of prompts and verdicts.
type loopScreen struct {
	out         io.Writer
	terminal    bool
	interactive bool
	tmux        bool
	paint       painter
}

// rashLoop is one open loop: a session, the bench that draws for it, the
// folder the session lives in and the screen it prints to.
type rashLoop struct {
	routes      *editRoutes
	runFinal    func(context.Context, string) error
	runPreview  func(context.Context, string, string, string) error
	startSketch func(context.Context, string) (*rashLoop, error)
	localSketch func() (rashSession, string, error)
	localCamera func() (rashSession, string, error)
	pending     *edits.Revision
	loopScreen
	session            *edits.Session
	workbench          bench.Slayer
	folder             string
	contract           string
	standing           string
	shows              int
	gadgetTarget       string
	gadgetChoice       *gadgetPlacementChoice
	chooseEngine       bool
	awaitSketchSubject bool
	completionChoices  []gadgetSpecimen
	nativeSketch       bool
}

// hasScene says whether args ask for the loop, by naming a scene.
func hasScene(args []string) bool {
	return slices.Contains(args, sceneOption)
}

// optionValue is the value of the option that opens rest. It refuses an
// option with nothing after it, or an empty value.
func optionValue(rest []string) (string, error) {
	if len(rest) < 2 || rest[1] == "" {
		return "", fmt.Errorf("rash: %s needs a file", rest[0])
	}
	return rest[1], nil
}

// parseLoopOptions reads the options that open args, in either order,
// and takes what follows them as the words of one turn. It refuses an
// option with no value and a command line that names no scene.
func parseLoopOptions(args []string) (*loopOptions, error) {
	options := &loopOptions{}
	targets := map[string]*string{sceneOption: &options.scene,
		replayOption: &options.replay}
	rest := args
	for len(rest) > nothing {
		target, isOption := targets[rest[nothing]]
		if !isOption {
			break
		}
		value, err := optionValue(rest)
		if err != nil {
			return nil, err
		}
		*target, rest = value, rest[2:]
	}
	options.words = strings.Join(rest, " ")
	if options.scene == "" {
		return nil, errors.New(noScene)
	}
	return options, nil
}

// readInputs reads the scene, chooses what answers the turns (the replay
// file when one is named, else a configured checkpoint, see
// chooseAnswerer) and parses the scene. The settings are the ones the
// start-up read once. A relative name is taken from dir, the shell's own
// place. An interactive loop may open without a specialist. It refuses
// invalid files and one-shot requests without a configured answerer.
func readInputs(dir string, options *loopOptions,
	settings slayerconfig.Settings, tools loopTools) (*loopInputs, error) {
	scene, err := os.ReadFile(absolute(dir, options.scene))
	if err != nil {
		return nil, fmt.Errorf("rash: the scene file will not read: %w", err)
	}
	document, err := newWorkingDocument(absolute(dir, options.scene), scene)
	if err != nil {
		return nil, err
	}
	if options.replay == "" {
		settings, err = installedCheckpoints(settings)
		if err != nil {
			return nil, err
		}
	}
	routes := &editRoutes{settings: settings, tools: tools, loaded: map[string]*answerer{}}
	if options.replay != "" {
		routes.replay, err = replayAnswerer(absolute(dir, options.replay))
		if err != nil {
			return nil, err
		}
	}
	agreement, chosen, err := routes.initial(document, options.words)
	if options.words == "" && options.replay == "" && errors.Is(err, errNoCheckpoint) {
		chosen = &answerer{source: missingSpecialist{err: err}}
	} else if err != nil {
		return nil, err
	}
	return &loopInputs{document: document, answerer: chosen, agreement: agreement, routes: routes}, nil
}

// ownerName is the team as a part of a folder's name: lower case, with
// each character that is not a letter a to z, a digit or a hyphen made a
// hyphen.
func ownerName(team string) string {
	return strings.Map(func(letter rune) rune {
		switch {
		case letter >= 'a' && letter <= 'z', letter >= '0' && letter <= '9',
			letter == '-':
			return letter
		}
		return '-'
	}, strings.ToLower(team))
}

// folderPrefix is the start of a session folder's name: date-owner-rash-,
// or DATE-rash- when there is no team.
func folderPrefix(date, team string) string {
	if team == "" {
		return date + "-" + rashFolder + "-"
	}
	return date + "-" + ownerName(team) + "-" + rashFolder + "-"
}

// newSessionFolder makes a new dated folder for a session under the
// stills of the renders home, named for the team when there is one,
// private to its owner (MkdirTemp gives it mode 0700), and gives its
// path.
func newSessionFolder(renders, team string, now func() time.Time) (string,
	error) {
	frames := filepath.Join(renders, stillsName)
	if err := os.MkdirAll(frames, folderMode); err != nil {
		return "", fmt.Errorf("rash: the stills folder could not be "+
			"made: %w", err)
	}
	made, err := os.MkdirTemp(frames, folderPrefix(
		now().Format(dateLayout), team))
	if err != nil {
		return "", fmt.Errorf("rash: the session folder could not be "+
			"made: %w", err)
	}
	return made, nil
}

// Assess writes the scene to the candidate file in the session folder
// and has the bench assess that file.
func (assessor benchAssessor) Assess(document *setdoc.Document) error {
	err := assessor.store.Write(candidateFile, document.Bytes())
	if err != nil {
		return err
	}
	return assessor.workbench.Assess(assessor.ctx,
		filepath.Join(assessor.folder, candidateFile))
}

// newRashLoop is the loop over inputs, kept in folder, printing to screen,
// with the bench to assess and draw by and the reader to check a scene
// reads by. Its contract is loopContract.
func newRashLoop(ctx context.Context, workbench bench.Slayer,
	reader check.Reader,
	inputs *loopInputs, folder string, screen loopScreen) (*rashLoop,
	error) {
	store, err := edits.NewFolder(folder)
	if err != nil {
		return nil, err
	}
	checker, err := check.NewChecker(reader,
		benchAssessor{ctx: ctx, store: store, workbench: workbench,
			folder: folder})
	if err != nil {
		return nil, err
	}
	agreement := inputs.agreement
	if inputs.routes != nil && inputs.routes.replay != nil {
		inputs.routes.replay = inputs.answerer
	}
	if agreement == nil {
		agreement = loopContract()
	}
	session, err := edits.NewSession(store, inputs.document, agreement,
		inputs.answerer.source, checker, time.Now)
	if err != nil {
		return nil, err
	}
	return &rashLoop{loopScreen: screen, session: session,
		workbench: workbench, folder: folder, contract: agreement.Name(),
		standing: inputs.answerer.standing, routes: inputs.routes}, nil
}

// atTerminal says whether out is a terminal.
func atTerminal(out io.Writer) bool {
	file, isFile := out.(*os.File)
	return isFile && term.IsTerminal(int(file.Fd()))
}

// rendersAndBench is the renders home and the slayer built in the
// checkout at root. It refuses when SLAYER_RENDERS is not set and when
// the checkout is not built.
func rendersAndBench(root string,
	settings slayerconfig.Settings) (string, bench.Slayer, error) {
	renders := setting(renderHomeVariable, settings.Renders)
	if !filepath.IsAbs(renders) {
		return "", nil, errors.New(noRenders)
	}
	slayer, err := bench.NewCheckout(root, bench.NewExecRunner())
	if err != nil {
		return "", nil, fmt.Errorf("rash: %w", err)
	}
	return renders, queuedBench{Slayer: slayer,
		drawer: queueDrawer{root: root, settings: settings}}, nil
}

// openLoop makes the loop for the options: it reads the settings once,
// then the inputs, finds the renders home and the checkout's slayer, and
// makes the session folder. It prints to the command's standard output.
func (inside *shell) openLoop(ctx context.Context,
	here interp.HandlerContext, options *loopOptions) (*rashLoop, error) {
	if err := engineeringQuestion(options.words); err != nil {
		return nil, err
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return nil, err
	}
	inputs, err := readInputs(here.Dir, options, settings, inside.tools)
	if err != nil {
		return nil, err
	}
	renders, slayer, err := rendersAndBench(inside.root, settings)
	if err != nil {
		return nil, err
	}
	folder, err := newSessionFolder(renders, setting("SLAYER_TEAM", settings.Team), time.Now)
	if err != nil {
		return nil, err
	}
	keeper := options.sourceKeeper()
	if err := keeper.keep(folder, inputs.document.Name()); err != nil {
		return nil, err
	}
	_, interactive := terminalOf(here.Stdin, here.Stdout)
	screen := loopScreen{out: here.Stdout, terminal: atTerminal(here.Stdout),
		interactive: interactive, tmux: os.Getenv("TMUX") != "",
		paint: inside.rashPainterFor(here.Stdin, here.Stdout)}
	reader := check.NewSetReaderOver(setReader)
	loop, err := newRashLoop(ctx, slayer, reader, inputs, folder, screen)
	if err != nil {
		return nil, err
	}
	if interactive {
		loop.runPreview = func(ctx context.Context, path, label, emoji string) error {
			return inside.runWorkflow(ctx, here,
				previewArgs(path, label, emoji))
		}
	}
	loop.runFinal = func(ctx context.Context, path string) error {
		return inside.runWorkflow(ctx, here, []string{finalCommand, path})
	}
	if options.words == "" && options.replay == "" {
		if loop.interactive {
			native, nativeErr := slayerconfig.ReadNative(settings)
			// A broken native companion is reported if the artist starts a
			// new sketch. Existing scene edits and scripted readers still open.
			loop.nativeSketch = nativeErr != nil || nativePlannerMode(native) != "off"
		}
		loop.localSketch = func() (rashSession, string, error) {
			return inside.openRash(here, rashLocal)
		}
		loop.localCamera = func() (rashSession, string, error) {
			return openAuthoredCameraSelector(here.Dir, settings, here.Stdout)
		}
		loop.startSketch = func(ctx context.Context, words string) (*rashLoop, error) {
			return inside.newArtistSketch(ctx, here, words)
		}
	}
	return loop, nil
}

// rashScene is the loop command. With words it takes one turn and
// returns, failing when the turn was neither applied nor declined; with
// none it opens the prompt.
func (inside *shell) rashScene(ctx context.Context,
	here interp.HandlerContext, args []string) error {
	options, err := parseLoopOptions(args)
	if err != nil {
		return fail(here, err.Error())
	}
	loop, err := inside.openLoop(ctx, here, options)
	if err != nil {
		return fail(here, err.Error())
	}
	if options.words == "" {
		read := inside.rashReader(here.Stdin, here.Stdout, &rashCompleter{loop: loop})
		loop.prompts(ctx, read)
		return nil
	}
	turn, err := loop.turn(ctx, options.words)
	if err != nil {
		return fail(here, err.Error())
	}
	if !turn.Declined() && !turn.Applied() {
		return interp.ExitStatus(statusFailed)
	}
	return nil
}

// oneTurn runs a non-interactive edit and reports a refused turn.
func (loop *rashLoop) oneTurn(ctx context.Context, words string) error {
	turn, err := loop.turn(ctx, words)
	if err != nil {
		return err
	}
	if !turn.Declined() && !turn.Applied() {
		return errors.New("the edit was refused")
	}
	return nil
}

// turn takes one turn on words and prints it. A scene file a person
// edited is taken first, and said. It gives the turn, or the refusal of
// a turn that could not be taken.
func (loop *rashLoop) turn(ctx context.Context,
	words string) (*edits.Turn, error) {
	if err := engineeringQuestion(words); err != nil {
		return nil, err
	}
	edited, err := loop.session.Refresh()
	if err != nil {
		return nil, err
	}
	if edited {
		fmt.Fprintln(loop.out, handEdited)
	}
	var turn *edits.Turn
	agreement, routeErr := requestContract(words)
	switch {
	case loop.routes == nil:
		turn, err = loop.session.Ask(ctx, words)
	case routeErr != nil:
		// Preserve the recorded body-only replay's out-of-domain control.
		if loop.routes.replay == nil || !errors.Is(routeErr, errUnknownEdit) {
			return nil, routeErr
		}
		turn, err = loop.session.Ask(ctx, words)
	default:
		var source *answerer
		agreement, source, err = loop.routes.forTurn(agreement, words)
		if err == nil {
			turn, err = loop.session.AskUnder(ctx, words, agreement, source.source)
			if err == nil {
				loop.contract, loop.standing = agreement.Name(), source.standing
			}
		}
	}
	if err != nil {
		return nil, err
	}
	loop.heading(turn)
	loop.outcome(ctx, turn)
	return turn, nil
}

// heading prints the three lines every turn prints: its number, the
// contract, the checkpoint that answered, its standing and the seconds
// it took, then what the turn did and what the checks said.
func (loop *rashLoop) heading(turn *edits.Turn) {
	loop.rashMessage(rolePlace, fmt.Sprintf(headingLine, turn.Number(), loop.contract,
		turn.Checkpoint(), loop.standing, turn.Elapsed().Seconds()))
	loop.rashMessage(roleCount, indent+turn.Line())
	fmt.Fprintln(loop.out, loop.paint.verdicts(indent+turn.Report().Line()))
}

// outcome prints what a turn came to after its heading: the picture of
// an applied turn, and the word that nothing changed for a declined one.
// A turn that did not apply prints nothing more.
func (loop *rashLoop) outcome(ctx context.Context, turn *edits.Turn) {
	switch {
	case turn.Declined():
		loop.rashMessage(roleStatus, notEdited)
	case turn.Applied():
		loop.draw(ctx, fmt.Sprintf(turnPicture, turn.Number()))
	}
}

// draw draws the scene in hand into the named picture in the session
// folder and shows it. A refusal is printed; the scene is no less good
// for a picture that is missing.
func (loop *rashLoop) draw(ctx context.Context, name string) {
	picture := filepath.Join(loop.folder, name)
	err := loop.workbench.Draw(ctx, filepath.Join(loop.folder,
		edits.SceneFile), picture, previewSizeFor(loop.session.Document()))
	if err == nil {
		err = present(loop.out, picture, loop.terminal, loop.tmux)
	}
	var queued queuedPreview
	if errors.As(err, &queued) {
		loop.rashLines(roleStatus, queued.Error())
		return
	}
	if err != nil {
		loop.rashLines(roleError, err.Error())
	}
}

// moved runs act, which changes the word of one turn, and gives the
// number of the turn it changed.
func (loop *rashLoop) moved(act func() error) (int, error) {
	turns := loop.session.Turns()
	before := make([]edits.Word, len(turns))
	for i, turn := range turns {
		before[i] = turn.Word()
	}
	if err := act(); err != nil {
		return nothing, err
	}
	var changed int
	for i, turn := range turns {
		if turn.Word() != before[i] {
			changed = turn.Number()
		}
	}
	return changed, nil
}

// told prints the refusal in err, or else the line made of format and
// number. It says whether there was no refusal.
func (loop *rashLoop) told(err error, format string, number int) bool {
	if err != nil {
		loop.rashLines(roleError, err.Error())
		return false
	}
	loop.rashMessage(roleStatus, fmt.Sprintf(format, number))
	return true
}

// keep records the person's yes and says which turn it was for.
func (loop *rashLoop) keep() {
	number, err := loop.moved(loop.session.Keep)
	loop.told(err, keptLine, number)
}

// undo takes the newest turn back, and draws the scene it leaves.
func (loop *rashLoop) undo(ctx context.Context) {
	number, err := loop.moved(loop.session.Undo)
	if loop.told(err, undoneLine, number) {
		loop.draw(ctx, fmt.Sprintf(beforePicture, number))
	}
}

// redo brings the turn undo took back, and draws the scene it gives.
func (loop *rashLoop) redo(ctx context.Context) {
	number, err := loop.moved(loop.session.Redo)
	if loop.told(err, redoneLine, number) {
		loop.draw(ctx, fmt.Sprintf(turnPicture, number))
	}
}

// show prints where the scene file is, and draws the scene in hand.
func (loop *rashLoop) show(ctx context.Context) {
	fmt.Fprintln(loop.out, filepath.Join(loop.folder, edits.SceneFile))
	loop.shows++
	loop.draw(ctx, fmt.Sprintf(showPicture, loop.shows))
}

// history prints one line for each turn: its number, the word said of
// it, and what it did.
func (loop *rashLoop) history() {
	for _, turn := range loop.session.Turns() {
		fmt.Fprintf(loop.out, logLine+"\n", turn.Number(), turn.Word(),
			turn.Line())
	}
}

// ask takes a turn on a line typed at the prompt, and prints the refusal
// of one that could not be taken.
func (loop *rashLoop) ask(ctx context.Context, line string) {
	_, err := loop.turn(ctx, line)
	if loop.localSketch != nil && errors.Is(err, errUnknownEdit) {
		if vagueVisualRequest(line) {
			fmt.Fprintln(loop.out, visualExample)
			return
		}
		if loop.pending != nil {
			loop.pending = nil
			fmt.Fprintln(loop.out, "Set aside the earlier sketch proposal.")
		}
		err = loop.proposeCreative(ctx, line)
	}
	if err != nil {
		loop.rashMessage(roleError, err.Error())
	}
}

// command does what one line typed at the prompt says: a word of the
// session's own, or else words for a turn.
func (loop *rashLoop) command(ctx context.Context, line string) {
	if reportToolCommand(ctx, loop.out, loop.paint, line) {
		return
	}
	if strings.EqualFold(strings.TrimSpace(line), "status") {
		loop.sessionStatus()
		return
	}
	if line == previewCommand || line == showWord && loop.runPreview != nil {
		loop.consolePreview(ctx, "")
		return
	}
	if strings.HasPrefix(line, "preview ") {
		loop.consolePreview(ctx, strings.TrimSpace(strings.TrimPrefix(line, "preview ")))
		return
	}
	if loop.awaitSketchSubject {
		loop.awaitSketchSubject = false
		if strings.EqualFold(strings.TrimSpace(line), "cancel") {
			loop.rashMessage(roleStatus, "Continuing with the current scene.")
			return
		}
		if _, explicit := newSketchSubject(line); !explicit && !wantsRefineHelp(line) {
			line = "new sketch " + line
		}
	}
	loop.completionChoices = nil
	choice := loop.gadgetChoice
	loop.gadgetChoice = nil
	if loop.engineConversation(ctx, line) {
		return
	}
	if wantsRefineHelp(line) {
		loop.refineHelp()
		return
	}
	switch strings.TrimRight(strings.ToLower(strings.TrimSpace(line)), "?!.") {
	case "prompt", "show prompt", "show me the prompt", "what was the prompt", "what was the original prompt":
		loop.showArtistPrompt()
		return
	}
	if loop.startNewSketch(ctx, line) {
		return
	}
	if loop.nativeDetailCommand(ctx, line) {
		return
	}
	if loop.subjectFrameCommand(ctx, line) || loop.cameraSlideCommand(ctx, line) {
		return
	}
	if loop.authoredCameraCommand(ctx, line) {
		return
	}
	if loop.gadgetCatalogueCommand(ctx, line) {
		return
	}
	inline := wantsInlineSchemaAuthoring(line)
	startsScene := inline && startsInlineSchemaScene(line) ||
		!inline && ((loop.nativeSketch && nativeNewBrief(line)) || startsSceneryStudy(line))
	if (startsScene || wantsWorkshopStudy(line)) && loop.startNewSketch(ctx, "new sketch "+line) {
		return
	}
	if loop.gadgetCommand(ctx, line) || loop.voxelCommand(ctx, line) {
		return
	}
	if loop.artistCommand(ctx, line) {
		return
	}
	switch line {
	case acceptWord:
		loop.acceptCreative()
	case discardWord:
		loop.discardCreative()
	case keepWord:
		loop.keep()
	case undoWord:
		loop.undo(ctx)
	case redoWord:
		loop.redo(ctx)
	case showWord:
		loop.show(ctx)
	case "queue preview":
		loop.show(ctx)
	case logWord:
		loop.history()
	default:
		if !loop.answerGadgetPlacement(ctx, line, choice) {
			loop.ask(ctx, line)
		}
	}
}

// prompt is "rash> " until a turn has been taken and "rash (contract)> "
// after it, in the shell's style.
func (loop *rashLoop) prompt() string {
	if len(loop.session.Turns()) == nothing {
		return loop.paint.rashPrompt("")
	}
	return loop.paint.rashPrompt(loop.contract)
}

// prompts reads lines under the prompt and does what each says, until an
// empty line, exit or the end of the input.
func (loop *rashLoop) prompts(ctx context.Context, read reader) {
	if loop.interactive {
		loop.rashMessage(roleStatus, "Theme "+loop.paint.rashThemeName())
		loop.refineExamples()
		look := loop.paint
		fmt.Fprintln(loop.out, look.rashSpan(roleCount, "Type ")+look.rashSpan(roleMarker, "help")+
			look.rashSpan(roleCount, " for commands or ")+look.rashSpan(roleMarker, "exit")+look.rashSpan(roleCount, " to leave."))
	}
	for {
		line, err := read(loop.prompt())
		line = strings.TrimSpace(line)
		if err != nil || line == exitWord {
			return
		}
		if line == "" {
			if loop.interactive {
				continue
			}
			return
		}
		loop.command(ctx, line)
	}
}

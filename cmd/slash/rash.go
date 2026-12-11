package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/sets"
	"golang.org/x/term"
	yaml "gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/interp"
)

// What rash names and keeps.
const (
	rashCommand = "rash"
	// rashAttempts is how many times a refused set is sent back to the
	// model before rash gives up.
	rashAttempts = 3
	rashFolder   = "rash"
	setFileName  = "rash.yaml"
	pictureName  = "rash.png"
	// stillsName is the folder under the renders home that holds stills.
	stillsName = "frames"
	dateLayout = "2006-01-02"
	exitWord   = "exit"
	schemaKey  = "$schema"
	schemaURL  = "https://github.com/janearc/slayer/schemas/" +
		"ecosystem-v2.json"
	folderMode = 0o755
	fileMode   = 0o644
)

// rashReply is the model's answer: a set and what it left out.
type rashReply struct {
	Set    map[string]any `json:"set"`
	Cannot []string       `json:"cannot_express"`
}

// rashSession is one open rash: a model to ask, a drawer to draw with,
// and where the pictures go and are shown.
type rashSession struct {
	authorGadget   func(context.Context, request) (bool, error)
	model          Modeller
	letteringModel Modeller
	readier        Readier
	target         rashTarget
	drawer         Drawer
	instruction    string
	authorSchema   []authorSchemaFragment
	schemaSource   []byte
	trace          *[]sceneAuthorTurn
	renders        string
	out            io.Writer
	paint          painter
	terminal       bool
	tmux           bool
	now            func() time.Time
}

// refusal is a request the model could not get past the reader in the
// attempts it was given: the last set and the last error.
type refusal struct {
	set      string
	err      error
	attempts int
}

// Error says the last error the reader gave.
func (given refusal) Error() string {
	if given.attempts == 1 {
		return fmt.Sprintf("refused after 1 try: %v", given.err)
	}
	return fmt.Sprintf("refused after %d tries: %v", given.attempts, given.err)
}

// check is the set text and what was left out, when the model's answer is
// a set the reader accepts and that holds the given stanza unchanged.
// Otherwise it is the set text so far and the error to send back.
func (chat rashSession) check(text string, asked request) (string, []string,
	error) {
	var answer rashReply
	var found bool
	if chat.target.remote() || chat.target.service == rashMLX {
		answer, found = exactAuthorAnswer(text)
	} else {
		answer, found = answerOf(text)
	}
	if !found {
		return text, nil, errors.New("the answer holds no JSON object " +
			"with a set and cannot_express")
	}
	set, err := applyCountedGeometry(asked, answer.Set)
	if err != nil {
		return text, nil, err
	}
	set[schemaKey] = schemaURL
	raw, err := yaml.Marshal(set)
	if err != nil {
		return text, nil, err
	}
	if err = checkAuthoredSet(set, raw); err != nil {
		return string(raw), nil, err
	}
	if err = holdsGiven(set, asked.given); err != nil {
		return string(raw), nil, err
	}
	if !chat.target.remote() {
		if err = checkInlineAuthorIntent(set, asked, answer.Cannot); err != nil {
			return string(raw), nil, err
		}
		if chat.target.service != rashMLX {
			if err = checkStudioComposition(raw, asked); err != nil {
				return string(raw), nil, err
			}
		}
	}
	return string(raw), answer.Cannot, nil
}

// answerOf is the first JSON object in the model's text that holds a
// set: the model may wrap its answer in words or a fence.
func answerOf(text string) (rashReply, bool) {
	for start := 0; start < len(text); start++ {
		if text[start] != '{' {
			continue
		}
		var answer rashReply
		decoder := json.NewDecoder(strings.NewReader(text[start:]))
		if decoder.Decode(&answer) == nil && answer.Set != nil {
			return answer, true
		}
	}
	return rashReply{}, false
}

// ask is the set for a request, going back to the model with the exact
// error each time the reader or the given stanza refuses it, at most
// rashAttempts times. It says each attempt's verdict and how long the
// model took.
func (chat rashSession) ask(ctx context.Context, asked request) (string,
	[]string, error) {
	if chat.trace != nil {
		*chat.trace = nil
	}
	if chat.target.service == rashMLX {
		return chat.askMLX(ctx, asked)
	}
	lettering := chat.letteringModel != nil && !chat.target.remote() && standaloneLettering(asked)
	early := lettering && directLetteringStudio(asked)
	var earlyProblem error
	earlyAttempts := 1
	if !chat.target.remote() && studioArrangementFits(asked) {
		fmt.Fprintln(chat.out, "Composing the tabletop arrangement with the local model.")
		text, cannot, err := chat.arrangeStudio(ctx, asked)
		if err == nil {
			return text, cannot, nil
		}
		if !canFallBackToWholeScene(ctx, rashLocal, err) {
			return "", nil, err
		}
		earlyProblem = fmt.Errorf("local tabletop plan: %w", err)
		earlyAttempts = studioArrangementAttempts
		fmt.Fprintln(chat.out, safeRashText(earlyProblem.Error(), false))
	}
	if early {
		fmt.Fprintln(chat.out, "Trying a bounded local lettering studio plan.")
		text, cannot, err := chat.recoverLettering(ctx, asked)
		if err == nil {
			return text, cannot, nil
		}
		earlyProblem = fmt.Errorf("local lettering plan: %w", err)
		fmt.Fprintln(chat.out, safeRashText(earlyProblem.Error(), false))
		fmt.Fprintln(chat.out, "Trying whole-set authoring.")
	}
	prompt := requestText(asked)
	instruction := chat.instruction + countedGeometryInstruction(asked)
	compact := ""
	var guidance string
	schemaDraft := false
	planetDraft := false
	if !chat.target.remote() {
		guidance = authorSchemaGuidance(chat.authorSchema, asked)
		schemaDraft = (strings.Contains(guidance, "\n\nscene.world.") || strings.Contains(guidance, "\n\nscene.set.")) && asked.source == nil && asked.given == nil && !lettering
		planetDraft = schemaDraft && bodyArrangementFits(asked)
		if planetDraft {
			fmt.Fprintln(chat.out, "Composing native world bodies and camera with the local model.")
			text, cannot, err := chat.arrangeBodies(ctx, asked)
			if err == nil {
				return text, cannot, nil
			}
			earlyProblem = fmt.Errorf("native world draft: %w", err)
			fmt.Fprintln(chat.out, safeRashText(earlyProblem.Error(), false))
		}
		instruction += guidance
		compact = compactWorldInstruction(asked, guidance)
		if compact != "" {
			instruction = compact
		}
		instruction += authorRecipeHints(asked.words) + inlineAuthorInstruction(asked)
	}
	var last string
	var problem error
	attempts := chat.attemptLimit(asked)
	for attempt := 1; attempt <= attempts; attempt++ {
		began := chat.now()
		text, err := chat.authorCompletion(ctx, chat.model, instruction, prompt)
		if err != nil {
			return "", nil, err
		}
		var cannot []string
		last, cannot, problem = chat.check(text, asked)
		if problem == nil && compact != "" {
			problem = checkCompactWorldEye([]byte(last))
		}
		fmt.Fprintf(chat.out, "Attempt %d, the model took %s: %s\n", attempt,
			chat.now().Sub(began).Round(time.Second), safeRashText(verdict(problem), false))
		if problem == nil {
			return last, cannot, nil
		}
		if compact != "" {
			prompt = retryCompactWorld(requestText(asked), problem.Error())
		} else {
			prompt = retryText(asked, last, problem.Error())
		}
		if !chat.target.remote() && attempt < attempts {
			prompt += repairSchemaGuidance(chat.schemaSource, problem)
		}
	}
	if lettering && !early {
		fmt.Fprintln(chat.out, "Trying one bounded local lettering plan.")
		text, cannot, err := chat.recoverLettering(ctx, asked)
		if err == nil {
			return text, cannot, nil
		}
		problem = errors.Join(problem, fmt.Errorf("local lettering plan: %w", err))
		attempts++
	}
	if schemaDraft && !planetDraft {
		fmt.Fprintln(chat.out, "Trying a local set and world draft with camera and film supplied by Slash.")
		text, cannot, err := chat.draftWorld(ctx, asked, guidance)
		if err == nil {
			return text, cannot, nil
		}
		problem = errors.Join(problem, fmt.Errorf("local world draft: %w", err))
		attempts++
	}
	if earlyProblem != nil {
		problem = errors.Join(earlyProblem, problem)
		attempts += earlyAttempts
	}
	return "", nil, refusal{set: last, err: errors.Join(problem, chat.saveRejectedTurns(asked.words, problem)), attempts: attempts}
}

// attemptLimit discloses and bounds each paid turn before the request.
func (chat rashSession) attemptLimit(asked request) int {
	if !chat.target.remote() {
		return rashAttempts
	}
	fmt.Fprintf(chat.out, "Sending %s to %s/%s (paid, up to %d output tokens).\n",
		sketchRequestContent(asked.source != nil),
		chat.target.service, safeRashText(chat.target.model, false), cloudOutputTokens)
	return 1
}

// verdict is what the reader said, in a line.
func verdict(problem error) string {
	if problem == nil {
		return "the reader accepted the set"
	}
	return "refused: " + problem.Error()
}

// ready is nil when the model server answers, or when the hooks crush
// declares for this model have brought it up. Hooks run only when the
// server does not answer, in order; the first to fail ends it. With no
// hook, a server that does not answer is said, by its address.
func (chat rashSession) ready(ctx context.Context) error {
	target := chat.target
	if target.remote() || target.service == rashMLX {
		return nil
	}
	if chat.readier.Answers(ctx, target.endpoint) {
		return nil
	}
	if target.standalone {
		return target.notListening()
	}
	if len(target.hooks) == nothing {
		return fmt.Errorf("the model server at %s does not answer, and "+
			"crush declares no PreModelUse hook for %s/%s to start it",
			target.endpoint, target.provider, target.model)
	}
	for _, hook := range target.hooks {
		fmt.Fprintf(chat.out, "Starting the model server: %s\n",
			hook.displayName())
		err := chat.readier.RunHook(ctx, hook.Command, hook.Timeout,
			target.provider, target.model)
		if err != nil {
			return fmt.Errorf("the PreModelUse hook %q failed, so the "+
				"model server at %s is not up: %v", hook.displayName(),
				target.endpoint, err)
		}
	}
	return nil
}

// handle makes one request: it asks, saves the set, draws it, shows the
// picture and says what could not be expressed. A set that is refused is
// printed with the last error, and nothing is drawn.
func (chat rashSession) handle(ctx context.Context, asked request) error {
	if chat.authorGadget != nil {
		if handled, err := chat.authorGadget(ctx, asked); handled {
			if err != nil {
				fmt.Fprintln(chat.out, "rash:", err)
			}
			return err
		}
	}
	if chat.voxelRequest(asked) {
		err := chat.sketchVoxels(ctx, asked, chat.out)
		if err != nil {
			fmt.Fprintln(chat.out, "rash:", err)
		}
		return err
	}
	if err := chat.ready(ctx); err != nil {
		fmt.Fprintln(chat.out, "rash:", err)
		return err
	}
	text, cannot, err := chat.ask(ctx, asked)
	if given, refused := err.(refusal); refused {
		fmt.Fprintln(chat.out, safeRashText(given.Error(), true))
		if !chat.target.remote() {
			fmt.Fprintf(chat.out, "The last set:\n%s", safeRashText(given.set, true))
		}
		return given
	}
	if err != nil {
		fmt.Fprintln(chat.out, "rash:", err)
		return err
	}
	picture, err := chat.drawn(ctx, asked, text, cannot)
	var queued queuedPreview
	if errors.As(err, &queued) {
		fmt.Fprintln(chat.out, queued.Error())
		chat.say(cannot)
		return nil
	}
	if err != nil {
		fmt.Fprintln(chat.out, "rash:", err)
		return err
	}
	if err = present(chat.out, picture, chat.terminal, chat.tmux); err != nil {
		return err
	}
	chat.say(cannot)
	return nil
}

// drawn saves the set in a new dated folder under the renders home, next
// to the picture it draws, and gives the picture's path.
func (chat rashSession) drawn(ctx context.Context, asked request, text string, cannot []string) (string,
	error) {
	path, err := chat.saveArtistScene(asked.words, text, cannot)
	if err != nil {
		return "", err
	}
	picture := filepath.Join(filepath.Dir(path), pictureName)
	return picture, chat.drawer.Draw(ctx, path, picture)
}

// save writes a checked set in a new dated folder under the renders home.
func (chat rashSession) save(text string) (string, error) {
	frames := filepath.Join(chat.renders, stillsName)
	if err := os.MkdirAll(frames, folderMode); err != nil {
		return "", err
	}
	date := chat.now().Format(dateLayout)
	folder, err := os.MkdirTemp(frames, date+"-"+rashFolder+"-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, setFileName)
	if err = os.WriteFile(path, []byte(text), fileMode); err != nil {
		return "", err
	}
	return path, nil
}

// sketchProposal holds the checked candidate and its model and structural feedback.
type sketchProposal struct {
	text    string
	cannot  []string
	changed []string
}

// proposeSketch is the shared local or explicitly selected authoring path.
func (chat rashSession) proposeSketch(ctx context.Context, asked request) (sketchProposal, error) {
	if err := chat.ready(ctx); err != nil {
		return sketchProposal{}, err
	}
	text, cannot, err := chat.ask(ctx, asked)
	if err != nil {
		return sketchProposal{}, err
	}
	changed, err := sketchChanges(asked.source, text)
	return sketchProposal{text: text, cannot: cannot, changed: changed}, err
}

// sketch saves a checked reply and asks Azazel for a preview when set up.
func (chat rashSession) sketch(ctx context.Context, asked request, out io.Writer) error {
	if chat.voxelRequest(asked) {
		return chat.sketchVoxels(ctx, asked, out)
	}
	if kinds := chat.landscapeOffer(asked); len(kinds) != 0 {
		return chat.sketchLandscape(ctx, asked, kinds, out)
	}
	proposal, err := chat.proposeSketch(ctx, asked)
	if err != nil {
		return err
	}
	path, err := chat.saveArtistScene(asked.words, proposal.text, proposal.cannot)
	if err != nil {
		return err
	}
	chat.say(proposal.cannot)
	if asked.source != nil {
		showSketchChanges(chat.out, proposal.changed)
	}
	if _, err := fmt.Fprintln(out, path); err != nil {
		return err
	}
	return chat.sketchPreview(ctx, path)
}

// sketchPreview preserves the checked set when the preview cannot start.
func (chat rashSession) sketchPreview(ctx context.Context, path string) error {
	picture := filepath.Join(filepath.Dir(path), pictureName)
	err := chat.drawer.Draw(ctx, path, picture)
	var queued queuedPreview
	switch {
	case errors.As(err, &queued):
		fmt.Fprintln(chat.out, queued.Error())
	case errors.Is(err, errNoRenderQueue):
		fmt.Fprintln(chat.out, "Preview skipped because no Azazel queue is configured.")
	case err != nil:
		return fmt.Errorf("preview unavailable for saved sketch %s: %w", path, err)
	default:
		fmt.Fprintln(chat.out, "Preview", picture)
	}
	return nil
}

// say prints what the model said it could not express.
func (chat rashSession) say(cannot []string) {
	if len(cannot) == nothing {
		fmt.Fprintln(chat.out, "The model reported no omissions.")
		return
	}
	fmt.Fprintln(chat.out, "The model reported these omissions:")
	for _, item := range cannot {
		fmt.Fprintln(chat.out, "  -", safeRashText(item, false))
	}
}

// prompts reads requests under the prompt until an empty line, exit or
// the end of the input. Each line is a request in words.
func (chat rashSession) prompts(ctx context.Context, read reader,
	prompt string) {
	if chat.terminal {
		fmt.Fprintln(chat.out, chat.paint.rashSpan(roleStatus, "Theme "+chat.paint.rashThemeName()))
		fmt.Fprintln(chat.out, chat.paint.rashSpan(roleCount, "Describe a scene to sketch, or type ")+
			chat.paint.rashSpan(roleMarker, "help")+chat.paint.rashSpan(roleCount, "."))
		fmt.Fprintln(chat.out, rashTabHint(chat.paint))
	}
	for {
		line, err := read(prompt)
		line = strings.TrimSpace(line)
		if err != nil || line == exitWord {
			return
		}
		if line == "" {
			if chat.terminal {
				continue
			}
			return
		}
		if reportToolCommand(ctx, chat.out, chat.paint, line) {
			continue
		}
		if wantsRefineHelp(line) {
			fmt.Fprintln(chat.out, chat.paint.rashHints("Describe a new picture. Try “A clay ball under one warm side light.”", roleCount))
			fmt.Fprintln(chat.out, chat.paint.rashHints("Each sketch prints a set path. To edit that picture, type exit, then refine followed by its set path.", roleCount))
			fmt.Fprintln(chat.out, chat.paint.rashHints(rashToolsHelp, roleCount))
			if chat.terminal {
				fmt.Fprintln(chat.out, rashTabHint(chat.paint))
			}
			continue
		}
		asked, err := parseRequest([]string{line}, "")
		if err != nil {
			fmt.Fprintln(chat.out, chat.paint.rashSpan(roleError, err.Error()))
			continue
		}
		_ = chat.handle(ctx, asked)
	}
}

// rash is the command: with words (and a stanza piped in) it makes one
// request and returns; bare, it opens the rash prompt.
func (inside *shell) rash(ctx context.Context, here interp.HandlerContext,
	args []string) error {
	leadingAuthor := len(args) > nothing &&
		(args[nothing] == "--" || spellsProvider(args[nothing]))
	if !leadingAuthor && hasScene(args) {
		if slices.ContainsFunc(args, spellsProvider) {
			return fail(here, "rash: --provider is for whole-set authoring")
		}
		return inside.rashScene(ctx, here, args)
	}
	options, err := parseAuthorOptions(args, here.Stdout)
	if err != nil {
		return fail(here, err.Error())
	}
	return inside.authorRash(ctx, here, options)
}

// authorRash runs one whole-set request or opens its prompt.
func (inside *shell) authorRash(ctx context.Context, here interp.HandlerContext,
	options authorOptions) error {
	if options.provider == rashLocal {
		if len(options.words) == 0 {
			return inside.artistSession(ctx, here, "")
		}
		if handled, err := takeToolCommand(ctx, here.Stdout, strings.Join(options.words, " ")); handled {
			return err
		}
	}
	var asked request
	if len(options.words) != nothing {
		parsed, err := parseRequest(options.words, pipedText(here.Stdin))
		if err != nil {
			return fail(here, err.Error())
		}
		asked = parsed
		if handled, err := inside.sketchMachinery(ctx, here, options.provider, asked); handled {
			if err != nil {
				return fail(here, err.Error())
			}
			return nil
		}
	}
	chat, name, err := inside.openRash(here, options.provider)
	if err != nil {
		return fail(here, err.Error())
	}
	if len(options.words) == nothing {
		completion := &rashCompleter{standaloneCloud: options.provider != rashLocal}
		chat.authorGadget = func(ctx context.Context, asked request) (bool, error) {
			handled, err := inside.sketchMachinery(ctx, here, options.provider, asked)
			if handled && err == nil && !completion.standaloneCloud {
				completion.choices = nil
				if choice, err := gadgetCatalogSelection(asked.words); err == nil {
					completion.choices = choice.choices
				}
			}
			return handled, err
		}
		read := inside.rashReader(here.Stdin, here.Stdout, completion)
		chat.prompts(ctx, read, chat.paint.rashPrompt(name))
		return nil
	}
	if chat.handle(ctx, asked) != nil {
		return interp.ExitStatus(statusFailed)
	}
	return nil
}

// pipedText is what was piped to the command, and nothing when its input
// is absent or a terminal.
func pipedText(in io.Reader) string {
	file, isFile := in.(*os.File)
	if in == nil || isFile && term.IsTerminal(int(file.Fd())) {
		return ""
	}
	raw, _ := io.ReadAll(in)
	return string(raw)
}

// openRash is a session for the checkout and one selected provider.
func (inside *shell) openRash(here interp.HandlerContext, provider rashProvider) (rashSession,
	string, error) {
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return rashSession{}, "", fmt.Errorf("rash: %w", err)
	}
	var model Modeller
	var target rashTarget
	if provider == rashMLX {
		target, model, err = configuredNativeAdapter(here.Stderr)
	} else {
		target, err = authorTarget(here.Dir, provider, settings)
		model = newModeller(target)
	}
	if err != nil {
		return rashSession{}, "", err
	}
	raw, err := readSchemaSource(inside.root)
	if err != nil {
		return rashSession{}, "", err
	}
	schema, err := compactSchema(raw)
	if err != nil {
		return rashSession{}, "", err
	}
	var grounding []authorSchemaFragment
	var lettering Modeller
	if !target.remote() && provider != rashMLX {
		grounding, err = authorSchemaGrounding(raw)
		if err != nil {
			return rashSession{}, "", err
		}
		small := target
		small.outputTokens = letteringRescueTokens
		lettering = newModeller(small)
	}
	renders := setting(renderHomeVariable, settings.Renders)
	if !filepath.IsAbs(renders) {
		return rashSession{}, "", fmt.Errorf("rash: set an absolute renders path with %s or the renders key", renderHomeVariable)
	}
	instruction := instructionFor(schema, manufacture.KindNames(),
		string(sets.ClayBall()))
	output, isFile := here.Stdout.(*os.File)
	var trace *[]sceneAuthorTurn
	if !target.remote() {
		trace = new([]sceneAuthorTurn)
	}
	return rashSession{model: model, letteringModel: lettering, target: target,
		readier: localReadier{directory: here.Dir},
		drawer:  queueDrawer{root: inside.root, settings: settings}, instruction: instruction,
		authorSchema: grounding, schemaSource: raw, trace: trace,
		renders: renders, out: here.Stdout, now: time.Now,
		paint:    inside.rashPainterFor(here.Stdin, here.Stdout),
		terminal: isFile && term.IsTerminal(int(output.Fd())),
		tmux:     os.Getenv("TMUX") != ""}, target.model, nil
}

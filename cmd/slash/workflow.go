package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/edits"
	"mvdan.cc/sh/v3/interp"
)

const (
	sketchCommand       = "sketch"
	sketchFromFlag      = "from"
	renderCommand       = "render"
	previewCommand      = "preview"
	refineCommand       = "refine"
	finalCommand        = "final"
	assessCommand       = "assess"
	testCommand         = "test"
	renderStatusCommand = "render-status"
	shellTestCommand    = "slash-test"
)

// workflow carries the shell's working directory and streams into the
// same Puzzlemouth verbs that run directly from a process command line.
type workflow struct {
	ctx       context.Context
	inside    *shell
	directory string
	stderr    io.Writer
}

// sketchPage documents the same options for both entry points.
const sketchPage = `# sketch

Use sketch [--from FILE] [--provider local|mlx|anthropic|openai] WORDS.
With --from, Slash uses an inline set to propose a complete candidate
and reports the structural changes. The original stays in place.
The default model is local. For a new scene, --provider mlx selects the
experimental native scene adapter configured in mlx-scene.
Selecting a hosted provider sends the request
and any source set or piped constructor stanza to that paid service.
Slash prints the accepted set's path and queues a preview when configured.
`

// refinePage is the help page for editing an authored set.
const refinePage = `# refine

Open a working copy with refine FILE. At the Rash prompt, describe one
change in your own words, such as “Halve the current exposure.” Enter
help, ?, or “What can I do here?” for examples and commands. The source
file stays in place.

Use refine FILE WORDS to take one turn and return. The --replay FILE
option uses recorded answers.
`

// declareWorkflow documents and registers the authoring verbs in one place.
func declareWorkflow(made *pzm.Tool, work workflow) {
	changes := verb.NewFacts(verb.WritesTo("the renders home"), verb.Changes,
		verb.ThisMachine, verb.NoOne, verb.Light)
	reads := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine,
		verb.NoOne, verb.Light)
	checks := verb.NewFacts(verb.WritesTree, verb.Changes, verb.ThisMachine,
		verb.NoOne, verb.Light)
	// The model, the render queue and the mlx lane are other processes;
	// slash waits on them, and its own process stays light.
	authors := verb.NewFacts(verb.WritesTo("the renders home and configured render queue"),
		verb.Changes, verb.Outside, verb.NoOne, verb.Delegated)
	session := verb.NewFacts(verb.WritesTo("the renders home and configured render queue"),
		verb.Changes, verb.Outside, verb.Prompt, verb.Delegated)
	made.Verb(rashCommand, verb.NoShort, "describe a picture and keep refining it in one local session",
		artistPage, "Example_rash", session, work.artist, pzm.Value("theme", verb.NoShort, themeHelp),
		pzm.Value(providerFlag, verb.NoShort, providerFlagHelp))
	made.Verb(sketchCommand, verb.NoShort, "save a checked set and queue its preview when configured",
		sketchPage, "Example_sketch", authors, work.sketch,
		pzm.Value(sketchFromFlag, verb.NoShort, "use an inline set as the source"),
		pzm.Value(providerFlag, verb.NoShort, providerFlagHelp))
	// preview's view is a slayer watch it starts and waits on, open until
	// the person watching quits it.
	console := verb.NewFacts(verb.WritesTo("the renderer cache when configured"),
		verb.Changes, verb.ThisMachine, verb.UntilEnded, verb.Delegated)
	made.Verb(previewCommand, verb.NoShort, "inspect a scene in sextants with keyboard orbit",
		previewPage, "Example_preview", console, work.preview,
		pzm.Value("camera", verb.NoShort, "camera to start from"),
		pzm.Value("renderer", verb.NoShort, "preview renderer, defaults to cpu"),
		pzm.Value("label", verb.NoShort, "caption below the console picture"),
		pzm.Value("emoji", verb.NoShort, "color emoji code point in hexadecimal"))
	declareDrawVerb(made, renderCommand, previewRender, work, changes)
	declareDrawVerb(made, finalCommand, finalRender, work, changes)
	made.Verb(refineCommand, verb.NoShort, "open FILE to describe edits, with help at the prompt",
		refinePage,
		"Example_refine", changes, work.refine,
		pzm.Value("replay", verb.NoShort, "recorded model answers"),
		pzm.Value("theme", verb.NoShort, themeHelp))
	made.Verb(assessCommand, verb.NoShort, "check a set or job with Slayer",
		"# assess\n\nUse `assess FILE` to check a scene and its render setup without drawing.\n",
		"Example_assess", reads, work.assess)
	made.Verb(testCommand, verb.NoShort, "run Slayer checks through Game",
		"# test\n\nUse `test` for Game check, or `test release` for the committed\ncandidate's ship-ready checks.\n",
		"Example_test", checks, work.test)
	made.Verb(renderStatusCommand, verb.NoShort, "check an Azazel render",
		"# render-status\n\nUse `render-status SEQUENCE` to check a submitted render and see its completed still path.\n",
		"Example_renderStatus", reads, work.renderStatus)
}

// declareDrawVerb gives the preview and final jobs the same options.
func declareDrawVerb(made *pzm.Tool, name verb.Name, mode renderMode,
	work workflow, facts verb.Facts) {
	help := verb.Help("submit a " + string(mode) + " draw through Azazel")
	page := "# " + string(name) + "\n\nUse `" + string(name) + " FILE` to submit a checked " + string(mode) +
		" draw. The receipt identifies the job and its planned output.\nUse `--wait` to follow it to a terminal state.\n"
	made.Verb(name, verb.NoShort, help, verb.Page(page), verb.Example("Example_"+string(name)), facts,
		func(call pzm.Call) error { return work.render(call, mode) },
		pzm.Switch("wait", verb.NoShort, "follow the render until it finishes"),
		pzm.Value(cpuWorkersFlag, verb.NoShort, "CPU workers for this render, 1 through 1024"))
}

// located finds the checkout for a one-shot command when Slash isn't open.
func (work workflow) located() (workflow, error) {
	if work.inside != nil {
		return work, nil
	}
	dir, err := files.Getwd()
	if err != nil {
		return work, err
	}
	root, err := locateCheckout(dir, os.Executable)
	if err != nil {
		return work, err
	}
	work.directory = dir
	work.inside = &shell{root: root, tools: realTools}
	return work, nil
}

// checkoutSlayer resolves the binary within the checkout before execution.
func checkoutSlayer(root string) (string, error) {
	binary := filepath.Join(root, "bin", slayerCommand)
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return "", fmt.Errorf("%s: %w", notBuilt, err)
	}
	if !withinCheckout(root, binary) {
		return "", fmt.Errorf("bin/slayer resolves outside the checkout")
	}
	info, err := files.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("bin/slayer is not an executable file")
	}
	return resolved, nil
}

// command runs an existing tool with the checkout's streams and context.
func (work workflow) command(call pzm.Call, directory, tool string, args ...string) error {
	cmd := exec.CommandContext(work.ctx, tool, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = directory, call.In(), call.Out(), work.stderr
	cmd.Env = rashChildEnvironment()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", filepath.Base(tool), args[0], err)
	}
	return nil
}

// assess delegates set and job assessment to the checkout's Slayer.
func (work workflow) assess(call pzm.Call) error {
	if len(call.Args()) != 1 {
		return fmt.Errorf("assess needs one set or job file")
	}
	work, err := work.located()
	if err != nil {
		return err
	}
	binary, err := checkoutSlayer(work.inside.root)
	if err != nil {
		return err
	}
	file := absolute(work.directory, call.Args()[0])
	original, err := workingSource(file)
	if err != nil {
		return err
	}
	args := []string{"assess", file}
	if original != file {
		args = append(args, "--source-path", original)
	}
	return work.command(call, work.directory, binary, args...)
}

// gameTestArgs maps the two scopes to existing Game checks.
func gameTestArgs(args []string) ([]string, error) {
	if len(args) == 0 {
		return []string{"check"}, nil
	}
	if len(args) == 1 && args[0] == "release" {
		return []string{"run", "ship-ready"}, nil
	}
	return nil, fmt.Errorf("usage: test [release]")
}

// test runs Game from the checkout root so it sees the release targets.
func (work workflow) test(call pzm.Call) error {
	args, err := gameTestArgs(call.Args())
	if err != nil {
		return err
	}
	if call.DryRun() {
		_, err = fmt.Fprintln(call.Out(), "game", strings.Join(args, " "))
		return err
	}
	work, err = work.located()
	if err != nil {
		return err
	}
	return work.command(call, work.inside.root, "game", args...)
}

// renderStatus reports one acknowledgement's current state.
func (work workflow) renderStatus(call pzm.Call) error {
	if len(call.Args()) != 1 {
		return fmt.Errorf("render-status needs one Azazel job number")
	}
	sequence, err := strconv.ParseUint(call.Args()[0], 10, 64)
	if err != nil || sequence == 0 {
		return fmt.Errorf("render-status needs a positive Azazel job number")
	}
	queue, err := readRenderQueue()
	if err != nil {
		return err
	}
	receipt, err := queue.status(work.ctx, sequence)
	if err != nil {
		return err
	}
	printRenderReceipt(call.Out(), work.screen(call.Out()), receipt)
	printRenderPictures(call.Out(), receipt)
	if receipt.State == "queued" {
		if err := queue.dispatchProblem(receipt); err != nil {
			fmt.Fprintln(call.Out(), err)
		}
	}
	return nil
}

// readRenderQueue reads the local settings shared by authoring verbs.
func readRenderQueue() (renderQueue, error) {
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return renderQueue{}, err
	}
	return renderQueueFrom(settings)
}

// screen returns the shell's role colours only for its own output.
func (work workflow) screen(out io.Writer) painter {
	if work.inside != nil {
		return work.inside.painterFor(out)
	}
	return painter{}
}

// printRenderReceipt says the durable job state and any queue explanation.
func printRenderReceipt(out io.Writer, look painter, receipt renderReceipt) {
	kind := roleStatus
	switch receipt.State {
	case "succeeded":
		kind = roleOk
	case "failed", "cancelled", "interrupted":
		kind = roleFailed
	}
	fmt.Fprintf(out, "Azazel job %d %s\n", receipt.Sequence, look.paint(kind, receipt.State))
	if details := strings.TrimSpace(receipt.Held + " " + receipt.Result.Reason); details != "" {
		fmt.Fprintln(out, details)
	}
}

// render submits a still preview or a final and prints its durable receipt.
func (work workflow) render(call pzm.Call, mode renderMode) error {
	if len(call.Args()) != 1 {
		return fmt.Errorf("%s needs one set or job file", mode)
	}
	workers := ""
	if call.Given(cpuWorkersFlag) {
		count, err := renderCPUWorkers(call.Value(cpuWorkersFlag))
		if err != nil {
			return err
		}
		workers = count
	}
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "Azazel", mode, call.Args()[0])
		return err
	}
	work, err := work.located()
	if err != nil {
		return err
	}
	draw, err := readRenderSource(absolute(work.directory, call.Args()[0]))
	if err != nil {
		return err
	}
	if workers != "" && draw.renderLane() == "gpu" {
		return fmt.Errorf("--cpu-workers applies to CPU renders")
	}
	queue, err := readRenderQueue()
	if err != nil {
		return err
	}
	folder, err := newRenderFolder(queue.renders, draw.job.Clock().Still(), string(mode))
	if err != nil {
		return err
	}
	target := filepath.Join(folder, string(mode)+".png")
	plan, err := draw.prepare(target, mode, renderSize{})
	if err != nil {
		return err
	}
	plan.cpuWorkers = workers
	receipt, err := queue.submit(work.ctx, work.inside.root, draw, plan, folder)
	if receipt.Sequence > 0 {
		work.printSubmission(call, receipt, plan.outputs)
	}
	if err != nil || !call.On("wait") {
		return err
	}
	return work.waitForRender(call, queue, receipt, plan.outputs)
}

// printSubmission shows where Azazel will place the requested outputs.
func (work workflow) printSubmission(call pzm.Call, receipt renderReceipt, outputs []string) {
	printRenderReceipt(call.Out(), work.screen(call.Out()), receipt)
	if receipt.State == "queued" && receipt.Pause != "" {
		fmt.Fprintln(call.Out(), pausedDispatch(receipt))
	}
	for _, path := range outputs {
		fmt.Fprintln(call.Out(), "Output", path)
	}
}

// waitForRender verifies that each requested output exists after success.
func (work workflow) waitForRender(call pzm.Call, queue renderQueue, receipt renderReceipt, outputs []string) error {
	result, err := queue.wait(work.ctx, receipt)
	if err != nil {
		return err
	}
	for _, output := range outputs {
		if _, err := os.Stat(output); err != nil {
			return fmt.Errorf("job %d in Azazel reported success but %s is unavailable: %w",
				result.Sequence, output, err)
		}
	}
	printRenderReceipt(call.Out(), work.screen(call.Out()), result)
	return nil
}

// newRenderFolder reserves a distinct destination for one Azazel request.
func newRenderFolder(renders string, still bool, tag string) (string, error) {
	if !filepath.IsAbs(renders) {
		return "", fmt.Errorf("set an absolute renders path with %s or the renders key", renderHomeVariable)
	}
	kind := "animations"
	if still {
		kind = stillsName
	}
	root := filepath.Join(renders, kind)
	if err := os.MkdirAll(root, folderMode); err != nil {
		return "", err
	}
	return os.MkdirTemp(root, time.Now().Format(dateLayout)+"-slash-"+tag+"-")
}

// sketch sends words or a constructor stanza to the existing model author.
func (work workflow) sketch(call pzm.Call) error {
	if len(call.Args()) == 0 {
		return fmt.Errorf("sketch needs words describing a scene")
	}
	provider, err := readAuthorProvider(call)
	if err != nil {
		return err
	}
	from := call.Value(sketchFromFlag)
	if call.Given(sketchFromFlag) && strings.TrimSpace(from) == "" {
		return fmt.Errorf("sketch --from needs a set file")
	}
	if call.DryRun() {
		return previewSketchRequest(call, provider, from)
	}
	work, err = work.located()
	if err != nil {
		return err
	}
	asked, err := parseRequest(call.Args(), pipedText(call.In()))
	if err != nil {
		return err
	}
	if from != "" {
		asked, err = withSketchSource(asked, absolute(work.directory, from), provider)
		if err != nil {
			return err
		}
	}
	here := work.handler(call)
	if handled, err := work.inside.sketchMachinery(work.ctx, here, provider, asked); handled {
		return err
	}
	chat, _, err := work.inside.openRash(here, provider)
	if err != nil {
		return err
	}
	chat.out = work.stderr
	return chat.sketch(work.ctx, asked, call.Out())
}

// previewSketchRequest describes the selected provider without contacting it.
func previewSketchRequest(call pzm.Call, provider rashProvider, from string) error {
	_, err := fmt.Fprintln(call.Out(), "Sketch", strings.Join(call.Args(), " "))
	if err == nil && from != "" {
		_, err = fmt.Fprintln(call.Out(), "Source set", from)
	}
	if err != nil || provider == rashLocal || provider == rashMLX {
		return err
	}
	_, err = fmt.Fprintf(call.Out(), "Would send %s to %s (paid, up to %d output tokens).\n",
		sketchRequestContent(from != ""), provider, cloudOutputTokens)
	return err
}

// refine opens the existing checked session on a copy of the source set.
func (work workflow) refine(call pzm.Call) error {
	if len(call.Args()) == 0 {
		return fmt.Errorf("refine needs a set file")
	}
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "Refine a copy of", call.Args()[0])
		return err
	}
	work, err := work.located()
	if err != nil {
		return err
	}
	work, err = work.refineTheme(call)
	if err != nil {
		return err
	}
	here := work.handler(call)
	options := &loopOptions{scene: call.Args()[0], replay: call.Value("replay"),
		words: strings.Join(call.Args()[1:], " ")}
	loop, err := work.inside.openLoop(work.ctx, here, options)
	if err != nil {
		return err
	}
	loop.rashWorkingSet("Working set", filepath.Join(loop.folder, edits.SceneFile))
	if options.words != "" {
		return loop.oneTurn(work.ctx, options.words)
	}
	read := work.inside.rashReader(call.In(), call.Out(), &rashCompleter{loop: loop})
	loop.prompts(work.ctx, read)
	return nil
}

// refineTheme inherits a live shell's choice or uses the normal selector.
func (work workflow) refineTheme(call pzm.Call) (workflow, error) {
	if work.inside.out != nil && !call.Given("theme") {
		return work, nil
	}
	theme, err := namedTheme(call.Value("theme"))
	if err != nil {
		return work, err
	}
	inside := *work.inside
	inside.out, inside.paint = call.Out(), painter{}
	if in, live := terminalOf(call.In(), call.Out()); live {
		inside.paint, _ = theme.terminalPainter(call.Out(), func() ground {
			return groundOfTerminal(in, call.Out())
		})
	}
	work.inside = &inside
	return work, nil
}

// handler supplies the same streams as the shell passes to rash.
func (work workflow) handler(call pzm.Call) interp.HandlerContext {
	return interp.HandlerContext{Dir: work.directory, Stdin: call.In(),
		Stdout: call.Out(), Stderr: work.stderr}
}

// isGameTest reserves the workflow forms of test and leaves ordinary
// shell expressions to the interpreter.
func isGameTest(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "release", "--help", "--dry-run":
		return true
	}
	return false
}

// runWorkflow runs a shell command through the same declarations as
// direct Slash invocations, including help, argument parsing and dry run.
func (inside *shell) runWorkflow(ctx context.Context,
	here interp.HandlerContext, args []string) error {
	// A live shell can enter virtual views. A direct artist session uses
	// the caller's real directory for relative set and sidecar paths.
	if inside.runner != nil && !withinCheckout(inside.root, here.Dir) {
		return fail(here, args[0]+" runs only outside a view")
	}
	if here.Stdin == nil {
		here.Stdin = strings.NewReader("")
	}
	work := workflow{ctx: ctx, inside: inside, directory: here.Dir, stderr: here.Stderr}
	code := toolFor(work).RunWith(args, here.Stdin, here.Stdout, here.Stderr)
	if code != 0 {
		return interp.ExitStatus(code)
	}
	return nil
}

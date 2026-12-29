package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/reeflective/readline"
	"github.com/slayer-engine/slash/cmd/slash/incoming"
	"golang.org/x/term"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// continuePrompt is what a command that is not finished is asked to go on
// with.
const continuePrompt = "> "

// shell is one open slash: an interpreter held to the checkout at root,
// and where it says what it has to say. views are the places off disk it
// can stand in, and saved is where it stood when it went into one.
type shell struct {
	root   string
	runner *interp.Runner
	out    io.Writer
	paint  painter
	views  []view
	saved  string
	watch  *incoming.Watcher
	// interactive identifies the live prompt where Slash offers its own help.
	interactive bool
	// read is how the shell asks for a line; rash's prompt uses it.
	read           reader
	terminalEditor *readline.Shell
	// tools makes what a configured checkpoint's command is run and
	// verified with; tests give mocks.
	tools loopTools
	// manufactory finds the manufactory module the checkout requires.
	manufactory *manufactoryLookup
	// git answers the questions startup asks of the checkout's remotes.
	git incoming.Git
	// mcpPreferred is the address the MCP server tries first when none is
	// given; empty means defaultMCPListen.
	mcpPreferred string
	// startupBudget is how long startup waits on git.
	startupBudget time.Duration
	// nativeModelCall lets local service fixtures supply their own admission.
	nativeModelCall nativeRequestCall
	// drawer draws the sets a rash saves; nil means the render queue.
	// Tests give a mock.
	drawer Drawer
}

// reader asks for one line under a prompt. It gives io.EOF when there are
// no more.
type reader func(prompt string) (string, error)

// shellTools is the tools a shell opens with. It is the real ones; tests
// that run slash from the outside replace it.
var shellTools loopTools = realTools

// open is a shell at start, inside the checkout at root. Its commands are
// slash's own, then charm.land/turtle's coreutils run in this process,
// then whatever is on PATH. stdin is what commands read, nil for none.
func open(root, start string, stdin io.Reader, out io.Writer, options ...interp.RunnerOption) (*shell, error) {
	inside := &shell{root: root, out: out, tools: shellTools,
		git: incoming.NewExec(root), startupBudget: startupBudget}
	inside.manufactory = newManufactoryLookup(root, &inside.tools)
	inside.views = []view{newTaxaView(root, inside.manufactory)}
	defaults := []interp.RunnerOption{interp.Dir(start),
		interp.StdIO(stdin, out, os.Stderr),
		interp.StatHandler(inside.stat),
		interp.AccessHandler(inside.access),
		interp.ReadDirHandler2(inside.readDir),
		interp.CallHandler(inside.guard),
		interp.ExecHandlers(inside.commands, turtleCommands, inside.commands,
			inside.diskOnly)}
	runner, err := interp.New(append(defaults, options...)...)
	inside.runner = runner
	return inside, err
}

// keep runs the shell the call asks for in the checkout at root, from
// start. At a terminal it reads lines with editing and history; anywhere
// else it reads a script, echoing each prompt and line.
func keep(call pzm.Call, root, start string, theme shellTheme) error {
	window, err := windowSetting()
	if err != nil {
		return err
	}
	file, typed := terminalOf(call.In(), call.Out())
	typed = typed && file == os.Stdin // the editor reads standard input
	var stdin io.Reader
	read := scripted(call.In(), call.Out())
	if typed {
		stdin = file
	}
	inside, err := open(root, start, stdin, call.Out())
	if err != nil {
		return err
	}
	if call.DryRun() {
		inside.preview()
		return nil
	}
	if typed {
		inside.interactive = true
		inside.paint, _ = theme.terminalPainter(call.Out(), func() ground {
			return groundOfTerminal(file, call.Out())
		})
		inside.terminalEditor = inside.editor()
		read = readlineReader(inside.terminalEditor)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if inside.interactive {
		inside.startup(ctx)
		closeMCP, err := inside.openMCP(ctx, call.Value("mcp-listen"))
		if err != nil {
			inside.status("MCP unavailable  " + safeRashText(err.Error(), false))
		} else {
			defer closeMCP()
		}
	}
	inside.watchRemotes(ctx, window)
	inside.loop(ctx, read)
	return nil
}

// terminalOf is the input as a file, and whether it and the output are
// both terminals.
func terminalOf(in io.Reader, out io.Writer) (*os.File, bool) {
	input, inFile := in.(*os.File)
	output, outFile := out.(*os.File)
	typed := inFile && outFile && term.IsTerminal(int(input.Fd())) &&
		term.IsTerminal(int(output.Fd()))
	return input, typed
}

// scripted reads lines from in, and says each prompt and the line it got,
// so the output is a transcript of the session.
func scripted(in io.Reader, out io.Writer) reader {
	lines := bufio.NewScanner(in)
	return func(prompt string) (string, error) {
		if !lines.Scan() {
			return "", io.EOF
		}
		fmt.Fprintln(out, prompt+lines.Text())
		return lines.Text(), nil
	}
}

// preview says what slash would open with, and runs nothing.
func (inside *shell) preview() {
	inside.say(inside.noticeOf(inside.runner.Dir))
	fmt.Fprintln(inside.out, strings.TrimRight(inside.prompt(), " "))
}

// loop says the notice for where the shell starts, then reads and runs
// commands until the input ends or the shell exits.
func (inside *shell) loop(ctx context.Context, read reader) {
	inside.read = read
	inside.say(inside.noticeOf(inside.runner.Dir))
	if inside.interactive {
		inside.status("Type help for Slash commands. Tab completes; Ctrl-R searches this session's history.")
	}
	for !inside.runner.Exited() {
		inside.announce()
		text, err := inside.command(read)
		if err != nil {
			return
		}
		line := strings.TrimSpace(text)
		if line == "" {
			continue
		}
		if inside.interactive && (line == "help" || line == "?") {
			inside.workflowHelp()
			continue
		}
		inside.execute(ctx, text)
	}
}

// workflowHelp gives the commands an artist can use from this prompt.
func (inside *shell) workflowHelp() {
	fmt.Fprintln(inside.out, inside.paint.line(rolePlace, "Make a scene in Slash"))
	inside.say(`  sketch a small clay ball under soft light
    Save a checked set and queue a preview when configured.
  refine FILE
    Describe a change in your own words. Type help at the Rash prompt.
  preview FILE   See the scene in your terminal. W A S D orbit it.
  render FILE    Queue a preview.
  render-status JOB    Check a queued render and find the result.
  code                 Inspect packages, coverage, tests and mutations.
  final FILE     Queue a render at the set's authored quality.

Browse constructors with taxa search TERM, or enter taxa.
Use help slash for this guide anywhere.
Use help cd for help with shell commands.`)
}

// prompt is "slash (name branch) > ": the name is slayer at the root and
// the directory's own name below it. After the branch it may say how far
// behind the upstream is and how many remote branches merge cleanly. The
// place, branch, counts and marker are each in their role; the rest is in
// the terminal's own ink.
func (inside *shell) prompt() string {
	name := filepath.Base(inside.runner.Dir)
	if inside.runner.Dir == inside.root {
		name = rootName
	}
	if shown, below, found := inside.viewAt(inside.runner.Dir); found {
		name = path.Join(shown.title(), below)
	}
	look := inside.paint
	text := "slash (" + look.paint(rolePlace, name) + " " +
		look.paint(roleBranch, branch(inside.root)) +
		look.paint(roleCounts, inside.remoteNote()) + ") " +
		look.paint(roleMarker, ">") + " "
	return look.plain(text)
}

// say writes text and a newline, in the terminal's own ink. Nothing at
// all is not written.
func (inside *shell) say(text string) {
	if text != "" {
		fmt.Fprintln(inside.out, inside.paint.plain(text))
	}
}

// status writes a line slash says of itself, in the status role.
func (inside *shell) status(text string) {
	fmt.Fprintln(inside.out, inside.paint.line(roleStatus, text))
}

// command reads one command, going on to further lines while the shell
// says it is not finished.
func (inside *shell) command(read reader) (string, error) {
	text, err := read(inside.prompt())
	for err == nil && unfinished(text) {
		var more string
		more, err = read(inside.paint.plain(continuePrompt))
		text += "\n" + more
	}
	return text, err
}

// unfinished is whether text is the start of a command that goes on.
func unfinished(text string) bool {
	_, err := syntax.NewParser().Parse(strings.NewReader(text), "")
	return syntax.IsIncomplete(err)
}

// execute runs one command line. When it moved the shell to another
// directory it says that directory's notice.
func (inside *shell) execute(parent context.Context, text string) {
	file, err := syntax.NewParser().Parse(strings.NewReader(text), "")
	if err != nil {
		fmt.Fprintln(inside.refusalsTo(os.Stderr), "slash:", err)
		return
	}
	before := inside.runner.Dir
	ctx, stop := signal.NotifyContext(parent, os.Interrupt)
	err = inside.runner.Run(ctx, file)
	stop()
	var status interp.ExitStatus
	if err != nil && !errors.As(err, &status) {
		fmt.Fprintln(inside.refusalsTo(os.Stderr), "slash:", err)
	}
	if inside.runner.Dir != before {
		inside.say(inside.noticeOf(inside.runner.Dir))
	}
}

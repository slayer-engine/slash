// Command slash is a small shell for walking a slayer checkout.
//
//	slash [shell] [--dry-run] [--theme NAME]
//	slash colours [--theme NAME]
//
// slash colours prints a sample of each colour the shell highlights with,
// in the theme in force, and exits.
//
// Bare slash at a terminal is slash shell. It opens at the checkout root,
// found by walking up to the directory that holds slayer's go.mod, and
// will not cd above it. Its prompt says where it is and on what branch:
//
//	slash (manufacture rc-v0.1.10) >
//
// On entering a directory it prints the What it is paragraph of that
// directory's PACKAGE.md above the prompt. A directory with Go files and
// no PACKAGE.md says so, so a gap in the docs shows. Beside the shell's
// own commands (ls, cat, grep, head and the rest, run in this process by
// charm.land/turtle) it has:
//
//	what [PATH]       the whole PACKAGE.md of here, or of PATH
//	which-model TERM  the manufactory packages and kinds TERM names
//	which-set TERM    the named scenes, set files and smokes TERM names
//	slayer ARGS...    the checkout's own bin/slayer, from the root
//	pre-flight ARGS... the checkout's Slayer pre-flight verb
//	taxa              enter the taxon view: cd and ls over the manufactory's
//	                  taxa and constructors, ls -l for parameters, ./NAME
//	                  --help, ./NAME --seed N --param value for what a set
//	                  would say to place it; cd .. from its top leaves it
//	taxa NAME ARGS... the same what-if from anywhere, writing only a set
//	                  (and its sketch as comments) to stdout
//	incoming        the upstream, rc-* and recent (incoming-days, default
//	                  7) remote branches HEAD lacks, and whether each
//	                  merges cleanly
//	incoming --all    every remote branch HEAD lacks
//	incoming BRANCH   one branch: its commits and conflicted files
//
// Every few minutes slash runs git fetch in the background and adds to
// the prompt "N behind" (commits the upstream has that HEAD lacks) and
// "M clean to merge", or "stale" when the last fetch failed. It never
// pulls or merges.
//
// Slash shows only what slayer says about itself: PACKAGE.md files, the
// manufactory's kind names, the named scenes, the set files and the
// smokes. It carries no list of its own. When its input is not a terminal
// it prints each prompt and the line it read, so a script leaves a
// transcript that reads as a session.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// build, built, who and sessions are set by the linker; they say which
// build this is.
var build, built, who, sessions string

var exitProcess = os.Exit

// main runs slash's tool on the command line and exits with its status.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	work := workflow{ctx: ctx, stderr: os.Stderr}
	exitProcess(toolFor(work).Run(os.Args[1:], os.Stdout, os.Stderr))
}

// shellPage is the shell verb's page.
const shellPage = `# shell

Opens Slash in the current Slayer checkout, or in the checkout
containing the binary if started somewhere else. SLAYER_CHECKOUT can
point to the absolute path of a local road or dist checkout. The prompt
names the directory and the branch. Interactive startup shows the
checkout, Git remotes, incoming fetch status and the local MCP endpoint.
Use --mcp-listen HOST:PORT to choose a loopback address, or
--mcp-listen off to disable MCP for this session. On
entering a directory it prints that package's PACKAGE.md paragraph, or says there is none.

At the live prompt, type help or ? for the scene workflow. Use help cd
or help followed by a shell command for the shell's own help.

The commands are the usual ones, run in this process, and what,
which-model, which-set, slayer, pre-flight, incoming and taxa. taxa enters
the taxon view, where cd and ls walk the manufactory's taxa and
constructors, ls -l shows each constructor's parameters, ./NAME --help says
what one takes, and ./NAME --seed N --param value prints the set that would
place it and a sketch of what it makes, drawing nothing. For a small
example draw, run slayer test-slay from the shell.

When the branch has an upstream, Slash runs git fetch in the background
every five minutes. The prompt then says "N behind" when the branch's upstream has commits HEAD lacks, "M clean
to merge" for remote branches that would merge into HEAD without conflict,
and "stale" when the last fetch failed or timed out. A remote branch that
is new since the last check is announced once. incoming lists the upstream,
rc-* branches and branches whose tip moved in the last incoming-days days
(default 7, a key in slayer's settings file), not merged into HEAD, with
commits ahead and "merges cleanly" or "conflicts". It ends by saying how
many it left out; incoming --all shows them, and
incoming BRANCH shows one with its commits and conflicted files. Nothing
is pulled, merged or checked out. Several new remote branches are
announced as one line; incoming --all lists them.

At a terminal of 256 colours or more, with NO_COLOR unset, the shell
highlights by role, in the foreground only: the prompt's place, branch,
counts and marker, slash's own status lines and refusals, the folders and
items of ls in a view, and the verdicts of a rash turn. Package notes and
command output stay in the terminal's own ink. slash asks the terminal
once at start-up whether its ground is dark or light; with no answer it
takes dark. --theme chooses roles (the default), plain (no colour),
charmtone-dark or charmtone-light, which paint one ink on one ground. slash
colours prints a sample of each role. Tab completes the first word from
slash's commands and turtle's programs, later words as paths inside the
checkout, and in a view its folders, items and a constructor's --parameters.
--dry-run prints the first notice and prompt and runs nothing.

rash turns words into a slayer set. Piped, it takes a stanza to build the
scene around and leaves it unchanged:

    taxa orca --pose spyhop | rash off svalbard at dawn
    rash "$(taxa orca --pose spyhop)"
    rash a submarine on an arctic sea under a full moon, at 8 knots

Bare, rash opens a prompt (rash (MODEL)> ); an empty line or exit leaves.
A model writes the set and Slayer's reader checks it. Rash saves the set
under SLAYER_RENDERS and submits a small preview to Azazel. The receipt
gives the preview's planned path. Rash reports any details the set
could not express.

To work on a set you already have, run refine FILE. Describe a change
at the Rash prompt, or type help for examples and session commands.

Rash uses a configured local Crush model when available. Otherwise it
uses qwen3.5:4b on loopback Ollama. Set rash-local-model MODEL and
optionally rash-local-endpoint URL for standalone use, or use
rash-local-model PROVIDER MODEL to select a Crush provider.

For a paid remote turn, choose it with rash --provider anthropic WORDS
or rash --provider openai WORDS. The turn sends the request and any
given stanza to that service. Set rash-anthropic-model or
rash-openai-model and export the provider's API key first. See
doc/rash-render-assistant.md for configuration.
`

// themeHelp is the help of the --theme flag of both verbs that take it.
const themeHelp = "theme: roles (default), plain, charmtone-dark or " +
	"charmtone-light"

// tool is slash's tool: the shell verb, run bare at a terminal.
func tool() *pzm.Tool {
	return toolFor(workflow{ctx: context.Background(), stderr: os.Stderr})
}

// toolFor attaches the authoring verbs to a specific shell or process.
func toolFor(work workflow) *pzm.Tool {
	made := pzm.New("slash", "walk a slayer checkout and read what it "+
		"says of itself", pzm.Build(build), pzm.Built(built),
		pzm.Who(who), pzm.Sessions(sessions))
	facts := verb.NewFacts(verb.WritesTree, verb.Changes, verb.ThisMachine,
		verb.Prompt, verb.Light)
	made.Verb("shell", verb.NoShort, "open a shell at the checkout root "+
		"that says what each package is", shellPage, "Example_shell",
		facts, walk, pzm.Value("theme", verb.NoShort, themeHelp),
		pzm.Value("mcp-listen", verb.NoShort, "MCP loopback address or off"))
	reads := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.NoOne, verb.Light)
	made.Verb("colours", verb.NoShort, "print a sample of each role's "+
		"colour in the theme in force", coloursPage, "Example_colours",
		reads, showColours, pzm.Value("theme", verb.NoShort, themeHelp),
		pzm.Switch("profile", verb.NoShort, "include the current libreadme reference"))
	declareWorkflow(made, work)
	declareCode(made, work)
	declareTaxaMCP(made, work)
	declareScript(made, work)
	if os.Getenv(nativeLeaseEnvironment) == "1" {
		made.Verb(nativeLeaseArgument, verb.NoShort, "hold the local model's Game lane",
			"Wait for the calling Slash process to close its input.", "Example_nativeLease", reads,
			func(call pzm.Call) error {
				if len(call.Args()) != 0 {
					return fmt.Errorf("the native lease takes no arguments")
				}
				if call.DryRun() {
					return nil
				}
				return holdNativeLease(call.In(), call.Out())
			})
	}
	made.Bare("shell")
	return made
}

// walk is the shell verb: it finds the checkout and runs the shell in it.
func walk(call pzm.Call) error {
	return walkFrom(call, os.Getwd)
}

// walkFrom is walk with the working directory lookup given, for testing.
func walkFrom(call pzm.Call, directory func() (string, error)) error {
	if len(call.Args()) != nothing {
		return fmt.Errorf("slash: shell takes no arguments")
	}
	start, err := directory()
	if err != nil {
		return err
	}
	root, err := locateCheckout(start, os.Executable)
	if err != nil {
		return err
	}
	theme, err := namedTheme(call.Value("theme"))
	if err != nil {
		return err
	}
	if !withinCheckout(root, start) {
		start = root
	}
	return keep(call, root, start, theme)
}

// nothing is a count of none.
const nothing = 0

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/scene/named"
	"github.com/slayer-engine/slayer/scene/smoke"
	"mvdan.cc/sh/v3/interp"
)

// The exit numbers slash's own commands give.
const (
	statusFailed   = 1   // defined: a command of slash's failed
	statusNotFound = 127 // defined: the shell's number for a missing program
)

// The names of slash's own commands, and the one a refused cd becomes.
const (
	whatCommand      = "what"
	modelCommand     = "which-model"
	setCommand       = "which-set"
	slayerCommand    = "slayer"
	preflightCommand = "pre-flight"
	refusedCommand   = "slash-refused"
	changeDirectory  = "cd"
)

// slashCommands are the names slash gives its own meaning: cd, held to the
// checkout by guard, and the commands that commands runs itself. Tab
// completion offers them, with turtle's programs, as a line's first word.
var slashCommands = []string{changeDirectory, whatCommand, modelCommand,
	setCommand, slayerCommand, preflightCommand, incomingCommand, rashCommand,
	sketchCommand, renderCommand, refineCommand, finalCommand, assessCommand,
	testCommand, renderStatusCommand, previewCommand, codeCommand, scriptCommand, "help"}

// notBuilt is what slash says when the checkout has no bin/slayer.
const notBuilt = "# bin/slayer is not built; game build slayer"

// guard holds cd to the checkout. It runs before every simple command and
// gives back the arguments to run in their place: for a bare cd, a cd to
// the top of the view the shell is in, or to the root outside one; a cd
// to the absolute place otherwise; or the refusal for a
// place above the root. The word that enters a view is a cd to its top,
// and a cd above a view's top goes back to where the view was entered.
func (inside *shell) guard(ctx context.Context, args []string) ([]string,
	error) {
	here := interp.HandlerCtx(ctx)
	if len(args) >= 2 && args[0] == "help" && args[1] == "slash" {
		return append([]string{slashHelpCommand}, args[2:]...), nil
	}
	if args[0] == testCommand && isGameTest(args[1:]) {
		return append([]string{shellTestCommand}, args[1:]...), nil
	}
	if shown := inside.viewNamed(args[0]); shown != nil && len(args) == 1 {
		return inside.enter(here, shown), nil
	}
	if args[0] != changeDirectory || len(args) > 2 {
		return args, nil
	}
	target := inside.root
	if shown, _, inView := inside.viewAt(here.Dir); inView {
		target = mount(shown)
	}
	if len(args) == 2 {
		target = args[1]
		if target == "-" {
			target = here.Env.Get("OLDPWD").String()
		}
		target = absolute(here.Dir, target)
	}
	if inside.leaving(here.Dir, target) {
		return []string{changeDirectory, inside.saved}, nil
	}
	if _, _, found := inside.viewAt(target); found {
		return []string{changeDirectory, target}, nil
	}
	if !withinCheckout(inside.root, target) {
		return []string{refusedCommand, target}, nil
	}
	return []string{changeDirectory, target}, nil
}

// absolute is path made absolute from dir and cleaned.
func absolute(dir, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
}

// handlerFunc is the interpreter's way of running a command by its name.
type handlerFunc = interp.ExecHandlerFunc

// diskOnly is the last exec middleware: what reaches it is a program from
// disk. A view has no folder on disk to run it in, and the interpreter
// would end the shell trying, so in a view it is refused and the shell
// carries on.
func (inside *shell) diskOnly(next handlerFunc) handlerFunc {
	return func(ctx context.Context, args []string) error {
		here := interp.HandlerCtx(ctx)
		if _, _, found := inside.viewAt(here.Dir); found {
			return fail(here, args[0]+" runs only outside a view; "+
				"cd out of it to use it")
		}
		return next(ctx, args)
	}
}

// commands is the exec middleware that runs slash's own commands and
// hands every other name on.
func (inside *shell) commands(next handlerFunc) handlerFunc {
	return func(ctx context.Context, args []string) error {
		here := interp.HandlerCtx(ctx)
		here.Stderr = inside.refusalsTo(here.Stderr)
		if shown := inside.viewNamed(args[0]); shown != nil && len(args) > 1 {
			if taxa, isTaxa := shown.(*taxaView); isTaxa {
				return inside.taxaOnce(here, taxa, args)
			}
			return inside.viewOnce(here, shown, args)
		}
		if shown, at, found := inside.viewAt(here.Dir); found {
			if args[0] == listCommand {
				return inside.viewList(ctx, here, shown, args[1:])
			}
			if strings.HasPrefix(args[0], itemPrefix) {
				return inside.viewRun(here, shown, at, args)
			}
		}
		switch args[0] {
		case slashHelpCommand:
			return inside.slashHelp(here, args[1:])
		case whatCommand:
			return inside.what(here, args[1:])
		case modelCommand:
			return inside.whichModel(here, args[1:])
		case setCommand:
			return inside.whichSet(here, args[1:])
		case slayerCommand:
			return inside.slayer(ctx, here, args[1:])
		case preflightCommand:
			return inside.slayer(ctx, here, args)
		case incomingCommand:
			return inside.incomingReport(ctx, here, args[1:])
		case rashCommand:
			return inside.rash(ctx, here, args[1:])
		case shellTestCommand:
			args = append([]string{testCommand}, args[1:]...)
			return inside.runWorkflow(ctx, here, args)
		case sketchCommand, renderCommand, refineCommand, finalCommand,
			assessCommand, renderStatusCommand, previewCommand, codeCommand, scriptCommand:
			return inside.runWorkflow(ctx, here, args)
		case refusedCommand:
			return fail(here, "will not go above the checkout root, "+
				inside.root)
		}
		return next(ctx, args)
	}
}

// fail says why a command of slash's failed, on its stderr, and gives
// the exit number a shell sees.
func fail(here interp.HandlerContext, why string) error {
	fmt.Fprintln(here.Stderr, "slash:", why)
	return interp.ExitStatus(statusFailed)
}

// what prints the whole PACKAGE.md of the shell's directory, or of the
// one named.
func (inside *shell) what(here interp.HandlerContext,
	args []string) error {
	dir := here.Dir
	if len(args) > 1 {
		return fail(here, "usage: what [path]")
	}
	if len(args) == 1 {
		dir = absolute(here.Dir, args[0])
	}
	if !withinCheckout(inside.root, dir) {
		return fail(here, "will not look above the checkout root, "+
			inside.root)
	}
	raw, err := readPackage(inside.root, dir)
	if err != nil {
		return fail(here, "no PACKAGE.md in "+dir)
	}
	fmt.Fprint(here.Stdout, string(raw))
	return nil
}

// whichModel prints what the manufactory says of a term.
func (inside *shell) whichModel(here interp.HandlerContext,
	args []string) error {
	if len(args) != 1 {
		return fail(here, "usage: which-model TERM")
	}
	dir, err := inside.manufactory.where()
	if err != nil {
		return fail(here, err.Error())
	}
	found, err := models(dir, args[0], manufacture.KindNames())
	if err != nil {
		return fail(here, err.Error())
	}
	none := fmt.Sprintf("nothing in the manufactory says %q", args[0])
	fmt.Fprint(here.Stdout, render(found, none))
	return nil
}

// whichSet prints what the scenes say of a term.
func (inside *shell) whichSet(here interp.HandlerContext,
	args []string) error {
	if len(args) != 1 {
		return fail(here, "usage: which-set TERM")
	}
	found, err := scenes(inside.root, args[0], named.All(), smoke.All())
	if err != nil {
		return fail(here, err.Error())
	}
	none := fmt.Sprintf("nothing in the scenes says %q", args[0])
	fmt.Fprint(here.Stdout, render(found, none))
	return nil
}

// slayer runs the checkout's own bin/slayer, found from the root and not
// from PATH, in the shell's directory with the shell's environment and
// streams. Its exit number is the shell's.
func (inside *shell) slayer(ctx context.Context, here interp.HandlerContext,
	args []string) error {
	if !withinCheckout(inside.root, here.Dir) {
		return fail(here, "will not run Slayer above the checkout root, "+inside.root)
	}
	binary := filepath.Join(inside.root, "bin", slayerCommand)
	if !withinCheckout(inside.root, binary) {
		return fail(here, "bin/slayer resolves outside the checkout")
	}
	if info, err := os.Stat(binary); err != nil || info.IsDir() {
		fmt.Fprintln(here.Stdout, notBuilt)
		return interp.ExitStatus(statusNotFound)
	}
	return interp.DefaultExecHandler(0)(ctx, append([]string{binary}, args...))
}

// directoryAccess is also used by the interpreter's indirect cd and
// directory stack operations. File access keeps the interpreter's rules.
func (inside *shell) directoryAccess(ctx context.Context, path string, mode interp.AccessMode) error {
	if mode&interp.AccessExec != 0 && !withinCheckout(inside.root, path) {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return os.ErrPermission
		}
	}
	return interp.DefaultAccessHandler()(ctx, path, mode)
}

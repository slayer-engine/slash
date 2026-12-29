package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/slayer-engine/slash/rash/edits"
	"mvdan.cc/sh/v3/interp"
)

const artistPage = `# rash

Open the local render conversation with slash rash. Describe the scene you want, compare its preview, and continue editing it at the same prompt. Type help for commands, render it for a final, or exit to leave. An optional brief after rash starts the first sketch immediately.

Use --provider mlx to run one downloaded Qwen3.5-4B scene-authoring adapter
on each new brief. Put runtime, base and pack in mlx-scene beside your Slayer
config. The model card gives the compatible base revision and runtime.
`

// artist opens a local session with a blank canvas. It can find the checkout
// through a symlink to its built binary, including from an artist's home directory.
func (work workflow) artist(call pzm.Call) error {
	provider, err := readAuthorProvider(call)
	if err != nil {
		return err
	}
	if call.DryRun() {
		if provider != rashLocal {
			return previewSketchRequest(call, provider, "")
		}
		_, err := fmt.Fprintln(call.Out(), "Open a local Rash render session.")
		return err
	}
	if provider == rashLocal {
		if handled, err := takeToolCommand(work.ctx, call.Out(), strings.Join(call.Args(), " ")); handled {
			return err
		}
	}
	work, err = work.located()
	if err != nil {
		return err
	}
	work, err = work.refineTheme(call)
	if err != nil {
		return err
	}
	if provider != rashLocal {
		return work.inside.authorRash(work.ctx, work.handler(call), authorOptions{provider: provider, words: call.Args()})
	}
	return work.inside.artistSession(work.ctx, work.handler(call), strings.Join(call.Args(), " "))
}

// artistSession starts the interactive authoring session for the selected scene.
func (inside *shell) artistSession(ctx context.Context, here interp.HandlerContext, first string) error {
	look := inside.rashPainterFor(here.Stdin, here.Stdout)
	completion := &rashCompleter{}
	read := inside.rashReader(here.Stdin, here.Stdout, completion)
	help := func() {
		fmt.Fprintln(here.Stdout, look.rashHints("Describe your picture. Once it opens, keep talking to change it, or type “render it” for the final.", roleCount))
		fmt.Fprintln(here.Stdout, look.rashHints("Type “gadget catalog” to browse machinery, “help” for guidance, or “exit” to leave.", roleCount))
		fmt.Fprintln(here.Stdout, look.rashHints(rashToolsHelp, roleCount))
	}
	live := artistTerminal.Live(here.Stdin, here.Stdout)
	if live && first == "" {
		help()
		fmt.Fprintln(here.Stdout, rashTabHint(look))
	}
	for {
		text := first
		first = ""
		if text == "" {
			line, err := read(look.rashPrompt("local"))
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			text = strings.TrimSpace(line)
		}
		if text == exitWord || text == "" && !live {
			return nil
		}
		if text == "" {
			continue
		}
		if handled, err := takeToolCommand(ctx, here.Stdout, text); handled {
			if err != nil && !live {
				return err
			}
			if err != nil {
				fmt.Fprintln(here.Stdout, look.rashSpan(roleError, safeToolText(err.Error(), true)))
			}
			continue
		}
		if wantsRefineHelp(text) {
			help()
			continue
		}
		if subject, asked := newSketchSubject(text); asked {
			if subject == "" {
				fmt.Fprintln(here.Stdout, "Describe your new scene.")
				continue
			}
			text = subject
		}
		if !requestedMachineStudy(text) {
			choice, err := gadgetCatalogSelection(text)
			if err != nil {
				return err
			}
			_, power := authoredPowerSubject(text)
			if choice.claimed && choice.chosen.ID == "" && !power {
				showGadgetSelection(here.Stdout, look, choice)
				completion.choices = choice.choices
				continue
			}
		}
		loop, err := inside.newArtistSketch(ctx, here, text)
		if err != nil {
			if !live {
				return err
			}
			fmt.Fprintln(here.Stdout, look.rashSpan(roleError, err.Error()))
			continue
		}
		loop.rashWorkingSet("Working set", filepath.Join(loop.folder, edits.SceneFile))
		completion.loop = loop
		loop.prompts(ctx, read)
		return nil
	}
}

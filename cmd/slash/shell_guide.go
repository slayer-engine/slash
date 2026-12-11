package main

import (
	"fmt"

	"mvdan.cc/sh/v3/interp"
)

const slashHelpCommand = "slash-workflow-help"

// slashHelp prints the workflow and terminal shortcuts.
func (inside *shell) slashHelp(here interp.HandlerContext, args []string) error {
	if len(args) != 0 {
		return fail(here, "usage: help slash")
	}
	guide := *inside
	guide.out, guide.paint = here.Stdout, inside.painterFor(here.Stdout)
	guide.workflowHelp()
	_, err := fmt.Fprintln(here.Stdout, "Tab completes commands and paths. Ctrl-R searches history. Ctrl-D at an empty prompt exits.")
	return err
}

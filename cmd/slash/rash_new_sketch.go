package main

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/slayer-engine/slash/rash/edits"
	"mvdan.cc/sh/v3/interp"
)

// newSketchSubject extracts the subject of a supported new-sketch request.
func newSketchSubject(line string) (string, bool) {
	words := strings.Join(strings.Fields(line), " ")
	lower := strings.ToLower(words)
	if lower == "new sketch" {
		return "", true
	}
	for _, prefix := range []string{"new sketch ", "start a new sketch of ", "start a new scene with ", "start a new scene of "} {
		if strings.HasPrefix(lower, prefix) {
			return words[len(prefix):], true
		}
	}
	return "", false
}

// startNewSketch switches work after a sketch produces a scene. A catalogue
// or a question leaves the current working set and its history available.
func (loop *rashLoop) startNewSketch(ctx context.Context, line string) bool {
	words, asked := newSketchSubject(line)
	if !asked || loop.startSketch == nil {
		return false
	}
	if loop.pending != nil {
		loop.rashMessage(roleStatus, "A sketch is awaiting review. Type accept or discard before starting another scene.")
		return true
	}
	if words == "" {
		loop.awaitSketchSubject = true
		fmt.Fprintln(loop.out, loop.paint.rashHints("What would you like to sketch? Describe a subject, or type 'cancel'.", roleCount))
		return true
	}
	if !requestedMachineStudy(words) {
		choice, err := gadgetCatalogSelection(words)
		if err != nil {
			loop.rashMessage(roleError, err.Error())
			return true
		}
		_, powerExhibit := authoredPowerSubject(words)
		if choice.claimed && choice.chosen.ID == "" && !powerExhibit {
			loop.showGadgetSelection(choice)
			return true
		}
	}
	next, err := loop.startSketch(ctx, words)
	if err != nil {
		loop.rashMessage(roleError, err.Error())
		return true
	}
	loop.rashWorkingSet("Previous working set", filepath.Join(loop.folder, edits.SceneFile))
	*loop = *next
	loop.rashWorkingSet("Working set", filepath.Join(loop.folder, edits.SceneFile))
	loop.refineExamples()
	return true
}

// newArtistSketch uses the normal local sketch verb and opens its emitted set.
func (inside *shell) newArtistSketch(ctx context.Context, here interp.HandlerContext, words string) (*rashLoop, error) {
	var dest bytes.Buffer
	sketch := here
	sketch.Stdin, sketch.Stdout, sketch.Stderr = strings.NewReader(""), &dest, here.Stdout
	if err := inside.runWorkflow(ctx, sketch, []string{sketchCommand, "--provider", "local", "--", words}); err != nil {
		return nil, err
	}
	path := strings.TrimSpace(dest.String())
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("the sketch did not return a working set path")
	}
	return inside.openLoop(ctx, here, &loopOptions{scene: path})
}

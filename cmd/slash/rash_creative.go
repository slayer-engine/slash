package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/model"
)

const (
	acceptWord  = "accept"
	discardWord = "discard"
)

const visualExample = `Try a visual change, such as "make the light warmer", "add two balls", or "make it feel like dusk".`

// missingSpecialist keeps the session available for a local sketch when it
// has no installed specialist. Checked requests still ask the router.
type missingSpecialist struct{ err error }

// Answer returns the configured specialist’s unavailability error.
func (source missingSpecialist) Answer(context.Context, *model.Request) (*model.Reply, error) {
	return nil, source.err
}

// vagueVisualRequest catches greetings and open questions before asking a
// model to change the scene. Polite visual requests go through as written.
func vagueVisualRequest(words string) bool {
	line := strings.ToLower(strings.Trim(words, " \t!?."))
	switch line {
	case "help me", "good morning", "good evening", "thank you", "try again", "looks good", "sounds good", "make it better", "change it":
		return true
	}
	for _, prefix := range []string{"what is ", "what are ", "how does ", "how do ", "who is ", "why "} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return len(strings.Fields(line)) < 2
}

// proposeCreative assesses a local whole-set revision and keeps its immutable
// candidate pending. The working set stays where it was until acceptance.
func (loop *rashLoop) proposeCreative(ctx context.Context, words string) error {
	asked, err := parseRequest([]string{words}, "")
	if err != nil {
		return err
	}
	asked, err = withSketchSource(asked, filepath.Join(loop.folder, edits.SceneFile), rashLocal)
	if err != nil {
		return err
	}
	if handled, err := loop.proposeSceneryMove(ctx, asked); handled || err != nil {
		return err
	}
	chat, model, err := loop.localSketch()
	if err != nil {
		return err
	}
	if chat.target.remote() {
		return errors.New("interactive sketch proposals require a local model")
	}
	fmt.Fprintf(loop.out, "Trying a local sketch with %s…\n", safeRashText(model, false))
	chat.out = io.Discard
	started := time.Now()
	proposal, err := chat.proposeSketch(ctx, asked)
	chat.out = loop.out
	if err != nil {
		var invalid refusal
		if errors.As(err, &invalid) {
			return fmt.Errorf("the local model could not write a readable revision after %d tries. Try one visual change with a named object or light", invalid.attempts)
		}
		return err
	}
	pending, err := loop.session.PrepareRevision(asked.source.Hash(), words, model, []byte(proposal.text), time.Since(started))
	if err != nil {
		return err
	}
	path, err := chat.save(proposal.text)
	if err != nil {
		return err
	}
	loop.pending = pending
	fmt.Fprintln(loop.out, "Checked sketch proposal", path)
	if addition := countedGeometry(asked); addition.count > 0 {
		fmt.Fprintf(loop.out, "New %s in this sketch  %d. Your original objects and framing are preserved.\n", addition.branch, addition.count)
	} else {
		showSketchChanges(loop.out, proposal.changed)
	}
	chat.say(proposal.cannot)
	if err := chat.sketchPreview(ctx, path); err != nil {
		fmt.Fprintln(loop.out, safeRashText(err.Error(), false))
	}
	fmt.Fprintln(loop.out, "Review the changes. Type accept to use this sketch or discard to drop it.")
	return nil
}

// acceptCreative applies the checked proposal as one undoable turn.
func (loop *rashLoop) acceptCreative() {
	if loop.pending == nil {
		fmt.Fprintln(loop.out, "There is no sketch proposal to accept.")
		return
	}
	turn, err := loop.session.AcceptRevision(loop.pending)
	if errors.Is(err, edits.ErrStaleRevision) {
		loop.pending = nil
		fmt.Fprintln(loop.out, "The working set changed since the proposal. Ask again against the current set.")
		return
	}
	if err != nil {
		fmt.Fprintln(loop.out, safeRashText(err.Error(), false))
		return
	}
	loop.pending = nil
	loop.contract = edits.RevisionName
	fmt.Fprintf(loop.out, "Applied sketch as turn %d. You can edit it further or undo it.\n", turn.Number())
}

// discardCreative drops a pending proposal from the interactive session.
func (loop *rashLoop) discardCreative() {
	if loop.pending == nil {
		fmt.Fprintln(loop.out, "There is no sketch proposal to discard.")
		return
	}
	loop.pending = nil
	fmt.Fprintln(loop.out, "Discarded the sketch proposal. The working set is unchanged.")
}

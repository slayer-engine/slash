package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/manufactory/gadgets/assembly"
	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

// pose resolves the staged assembly pose of the placed gadget.
func (gadget placedGadget) pose(scene *set.Set) (assembly.SolvedPose, error) {
	recipe, found := scene.Recipe(gadget.recipe)
	if !found {
		return assembly.SolvedPose{}, fmt.Errorf("the recipe %q is missing", gadget.recipe)
	}
	kind, err := recipe.Construction()
	if err != nil {
		return assembly.SolvedPose{}, err
	}
	provider, err := manufacture.GadgetAssemblyProvider(*kind)
	if err != nil {
		return assembly.SolvedPose{}, err
	}
	return provider.PoseAt(0)
}

// view builds an edited copy with a selected gadget view.
func (gadget placedGadget) view(document *setdoc.Document, name string) (*setdoc.Document, assembly.SolvedPose, error) {
	candidate, err := document.WithText(gadget.selector, name)
	if err != nil {
		return nil, assembly.SolvedPose{}, err
	}
	loaded, err := set.Read(document.Name(), candidate.Bytes())
	if err != nil {
		return nil, assembly.SolvedPose{}, err
	}
	pose, err := gadget.pose(&loaded)
	return candidate, pose, err
}

// availableViews lists the camera views supported by the resolved gadget.
func (gadget placedGadget) availableViews(document *setdoc.Document) ([]string, error) {
	_, baseline, err := gadget.view(document, "assembled")
	if err != nil {
		return nil, err
	}
	available := []string{"assembled"}
	for _, name := range gadgetViews[1:] {
		_, pose, err := gadget.view(document, name)
		if err == nil && !slices.Equal(baseline.Parts, pose.Parts) {
			available = append(available, name)
		}
	}
	return available, nil
}

// gadgetParts prints the assembly parts and their evaluated positions.
func (loop *rashLoop) gadgetParts(document *setdoc.Document, gadget placedGadget) error {
	_, pose, err := gadget.view(document, "assembled")
	if err != nil {
		return err
	}
	parts := make([]string, 0, len(pose.Parts))
	for _, part := range pose.Parts {
		parts = append(parts, part.MeshID)
	}
	slices.Sort(parts)
	message := fmt.Sprintf("%s has %d leaf parts in its assembled pose. Current selector %s.",
		gadget.name, len(parts), gadget.current)
	fmt.Fprintln(loop.out, loop.paint.rashHints(message, rolePlace))
	for _, part := range parts {
		loop.rashMessage(roleItem, "  "+part)
	}
	return nil
}

// gadgetLeaf resolves an exact native path or an unambiguous leaf name.
func gadgetLeaf(pose assembly.SolvedPose, words string) (string, error) {
	var matches []string
	name := gadgetName(words)
	fullID := strings.Contains(words, "/")
	for _, part := range pose.Parts {
		id := part.MeshID
		if fullID {
			if words == id {
				return id, nil
			}
			continue
		}
		if name == gadgetName(path.Base(id)) || name == "sun gear" && strings.HasSuffix("/"+id, "/sun-input/sun") {
			matches = append(matches, id)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no assembled leaf matches %q. Type 'what parts' to see its exact IDs", words)
	}
	slices.Sort(matches)
	return "", fmt.Errorf("%q matches multiple leaves. Use one full ID: %s", words, strings.Join(matches, ", "))
}

// proposeGadgetView validates and records the requested gadget view as a draft edit.
func (loop *rashLoop) proposeGadgetView(ctx context.Context, line, name string,
	document *setdoc.Document, gadget placedGadget) error {
	if loop.pending != nil {
		loop.pending = nil
		fmt.Fprintln(loop.out, "Set aside the earlier proposal.")
	}
	if gadget.current == name {
		fmt.Fprintf(loop.out, "%s already uses its %s view.\n", safeRashText(gadget.name, false), name)
		return nil
	}
	if gadget.shared {
		return fmt.Errorf("%s shares a recipe with other placements. Give it its own recipe before changing the view", gadget.name)
	}
	started := time.Now()
	candidate, pose, err := gadget.view(document, name)
	if err != nil {
		return err
	}
	leaf, isolated := strings.CutPrefix(name, "assembled/")
	if isolated {
		if len(pose.Parts) != 1 || pose.Parts[0].MeshID != leaf {
			return fmt.Errorf("the native selector did not isolate exactly %q", leaf)
		}
	} else if name != "assembled" {
		_, baseline, err := gadget.view(document, "assembled")
		if err != nil {
			return err
		}
		if slices.Equal(baseline.Parts, pose.Parts) {
			return fmt.Errorf("%s has no distinct authored %s view", gadget.name, name)
		}
	}
	pending, err := loop.session.PrepareRevision(document.Hash(), line, gadgetViewProvenance,
		candidate.Bytes(), time.Since(started))
	if err != nil {
		return err
	}
	loop.pending = pending
	if isolated {
		loop.rashMessage(roleStatus, fmt.Sprintf("Checked native leaf %s for %s. The preview uses the existing camera.", leaf, gadget.name))
	} else {
		loop.rashMessage(roleStatus, fmt.Sprintf("Checked native %s view for %s with %d leaf parts. The preview uses the existing camera.",
			name, gadget.name, len(pose.Parts)))
	}
	loop.drawProposedView(ctx, candidate, "gadget-view")
	fmt.Fprintln(loop.out, "Type accept to use this view or discard to drop the proposal.")
	return nil
}

// drawProposedView draws the accepted view when a renderer is configured.
func (loop *rashLoop) drawProposedView(ctx context.Context, candidate *setdoc.Document, kind string) {
	loop.shows++
	path := filepath.Join(loop.folder, candidateFile)
	picture := filepath.Join(loop.folder, fmt.Sprintf("%s-%d.png", kind, loop.shows))
	err := loop.workbench.Draw(ctx, path, picture, previewSizeFor(candidate))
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

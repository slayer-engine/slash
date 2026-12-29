package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/dispatch"
	"github.com/slayer-engine/slayer/set"
)

const gadgetViewProvenance = "Slayer native gadget-assembly selector"

var gadgetViews = []string{"assembled", "cutaway", "exploded"}

type placedGadget struct {
	name, recipe, file, current string
	selector                    *setdoc.Path
	shared                      bool
}

// gadgetPlacementChoice is one unresolved native request on a particular set.
type gadgetPlacementChoice struct {
	line, sceneHash string
	request         gadgetWords
	options         []placedGadget
}

// gadgetPlacements identifies placed gadgets with source information usable for editing.
func gadgetPlacements(document *setdoc.Document, scene *set.Set) []placedGadget {
	things := scene.Things()
	uses := map[string]int{}
	for _, thing := range things {
		uses[thing.Recipe()]++
	}
	for _, stand := range scene.Stands() {
		uses[stand.Recipe()]++
	}
	var found []placedGadget
	for _, thing := range things {
		recipe, ok := scene.Recipe(thing.Recipe())
		if !ok || recipe.Kind() != manufacture.GadgetAssemblyKind {
			continue
		}
		prefix := []string{"scene", "recipes", thing.Recipe(), manufacture.GadgetAssemblyKind}
		file := ""
		if filePath, err := setdoc.NewPath(append(prefix, "file")...); err == nil {
			file, _ = document.Text(filePath)
		}
		if file == "" {
			if namePath, err := setdoc.NewPath(append(prefix, "name")...); err == nil {
				file, _ = document.Text(namePath)
			}
		}
		if file == "" {
			continue
		}
		// A file path or a name path was built from this prefix above, so
		// no key of it is empty and the component path cannot fail.
		selector, _ := setdoc.NewPath(append(prefix, "component")...)
		mode, _ := document.Text(selector)
		if mode == "" {
			mode = "assembled"
		}
		found = append(found, placedGadget{name: thing.Name(), recipe: thing.Recipe(),
			file: filepath.Base(file), current: mode, selector: selector, shared: uses[thing.Recipe()] > 1})
	}
	slices.SortFunc(found, func(first, second placedGadget) int {
		return strings.Compare(first.name, second.name)
	})
	return found
}

// matches matches the requested name against the gadget placement and recipe.
func (gadget placedGadget) matches(target string) bool {
	if target == gadgetName(gadget.recipe) {
		return true
	}
	profile := gadgetName(strings.TrimSuffix(gadget.file, filepath.Ext(gadget.file)))
	switch target {
	case profile, "gadget", "assembly":
		return true
	case "gearbox", "planetary gearbox":
		return dispatch.Mentions(profile, "gearbox", "planetary")
	}
	return false
}

// gadgetTargets resolves an explicit or previously selected gadget from the scene.
func gadgetTargets(entries []placedGadget, target, last string) []placedGadget {
	if target == "" && last == "" {
		return entries
	}
	var named []placedGadget
	for _, entry := range entries {
		if target == "" && entry.name == last || target != "" && target == gadgetName(entry.name) {
			named = append(named, entry)
		}
	}
	if target == "" || len(named) != 0 {
		return named
	}
	for _, entry := range entries {
		if entry.matches(target) {
			named = append(named, entry)
		}
	}
	return named
}

// gadgetNames formats available gadget placement names for a refusal or choice.
func gadgetNames(entries []placedGadget) string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.name)
	}
	return strings.Join(names, ", ")
}

// gadgetCommand handles explicit questions and view selections before creative
// prompting. Unsupported requests cannot fall through to a fabricated gadget.
func (loop *rashLoop) gadgetCommand(ctx context.Context, line string) bool {
	request := readGadgetWords(line)
	if request.action == "" || loop.localSketch == nil {
		return false
	}
	namesGadget := dispatch.Mentions(request.target, "gadget", "gearbox", "engine", "assembly", "turbine")
	explicit := request.target == "" || namesGadget
	if request.action == "part" {
		explicit = strings.Contains(request.part, "/") || namesGadget
	}
	if edited, err := loop.session.Refresh(); err != nil {
		if explicit {
			loop.rashMessage(roleError, err.Error())
		}
		return explicit
	} else if edited {
		fmt.Fprintln(loop.out, handEdited)
	}
	document := loop.session.Document()
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		if explicit {
			loop.rashMessage(roleError, err.Error())
		}
		return explicit
	}
	entries := gadgetPlacements(document, &scene)
	if request.action == "part" && len(entries) != 0 {
		explicit = true
	}
	if request.action == "list" {
		if len(entries) == 0 {
			loop.rashMessage(roleStatus, "This set has no placed file-backed gadget assemblies with native views.")
		} else {
			loop.rashGadgetChoices("Gadget assemblies in this set  ", gadgetNames(entries), "")
		}
		return true
	}
	targets := gadgetTargets(entries, request.target, loop.gadgetTarget)
	switch len(targets) {
	case 0:
		if !explicit {
			return false
		}
		if len(entries) == 0 {
			loop.rashMessage(roleError, "This set has no placed file-backed gadget assembly to inspect or change.")
		} else {
			loop.rashGadgetChoices("There is no matching gadget. Choose ", gadgetNames(entries), ".")
		}
	case 1:
		if err := loop.handleGadget(ctx, line, request, document, targets[0]); err != nil {
			loop.rashMessage(roleError, err.Error())
		}
	default:
		loop.gadgetChoice = &gadgetPlacementChoice{line: line, sceneHash: document.Hash(),
			request: request, options: targets}
		loop.rashGadgetChoices("Name one gadget placement. Reply with ", gadgetNames(targets), ".")
	}
	return true
}

// answerGadgetPlacement resumes the previous request only for a listed ID.
func (loop *rashLoop) answerGadgetPlacement(ctx context.Context, line string,
	choice *gadgetPlacementChoice) bool {
	if choice == nil {
		return false
	}
	name := strings.TrimSpace(line)
	for _, option := range choice.options {
		if option.name != name {
			continue
		}
		if _, err := loop.session.Refresh(); err != nil {
			loop.rashMessage(roleError, err.Error())
			return true
		}
		document := loop.session.Document()
		if document.Hash() != choice.sceneHash {
			loop.rashMessage(roleStatus, "The working set changed. Repeat the gadget request.")
			return true
		}
		if err := loop.handleGadget(ctx, choice.line, choice.request, document, option); err != nil {
			loop.rashMessage(roleError, err.Error())
		}
		return true
	}
	if len(strings.Fields(name)) == 1 {
		loop.rashMessage(roleError, "That placement was not listed. Repeat the gadget request.")
		return true
	}
	return false
}

// rashGadgetChoices writes gadget choices using the shell’s current colour roles.
func (loop *rashLoop) rashGadgetChoices(prefix, choices, end string) {
	look := loop.paint
	fmt.Fprintln(loop.out, look.rashSpan(roleCount, prefix)+look.rashSpan(roleMarker, choices)+look.rashSpan(roleCount, end))
}

// handleGadget dispatches a parsed gadget inspection or edit against the active draft.
func (loop *rashLoop) handleGadget(ctx context.Context, line string, request gadgetWords,
	document *setdoc.Document, gadget placedGadget) error {
	loop.gadgetTarget = gadget.name
	switch request.action {
	case "parts":
		return loop.gadgetParts(document, gadget)
	case "part":
		_, pose, err := gadget.view(document, "assembled")
		if err != nil {
			return err
		}
		leaf, err := gadgetLeaf(pose, request.part)
		if err != nil {
			return err
		}
		return loop.proposeGadgetView(ctx, line, "assembled/"+leaf, document, gadget)
	case "views", "poses":
		options, err := gadget.availableViews(document)
		if err != nil {
			return err
		}
		fmt.Fprintf(loop.out, "%s is %s. Authored views  %s\n", safeRashText(gadget.name, false),
			safeRashText(gadget.current, false), strings.Join(options, ", "))
		return nil
	}
	return loop.proposeGadgetView(ctx, line, request.action, document, gadget)
}

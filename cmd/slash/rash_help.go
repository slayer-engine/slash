package main

import (
	"fmt"
	"strings"

	"github.com/slayer-engine/slash/rash/contract/bodyratio"
	"github.com/slayer-engine/slash/rash/contract/camerafilm"
	"github.com/slayer-engine/slash/rash/contract/humanpatch"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// wantsRefineHelp recognizes a whole help question at the edit prompt.
func wantsRefineHelp(line string) bool {
	question := strings.ToLower(strings.Join(strings.Fields(line), " "))
	if question == "?" {
		return true
	}
	switch strings.TrimRight(question, "?!. ") {
	case "help", "help please", "show help", "what can i do", "what can i do here",
		"what can you do", "how do i use this", "how can you help":
		return true
	}
	return false
}

// refineExamples gives the artist sample requests for this working set.
func (loop *rashLoop) refineExamples() {
	loop.rashMessage(rolePlace, "Refine this set")
	loop.rashMessage(roleCount, "Describe one change in your own words.")
	if loop.interactive {
		fmt.Fprintln(loop.out, rashTabHint(loop.paint))
	}
	loop.eachRefineExample(loop.helpExamples)
}

// rashTabHint formats the shell’s completion hint using the current colour roles.
func rashTabHint(look painter) string {
	return look.rashSpan(roleCount, "Press ") + look.rashSpan(roleMarker, "Tab") +
		look.rashSpan(roleCount, " to complete a phrase. Press ") + look.rashSpan(roleMarker, "Enter") +
		look.rashSpan(roleCount, " to send it.")
}

// eachRefineExample supplies the same working-set examples to help and Tab.
func (loop *rashLoop) eachRefineExample(example func(label string, phrases ...string)) {
	doc := loop.session.Document()
	if names, _ := cameraNames(doc.Bytes()); len(names) > 1 {
		example("Camera", "cameras", "camera "+names[1])
	}
	voxelPath, _ := setdoc.NewPath("scene", "world", "voxels")
	grids, _ := doc.Keys(voxelPath)
	recipePath, _ := setdoc.NewPath("scene", "recipes")
	recipes, _ := doc.Keys(recipePath)
	hasGadget := false
	for _, name := range recipes {
		path, err := setdoc.NewPath("scene", "recipes", name, "gadget-assembly")
		if err == nil && doc.Has(path) {
			hasGadget = true
			example("Gadget", "List gadgets.", "What views does "+name+" have?")
			break
		}
	}
	if loop.localSketch != nil && !hasGadget && len(grids) == 0 {
		example("Sketch", "Add two balls.", "Make the light warmer.")
	}
	if _, err := (camerafilm.Editor{}).Cut(doc); err == nil {
		example("Film", "Add 7 degrees to the field of view.")
	}
	if len(grids) > 0 {
		example("Voxel", "Describe voxel grids.", "Turn the voxel grid "+grids[0]+" to 45 degrees.")
		example("", "Resize the voxel grid "+grids[0]+" to 0.25 metres per cube.")
	}
	switch loop.contract {
	case bodyratio.Name:
		example("Human", "Make the shoulders two percent broader.")
	case humanpatch.Name:
		example("Human", "Set the stature to 1.54 m.")
	}
}

// helpExamples prints a labeled group of sample commands.
func (loop *rashLoop) helpExamples(label string, examples ...string) {
	look := loop.paint
	tokens := make([]string, 0, len(examples))
	for _, example := range examples {
		tokens = append(tokens, look.rashSpan(roleMarker, example))
	}
	fmt.Fprintln(loop.out, look.rashSpan(rolePlace, fmt.Sprintf("  %-9s", label))+
		strings.Join(tokens, look.rashSpan(roleCount, "  •  ")))
}

// refineHelp explains the session's commands without taking a turn.
func (loop *rashLoop) refineHelp() {
	loop.refineExamples()
	if loop.localSketch != nil {
		look := loop.paint
		fmt.Fprintln(loop.out, look.rashSpan(roleCount, "For a proposed sketch, type ")+look.rashSpan(roleMarker, "accept")+
			look.rashSpan(roleCount, " to use it or ")+look.rashSpan(roleMarker, "discard")+look.rashSpan(roleCount, " to try again."))
	}
	if loop.startSketch != nil {
		loop.rashMessage(roleCount, "You can start another scene from this prompt.")
		loop.rashMessage(roleMarker, "  gadget catalog")
		loop.rashMessage(roleMarker, "  design a new three-cylinder inline engine")
		loop.rashMessage(roleMarker, "  new sketch make a gold voxel arch with blue pillars")
	}
	fmt.Fprintln(loop.out)
	loop.helpCommand(23, "What's in the scene?", "Read the authored objects, lights and framing")
	loop.helpCommand(23, "render it", "Queue the final image from the working set")
	fmt.Fprintln(loop.out)
	loop.helpCommand(11, "show", "Open the terminal preview (W A S D to orbit)")
	loop.helpCommand(15, "preview emoji HEX", "Preview with a color glyph such as 1F30A")
	loop.helpCommand(15, "queue preview", "Queue an image preview with Azazel")
	loop.helpCommand(11, "status", "Show the working set, camera and pending choices")
	loop.helpCommand(11, "keep", "Mark the latest edit as kept")
	loop.helpCommand(11, "undo", "Step back one edit")
	loop.helpCommand(11, "redo", "Bring back an undone edit")
	loop.helpCommand(11, "tools", "List configured MCP servers")
	loop.helpCommand(17, "tools SERVER", "List its tools or add NAME for the input schema")
	loop.helpCommand(27, "tool SERVER NAME [JSON]", "Call one tool and print its result")
	loop.helpCommand(11, "log", "List this session's edits")
	loop.helpCommand(11, "exit", "Leave the working copy on disk")
}

// helpCommand prints an aligned command and its description.
func (loop *rashLoop) helpCommand(width int, words, description string) {
	look := loop.paint
	fmt.Fprintln(loop.out, look.rashSpan(roleMarker, fmt.Sprintf("  %-*s", width, words))+
		look.rashSpan(roleCount, description))
}

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// artistCommand answers questions about the working scene and lets the artist
// send its final draw through Slash without copying a path out of the prompt.
func (loop *rashLoop) artistCommand(ctx context.Context, line string) bool {
	words := strings.ToLower(strings.ReplaceAll(line, "’", "'"))
	words = strings.TrimRight(strings.Join(strings.Fields(words), " "), ".!?")
	switch words {
	case "looks good", "use that", "use this sketch":
		if loop.pending == nil {
			fmt.Fprintln(loop.out, "The current set is ready. Type “render it” to draw the final image.")
		} else {
			loop.acceptCreative()
		}
	case "discard that", "never mind":
		loop.discardCreative()
	case "undo that", "undo that change", "go back one edit":
		loop.undo(ctx)
	case "show me", "show me the scene", "show me a preview":
		loop.show(ctx)
	case "what's in the scene", "what is in the scene", "what am i looking at",
		"describe the scene", "describe this scene", "what's in this scene":
		if _, err := loop.session.Refresh(); err != nil {
			fmt.Fprintln(loop.out, err)
			return true
		}
		loop.describeScene(loop.session.Document())
	case "final", "render", "render it", "render this", "render the scene",
		"render the final", "render the final image", "final render":
		if loop.pending != nil {
			fmt.Fprintln(loop.out, "A sketch is awaiting review. Type accept or discard, then render it.")
			return true
		}
		if loop.runFinal == nil {
			fmt.Fprintln(loop.out, "Final rendering is unavailable in this session.")
			return true
		}
		path := filepath.Join(loop.folder, edits.SceneFile)
		if err := loop.runFinal(ctx, path); err != nil {
			fmt.Fprintln(loop.out, "Final render:", err)
		}
	default:
		return loop.sceneAdvice(words)
	}
	return true
}

// sceneAdvice keeps a question about a possible edit separate from an
// instruction to make it. The readout comes from the set, without inference.
func (loop *rashLoop) sceneAdvice(words string) bool {
	question := false
	for _, lead := range []string{"how could i ", "how can i ", "how do i ", "what should i ", "what would you ", "why is ", "why are "} {
		if strings.HasPrefix(words, lead) {
			question = true
			break
		}
	}
	if !question || engineeringQuestion(words) != nil {
		return false
	}
	loop.describeScene(loop.session.Document())
	if strings.Contains(words, "shadow") || strings.Contains(words, "lighting") {
		fmt.Fprintln(loop.out, "For a lighting comparison, try “Add a dim fill light opposite the key light.” Compare the proposed preview with your current picture.")
	} else {
		fmt.Fprintln(loop.out, "I can read the set and sketch a change for comparison. Tell me what you’d like to try in the picture.")
	}
	return true
}

// describeScene reads authored names and framing directly from the current set.
func (loop *rashLoop) describeScene(doc *setdoc.Document) {
	fmt.Fprintln(loop.out, "Working set", safeRashText(filepath.Join(loop.folder, edits.SceneFile), false))
	for _, group := range []struct {
		label string
		keys  []string
	}{
		{"Things", []string{"scene", "set", "things"}},
		{"Spheres", []string{"scene", "world", "spheres"}},
		{"Boxes", []string{"scene", "world", "boxes"}},
		{"Voxel grids", []string{"scene", "world", "voxels"}},
		{"Lamps", []string{"scene", "world", "lamps"}},
		{"Cameras", []string{"scene", "cameras"}},
	} {
		path, _ := setdoc.NewPath(group.keys...)
		names, err := doc.Keys(path)
		if err != nil || len(names) == 0 {
			continue
		}
		const nameLimit = 6
		count := min(len(names), nameLimit)
		labeled := strings.Join(names[:count], ", ")
		shown := safeRashText(labeled, false)
		if len(names) > nameLimit {
			shown += fmt.Sprintf(", and %d more", len(names)-nameLimit)
		}
		fmt.Fprintf(loop.out, "%s (%d)  %s\n", group.label, len(names), shown)
	}
	field, _ := setdoc.NewPath("scene", "film", "wide")
	if wide, err := doc.Number(field); err == nil {
		fmt.Fprintf(loop.out, "Field of view  %g°\n", wide)
	}
}

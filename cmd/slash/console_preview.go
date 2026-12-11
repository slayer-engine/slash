package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/slayer-engine/slash/rash/edits"
)

const previewPage = `# preview

Use preview FILE to view a set or job as colored sextants. W A S D orbit
a still's static camera around its aim point, r resets, and q returns.
The preview defaults to CPU and writes no PNG or render job.

--camera picks the starting camera. --label adds a caption in your
terminal's font. --emoji 1F30A overlays one color emoji from the system font.
`

// preview opens the requested set or job in a temporary terminal view.
func (work workflow) preview(call pzm.Call) error {
	if len(call.Args()) != 1 {
		return fmt.Errorf("preview needs one set or job file")
	}
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "Console preview", call.Args()[0])
		return err
	}
	work, err := work.located()
	if err != nil {
		return err
	}
	if _, tty := terminalOf(call.In(), call.Out()); !tty {
		return fmt.Errorf("preview needs a terminal. Use render FILE to queue a preview image")
	}
	binary, err := checkoutSlayer(work.inside.root)
	if err != nil {
		return err
	}
	file := absolute(work.directory, call.Args()[0])
	origin, err := workingSource(file)
	if err != nil {
		return err
	}
	args := []string{"watch", "--console", file}
	if !call.Given("renderer") {
		args = append(args, "--renderer=cpu")
	}
	if origin != file {
		args = append(args, "--source-path", origin)
	}
	for _, flag := range []string{"camera", "label", "emoji", "renderer"} {
		if call.Given(flag) {
			args = append(args, "--"+flag+"="+call.Value(flag))
		}
	}
	return work.command(call, work.directory, binary, args...)
}

// consolePreview opens the working set with a caption or a color glyph.
func (loop *rashLoop) consolePreview(ctx context.Context, label string) {
	if loop.runPreview == nil {
		loop.rashMessage(roleStatus, "Console preview needs a terminal. Type queue preview to request a preview image.")
		return
	}
	emoji := ""
	if code, found := strings.CutPrefix(label, "emoji "); found {
		emoji, label = strings.TrimSpace(code), ""
	}
	if err := loop.runPreview(ctx, filepath.Join(loop.folder, edits.SceneFile), label, emoji); err != nil {
		loop.rashMessage(roleError, err.Error())
	}
}

// sessionStatus shows the working set, camera and pending decision.
func (loop *rashLoop) sessionStatus() {
	loop.rashWorkingSet("Working set", filepath.Join(loop.folder, edits.SceneFile))
	if names, _ := cameraNames(loop.session.Document().Bytes()); len(names) != 0 {
		loop.rashMessage(roleCount, "Active camera "+names[0])
	}
	loop.rashMessage(roleCount, fmt.Sprintf("Recorded turns %d. Type log for the edit history.", len(loop.session.Turns())))
	if loop.pending != nil {
		loop.rashMessage(roleStatus, "A proposal is waiting. Type accept or discard.")
	}
	loop.choiceHint()
}

// choiceHint shows the replies available for the pending choice.
func (loop *rashLoop) choiceHint() {
	switch {
	case loop.chooseEngine:
		loop.rashMessage(roleStatus, "Reply inline or turbine.")
	case loop.awaitSketchSubject:
		loop.rashMessage(roleStatus, "Describe your new scene, or type cancel.")
	case loop.gadgetChoice != nil:
		loop.rashMessage(roleStatus, "Choose a part by name. Tab shows the available parts.")
	}
}

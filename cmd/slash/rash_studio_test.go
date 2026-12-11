package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/sets"
)

func Example_rash() {
	showWorkflow("rash", "--dry-run")
	// Output: Open a local Rash render session.
}

func TestArtistCanAskForHelpBeforeLoadingAnyModel(t *testing.T) {
	var out, stderr bytes.Buffer
	w := workflow{ctx: t.Context(), inside: &shell{root: t.TempDir(), tools: realTools}, stderr: &stderr}
	app := toolFor(w)
	if code := app.RunWith([]string{"rash"}, strings.NewReader("help\nexit\n"), &out, &stderr); code != 0 {
		t.Fatalf("artist exited %d: %s", code, stderr.String())
	}
	wants(t, out.String(), "Describe your picture", "render it")
}

func TestReopenedArtistCanRenderARelativeSetOutsideTheCheckout(t *testing.T) {
	root := smallCheckout(t)
	folder := t.TempDir()
	fixtureSketchFollowup(t, root, "")
	put(t, folder, "drawing.yaml", string(sets.ClayBall()))
	var out, stderr bytes.Buffer
	w := workflow{ctx: t.Context(), inside: &shell{root: root, tools: realTools}, directory: folder, stderr: &stderr}
	code := toolFor(w).RunWith([]string{"refine", "drawing.yaml"}, strings.NewReader("render it\nexit\n"), &out, &stderr)
	if code != 0 {
		t.Fatalf("refine exited %d: %s", code, stderr.String())
	}
	wants(t, out.String()+stderr.String(), "Working set", "Azazel job 12")
}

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

// TestAnUnknownProviderEndsTheArtistAtOnce
//
//	tests: workflow.artist
//	behaviour: asking the artist for a provider that does not exist is an error and opens no session
//	added: 2026-12-11
//	anti-test of: TestArtistCanAskForHelpBeforeLoadingAnyModel
func TestAnUnknownProviderEndsTheArtistAtOnce(t *testing.T) {
	// An artist that opened a session whatever it was asked for passes the
	// help test and fails here.
	var out, stderr bytes.Buffer
	w := workflow{ctx: t.Context(), inside: &shell{root: t.TempDir(), tools: realTools}, stderr: &stderr}
	if code := toolFor(w).RunWith([]string{"rash", "--provider", "nonesuch"}, strings.NewReader("help\nexit\n"), &out, &stderr); code == 0 {
		t.Fatalf("an unknown provider opened a session: %s", out.String())
	}
}

// TestArtistCanAskForHelpBeforeLoadingAnyModel
//
//	tests: workflow.artist, shell.artistSession
//	behaviour: the artist answers help with its guidance and leaves on exit with no model
//	added: 2026-12-11
func TestArtistCanAskForHelpBeforeLoadingAnyModel(t *testing.T) {
	var out, stderr bytes.Buffer
	w := workflow{ctx: t.Context(), inside: &shell{root: t.TempDir(), tools: realTools}, stderr: &stderr}
	app := toolFor(w)
	if code := app.RunWith([]string{"rash"}, strings.NewReader("help\nexit\n"), &out, &stderr); code != 0 {
		t.Fatalf("artist exited %d: %s", code, stderr.String())
	}
	wants(t, out.String(), "Describe your picture", "render it")
}

// TestTheArtistAsksForASubjectAfterABareNewSketchAndLeavesAtTheEndOfInput
//
//	tests: shell.artistSession
//	behaviour: a bare new sketch asks to describe the scene, and the end of input ends the session quietly
//	added: 2026-12-11
//	anti-test of: TestReopenedArtistCanRenderARelativeSetOutsideTheCheckout
func TestTheArtistAsksForASubjectAfterABareNewSketchAndLeavesAtTheEndOfInput(t *testing.T) {
	// An artist that rendered something for every line passes the reopened
	// test and fails here.
	var out, stderr bytes.Buffer
	w := workflow{ctx: t.Context(), inside: &shell{root: t.TempDir(), tools: realTools}, stderr: &stderr}
	if code := toolFor(w).RunWith([]string{"rash"}, strings.NewReader("new sketch\n"), &out, &stderr); code != 0 {
		t.Fatalf("artist exited %d: %s", code, stderr.String())
	}
	wants(t, out.String(), "Describe your new scene.")
}

// TestReopenedArtistCanRenderARelativeSetOutsideTheCheckout
//
//	tests: workflow.artist, shell.artistSession
//	behaviour: refine on a relative set renders it from outside the checkout and names the working set
//	added: 2026-12-11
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

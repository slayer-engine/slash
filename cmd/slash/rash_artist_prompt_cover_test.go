package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/sets"
)

// artistReceipt is the JSON of a receipt that names brief for source bytes.
func artistReceipt(brief string, source []byte) string {
	return fmt.Sprintf(`{"brief":%q,"scene_sha256":"%x"}`, brief,
		sha256.Sum256(source))
}

// promptRig is a loop over a scene in a folder of its own, and the folder.
func promptRig(t *testing.T) (*loopRig, string) {
	t.Helper()
	noSettings(t)
	dir := t.TempDir()
	put(t, dir, "original.yaml", string(sets.ClayBall()))
	inputs, err := readInputs(dir, &loopOptions{scene: "original.yaml"},
		plainSettings, realTools)
	if err != nil {
		t.Fatal(err)
	}
	rig := newRigWith(t, inputs)
	return rig, filepath.Dir(rig.loop.session.Document().Name())
}

// TestArtistPromptReadsTheWholeSceneReceiptWhenThereIsNoNativeOne
//
//	tests: nativeArtistPrompt
//	behaviour: with no native receipt the whole-scene receipt gives the brief and its own path
//	added: 2026-12-11
func TestArtistPromptReadsTheWholeSceneReceiptWhenThereIsNoNativeOne(t *testing.T) {
	root := t.TempDir()
	const original = "one artist source\n"
	put(t, root, "rash.yaml", original)
	put(t, root, wholeSceneReceipt, artistReceipt("Sketch the sea", []byte(original)))
	brief, path, err := nativeArtistPrompt(filepath.Join(root, "rash.yaml"))
	if err != nil || brief != "Sketch the sea" ||
		path != filepath.Join(root, wholeSceneReceipt) {
		t.Fatalf("%q at %s: %v", brief, path, err)
	}
}

// TestArtistPromptGivesNothingFromReceiptsThatAreNotUsable
//
//	tests: nativeArtistPrompt
//	behaviour: a receipt that will not decode, has no brief or has no source gives an error
//	added: 2026-12-11
//	anti-test of: TestArtistPromptReadsTheWholeSceneReceiptWhenThereIsNoNativeOne
func TestArtistPromptGivesNothingFromReceiptsThatAreNotUsable(t *testing.T) {
	// A reader that accepts any receipt file passes the positive and
	// returns a brief here.
	const original = "one artist source\n"
	for name, receipt := range map[string]string{
		"not json":           "{",
		"no brief":           artistReceipt("", []byte(original)),
		"source gone":        artistReceipt("A brief", []byte(original)),
		"other source":       artistReceipt("A brief", []byte("another")),
		"source is a folder": artistReceipt("A brief", []byte(original)),
	} {
		root := t.TempDir()
		switch name {
		case "source gone":
		case "source is a folder":
			if err := os.Mkdir(filepath.Join(root, "rash.yaml"), folderMode); err != nil {
				t.Fatal(err)
			}
		default:
			put(t, root, "rash.yaml", original)
		}
		put(t, root, wholeSceneReceipt, receipt)
		brief, path, err := nativeArtistPrompt(filepath.Join(root, "rash.yaml"))
		if err == nil || brief != "" || path != "" {
			t.Errorf("%s: %q at %s: %v", name, brief, path, err)
		}
	}
}

// TestArtistPromptSaysNotExistWhereNoReceiptWasKept
//
//	tests: nativeArtistPrompt
//	behaviour: a folder with neither receipt gives an error that is not-exist
//	added: 2026-12-11
//	anti-test of: TestArtistPromptFollowsOnlyTheRecordedOriginalScene
func TestArtistPromptSaysNotExistWhereNoReceiptWasKept(t *testing.T) {
	// A reader that makes up a brief from the scene passes the positive
	// and returns no error here.
	root := t.TempDir()
	put(t, root, "rash.yaml", "one artist source\n")
	brief, _, err := nativeArtistPrompt(filepath.Join(root, "rash.yaml"))
	if !errors.Is(err, os.ErrNotExist) || brief != "" {
		t.Errorf("%q: %v", brief, err)
	}
}

// TestShowArtistPromptSaysTheBriefAndItsReceipt
//
//	tests: rashLoop.showArtistPrompt
//	behaviour: a scene with a matching receipt shows the original prompt and the receipt path
//	added: 2026-12-11
func TestShowArtistPromptSaysTheBriefAndItsReceipt(t *testing.T) {
	rig, dir := promptRig(t)
	source, err := os.ReadFile(rig.loop.session.Document().Name())
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, nativeReceiptFile, artistReceipt("Sketch the dawn", source))
	rig.loop.showArtistPrompt()
	wants(t, rig.out.String(), "Original artist prompt", "Sketch the dawn",
		"Model receipt", nativeReceiptFile)
}

// TestShowArtistPromptSaysWhyThereIsNoPrompt
//
//	tests: rashLoop.showArtistPrompt
//	behaviour: with no receipt, or one for another scene, no prompt is shown and the reason is
//	added: 2026-12-11
//	anti-test of: TestShowArtistPromptSaysTheBriefAndItsReceipt
func TestShowArtistPromptSaysWhyThereIsNoPrompt(t *testing.T) {
	// A command that shows a brief whatever the receipt says passes the
	// positive and shows one here.
	rig, dir := promptRig(t)
	rig.loop.showArtistPrompt()
	wants(t, rig.out.String(), "no recorded sketch prompt")
	rig.out.Reset()
	put(t, dir, nativeReceiptFile, artistReceipt("Sketch the dawn", []byte("x")))
	rig.loop.showArtistPrompt()
	wants(t, rig.out.String(), "does not match the original scene")
	if strings.Contains(rig.out.String(), "Original artist prompt") {
		t.Errorf("showed a prompt: %s", rig.out)
	}
}

// TestSaveArtistSceneKeepsTheBriefAndTheSceneHash
//
//	tests: rashSession.saveArtistScene
//	behaviour: a scene is saved with a receipt beside it that holds the brief and its hash
//	added: 2026-12-11
func TestSaveArtistSceneKeepsTheBriefAndTheSceneHash(t *testing.T) {
	chat, _, _, _ := opened(t)
	const scene = "scene: {}\n"
	path, err := chat.saveArtistScene("Sketch the dawn", scene, []string{"sound"})
	if err != nil {
		t.Fatal(err)
	}
	brief, receipt, err := nativeArtistPrompt(path)
	if err != nil || brief != "Sketch the dawn" ||
		receipt != filepath.Join(filepath.Dir(path), wholeSceneReceipt) {
		t.Errorf("%q at %s: %v", brief, receipt, err)
	}
}

// TestSaveArtistSceneWritesNoReceiptWhereTheSceneCannotBeSaved
//
//	tests: rashSession.saveArtistScene
//	behaviour: when the scene cannot be saved there is an error, no path and no receipt
//	added: 2026-12-11
//	anti-test of: TestSaveArtistSceneKeepsTheBriefAndTheSceneHash
func TestSaveArtistSceneWritesNoReceiptWhereTheSceneCannotBeSaved(t *testing.T) {
	// A saver that writes the receipt whatever happened to the scene
	// passes the positive and leaves a receipt here.
	chat, _, _, _ := opened(t)
	root := t.TempDir()
	put(t, root, "file", "not a folder")
	chat.renders = filepath.Join(root, "file")
	path, err := chat.saveArtistScene("Sketch", "scene: {}\n", nil)
	if err == nil || path != "" {
		t.Errorf("%q: %v", path, err)
	}
	if _, found := os.Stat(filepath.Join(root, wholeSceneReceipt)); found == nil {
		t.Error("a receipt was written")
	}
}

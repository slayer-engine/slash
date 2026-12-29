package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestArtistPromptFollowsOnlyTheRecordedOriginalScene
//
//	tests: nativeArtistPrompt
//	behaviour: a receipt gives its brief for the scene it hashes and not for a changed neighbour
//	added: 2026-12-09
func TestArtistPromptFollowsOnlyTheRecordedOriginalScene(t *testing.T) {
	root := t.TempDir()
	const original = "one artist source\n"
	put(t, root, "rash.yaml", original)
	digest := sha256.Sum256([]byte(original))
	receipt := fmt.Sprintf(`{"brief":"Sketch the dawn","scene_sha256":"%x"}`, digest)
	put(t, root, nativeReceiptFile, receipt)
	source := filepath.Join(root, "rash.yaml")
	brief, path, err := nativeArtistPrompt(source)
	if err != nil || brief != "Sketch the dawn" || path != filepath.Join(root, nativeReceiptFile) {
		t.Fatalf("prompt %q at %s: %v", brief, path, err)
	}
	if err := os.WriteFile(source, []byte("different source"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nativeArtistPrompt(source); err == nil {
		t.Fatal("reported a neighboring scene's prompt")
	}
}

package edits_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// TestFolderAppendToOneFileLeavesAnotherAlone
//
//	tests: NewFolder
//	behaviour: lines appended to two files each end up in their own file and in no other
//	added: 2026-12-11
//	anti-test of: TestFolderAppendAddsALineEachTime
func TestFolderAppendToOneFileLeavesAnotherAlone(t *testing.T) {
	store, _, _ := openRoot(t)
	if err := store.Append("a.jsonl", raw("one")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := store.Append("b.jsonl", raw("two")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	first, _ := store.Read("a.jsonl")
	second, _ := store.Read("b.jsonl")
	if string(first) != "one\n" || string(second) != "two\n" {
		t.Fatalf("files hold %q and %q, want one line each", first, second)
	}
}

// TestFolderAppendRefusesToMakeAFolderUnderAFile
//
//	tests: NewFolder
//	behaviour: an append whose folder would have to be made inside a plain file is refused, file kept
//	added: 2026-12-11
//	anti-test of: TestFolderAppendMakesMissingFolders
func TestFolderAppendRefusesToMakeAFolderUnderAFile(t *testing.T) {
	store, root, _ := openRoot(t)
	if err := store.Write("plain", raw("x")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	wantRefusal(t, store.Append("plain/log/turns.jsonl", raw("x")))
	wantFile(t, root, "plain", raw("x"))
	if _, err := os.Stat(filepath.Join(root, "plain", "log")); err == nil {
		t.Fatal("a folder was made under a plain file")
	}
}

// TestWholeSessionRefusesARefreshWhenTheSceneFileIsGone
//
//	tests: NewFolder, NewSession, Session.Refresh
//	behaviour: on a real folder, a scene file that is removed makes Refresh refuse and moves nothing
//	added: 2026-12-11
//	anti-test of: TestWholeSessionOnARealFolder
func TestWholeSessionRefusesARefreshWhenTheSceneFileIsGone(t *testing.T) {
	rig := newFixture(t)
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	first := document(t, firstScene)
	rig.identity()
	session, err := rig.sessionOn(store, first)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := os.Remove(filepath.Join(folder, edits.SceneFile)); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	changed, err := session.Refresh()
	wantRefusal(t, err)
	if changed || session.Document() != first {
		t.Fatal("a refresh that failed must move nothing")
	}
}

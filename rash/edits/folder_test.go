package edits_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
)

// The modes the folder makes things with.
const (
	fileMode   os.FileMode = 0o600
	folderMode os.FileMode = 0o700
)

// rootName is the folder a test opens, inside the test's own folder.
const rootName = "root"

// openRoot makes a folder called rootName in a folder of the test's own
// and opens it as a Store. It also gives the path of the folder that
// holds it, which no store call may touch.
func openRoot(t *testing.T) (edits.Store, string, string) {
	t.Helper()
	outer := t.TempDir()
	root := filepath.Join(outer, rootName)
	if err := os.Mkdir(root, folderMode); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	store, err := edits.NewFolder(root)
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	return store, root, outer
}

// wantRefusal fails the test unless err is a refusal of this package.
func wantRefusal(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
		t.Fatalf("want a refusal opening %q, got %v", refusalPrefix, err)
	}
}

// modeOf is the permission bits of the file or folder at path.
func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	return info.Mode().Perm()
}

// TestNewFolderOpensAFolder
//
//	tests: NewFolder
//	behaviour: a path that is a folder gives a store
//	added: 2026-12-09
func TestNewFolderOpensAFolder(t *testing.T) {
	store, err := edits.NewFolder(t.TempDir())
	if err != nil || store == nil {
		t.Fatalf("NewFolder on a folder: %v, %v", store, err)
	}
}

// TestNewFolderRefusesWhatIsNotAFolder
//
//	tests: NewFolder
//	behaviour: a file, a missing path, an empty path or a path under a file gives a refusal and no store
//	added: 2026-12-09
//	anti-test of: TestNewFolderOpensAFolder
func TestNewFolderRefusesWhatIsNotAFolder(t *testing.T) {
	outer := t.TempDir()
	file := filepath.Join(outer, "plain")
	if err := os.WriteFile(file, raw("x"), fileMode); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	for name, path := range map[string]string{
		"a file":     file,
		"nothing":    filepath.Join(outer, "absent"),
		"empty path": "",
		"under file": filepath.Join(file, "below"),
	} {
		t.Run(name, func(t *testing.T) {
			store, err := edits.NewFolder(path)
			wantRefusal(t, err)
			if store != nil {
				t.Fatalf("a refusal must give nil, got %v", store)
			}
		})
	}
}

// TestFolderWritesThenReads
//
//	tests: NewFolder
//	behaviour: a file written in a deep name reads back, privately, with its folders made privately
//	added: 2026-12-09
func TestFolderWritesThenReads(t *testing.T) {
	store, root, _ := openRoot(t)
	const name = "scenes/deep/one.yaml"
	if err := store.Write(name, raw("hip: 1\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := store.Read(name)
	if err != nil || string(got) != "hip: 1\n" {
		t.Fatalf("Read: %q, %v", got, err)
	}
	if mode := modeOf(t, filepath.Join(root, name)); mode != fileMode {
		t.Fatalf("file mode %v, want %v", mode, fileMode)
	}
	for _, folder := range []string{"scenes", "scenes/deep"} {
		if mode := modeOf(t, filepath.Join(root, folder)); mode != folderMode {
			t.Fatalf("folder %s mode %v, want %v", folder, mode, folderMode)
		}
	}
}

// TestFolderWriteReplacesWhatWasThere
//
//	tests: NewFolder
//	behaviour: a second write to a name replaces the first, even when the first was longer
//	added: 2026-12-09
func TestFolderWriteReplacesWhatWasThere(t *testing.T) {
	store, _, _ := openRoot(t)
	for _, text := range []string{"a long first text\n", "short\n"} {
		if err := store.Write("scene.yaml", raw(text)); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	got, err := store.Read("scene.yaml")
	if err != nil || string(got) != "short\n" {
		t.Fatalf("a second Write must replace the first: %q, %v", got, err)
	}
}

// TestFolderAppendAddsALineEachTime
//
//	tests: NewFolder
//	behaviour: each append adds one line to the file, which is made private when it is new
//	added: 2026-12-09
func TestFolderAppendAddsALineEachTime(t *testing.T) {
	store, root, _ := openRoot(t)
	for _, line := range []string{"one", "two"} {
		if err := store.Append("turns.jsonl", raw(line)); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	got, err := store.Read("turns.jsonl")
	if err != nil || string(got) != "one\ntwo\n" {
		t.Fatalf("Read after two Appends: %q, %v", got, err)
	}
	if mode := modeOf(t, filepath.Join(root, "turns.jsonl")); mode != fileMode {
		t.Fatalf("record mode %v, want %v", mode, fileMode)
	}
}

// TestFolderAppendKeepsWhatWasThere
//
//	tests: NewFolder
//	behaviour: an append to a file that held text keeps that text, where a write replaces it
//	added: 2026-12-09
//	anti-test of: TestFolderWriteReplacesWhatWasThere
func TestFolderAppendKeepsWhatWasThere(t *testing.T) {
	store, _, _ := openRoot(t)
	if err := store.Write("turns.jsonl", raw("old\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := store.Append("turns.jsonl", raw("new")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, _ := store.Read("turns.jsonl")
	if string(got) != "old\nnew\n" {
		t.Fatalf("Append must keep the old lines: %q", got)
	}
}

// TestFolderAppendMakesMissingFolders
//
//	tests: NewFolder
//	behaviour: an append under a folder that is not there makes the folder privately
//	added: 2026-12-09
func TestFolderAppendMakesMissingFolders(t *testing.T) {
	store, root, _ := openRoot(t)
	if err := store.Append("log/turns.jsonl", raw("x")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if mode := modeOf(t, filepath.Join(root, "log")); mode != folderMode {
		t.Fatalf("folder mode %v, want %v", mode, folderMode)
	}
}

// leaving is names that would put a file outside the folder, or that
// are not names of a place in it at all. Each is made against outer. The
// second is absolute and beside outer, in the test's own temporary
// folder, so that a refusal that failed to hold would write there and
// nowhere else.
func leaving(outer string) []string {
	return []string{
		filepath.Join(outer, "escaped"),
		filepath.Join(filepath.Dir(outer), "escaped"),
		"../escaped",
		"a/../../escaped",
		"a/..",
		"..",
		".",
		"",
		"a//b",
		"./a",
		"a/",
	}
}

// TestFolderRefusesNamesThatLeave
//
//	tests: NewFolder
//	behaviour: absolute, parent, dot, empty and doubled-slash names are refused and make nothing
//	added: 2026-12-09
//	anti-test of: TestFolderAcceptsNamesThatStay
func TestFolderRefusesNamesThatLeave(t *testing.T) {
	store, root, outer := openRoot(t)
	for _, name := range leaving(outer) {
		t.Run(name, func(t *testing.T) {
			_, readErr := store.Read(name)
			wantRefusal(t, readErr)
			wantRefusal(t, store.Write(name, raw("x")))
			wantRefusal(t, store.Append(name, raw("x")))
		})
	}
	around, err := os.ReadDir(outer)
	if err != nil || len(around) != 1 || around[0].Name() != rootName {
		t.Fatalf("nothing may be made beside the folder: %v, %v", around, err)
	}
	beside := filepath.Join(filepath.Dir(outer), "escaped")
	if _, err := os.Stat(beside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s must not be made: %v", beside, err)
	}
	inside, err := os.ReadDir(root)
	if err != nil || len(inside) != 0 {
		t.Fatalf("nothing may be made in the folder: %v, %v", inside, err)
	}
}

// TestFolderAcceptsNamesThatStay
//
//	tests: NewFolder
//	behaviour: plain, nested and dotted-but-not-parent names are written inside the folder
//	added: 2026-12-09
func TestFolderAcceptsNamesThatStay(t *testing.T) {
	store, root, outer := openRoot(t)
	names := []string{"a.yaml", "b/c.yaml", "b/d/e.yaml", "f..g", "..h", "i.."}
	for _, name := range names {
		if err := store.Write(name, raw("x")); err != nil {
			t.Fatalf("Write %q: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("%q must be made inside the folder: %v", name, err)
		}
	}
	around, err := os.ReadDir(outer)
	if err != nil || len(around) != 1 {
		t.Fatalf("nothing may be made beside the folder: %v, %v", around, err)
	}
}

// TestFolderPassesOnWhatTheDiskRefuses
//
//	tests: NewFolder
//	behaviour: a missing file, a folder read as a file or a file used as a folder is refused with the cause
//	added: 2026-12-09
//	anti-test of: TestFolderWritesThenReads
func TestFolderPassesOnWhatTheDiskRefuses(t *testing.T) {
	store, root, _ := openRoot(t)
	if err := os.Mkdir(filepath.Join(root, "taken"), folderMode); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := store.Write("plain", raw("x")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	_, missing := store.Read("absent")
	_, readsFolder := store.Read("taken")
	refusals := []struct {
		what  string
		err   error
		cause error
	}{
		{"a missing file read", missing, os.ErrNotExist},
		{"a folder read", readsFolder, syscall.EISDIR},
		{"a folder written", store.Write("taken", raw("x")), syscall.EISDIR},
		{"a folder appended to", store.Append("taken", raw("x")),
			syscall.EISDIR},
		{"a file written as a folder", store.Write("plain/below", raw("x")),
			syscall.ENOTDIR},
		{"a file appended to as a folder", store.Append("plain/below",
			raw("x")), syscall.ENOTDIR},
	}
	for _, refusal := range refusals {
		wantRefusal(t, refusal.err)
		if !errors.Is(refusal.err, refusal.cause) {
			t.Errorf("%s must wrap %v: %v", refusal.what, refusal.cause,
				refusal.err)
		}
	}
}

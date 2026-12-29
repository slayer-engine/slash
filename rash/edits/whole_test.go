package edits_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// readRecord is the lines of the record file in folder, in order.
func readRecord(t *testing.T, folder string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, edits.RecordFile))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(data)
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("every record line ends with a newline: %q", text)
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// wantFile fails the test unless the file called name in folder holds
// want.
func wantFile(t *testing.T, folder, name string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%s holds %q (%v), want %q", name, got, err, want)
	}
}

// wantLines fails the test unless got is want.
func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("record:\n got %q\nwant %q", got, want)
	}
}

// wantScenesFolder fails the test unless the scenes folder holds one
// file for each of made, named by its hash, and no other.
func wantScenesFolder(t *testing.T, folder string, made ...*setdoc.Document) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(folder, edits.ScenesFolder))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var got, want []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	for _, one := range made {
		want = append(want, hashOf(t, one)+".yaml")
	}
	slices.Sort(got)
	slices.Sort(want)
	wantLines(t, got, want)
}

// TestWholeSessionOnARealFolder
//
//	tests: NewFolder, NewSession, Session.Ask, Session.Keep, Session.Undo, Session.Redo, Session.Refresh
//	behaviour: a session on a real folder leaves the record, scene file and scene copies a reader expects
//	added: 2026-12-09
func TestWholeSessionOnARealFolder(t *testing.T) {
	rig := newFixture(t)
	rig.real = true
	folder := t.TempDir()
	store, err := edits.NewFolder(folder)
	if err != nil {
		t.Fatalf("NewFolder: %v", err)
	}
	first, second := document(t, firstScene), document(t, secondScene)
	third, hand := document(t, thirdScene), document(t, handScene)
	rig.identity()
	session, err := rig.sessionOn(store, first)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	plays := []*script{
		appliedScript(t, first, second),
		declinedScript(t, second),
		appliedScript(t, second, third),
	}
	want := []string{startLine(0, hashOf(t, first))}
	for i, play := range plays {
		if _, err := rig.attempt(session, play); err != nil {
			t.Fatalf("Ask %d: %v", i+1, err)
		}
		want = append(want, play.record(i+1, i+1))
	}
	wantLines(t, readRecord(t, folder), want)
	wantFile(t, folder, edits.SceneFile, bytesOf(t, third))
	for tick, step := range []func() error{
		session.Keep, session.Undo, session.Redo,
	} {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", tick, err)
		}
	}
	want = append(want,
		markLine("keep", 3, 4), markLine("undo", 3, 5), markLine("redo", 3, 6))
	wantLines(t, readRecord(t, folder), want)
	wantFile(t, folder, edits.SceneFile, bytesOf(t, third))
	if session.Turns()[2].Word() != edits.Unsaid {
		t.Fatalf("redo must put the word back, got %v",
			session.Turns()[2].Word())
	}

	changed, err := session.Refresh()
	if err != nil || changed {
		t.Fatalf("Refresh with nothing edited = %v, %v", changed, err)
	}
	wantLines(t, readRecord(t, folder), want)

	handPath := filepath.Join(folder, edits.SceneFile)
	if err := os.WriteFile(handPath, raw(handScene), fileMode); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	changed, err = session.Refresh()
	if err != nil || !changed {
		t.Fatalf("Refresh after an edit = %v, %v", changed, err)
	}
	want = append(want, handLine(7, hashOf(t, third), hashOf(t, hand)))
	wantLines(t, readRecord(t, folder), want)
	wantFile(t, folder, edits.SceneFile, raw(handScene))
	wantScenesFolder(t, folder, first, second, third, hand)
	recordPath := filepath.Join(folder, edits.RecordFile)
	if mode := modeOf(t, recordPath); mode != fileMode {
		t.Fatalf("record mode %v, want %v", mode, fileMode)
	}
}

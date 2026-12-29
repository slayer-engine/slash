package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/mock/gomock"
)

// TestRememberSourceRefusesAPathThatIsNotAbsolute
//
//	tests: rememberSource
//	behaviour: a relative source path is refused and no record is written
//	added: 2026-12-11
func TestRememberSourceRefusesAPathThatIsNotAbsolute(t *testing.T) {
	folder := t.TempDir()
	if err := rememberSource(folder, "relative.yaml"); err == nil {
		t.Fatal("a relative path was recorded")
	}
	if _, err := os.Stat(filepath.Join(folder, sourceRecord)); err == nil {
		t.Error("a record was written")
	}
}

// TestRememberSourceRecordsAnAbsolutePathAsJSON
//
//	tests: rememberSource, workingSource
//	behaviour: an absolute source path is written as a JSON string that workingSource gives back
//	added: 2026-12-11
//	anti-test of: TestRememberSourceRefusesAPathThatIsNotAbsolute
func TestRememberSourceRecordsAnAbsolutePathAsJSON(t *testing.T) {
	// A recorder that refuses every path passes the positive and fails
	// this.
	folder, original := t.TempDir(), filepath.Join(t.TempDir(), "a.yaml")
	if err := rememberSource(folder, original); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(folder, sourceRecord))
	var recorded string
	if err != nil || json.Unmarshal(raw, &recorded) != nil || recorded != original {
		t.Fatalf("%q, %v", raw, err)
	}
	got, err := workingSource(filepath.Join(folder, candidateFile))
	if err != nil || got != original {
		t.Errorf("%q, %v", got, err)
	}
}

// TestAWorkingDocumentRefusesABadSourceRecord
//
//	tests: newWorkingDocument
//	behaviour: a candidate beside a record that is not an absolute path gives an error and no document
//	added: 2026-12-11
func TestAWorkingDocumentRefusesABadSourceRecord(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, sourceRecord, `"relative.yaml"`)
	got, err := newWorkingDocument(filepath.Join(folder, candidateFile),
		[]byte("scene: {}\n"))
	if err == nil || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAWorkingDocumentOfAnOrdinaryFileKeepsItsOwnName
//
//	tests: newWorkingDocument
//	behaviour: a file that is not a working copy gives a document under its own absolute path
//	added: 2026-12-11
//	anti-test of: TestAWorkingDocumentRefusesABadSourceRecord
func TestAWorkingDocumentOfAnOrdinaryFileKeepsItsOwnName(t *testing.T) {
	// A constructor that refuses every file passes the positive and
	// fails this.
	file := filepath.Join(t.TempDir(), "other.yaml")
	got, err := newWorkingDocument(file, []byte("scene: {}\n"))
	if err != nil || got.Name() != file {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAWorkingDocumentNeedsAFolderToMakeAPathAbsolute
//
//	tests: newWorkingDocument
//	behaviour: with the current folder gone a relative file gives an error and no document
//	added: 2026-12-11
func TestAWorkingDocumentNeedsAFolderToMakeAPathAbsolute(t *testing.T) {
	failed := errors.New("the current folder is gone")
	paths := NewMocksourcePaths(gomock.NewController(t))
	paths.EXPECT().Abs("relative.yaml").Return("", failed)
	previous := workingPaths
	workingPaths = paths
	t.Cleanup(func() { workingPaths = previous })
	got, err := newWorkingDocument("relative.yaml", []byte("scene: {}\n"))
	if !errors.Is(err, failed) || got != nil {
		t.Errorf("%v, %v", got, err)
	}
}

// TestAWorkingDocumentTakesThePathTheResolverGives
//
//	tests: newWorkingDocument
//	behaviour: the document is named by the absolute path the resolver gave for the file
//	added: 2026-12-11
//	anti-test of: TestAWorkingDocumentNeedsAFolderToMakeAPathAbsolute
func TestAWorkingDocumentTakesThePathTheResolverGives(t *testing.T) {
	// A constructor that ignores the resolver's answer passes the positive
	// and names the document by the relative path here.
	absolute := filepath.Join(t.TempDir(), "relative.yaml")
	paths := NewMocksourcePaths(gomock.NewController(t))
	paths.EXPECT().Abs("relative.yaml").Return(absolute, nil)
	previous := workingPaths
	workingPaths = paths
	t.Cleanup(func() { workingPaths = previous })
	got, err := newWorkingDocument("relative.yaml", []byte("scene: {}\n"))
	if err != nil || got.Name() != absolute {
		t.Errorf("%v, %v", got, err)
	}
}

// TestASourceRecordThatCannotBeReadIsRefused
//
//	tests: workingSource
//	behaviour: a source record that is a folder gives an error and not the file itself
//	added: 2026-12-11
func TestASourceRecordThatCannotBeReadIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, sourceRecord), folderMode); err != nil {
		t.Fatal(err)
	}
	got, err := workingSource(filepath.Join(root, candidateFile))
	if err == nil || got != "" {
		t.Errorf("%q, %v", got, err)
	}
}

// TestAMissingSourceRecordGivesTheFileItself
//
//	tests: workingSource
//	behaviour: with no source record a working copy is its own source
//	added: 2026-12-11
//	anti-test of: TestASourceRecordThatCannotBeReadIsRefused
func TestAMissingSourceRecordGivesTheFileItself(t *testing.T) {
	// A reader that refuses every unreadable record, including a missing
	// one, passes the positive and fails this.
	file := filepath.Join(t.TempDir(), candidateFile)
	got, err := workingSource(file)
	if err != nil || got != file {
		t.Errorf("%q, %v", got, err)
	}
}

package edits

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeFile is a file that appends to a buffer, and fails as it is told.
type fakeFile struct {
	written  bytes.Buffer
	writeErr error
	closeErr error
	closed   bool
}

// Write adds data to the buffer, or fails with the fake's write error.
func (file *fakeFile) Write(data []byte) (int, error) {
	if file.writeErr != nil {
		return 0, file.writeErr
	}
	return file.written.Write(data)
}

// Close notes that it was called, and fails with the fake's close error.
func (file *fakeFile) Close() error {
	file.closed = true
	return file.closeErr
}

// opening is an appendOpener that always gives file.
func opening(file io.WriteCloser) appendOpener {
	return func(string) (io.WriteCloser, error) { return file, nil }
}

// wantPrefixed fails the test unless err opens with this package's name.
func wantPrefixed(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), "rash/edits:") {
		t.Fatalf("want a refusal of this package, got %v", err)
	}
}

func TestFolderAppendReportsAFileThatWillNotWrite(t *testing.T) {
	cause := errors.New("no space left")
	file := &fakeFile{writeErr: cause}
	place := &folder{root: t.TempDir(), open: opening(file)}
	err := place.Append("turns.jsonl", []byte("line"))
	wantPrefixed(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal must wrap the writer's: %v", err)
	}
	if !file.closed {
		t.Fatal("a file that would not write must still be closed")
	}
}

func TestFolderAppendReportsAFileThatWillNotClose(t *testing.T) {
	cause := errors.New("close failed")
	file := &fakeFile{closeErr: cause}
	place := &folder{root: t.TempDir(), open: opening(file)}
	err := place.Append("turns.jsonl", []byte("line"))
	wantPrefixed(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal must wrap the closer's: %v", err)
	}
}

func TestFolderAppendWritesTheLineInOneWriteThroughTheSeam(t *testing.T) {
	file := new(fakeFile)
	place := &folder{root: t.TempDir(), open: opening(file)}
	if err := place.Append("turns.jsonl", []byte("line")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got := file.written.String(); got != "line\n" || !file.closed {
		t.Fatalf("wrote %q, closed %v, want a line and a newline, closed",
			got, file.closed)
	}
}

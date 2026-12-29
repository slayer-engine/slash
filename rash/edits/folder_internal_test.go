package edits

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits/mocks"
	"go.uber.org/mock/gomock"
)

// seen is what a mocked file was given: the bytes written to it, and how
// many times it was closed.
type seen struct {
	written bytes.Buffer
	closed  int
}

// mockedFile is a generated io.WriteCloser that is expected to be
// written and closed times times. Each write adds its bytes to what is
// seen, or fails with writeErr; each close fails with closeErr.
func mockedFile(t *testing.T, writeErr, closeErr error,
	times int) (*mocks.MockWriteCloser, *seen) {
	t.Helper()
	got := new(seen)
	file := mocks.NewMockWriteCloser(gomock.NewController(t))
	file.EXPECT().Write(gomock.Any()).DoAndReturn(
		func(data []byte) (int, error) {
			if writeErr != nil {
				return 0, writeErr
			}
			return got.written.Write(data)
		}).Times(times)
	file.EXPECT().Close().DoAndReturn(func() error {
		got.closed++
		return closeErr
	}).Times(times)
	return file, got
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

// TestFolderAppendReportsAFileThatWillNotWrite
//
//	tests: folder.Append
//	behaviour: a file that fails to write gives a refusal wrapping the cause, and is still closed
//	added: 2026-12-09
func TestFolderAppendReportsAFileThatWillNotWrite(t *testing.T) {
	cause := errors.New("no space left")
	file, got := mockedFile(t, cause, nil, 1)
	place := &folder{root: t.TempDir(), open: opening(file)}
	err := place.Append("turns.jsonl", []byte("line"))
	wantPrefixed(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal must wrap the writer's: %v", err)
	}
	if got.closed != 1 {
		t.Fatal("a file that would not write must still be closed")
	}
}

// TestFolderAppendReportsAFileThatWillNotClose
//
//	tests: folder.Append
//	behaviour: a file that writes but fails to close gives a refusal wrapping the closer's cause
//	added: 2026-12-09
func TestFolderAppendReportsAFileThatWillNotClose(t *testing.T) {
	cause := errors.New("close failed")
	file, _ := mockedFile(t, nil, cause, 1)
	place := &folder{root: t.TempDir(), open: opening(file)}
	err := place.Append("turns.jsonl", []byte("line"))
	wantPrefixed(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal must wrap the closer's: %v", err)
	}
}

// TestFolderAppendGivesNoRefusalWhenTheFileCloses
//
//	tests: folder.Append
//	behaviour: two lines through a file that closes cleanly give no refusal and both reach the file
//	added: 2026-12-11
//	anti-test of: TestFolderAppendReportsAFileThatWillNotClose
func TestFolderAppendGivesNoRefusalWhenTheFileCloses(t *testing.T) {
	file, got := mockedFile(t, nil, nil, 2)
	place := &folder{root: t.TempDir(), open: opening(file)}
	for _, line := range []string{"one", "two"} {
		if err := place.Append("turns.jsonl", []byte(line)); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	if text := got.written.String(); text != "one\ntwo\n" {
		t.Fatalf("wrote %q, want both lines", text)
	}
}

// TestFolderAppendWritesTheLineInOneWriteThroughTheSeam
//
//	tests: folder.Append
//	behaviour: the line and one newline reach the opened file in a single write, and the file is closed
//	added: 2026-12-09
//	anti-test of: TestFolderAppendReportsAFileThatWillNotWrite
func TestFolderAppendWritesTheLineInOneWriteThroughTheSeam(t *testing.T) {
	file, got := mockedFile(t, nil, nil, 1)
	place := &folder{root: t.TempDir(), open: opening(file)}
	if err := place.Append("turns.jsonl", []byte("line")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if text := got.written.String(); text != "line\n" || got.closed != 1 {
		t.Fatalf("wrote %q, closed %d, want a line and a newline, closed once",
			text, got.closed)
	}
}

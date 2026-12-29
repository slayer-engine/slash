package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pictureBytes is the size of the stand-in picture most tests show.
const pictureBytes = 100 // chosen: small enough to be one chunk

// pictureChunkedBytes is the size of a stand-in picture that needs chunks.
const pictureChunkedBytes = 10000 // chosen: several chunks of base64

// tmuxStart is how a tmux passthrough sequence begins.
const tmuxStart = "\x1bPtmux;"

// picturePath is a PNG-like file in a temporary folder.
func picturePath(t *testing.T, size int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), pictureName)
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), size),
		fileMode); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestPictureIsInlineAtATerminal
//
//	tests: present, inlineImage
//	behaviour: at a plain terminal the picture is a kitty image and its path is not said
//	added: 2026-12-09
func TestPictureIsInlineAtATerminal(t *testing.T) {
	path := picturePath(t, pictureBytes)
	var out bytes.Buffer
	if err := present(&out, path, true, false); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "\x1b_Ga=T,f=100,q=2,m=0;") ||
		!strings.Contains(out.String(), "\x1b\\") {
		t.Errorf("not a kitty image: %q", out.String())
	}
	if strings.Contains(out.String(), path) {
		t.Errorf("the path was said at a plain terminal: %q", out.String())
	}
}

// TestPictureIsOnlyAPathInAPipe
//
//	tests: present
//	behaviour: where out is not a terminal only the path is written, with no image escapes
//	added: 2026-12-09
//	anti-test of: TestPictureIsInlineAtATerminal
func TestPictureIsOnlyAPathInAPipe(t *testing.T) {
	path := picturePath(t, pictureBytes)
	var out bytes.Buffer
	if err := present(&out, path, false, true); err != nil {
		t.Fatal(err)
	}
	if out.String() != path+"\n" {
		t.Errorf("got %q, want only the path", out.String())
	}
}

// TestPictureIsWrappedForTmuxAndItsPathIsSaid
//
//	tests: present, wrapped
//	behaviour: under tmux the image is wrapped in passthrough and the path follows it
//	added: 2026-12-09
func TestPictureIsWrappedForTmuxAndItsPathIsSaid(t *testing.T) {
	path := picturePath(t, pictureBytes)
	var out bytes.Buffer
	if err := present(&out, path, true, true); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.HasPrefix(text, tmuxStart+"\x1b\x1b_Ga=T") {
		t.Errorf("not in passthrough with doubled escapes: %q", text)
	}
	if !strings.Contains(text, path) {
		t.Errorf("the path was not said under tmux: %q", text)
	}
}

// TestPictureOutsideTmuxIsNotWrappedAndSaysNoPath
//
//	tests: present, wrapped
//	behaviour: the same picture without tmux has no passthrough wrapper and no path
//	added: 2026-12-11
//	anti-test of: TestPictureIsWrappedForTmuxAndItsPathIsSaid
func TestPictureOutsideTmuxIsNotWrappedAndSaysNoPath(t *testing.T) {
	path := picturePath(t, pictureBytes)
	var out bytes.Buffer
	if err := present(&out, path, true, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), tmuxStart) ||
		strings.Contains(out.String(), path) {
		t.Errorf("tmux's wrapper or the path appeared: %q", out.String())
	}
}

// TestALargePictureGoesInChunksTheLastOfWhichEnds
//
//	tests: inlineImage
//	behaviour: a large picture is sent in several chunks and only the last is marked final
//	added: 2026-12-09
func TestALargePictureGoesInChunksTheLastOfWhichEnds(t *testing.T) {
	sequence := inlineImage(bytes.Repeat([]byte("x"), pictureChunkedBytes), false)
	if strings.Count(sequence, "\x1b_G") < 3 {
		t.Errorf("a large picture was not chunked")
	}
	if strings.Count(sequence, "m=1;") < 2 ||
		strings.Count(sequence, "m=0;") != 1 {
		t.Errorf("chunks are not marked as more or last: %q",
			sequence[:60])
	}
}

// TestASmallPictureIsOneChunkThatEnds
//
//	tests: inlineImage
//	behaviour: a small picture is one chunk, marked final, with none marked as more to come
//	added: 2026-12-11
//	anti-test of: TestALargePictureGoesInChunksTheLastOfWhichEnds
func TestASmallPictureIsOneChunkThatEnds(t *testing.T) {
	sequence := inlineImage(bytes.Repeat([]byte("x"), pictureBytes), false)
	if strings.Count(sequence, "\x1b_G") != 1 ||
		strings.Count(sequence, "m=1;") != 0 ||
		strings.Count(sequence, "m=0;") != 1 {
		t.Errorf("a small picture was not one final chunk: %q", sequence)
	}
}

// TestMissingPictureIsAnErrorAtATerminal
//
//	tests: present
//	behaviour: a picture file that is not there is an error and nothing is written
//	added: 2026-12-09
func TestMissingPictureIsAnErrorAtATerminal(t *testing.T) {
	var out bytes.Buffer
	err := present(&out, filepath.Join(t.TempDir(), "none.png"), true, false)
	if err == nil {
		t.Error("a picture that is not there was shown")
	}
	if out.Len() != 0 {
		t.Errorf("something was written for a missing picture: %q", out.String())
	}
}

// TestAPictureThereIsShownWithoutAnError
//
//	tests: present
//	behaviour: a picture file that is there is shown at a terminal with no error and some output
//	added: 2026-12-11
//	anti-test of: TestMissingPictureIsAnErrorAtATerminal
func TestAPictureThereIsShownWithoutAnError(t *testing.T) {
	var out bytes.Buffer
	err := present(&out, picturePath(t, pictureBytes), true, false)
	if err != nil || out.Len() == 0 {
		t.Errorf("a picture that is there was refused: %v, %q", err, out.String())
	}
}

// TestAWriterThatCannotWriteMakesPresentFail
//
//	tests: present
//	behaviour: a writer that fails makes present return an error, for the image and the bare path
//	added: 2026-12-11
func TestAWriterThatCannotWriteMakesPresentFail(t *testing.T) {
	path := picturePath(t, pictureBytes)
	for _, terminal := range []bool{false, true} {
		if err := present(brokenWriter{}, path, terminal, false); err == nil {
			t.Errorf("terminal %v: a failed write was not an error", terminal)
		}
	}
}

// TestAWriterThatWritesMakesPresentSucceed
//
//	tests: present
//	behaviour: with a writer that works, each way of showing a picture ends with no error
//	added: 2026-12-11
//	anti-test of: TestAWriterThatCannotWriteMakesPresentFail
func TestAWriterThatWritesMakesPresentSucceed(t *testing.T) {
	path := picturePath(t, pictureBytes)
	for _, terminal := range []bool{false, true} {
		var out bytes.Buffer
		if err := present(&out, path, terminal, false); err != nil || out.Len() == 0 {
			t.Errorf("terminal %v: %v, %q", terminal, err, out.String())
		}
	}
}

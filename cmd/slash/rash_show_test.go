package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestPictureIsInlineAtATerminal(t *testing.T) {
	path := picturePath(t, 100)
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

func TestPictureIsOnlyAPathInAPipe(t *testing.T) {
	path := picturePath(t, 100)
	var out bytes.Buffer
	if err := present(&out, path, false, true); err != nil {
		t.Fatal(err)
	}
	if out.String() != path+"\n" {
		t.Errorf("got %q, want only the path", out.String())
	}
}

func TestPictureIsWrappedForTmuxAndItsPathIsSaid(t *testing.T) {
	path := picturePath(t, 100)
	var out bytes.Buffer
	if err := present(&out, path, true, true); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.HasPrefix(text, "\x1bPtmux;\x1b\x1b_Ga=T") {
		t.Errorf("not in passthrough with doubled escapes: %q", text)
	}
	if !strings.Contains(text, path) {
		t.Errorf("the path was not said under tmux: %q", text)
	}
}

func TestALargePictureGoesInChunksTheLastOfWhichEnds(t *testing.T) {
	sequence := inlineImage(bytes.Repeat([]byte("x"), 10000), false)
	if strings.Count(sequence, "\x1b_G") < 3 {
		t.Errorf("a large picture was not chunked")
	}
	if strings.Count(sequence, "m=1;") < 2 ||
		strings.Count(sequence, "m=0;") != 1 {
		t.Errorf("chunks are not marked as more or last: %q",
			sequence[:60])
	}
}

func TestMissingPictureIsAnErrorAtATerminal(t *testing.T) {
	var out bytes.Buffer
	err := present(&out, filepath.Join(t.TempDir(), "none.png"), true, false)
	if err == nil {
		t.Error("a picture that is not there was shown")
	}
}

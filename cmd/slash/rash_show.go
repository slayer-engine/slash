package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
)

// The kitty graphics protocol, and tmux's passthrough around it.
const (
	escape = "\x1b"
	// chunkSize is the most base64 characters the protocol takes in one
	// escape.
	chunkSize = 4096
	// imageStart opens a transmit-and-display of a PNG, quietly.
	imageStart = escape + "_Ga=T,f=100,q=2"
	// passthroughStart and stringEnd wrap an escape for tmux to hand on
	// to the terminal.
	passthroughStart = escape + "Ptmux;"
	stringEnd        = escape + "\\"
)

// inlineImage is the escapes that show a PNG in a terminal that speaks the
// kitty graphics protocol (kitty, Ghostty), in chunks. With passthrough,
// each is wrapped for tmux.
func inlineImage(png []byte, passthrough bool) string {
	text := base64.StdEncoding.EncodeToString(png)
	var shown strings.Builder
	for first := true; len(text) > nothing; first = false {
		size := min(chunkSize, len(text))
		more := "0"
		if size < len(text) {
			more = "1"
		}
		head := escape + "_G"
		if first {
			head = imageStart + ","
		}
		piece := head + "m=" + more + ";" + text[:size] + stringEnd
		text = text[size:]
		if passthrough {
			piece = wrapped(piece)
		}
		shown.WriteString(piece)
	}
	return shown.String()
}

// wrapped is an escape in tmux's passthrough: each escape character in
// it doubled.
func wrapped(sequence string) string {
	return passthroughStart + strings.ReplaceAll(sequence, escape,
		escape+escape) + stringEnd
}

// present shows the picture at path to out. At a terminal it is drawn
// inline; under tmux its path is said as well, since passthrough may be
// off. Where out is not a terminal, only the path is written.
func present(out io.Writer, path string, terminal, tmux bool) error {
	if !terminal {
		_, err := fmt.Fprintln(out, path)
		return err
	}
	png, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(out, inlineImage(png, tmux)); err != nil {
		return err
	}
	if tmux {
		_, err = fmt.Fprintln(out, path)
	}
	return err
}

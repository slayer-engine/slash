package main

import (
	"fmt"
	"io"
	"os"

	"github.com/janearc/puzzlemouth/yamlfile"
	"github.com/slayer-engine/slash/rash/setdoc"
)

// localSketchBytes bounds a first follow-up request on a local model.
const localSketchBytes = 1 << 20

// withSketchSource takes a validated snapshot and checks the combined input
// size before opening the provider.
func withSketchSource(asked request, path string, provider rashProvider) (request, error) {
	limit := localSketchBytes
	if provider != rashLocal {
		limit = cloudRequestBytes
	}
	source, err := readSketchSource(path, limit)
	if err != nil {
		return request{}, err
	}
	asked.source = source
	if len(requestText(asked)) > limit {
		return request{}, fmt.Errorf("the sketch follow-up exceeds %d bytes including its source set and any given stanza", limit)
	}
	return asked, nil
}

// readSketchSource uses the same isolated set reader as model replies.
func readSketchSource(path string, limit int) (*setdoc.Document, error) {
	raw, err := readSketchFile(path, limit)
	if err != nil {
		return nil, err
	}
	source, err := setdoc.NewDocument(path, raw)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := yamlfile.Read(path, raw, &fields); err != nil {
		return nil, err
	}
	if err := checkAuthoredSet(fields, raw); err != nil {
		return nil, fmt.Errorf("source set %q must be self-contained: %w. Use an inline copy or refine for supported typed edits", path, err)
	}
	return source, nil
}

// readSketchFile reads only a bounded regular file selected with --from.
func readSketchFile(path string, limit int) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read source set %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("source set %q must be a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open source set %q: %w", path, err)
	}
	defer file.Close() //nolint:errcheck // read-only source
	raw, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read source set %q: %w", path, err)
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("source set %q exceeds %d bytes", path, limit)
	}
	return raw, nil
}

// sketchRequestContent supplies the same disclosure for live and dry-run calls.
func sketchRequestContent(source bool) string {
	if source {
		return "this render request, any given stanza and the source set"
	}
	return "this render request and any given stanza"
}

// sketchChanges compares the actual candidate with the snapshot the model saw.
func sketchChanges(source *setdoc.Document, text string) ([]string, error) {
	if source == nil {
		return nil, nil
	}
	candidate, err := setdoc.NewDocument(setFileName, []byte(text))
	if err != nil {
		return nil, err
	}
	return source.Changed(candidate)
}

// showSketchChanges prints sorted structural paths on the diagnostic stream.
func showSketchChanges(out io.Writer, changed []string) {
	if len(changed) == 0 {
		fmt.Fprintln(out, "No structural changes.")
		return
	}
	fmt.Fprintln(out, "Structural changes")
	for _, path := range changed {
		fmt.Fprintln(out, "  -", safeRashText(path, false))
	}
}

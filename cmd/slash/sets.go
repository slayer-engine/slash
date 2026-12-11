package main

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/slayer-engine/slayer/scene/named"
	"github.com/slayer-engine/slayer/scene/smoke"
)

// setsFolder is where the set files are, below the root.
const setsFolder = "sets"

// The labels of the three places a scene can be found.
const (
	namedLabel = "scene/named"
	setsLabel  = "sets"
	smokeLabel = "scene/smoke"
)

// scenes is the answer to term from the three places slayer keeps
// scenes: the named scenes given, the set files under root's sets
// folder, and the smokes given. A place that holds nothing for the term
// is left out.
func scenes(root, term string, listed []named.Listed,
	smokes []smoke.Smoke) ([]section, error) {
	files, err := setFiles(root, term)
	places := []section{
		{namedLabel, namedMatches(term, listed)},
		{setsLabel, files},
		{smokeLabel, smokeLines(term, smokes)},
	}
	var found []section
	for _, place := range places {
		if len(place.items) > nothing {
			found = append(found, place)
		}
	}
	return found, err
}

// namedMatches is the names of the named scenes that hold term, in their
// order. What a scene says it is, its About, is not searched: a scene
// that names another in passing is not that scene.
func namedMatches(term string, listed []named.Listed) []string {
	var found []string
	for _, each := range listed {
		name := each.Name()
		if contains(name, term) {
			found = append(found, name)
		}
	}
	return found
}

// smokeLines is the numbered smokes whose name or group holds term, or
// whose number it is, each as its number and name.
func smokeLines(term string, smokes []smoke.Smoke) []string {
	var lines []string
	for _, each := range smokes {
		number := strconv.Itoa(each.Number)
		if term == number || contains(each.Name, term) ||
			contains(each.Group(), term) {
			lines = append(lines, number+" "+each.Name)
		}
	}
	return lines
}

// setFiles is the set files under root's sets folder whose path or top
// comment holds term, by path below that folder.
func setFiles(root, term string) ([]string, error) {
	folder := filepath.Join(root, setsFolder)
	var found []string
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry,
		err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && entry.Name() == testdataFolder:
			return filepath.SkipDir
		case entry.IsDir() || !isYAML(path):
			return nil
		}
		relative, _ := filepath.Rel(folder, path)
		relative = filepath.ToSlash(relative)
		top, err := topComment(path)
		if contains(relative, term) || contains(top, term) {
			found = append(found, relative)
		}
		return err
	})
	return found, err
}

// isYAML is whether a path names a YAML file.
func isYAML(path string) bool {
	return strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")
}

// topComment is the comment lines at the top of a file, as one line of
// text without their "#". Blank lines before the first comment are
// passed over; the first line that is neither ends it.
func topComment(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	var words []string
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if rest, found := strings.CutPrefix(line, "#"); found {
			words = append(words, strings.Fields(rest)...)
		} else if line != "" || len(words) > nothing {
			break
		}
	}
	return strings.Join(words, " "), lines.Err()
}

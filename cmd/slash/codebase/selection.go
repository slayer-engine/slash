package codebase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TestPattern makes a literal Go test selector from names or one subtest path.
func TestPattern(names []string) string {
	if len(names) == 1 {
		parts := strings.Split(names[0], "/")
		for index, part := range parts {
			parts[index] = "^" + regexp.QuoteMeta(strings.ReplaceAll(part, " ", "_")) + "$"
		}
		return strings.Join(parts, "/")
	}
	pieces := make([]string, len(names))
	for index, name := range names {
		pieces[index] = regexp.QuoteMeta(name)
	}
	return "^(" + strings.Join(pieces, "|") + ")$"
}

// key identifies a declaration by its file and qualified name.
func (symbol Symbol) key() string { return symbol.File + ":" + symbol.Name }

// mutantName gives Game's file and bare method name for a declaration.
func (symbol Symbol) mutantName() string {
	return symbol.File + ":" + strings.TrimPrefix(symbol.Name, symbol.Member+".")
}

// MutationPattern is an exact Game file:function match. Game uses bare
// method names, so an indistinguishable unselected method is a refusal.
func (pkg Package) MutationPattern(symbols []Symbol) (string, error) {
	if len(symbols) == 0 {
		return "", fmt.Errorf("no receiver methods to mutate in %s", pkg.Dir)
	}
	chosen, names := make(map[string]bool), make(map[string]bool)
	for _, symbol := range symbols {
		chosen[symbol.key()] = true
		names[symbol.mutantName()] = true
	}
	var parts []string
	for _, symbol := range pkg.Symbols {
		if symbol.Kind != Type && names[symbol.mutantName()] && !chosen[symbol.key()] {
			return "", fmt.Errorf("game cannot distinguish %s from another method of that name in %s",
				symbol.Name, symbol.File)
		}
	}
	for name := range names {
		parts = append(parts, regexp.QuoteMeta(name))
	}
	slices.Sort(parts)
	return "^(" + strings.Join(parts, "|") + ")$", nil
}

// Evidence is the subset of Game's coverage record used for selection.
type Evidence struct {
	Package, Sum string
	When         time.Time
	Tests        []ReachTest
}

type ReachTest struct {
	Name               string
	Passed, Everything bool
	Reached            []string
}

type Selection struct {
	Measured, Unknown []string
}

// Recorded finds the newest complete Game reach collection. The paired
// source record proves Game finished filing the collection.
func Recorded(root, pkg string) (Evidence, error) {
	tree, err := os.OpenRoot(root)
	if err != nil {
		return Evidence{}, err
	}
	defer tree.Close()
	const base = ".game5/testing/"
	folder := path.Join(base, "coverage", pkg)
	files, err := fs.ReadDir(tree.FS(), folder)
	if errors.Is(err, fs.ErrNotExist) {
		return Evidence{}, nil
	}
	if err != nil {
		return Evidence{}, err
	}
	var best Evidence
	for _, file := range files {
		key, profile := strings.CutSuffix(file.Name(), ".json")
		if file.IsDir() || !profile {
			continue
		}
		if _, err := tree.Stat(path.Join(base, "ast", pkg, file.Name())); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return Evidence{}, err
		}
		raw, err := tree.ReadFile(path.Join(folder, file.Name()))
		if err != nil {
			return Evidence{}, err
		}
		var found Evidence
		if err := json.Unmarshal(raw, &found); err != nil {
			return Evidence{}, fmt.Errorf("cannot parse Game reach record %s: %w", file.Name(), err)
		}
		if found.Package != pkg || found.Sum != key || found.When.IsZero() {
			return Evidence{}, fmt.Errorf("invalid identity in Game reach record %s", file.Name())
		}
		if !found.When.Before(best.When) {
			best = found
		}
	}
	return best, nil
}

// Related groups tests by measured reach or insufficient evidence.
func (pkg Package) Related(evidence Evidence, symbols []Symbol) Selection {
	keys := make(map[string]bool)
	for _, symbol := range symbols {
		keys[symbol.key()] = true
	}
	recorded := make(map[string]ReachTest)
	for _, test := range evidence.Tests {
		recorded[test.Name] = test
	}
	var selected Selection
	for _, name := range pkg.Tests {
		test, seen := recorded[name]
		if !seen || test.Everything || !test.Passed {
			selected.Unknown = append(selected.Unknown, name)
			continue
		}
		if slices.ContainsFunc(test.Reached, func(key string) bool { return keys[key] }) {
			selected.Measured = append(selected.Measured, name)
		}
	}
	return selected
}

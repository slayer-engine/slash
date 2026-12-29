package main

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/interp"
)

const taxaHelp = `taxa                       Enter the browser. Use ls and cd to explore.
taxa search TERM           Find constructors by name or taxon path.
taxa NAME --help           Inspect a constructor's parameters from anywhere.
taxa PATH --help           Use the full path printed by search to pick a match.
taxa NAME --seed 7         Print a set stanza and its geometry summary.`

// taxaOnce handles help, search and one-shot constructor commands.
func (inside *shell) taxaOnce(here interp.HandlerContext, taxa *taxaView, args []string) error {
	switch args[1] {
	case "help", "--help":
		if len(args) != 2 {
			return fail(here, "usage: taxa help")
		}
		_, err := fmt.Fprintln(here.Stdout, taxaHelp)
		return err
	case "search":
		if len(args) < 3 || strings.TrimSpace(strings.Join(args[2:], " ")) == "" {
			return fail(here, "usage: taxa search TERM")
		}
		term := strings.ToLower(strings.Join(args[2:], " "))
		taxa.lookup.tell(here.Stderr)
		found := taxa.paths(term)
		if len(found) == 0 {
			_, err := fmt.Fprintf(here.Stdout, "No constructors match %q.\n", strings.Join(args[2:], " "))
			return err
		}
		_, err := fmt.Fprintln(here.Stdout, strings.Join(found, "\n"))
		return err
	}
	if strings.Contains(args[1], "/") {
		target := strings.TrimPrefix(strings.TrimPrefix(args[1], "/"), taxaWord+"/")
		if fs.ValidPath(target) && taxa.owns(parent(target), path.Base(target)) {
			return taxa.run(here, parent(target), path.Base(target), args[2:])
		}
		return fail(here, "no taxa item "+args[1]+". Try taxa search TERM")
	}
	return inside.viewOnce(here, taxa, args)
}

// paths finds matching constructors in taxon folders with Go source.
func (taxa *taxaView) paths(term string) []string {
	return taxa.matchingPaths(term, func(folder string) bool {
		_, place := taxa.resolveDir(folder)
		return hasGoFiles(place)
	})
}

// matchingPaths returns sorted, unique paths from eligible taxon folders.
func (taxa *taxaView) matchingPaths(term string, present func(string) bool) []string {
	var found []string
	for folder, kinds := range taxa.owned {
		for _, tree := range taxonFolders {
			below, ok := strings.CutPrefix(folder, tree+"/")
			if !ok || !present(folder) {
				continue
			}
			for _, kind := range kinds {
				if strings.Contains(strings.ToLower(path.Join(below, kind)), term) {
					found = append(found, path.Join(taxaWord, below, kind))
				}
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// arguments completes search commands, constructor names and explicit paths.
func (taxa *taxaView) arguments(words []string, word string) []option {
	if len(words) != 1 {
		return nil
	}
	var out []option
	for _, name := range []string{"help", "search"} {
		if strings.HasPrefix(name, word) {
			out = append(out, option{text: name, shown: name})
		}
	}
	if word == "" {
		return out
	}
	seen := make(map[string]bool)
	for _, target := range taxa.paths(strings.ToLower(word)) {
		name := path.Base(target)
		if strings.Contains(word, "/") {
			name = target
		}
		if strings.HasPrefix(name, word) && typable(name) && !seen[name] {
			seen[name] = true
			out = append(out, option{text: name, shown: name, kind: itemOption})
		}
	}
	return out
}

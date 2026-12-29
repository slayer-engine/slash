package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/set"
	"mvdan.cc/sh/v3/interp"
)

// taxaWord is the word that enters the taxon view.
const taxaWord = "taxa"

// The folders the taxon tree grows from, below the manufactory module the
// checkout requires; the manufactory prefix stands for that module's
// folder, wherever it is.
var taxonFolders = []string{"manufactory/manufacture/animals",
	"manufactory/manufacture/plants"}

const manufactoryModule = "github.com/slayer-engine/manufactory"

// The words the taxon view says of itself.
const (
	taxaNote = "The taxa: the animals and plants the manufactory makes. " +
		"Use ls to explore, taxa search TERM to find a constructor, or taxa help."
	noDocWords = "no PACKAGE.md here"
	// groupingWords begin what a taxon folder with no code of its own
	// says: the taxa it holds follow.
	groupingWords = "A grouping of taxa: "
)

// parameterFormat is a parameter as a line: its flag, type, default and
// the values it allows, in columns.
const parameterFormat = "--%-15s %-8s default %-18s range %s"

// seedFlag names the seed among the arguments.
const seedFlag = "seed"

// taxaOwner says which package builds a kind, as manufacture's KindOwner
// does, and whether the kind is known.
type taxaOwner func(kind string) (string, bool)

// taxaView is the taxon packages under the manufactory's animal and plant
// folders as a tree, and the constructors each owns as its items. A
// constructor is a kind whose owner, by the manufactory's own say, is that
// package.
type taxaView struct {
	root   string
	owned  map[string][]string
	made   map[string]set.Constructor
	finder func(kind string) set.Constructor
	// lookup says where the manufactory module is.
	lookup *manufactoryLookup
}

var _ view = (*taxaView)(nil)

// newTaxaView is the taxon view of the checkout at root, over the kinds
// the manufactory has and the species its embedded books make. A name in
// both is the table's.
func newTaxaView(root string, lookup *manufactoryLookup) *taxaView {
	owners := manufacture.KindOwners()
	for name, pkg := range set.SpeciesOwners() {
		if _, tabled := owners[name]; !tabled {
			owners[name] = pkg
		}
	}
	return taxaViewOf(root, slices.Sorted(maps.Keys(owners)), func(kind string) (string, bool) {
		pkg, known := owners[kind]
		return pkg, known
	}, lookup)
}

// taxaViewOf is the taxon view of root over these kinds and the owner that
// says whose each is, with the manufactory found by lookup.
func taxaViewOf(root string, kinds []string, owner taxaOwner,
	lookup *manufactoryLookup) *taxaView {
	owned := map[string][]string{}
	for _, name := range kinds {
		pkg, known := owner(name)
		if !known {
			continue
		}
		if folder, inside := strings.CutPrefix(pkg, moduleName+"/"); inside {
			owned[folder] = append(owned[folder], name)
		} else if sub, inside := strings.CutPrefix(pkg, manufactoryModule+"/"); inside {
			owned["manufactory/"+sub] = append(owned["manufactory/"+sub], name)
		}
	}
	return &taxaView{root: root, owned: owned,
		made: map[string]set.Constructor{}, finder: set.ConstructorOf,
		lookup: lookup}
}

// title is the word that enters the view.
func (taxa *taxaView) title() string { return taxaWord }

// constructor is the constructor of a kind, found once.
func (taxa *taxaView) constructor(kind string) set.Constructor {
	if known, found := taxa.made[kind]; found {
		return known
	}
	taxa.made[kind] = taxa.finder(kind)
	return taxa.made[kind]
}

// resolveDir locates folder: a folder of the manufactory is below the
// module the checkout requires, and any other is below taxa.root. It gives
// the folder that holds the documents, and the place. A manufactory that is
// not found gives neither: the place is empty and no folder is there, so
// the layout from before the split is not read.
func (taxa *taxaView) resolveDir(folder string) (string, string) {
	below, manufactory := strings.CutPrefix(folder, manufactoryPrefix)
	if !manufactory {
		return taxa.root, filepath.Join(taxa.root, filepath.FromSlash(folder))
	}
	dir, err := taxa.lookup.where()
	if err != nil {
		return "", ""
	}
	return dir, filepath.Join(dir, filepath.FromSlash(below))
}

// folderOf is the folder, relative to the root, of the taxon at dir, or
// false when the path is no taxon. The top has no folder.
func (taxa *taxaView) folderOf(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	for _, part := range strings.Split(dir, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	for _, tree := range taxonFolders {
		folder := path.Join(tree, dir)
		_, place := taxa.resolveDir(folder)
		if isTaxon(place) {
			return folder, true
		}
	}
	return "", false
}

// isTaxon is whether a folder is a Go package, or holds a taxon below it.
func isTaxon(dir string) bool {
	return hasGoFiles(dir) || len(taxaBelow(dir)) > nothing
}

// taxaBelow are the names of the folders directly in dir that are taxa.
func taxaBelow(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != testdataFolder &&
			isTaxon(filepath.Join(dir, entry.Name())) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// taxaIn are the child taxa in a folder below the root, as entries.
func (taxa *taxaView) taxaIn(folder string) []viewEntry {
	var entries []viewEntry
	_, place := taxa.resolveDir(folder)
	for _, name := range taxaBelow(place) {
		entries = append(entries, viewEntry{name: name, dir: true})
	}
	return entries
}

// list is the child taxa of the taxon at dir, and the constructors it
// owns. The top lists the children of every tree.
func (taxa *taxaView) list(dir string) ([]viewEntry, error) {
	var entries []viewEntry
	if dir == "" {
		for _, tree := range taxonFolders {
			entries = append(entries, taxa.taxaIn(tree)...)
		}
		return sortedEntries(entries), nil
	}
	folder, found := taxa.folderOf(dir)
	if !found {
		return nil, fs.ErrNotExist
	}
	entries = taxa.taxaIn(folder)
	for _, kind := range taxa.owned[folder] {
		entries = append(entries, viewEntry{name: kind})
	}
	return sortedEntries(entries), nil
}

// sortedEntries is entries in name order.
func sortedEntries(entries []viewEntry) []viewEntry {
	slices.SortFunc(entries, func(left, right viewEntry) int {
		return strings.Compare(left.name, right.name)
	})
	return entries
}

// paragraphOf is the What it is paragraph of the taxon at dir. A folder
// with no page and no code of its own is a grouping, and its paragraph
// names the taxa it holds; a package with no page gets the words for a
// gap in the docs.
func (taxa *taxaView) paragraphOf(dir string) string {
	folder, found := taxa.folderOf(dir)
	if !found {
		return noDocWords
	}
	docRoot, place := taxa.resolveDir(folder)
	doc, err := readDocument(docRoot, place)
	if err == nil && doc.summary != "" {
		return doc.summary
	}
	if hasGoFiles(place) {
		return noDocWords
	}
	return groupingWords + strings.Join(taxaBelow(place), ", ") + "."
}

// firstSentence is text up to and including its first full stop that is
// followed by a space, or all of it when it has none.
func firstSentence(text string) string {
	if end := strings.Index(text, ". "); end >= nothing {
		return text[:end+1]
	}
	return text
}

// note is what the taxon at dir says of itself: its whole What it is
// paragraph, and for the top, what the view is.
func (taxa *taxaView) note(dir string) string {
	if dir == "" {
		return taxaNote
	}
	return taxa.paragraphOf(dir)
}

// where is the taxa that own a constructor of this name, as paths below
// the top, in order.
func (taxa *taxaView) where(item string) []string {
	var dirs []string
	for folder, kinds := range taxa.owned {
		if !slices.Contains(kinds, item) {
			continue
		}
		for _, tree := range taxonFolders {
			if below, found := strings.CutPrefix(folder, tree+"/"); found {
				dirs = append(dirs, below)
			}
		}
	}
	slices.Sort(dirs)
	return dirs
}

// parameterLine is one parameter as a line.
func parameterLine(parameter set.Parameter) string {
	return fmt.Sprintf(parameterFormat, parameter.Name, parameter.Type,
		parameter.Default, parameter.Range())
}

// detail is the parameters of the constructor, one to a line.
func (taxa *taxaView) detail(dir, item string) ([]string, error) {
	if !taxa.owns(dir, item) {
		return nil, fs.ErrNotExist
	}
	var lines []string
	for _, parameter := range taxa.constructor(item).Parameters() {
		lines = append(lines, parameterLine(parameter))
	}
	return lines, nil
}

// owns is whether the taxon at dir owns the constructor.
func (taxa *taxaView) owns(dir, item string) bool {
	folder, found := taxa.folderOf(dir)
	return found && slices.Contains(taxa.owned[folder], item)
}

// run is a constructor run: --help says what it takes, and any arguments
// say what a set would write to place it and what it would make.
func (taxa *taxaView) run(here interp.HandlerContext, dir, item string,
	args []string) error {
	if !taxa.owns(dir, item) {
		return fail(here, "no constructor "+item+" in this taxon")
	}
	constructor := taxa.constructor(item)
	if slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		fmt.Fprint(here.Stdout, taxa.help(dir, constructor))
		return nil
	}
	seed, options, err := parseArguments(args)
	if err != nil {
		return fail(here, err.Error())
	}
	return whatIf(here, constructor, seed, options)
}

// help is the constructor's usage: its taxon's one-line summary, the
// command line it takes and each parameter.
func (taxa *taxaView) help(dir string, constructor set.Constructor) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s: %s\n", constructor.Kind,
		firstSentence(taxa.paragraphOf(dir)))
	fmt.Fprintf(&text, "usage: ./%s [--PARAMETER VALUE]...\n", constructor.Kind)
	for _, parameter := range constructor.Parameters() {
		fmt.Fprintln(&text, detailIndent+parameterLine(parameter))
	}
	return text.String()
}

// parseArguments reads "--name value" and "--name=value" arguments into
// the seed, as written, and the other options in the order given.
func parseArguments(args []string) (string, []set.Option, error) {
	seed := ""
	var options []set.Option
	for at := nothing; at < len(args); at++ {
		name, found := strings.CutPrefix(args[at], "--")
		if !found {
			return "", nil, fmt.Errorf("%q is not a --parameter", args[at])
		}
		name, value, joined := strings.Cut(name, "=")
		if !joined {
			at++
			if at >= len(args) {
				return "", nil, fmt.Errorf("--%s needs a value", name)
			}
			value = args[at]
		}
		if name == seedFlag {
			seed = value
			continue
		}
		options = append(options, set.Option{Name: name, Value: value})
	}
	return seed, options, nil
}

// whatIf checks the arguments as a set checks them, and writes what a set
// would say to place the constructor with them, then a sketch of what it
// makes from the seed. Nothing is drawn. The reader's own refusal is the
// stderr of a refused run.
func whatIf(here interp.HandlerContext, constructor set.Constructor,
	seed string, options []set.Option) error {
	text, made, err := constructor.Place(seed, options)
	if err != nil {
		fmt.Fprintln(here.Stderr, err)
		return interp.ExitStatus(statusFailed)
	}
	fmt.Fprint(here.Stdout, text)
	if seed == "" {
		seed = constructor.Parameters()[nothing].Default
	}
	lines, err := sketchOf(made, constructor.Kind, seed)
	for _, line := range lines {
		fmt.Fprintln(here.Stdout, line)
	}
	if err != nil {
		fmt.Fprintln(here.Stderr, err)
		return interp.ExitStatus(statusFailed)
	}
	return nil
}

// seedNumber is a seed as the number the manufactory takes.
func seedNumber(text string) (uint64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value < nothing {
		return nothing, fmt.Errorf("seed %q is not a number", text)
	}
	return uint64(value), nil
}

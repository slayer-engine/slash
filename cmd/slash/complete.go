package main

// Tab completion for the shell's line editor. The candidates are made
// here and handed to the editor's completer, which shows them as a menu
// and inserts the one chosen. The first word of a command completes from
// slash's own commands and the programs turtle provides, and from nothing
// on PATH. A later word completes as a path from the shell's directory,
// inside the checkout and never outside it, with a slash after a folder.
//
// Inside a view a word completes from the view's folders and items as ls
// shows them, and after ./NAME a word that starts with two dashes from
// that constructor's parameter names.
//
// Folders and items are given their roles' colours in the menu. Completion
// reads names; it never runs a command.

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/reeflective/readline"
)

// unsafeWord are the characters that make a word the shell's to read and
// not to complete: quotes, escapes, expansions and operators. A name that
// has one, or a space, is not offered either.
const unsafeWord = "'\"\\$`*?[]{}()<>|&;!#~ \t\n"

// operators are the words after which a command starts again.
var operators = []string{"|", "||", "&&", ";", "&"}

// parameterDashes begin the name of a parameter.
const parameterDashes = "--"

// folderEnd is what a folder's candidate ends with. The editor is told it
// is the ending the editor keeps when the next key is any other.
const folderEnd = '/'

// optionKind is what an option is, for its colour.
type optionKind int

// The kinds of option. A plain option is a command or a file.
const (
	plainOption optionKind = iota
	folderOption
	itemOption
)

// option is one word that could finish the word typed: the text that goes
// on the line, the name shown in the menu, and what it is.
type option struct {
	text  string
	shown string
	kind  optionKind
}

// completer finishes the word at the cursor. here is the shell's
// directory, views says whether a directory is in a view and where, names
// is the commands a first word may be, and look paints the menu.
type completer struct {
	root  string
	here  func() string
	views func(dir string) (view, string, bool)
	names func() []string
	taxa  *taxaView
	look  painter
}

// completer is the completer of this shell.
func (inside *shell) completer() *completer {
	taxa, _ := inside.viewNamed(taxaWord).(*taxaView)
	return &completer{root: inside.root, taxa: taxa,
		here:  func() string { return inside.runner.Dir },
		views: inside.viewAt, names: inside.commandNames,
		look: inside.paint}
}

// commandNames are the words a command may start with: slash's own, the
// names that enter a view, and turtle's programs.
func (inside *shell) commandNames() []string {
	names := slices.Clone(slashCommands)
	for _, shown := range inside.views {
		names = append(names, shown.title())
	}
	names = append(names, turtlePrograms...)
	slices.Sort(names)
	return slices.Compact(names)
}

// completions are the candidates for the word before the cursor of a line,
// for the editor's completer. The editor inserts a value as it is, so a
// candidate that is not a folder ends with the space that goes after it,
// which the editor takes back when the next key is a space; a folder ends
// with its slash and is followed by nothing.
func (done *completer) completions(line []rune,
	cursor int) readline.Completions {
	_, _, found := done.options(string(line), len(string(line[:cursor])))
	values := make([]readline.Completion, len(found))
	for at, each := range found {
		values[at] = readline.Completion{Value: each.text + closing(each),
			Display: each.shown, Style: done.style(each.kind)}
	}
	return readline.CompleteRaw(values).NoSpace(folderEnd)
}

// closing is what goes after a candidate's text: a space, except after a
// folder.
func closing(each option) string {
	if each.kind == folderOption {
		return ""
	}
	return " "
}

// style is the editor's style string for an option kind: the parameters of
// the role's colour, with no escape around them. Without roles painted,
// and for a plain option, it is none.
func (done *completer) style(kind optionKind) string {
	switch {
	case kind == folderOption && done.look.active():
		return strings.Join(done.look.roles[roleFolder], ";")
	case kind == itemOption && done.look.active():
		return strings.Join(done.look.roles[roleItem], ";")
	}
	return ""
}

// options splits the line before the cursor into what comes before the
// word and the word, and gives the options that could finish the word.
func (done *completer) options(line string, pos int) (string, string,
	[]option) {
	head, word := splitWord(line[:pos])
	switch {
	case strings.ContainsAny(word, unsafeWord):
		return head, word, nil
	case startsCommand(head) && !strings.Contains(word, "/"):
		return head, word, done.commands(word)
	}
	return head, word, done.arguments(head, word)
}

// splitWord is text split before its last word.
func splitWord(text string) (string, string) {
	at := strings.LastIndexAny(text, " \t")
	return text[:at+1], text[at+1:]
}

// splitPath is a word split after its last slash.
func splitPath(word string) (string, string) {
	at := strings.LastIndex(word, "/")
	return word[:at+1], word[at+1:]
}

// startsCommand is whether a word after head is the start of a command:
// the first on the line, or the first after a pipe or a list operator.
func startsCommand(head string) bool {
	words := strings.Fields(head)
	return len(words) == nothing ||
		slices.Contains(operators, words[len(words)-1])
}

// commandWords are the words of the command that head ends in.
func commandWords(head string) []string {
	words := strings.Fields(head)
	for at := len(words) - 1; at >= nothing; at-- {
		if slices.Contains(operators, words[at]) {
			return words[at+1:]
		}
	}
	return words
}

// commands are the command names that start with word.
func (done *completer) commands(word string) []option {
	var found []option
	for _, name := range done.names() {
		if strings.HasPrefix(name, word) {
			found = append(found, option{text: name, shown: name})
		}
	}
	return found
}

// arguments are the options for a word that is not a command's name: a
// view's folders, items and parameters inside a view, and paths in the
// checkout anywhere else.
func (done *completer) arguments(head, word string) []option {
	words := commandWords(head)
	if len(words) > 0 && words[0] == taxaWord && done.taxa != nil {
		return done.taxa.arguments(words, word)
	}
	dir := done.here()
	if shown, at, found := done.views(dir); found {
		return viewOptions(shown, at, words, word)
	}
	return fileOptions(done.root, dir, word)
}

// belowTop is the path of relative below the view's top, from the
// directory at, and false when it goes above the top or is absolute.
func belowTop(at, relative string) (string, bool) {
	if strings.HasPrefix(relative, "/") {
		return "", false
	}
	below := path.Join(at, relative)
	if below == "." {
		return "", true
	}
	return below, below != ".." && !strings.HasPrefix(below, "../")
}

// viewOptions are the options for a word in a view, at the directory at:
// the parameters of a constructor for a word of dashes, and otherwise the
// folders and items of the directory the word names.
func viewOptions(shown view, at string, words []string, word string) []option {
	if strings.HasPrefix(word, parameterDashes) {
		return parameterOptions(shown, at, words, word)
	}
	dirPart, base := splitPath(word)
	below, inside := belowTop(at, dirPart)
	if !inside {
		return nil
	}
	entries, err := shown.list(below)
	if err != nil {
		return nil
	}
	var found []option
	for _, entry := range entries {
		if strings.HasPrefix(entry.name, base) && typable(entry.name) {
			found = append(found, entryOption(dirPart, entry))
		}
	}
	return found
}

// entryOption is a view's entry as an option in the directory dirPart.
func entryOption(dirPart string, entry viewEntry) option {
	if entry.dir {
		return option{text: dirPart + entry.name + "/",
			shown: entry.name + "/", kind: folderOption}
	}
	return option{text: dirPart + entry.name, shown: entry.name,
		kind: itemOption}
}

// parameterOptions are the parameters of the constructor the command's
// first word names, ./NAME, that start with word.
func parameterOptions(shown view, at string, words []string,
	word string) []option {
	if len(words) == nothing || !strings.HasPrefix(words[nothing], itemPrefix) {
		return nil
	}
	name := strings.TrimPrefix(words[nothing], itemPrefix)
	below, inside := belowTop(at, path.Dir(name))
	if !inside {
		return nil
	}
	lines, err := shown.detail(below, path.Base(name))
	if err != nil {
		return nil
	}
	var found []option
	for _, line := range lines {
		first := strings.Fields(line)[nothing]
		if strings.HasPrefix(first, word) {
			found = append(found, option{text: first, shown: first})
		}
	}
	return found
}

// fileOptions are the names in the folder a word names, from dir, that
// start with the rest of the word. The folder must be in the checkout at
// root, and so must what each name leads to. Hidden names are offered to a
// word that starts with a dot.
func fileOptions(root, dir, word string) []option {
	dirPart, base := splitPath(word)
	target := absolute(dir, dirPart)
	if !withinCheckout(root, target) {
		return nil
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil
	}
	var found []option
	for _, entry := range entries {
		name := entry.Name()
		hidden := strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")
		if strings.HasPrefix(name, base) && !hidden && typable(name) &&
			withinCheckout(root, filepath.Join(target, name)) {
			found = append(found, fileOption(target, dirPart, name))
		}
	}
	return found
}

// fileOption is the name in the folder target as an option for a word
// that began with dirPart: a folder, or what a link to one leads to, ends
// with a slash.
func fileOption(target, dirPart, name string) option {
	info, err := os.Stat(filepath.Join(target, name))
	if err == nil && info.IsDir() {
		return option{text: dirPart + name + "/", shown: name + "/",
			kind: folderOption}
	}
	return option{text: dirPart + name, shown: name}
}

// typable is whether a name can be put on a line as it is.
func typable(name string) bool {
	return !strings.ContainsAny(name, unsafeWord)
}

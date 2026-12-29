package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/reeflective/readline"
	"pgregory.net/rapid"
)

// completionFixture is a checkout with names to complete: two that share
// a start, a hidden file, a name with a space, a link to a folder
// outside the checkout, a link to one inside it, and a link to nothing.
// It gives the root and the folder outside.
func completionFixture(t *testing.T) (string, string) {
	t.Helper()
	root := taxaFixture(t)
	outside := t.TempDir()
	put(t, outside, "secret.txt", "not yours\n")
	put(t, root, "alpha.txt", "a\n")
	put(t, root, "alphabet/inside.txt", "b\n")
	put(t, root, ".hidden", "c\n")
	put(t, root, "with space.txt", "d\n")
	links := map[string]string{"escape": outside,
		"inner":    filepath.Join(root, "plain"),
		"dangling": filepath.Join(root, "missing")}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	return root, outside
}

// completing is a completer for a shell over root, standing at dir, with
// the roles painted.
func completing(t *testing.T, root, dir string) *completer {
	t.Helper()
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.views = []view{taxaViewOf(root, []string{"orca", "fir", "stray"},
		fixtureOwner, fixtureLookup(t, root))}
	inside.paint = rolesPainter(t, colorprofile.TrueColor, darkGround)
	done := inside.completer()
	done.here = func() string { return dir }
	return done
}

// candidates are the values the editor is offered for a line, with the
// cursor at its end.
func candidates(done *completer, line string) []readline.Completion {
	var offered []readline.Completion
	found := done.completions([]rune(line), len([]rune(line)))
	found.EachValue(func(each readline.Completion) readline.Completion {
		offered = append(offered, each)
		return each
	})
	return offered
}

// finish is the line once the editor has completed it, which it does for
// one candidate: its value, which has the space after it unless it is a
// folder. With none or several the line is as it was.
func finish(done *completer, line string) string {
	offered := candidates(done, line)
	if len(offered) != 1 {
		return line
	}
	head, _ := splitWord(line)
	return head + offered[0].Value
}

// texts are the words the options would put on the line.
func texts(found []option) []string {
	var words []string
	for _, each := range found {
		words = append(words, each.text)
	}
	return words
}

// TestTheFirstWordCompletesFromCommands
//
//	tests: completer.commands, completer.completions
//	behaviour: the first word completes from slash's own commands and turtle's programs
//	added: 2026-12-09
//
// TestTheFirstWordCompletesFromCommands: one match is the one offered; the
// commands are slash's own and turtle's.
func TestTheFirstWordCompletesFromCommands(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	for line, want := range map[string]string{"inc": "incoming ",
		"which-m": "which-model ", "  pre-": "  pre-flight ", "  prev": "  preview ", "  pre": "  pre",
		"sha25": "sha256sum ", "tax": "taxa ", "gre": "grep ", "c": "c"} {
		if got := finish(done, line); got != want {
			t.Errorf("%q became %q, want %q", line, got, want)
		}
	}
	if got := len(candidates(done, "which")); got != 3 {
		t.Errorf("which has %d candidates", got)
	}
}

// TestNothingIsCompletedThatIsNotACommand
//
//	tests: completer.commands
//	behaviour: a word no command starts with, or a program only on PATH, is not offered
//	added: 2026-12-09
//	anti-test of: TestTheFirstWordCompletesFromCommands
//
// TestNothingIsCompletedThatIsNotACommand is the anti-test: a word no
// command starts with is left, and a program that is only on PATH is not
// offered.
func TestNothingIsCompletedThatIsNotACommand(t *testing.T) {
	root, _ := completionFixture(t)
	bin := t.TempDir()
	put(t, bin, "zzprog", "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "zzprog"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	done := completing(t, root, root)
	for _, line := range []string{"qqq", "zzp"} {
		if got := candidates(done, line); len(got) != 0 {
			t.Errorf("%q offered %v", line, got)
		}
	}
}

// TestLaterWordsAreInsideTheCheckoutPaths
//
//	tests: fileOptions, completer.arguments
//	behaviour: later words complete to checkout paths, folders with a slash, files with a space
//	added: 2026-12-09
//
// TestLaterWordsAreInsideTheCheckoutPaths: a folder gets a slash and no
// space, a file a space, hidden names and names with a space are not
// offered, and a word not found is left.
func TestLaterWordsAreInsideTheCheckoutPaths(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	for line, want := range map[string]string{
		"cat alphab": "cat alphabet/", "cat alpha.": "cat alpha.txt ",
		"cat plain/n": "cat plain/notes.txt ", "cat zzz": "cat zzz",
		"echo x | cat und": "echo x | cat undocumented/",
	} {
		if got := finish(done, line); got != want {
			t.Errorf("%q became %q, want %q", line, got, want)
		}
	}
	_, _, found := done.options("cat ", 4)
	for _, word := range []string{".hidden", "with space.txt", ".git/"} {
		if slices.Contains(texts(found), word) {
			t.Errorf("%q was offered", word)
		}
	}
	if !slices.Contains(texts(found), "alphabet/") {
		t.Errorf("alphabet/ was not offered: %q", texts(found))
	}
}

// TestAHiddenNameIsOfferedToAWordThatStartsWithADot
//
//	tests: fileOptions
//	behaviour: hidden names are offered when the word being completed starts with a dot
//	added: 2026-12-09
//	anti-test of: TestLaterWordsAreInsideTheCheckoutPaths
func TestAHiddenNameIsOfferedToAWordThatStartsWithADot(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	_, _, found := done.options("cat .", 5)
	if !slices.Contains(texts(found), ".hidden") ||
		!slices.Contains(texts(found), ".git/") {
		t.Errorf("a dot offered %q", texts(found))
	}
}

// TestNothingOutsideTheCheckoutIsOffered
//
//	tests: fileOptions, belowTop
//	behaviour: words above the root, absolute words and links that lead out are not completed
//	added: 2026-12-09
//
// TestNothingOutsideTheCheckoutIsOffered: a word above the root, an
// absolute one, and a link that leads out are not completed, and the
// outside file is never named.
func TestNothingOutsideTheCheckoutIsOffered(t *testing.T) {
	root, outside := completionFixture(t)
	done := completing(t, root, root)
	for _, line := range []string{"cat ../", "cat /", "cat " + outside + "/",
		"cat escape/", "cat escape/s", "cat esc"} {
		if _, _, found := done.options(line, len(line)); len(found) != 0 {
			t.Errorf("%q offered %q", line, texts(found))
		}
	}
}

// TestWhatIsInsideIsOfferedBelowAndAboveTheDirectory
//
//	tests: fileOptions, belowTop
//	behaviour: links that stay inside and words that go up within the checkout are completed
//	added: 2026-12-09
//	anti-test of: TestNothingOutsideTheCheckoutIsOffered
//
// TestWhatIsInsideIsOfferedBelowAndAboveTheDirectory is the anti-test: a
// link that stays inside is offered, and a word that goes up is offered
// from a folder, as long as it stays in the checkout.
func TestWhatIsInsideIsOfferedBelowAndAboveTheDirectory(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, filepath.Join(root, "plain"))
	for line, want := range map[string]string{"cat ../inner/": "notes.txt",
		"cat ../alpha": "alpha.txt", "cat ../d": "dangling"} {
		_, _, found := done.options(line, len(line))
		if !slices.ContainsFunc(texts(found), func(text string) bool {
			return strings.HasSuffix(text, want)
		}) {
			t.Errorf("%q offered %q, want one ending %q", line, texts(found),
				want)
		}
	}
}

// TestAWordInsideAViewCompletesFromItsFoldersAndItems
//
//	tests: viewOptions, entryOption
//	behaviour: inside a view words complete from its folders and items, as ls shows them
//	added: 2026-12-09
//
// TestAWordInsideAViewCompletesFromItsFoldersAndItems: as ls shows them,
// a folder with its slash, an item with a space, in the view's own
// words and through a path inside it.
func TestAWordInsideAViewCompletesFromItsFoldersAndItems(t *testing.T) {
	root, _ := completionFixture(t)
	for _, entry := range []struct{ dir, line, want string }{
		{"/taxa", "ls v", "ls vertebrates/"},
		{"/taxa", "ls ./v", "ls ./vertebrates/"},
		{"/taxa", "ls vertebrates/m", "ls vertebrates/mammals/"},
		{"/taxa/vertebrates/mammals/whales", "ls o", "ls orca "},
		{"/taxa/vertebrates/mammals/whales", "./o", "./orca "},
		{"/taxa/vertebrates", "ls mammals/whales/o", "ls mammals/whales/orca "},
	} {
		done := completing(t, root, entry.dir)
		if got := finish(done, entry.line); got != entry.want {
			t.Errorf("%s: %q became %q, want %q", entry.dir, entry.line, got,
				entry.want)
		}
	}
}

// TestAViewDoesNotOfferWhatIsNotInIt
//
//	tests: viewOptions
//	behaviour: inside a view other taxa's items, checkout files and words above the top are not offered
//	added: 2026-12-09
//	anti-test of: TestAWordInsideAViewCompletesFromItsFoldersAndItems
//
// TestAViewDoesNotOfferWhatIsNotInIt is the anti-test: a constructor of
// another taxon, the checkout's own files, and a word that goes above the
// view's top, are not offered inside it.
func TestAViewDoesNotOfferWhatIsNotInIt(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, "/taxa/vertebrates/mammals/whales")
	for _, line := range []string{"./f", "cat alp", "cat ../../../../..",
		"cat ../../../../../a", "cat /taxa/v", "cat vertebrates/zz"} {
		if _, _, found := done.options(line, len(line)); len(found) != 0 {
			t.Errorf("%q offered %q", line, texts(found))
		}
	}
}

// parameterWords are the names of a constructor's parameters, as its
// long listing says them.
func parameterWords(t *testing.T, done *completer, dir, item string) []string {
	t.Helper()
	shown, at, _ := done.views(dir)
	lines, err := shown.detail(at, item)
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, line := range lines {
		words = append(words, strings.Fields(line)[0])
	}
	return words
}

// TestAfterAConstructorAWordWithDashesCompletesItsParameters
//
//	tests: parameterOptions
//	behaviour: after a constructor a word with dashes completes its parameters, narrowed by prefix
//	added: 2026-12-09
//
// TestAfterAConstructorAWordWithDashesCompletesItsParameters: the
// parameter names are those of its long listing, and a prefix narrows them.
func TestAfterAConstructorAWordWithDashesCompletesItsParameters(t *testing.T) {
	root, _ := completionFixture(t)
	dir := "/taxa/vertebrates/mammals/whales"
	done := completing(t, root, dir)
	want := parameterWords(t, done, dir, "orca")
	_, _, found := done.options("./orca --", 9)
	if !slices.Equal(texts(found), want) || len(want) < 2 {
		t.Errorf("offered %q, want %q", texts(found), want)
	}
	if got := finish(done, "./orca --see"); got != "./orca --seed " {
		t.Errorf("got %q", got)
	}
	line := "echo hi | ./orca --see"
	if got := finish(done, line); got != "echo hi | ./orca --seed " {
		t.Errorf("after a pipe got %q", got)
	}
}

// TestParametersAreOnlyOfferedAfterAConstructor
//
//	tests: parameterOptions
//	behaviour: parameters are not offered for a word without dashes, another command or an absent item
//	added: 2026-12-09
//	anti-test of: TestAfterAConstructorAWordWithDashesCompletesItsParameters
//
// TestParametersAreOnlyOfferedAfterAConstructor is the anti-test: with a
// word that has no dashes, after another command, for a constructor that
// is not here, and outside a view, nothing is offered.
func TestParametersAreOnlyOfferedAfterAConstructor(t *testing.T) {
	root, _ := completionFixture(t)
	dir := "/taxa/vertebrates/mammals/whales"
	done := completing(t, root, dir)
	for _, line := range []string{"./orca s", "ls --", "./fir --", "./nobody --",
		"--", "./../orca --", "./../../../../orca --"} {
		if _, _, found := done.options(line, len(line)); len(found) != 0 {
			t.Errorf("%q offered %q", line, texts(found))
		}
	}
	outside := completing(t, root, root)
	if _, _, found := outside.options("./orca --", 9); len(found) != 0 {
		t.Errorf("outside a view offered %q", texts(found))
	}
}

// TestUnsafeWordsAreNotCompleted
//
//	tests: completer.completions, completer.options
//	behaviour: a word with a quote, an escape or an expansion is left to the shell
//	added: 2026-12-09
//
// TestUnsafeWordsAreNotCompleted: a word with a quote, an escape or an
// expansion is the shell's to read, and is left alone.
func TestUnsafeWordsAreNotCompleted(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	for _, line := range []string{"cat 'al", `cat "al`, `cat \al`, "cat $HO",
		"cat al*"} {
		if got := candidates(done, line); len(got) != 0 {
			t.Errorf("%q offered %v", line, got)
		}
	}
}

// TestTheWordBeforeTheCursorIsTheOneCompleted
//
//	tests: completer.completions
//	behaviour: with the cursor mid-line the candidates are for the word before the cursor
//	added: 2026-12-09
//
// TestTheWordBeforeTheCursorIsTheOneCompleted: with the cursor in the
// middle of a line, the candidates are for the word before it.
func TestTheWordBeforeTheCursorIsTheOneCompleted(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	line := []rune("cat alph foo")
	offered := done.completions(line, len("cat alph"))
	var values []string
	offered.EachValue(func(each readline.Completion) readline.Completion {
		values = append(values, each.Value)
		return each
	})
	if !slices.Equal(values, []string{"alpha.txt ", "alphabet/"}) {
		t.Errorf("offered %q", values)
	}
}

// TestCompletionNeverRunsACommand
//
//	tests: completer.completions
//	behaviour: completing a line that would delete a file leaves the file and the shell silent
//	added: 2026-12-09
//
// TestCompletionNeverRunsACommand: completing a line that would delete a
// file leaves the file, and the shell says nothing.
func TestCompletionNeverRunsACommand(t *testing.T) {
	root, _ := completionFixture(t)
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	done := inside.completer()
	if got := finish(done, "rm alpha.t"); got != "rm alpha.txt " {
		t.Errorf("got %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "alpha.txt")); err != nil ||
		out.Len() != 0 {
		t.Errorf("a file was touched (%v) or something was said: %q", err,
			out.String())
	}
}

// TestTheCandidatesCarryTheirRolesColours
//
//	tests: completer.style, completer.completions
//	behaviour: folder and item candidates carry their role's style, a command or file none
//	added: 2026-12-09
//
// TestTheCandidatesCarryTheirRolesColours: a folder and an item are given
// their roles' colours, as the parameters of the style, and a command or
// a file none.
func TestTheCandidatesCarryTheirRolesColours(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, "/taxa/vertebrates/mammals/whales")
	folder := strings.Join(done.look.roles[roleFolder], ";")
	item := strings.Join(done.look.roles[roleItem], ";")
	if got := candidates(done, "./o"); len(got) != 1 || got[0].Style != item ||
		got[0].Display != "orca" || item == "" {
		t.Errorf("item candidates %+v, want style %q", got, item)
	}
	done.here = func() string { return "/taxa" }
	got := candidates(done, "ls v")
	if len(got) != 1 || got[0].Style != folder ||
		got[0].Display != "vertebrates/" {
		t.Errorf("folder candidates %+v, want style %q", got, folder)
	}
	if got := candidates(done, "inc"); len(got) != 1 || got[0].Style != "" {
		t.Errorf("a command was styled: %+v", got)
	}
}

// TestTheCandidatesAreNotColouredWithoutRoles
//
//	tests: completer.style, completer.completions
//	behaviour: with no roles painted folder and item candidates have no style
//	added: 2026-12-09
//	anti-test of: TestTheCandidatesCarryTheirRolesColours
//
// TestTheCandidatesAreNotColouredWithoutRoles is the anti-test: with no
// roles painted, a folder and an item have no style.
func TestTheCandidatesAreNotColouredWithoutRoles(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, "/taxa")
	done.look = painter{}
	for _, line := range []string{"ls v", "ls c"} {
		got := candidates(done, line)
		if len(got) != 1 || got[0].Style != "" {
			t.Errorf("%q candidates %+v", line, got)
		}
	}
	done.here = func() string { return "/taxa/vertebrates/mammals/whales" }
	if got := candidates(done, "./o"); len(got) != 1 || got[0].Style != "" {
		t.Errorf("item candidates %+v", got)
	}
}

// TestDrawnWordsOnlyOfferWhatStartsWithThem
//
//	tests: completer.options, completer.completions
//	behaviour: every candidate starts with the word typed, and a word names are found for is offered some
//	added: 2026-12-09
//
// TestDrawnWordsOnlyOfferWhatStartsWithThem is the property that every
// candidate starts with the word typed, in the root, in a folder and in
// a view, whatever the word.
func TestDrawnWordsOnlyOfferWhatStartsWithThem(t *testing.T) {
	root, _ := completionFixture(t)
	dirs := []string{root, filepath.Join(root, "plain"), "/taxa",
		"/taxa/vertebrates/mammals/whales"}
	done := completing(t, root, root)
	rapid.Check(t, func(t *rapid.T) {
		dir := rapid.SampledFrom(dirs).Draw(t, "dir")
		done.here = func() string { return dir }
		line := rapid.StringMatching(`[a-z]{0,3}( [a-z./-]{0,8}){0,2}`).Draw(t,
			"line")
		head, word, found := done.options(line, len(line))
		for _, each := range found {
			if !strings.HasPrefix(each.text, word) {
				t.Fatalf("%q at %s offered %q for %q", line, dir, each.text,
					word)
			}
		}
		for _, each := range candidates(done, line) {
			if !strings.HasPrefix(each.Value, word) {
				t.Fatalf("%q at %s was handed %q for %q", line, dir,
					each.Value, word)
			}
		}
		if head+word != line {
			t.Fatalf("%q split into %q and %q", line, head, word)
		}
	})
	done.here = func() string { return root }
	for _, line := range []string{"cat alph", "inc"} {
		if len(candidates(done, line)) == 0 {
			t.Errorf("%q was offered nothing, and names start with it", line)
		}
	}
}

// TestNothingOutsideTheCheckoutIsEverOffered
//
//	tests: fileOptions, belowTop
//	behaviour: every path word offered from any folder stays in the checkout, secret never offered
//	added: 2026-12-09
//
// TestNothingOutsideTheCheckoutIsEverOffered is the property that every
// word offered for a path, from any folder, stays in the checkout, and
// that the file outside is never offered.
func TestNothingOutsideTheCheckoutIsEverOffered(t *testing.T) {
	root, _ := completionFixture(t)
	dirs := []string{root, filepath.Join(root, "plain"),
		filepath.Join(root, "manufacture/animals")}
	done := completing(t, root, root)
	pieces := []string{"../", "./", "plain/", "escape/", "inner/", "alpha",
		"/", "..", "a", "s", "manufacture/", "animals/", "whales/"}
	rapid.Check(t, func(t *rapid.T) {
		dir := rapid.SampledFrom(dirs).Draw(t, "dir")
		done.here = func() string { return dir }
		word := strings.Join(rapid.SliceOfN(rapid.SampledFrom(pieces), 0,
			5).Draw(t, "pieces"), "")
		for _, each := range candidates(done, "cat "+word) {
			target := absolute(dir, strings.TrimSuffix(each.Value, " "))
			if !withinCheckout(root, target) || strings.Contains(each.Value,
				"secret") {
				t.Fatalf("%q from %s offered %q", word, dir, each.Value)
			}
		}
	})
}

// TestTheShellsCommandNamesAreOneListOfWhatItRuns
//
//	tests: shell.commandNames
//	behaviour: every name in the command list is one commands.go dispatches, listed once and offered
//	added: 2026-12-09
//
// TestTheShellsCommandNamesAreOneListOfWhatItRuns: every name in the
// list, not some of them, is one commands.go names, and each is offered.
func TestTheShellsCommandNamesAreOneListOfWhatItRuns(t *testing.T) {
	dispatch, err := os.ReadFile("commands.go")
	if err != nil {
		t.Fatal(err)
	}
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var constants strings.Builder
	for _, file := range sources {
		if !strings.HasSuffix(file, "_test.go") {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			constants.Write(raw)
		}
	}
	root, _ := completionFixture(t)
	offered := completing(t, root, root).names()
	for _, name := range slashCommands {
		named := strings.Contains(string(dispatch), strconv.Quote(name))
		for _, found := range regexp.MustCompile(`(\w+)\s*=\s*`+
			regexp.QuoteMeta(strconv.Quote(name))).FindAllStringSubmatch(
			constants.String(), -1) {
			named = named || regexp.MustCompile(`\b`+found[1]+`\b`).Match(dispatch)
		}
		if !named || !slices.Contains(offered, name) {
			t.Errorf("%s is not dispatched by commands.go and offered", name)
		}
	}
	if unique := slices.Compact(slices.Sorted(slices.Values(
		slashCommands))); len(slashCommands) != len(unique) {
		t.Errorf("a name is listed twice: %q", slashCommands)
	}
}

// buildersPattern finds the names in turtle's table of programs.
var buildersPattern = regexp.MustCompile(
	`(?m)^\t"([a-z0-9]+)":\s+[a-z0-9]+\.New,`)

// turtleTable is the programs of the turtle module in use, read from its
// source, and the six that the interpreter's own commands shadow.
func turtleTable(t *testing.T) []string {
	t.Helper()
	root := moduleFolder(t, "charm.land/turtle/shcoreutils")
	source, err := os.ReadFile(filepath.Join(root, "coreutils.go"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, found := range buildersPattern.FindAllStringSubmatch(string(source),
		-1) {
		want = append(want, found[1])
	}
	want = append(want, "echo", "false", "printf", "pwd", "test", "true")
	slices.Sort(want)
	return want
}

// TestTheTurtleProgramsAreTheTurtleModulesOwn
//
//	tests: shell.commandNames
//	behaviour: the programs list is the turtle module's table plus the six the interpreter shadows
//	added: 2026-12-09
//
// It is the guard on the list of programs: the table of the turtle module
// in use, and the six that the interpreter's own commands shadow.
func TestTheTurtleProgramsAreTheTurtleModulesOwn(t *testing.T) {
	want := turtleTable(t)
	if !slices.Equal(want, turtlePrograms) {
		t.Errorf("turtle has %d programs and the list has %d:\n%q\n%q",
			len(want), len(turtlePrograms), want, turtlePrograms)
	}
}

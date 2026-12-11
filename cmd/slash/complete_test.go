package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
		fixtureOwner)}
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

// TestAHiddenNameIsOfferedToAWordThatStartsWithADot is the anti-test of
// the hidden names above.
func TestAHiddenNameIsOfferedToAWordThatStartsWithADot(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	_, _, found := done.options("cat .", 5)
	if !slices.Contains(texts(found), ".hidden") ||
		!slices.Contains(texts(found), ".git/") {
		t.Errorf("a dot offered %q", texts(found))
	}
}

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
}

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

// TestTheShellsCommandNamesAreOneListOfWhatItRuns: every name in the
// list is one commands() has a case for, and each is offered.
func TestTheShellsCommandNamesAreOneListOfWhatItRuns(t *testing.T) {
	source, err := os.ReadFile("commands.go")
	if err != nil {
		t.Fatal(err)
	}
	for name, identifier := range map[string]string{whatCommand: "whatCommand",
		modelCommand: "modelCommand", setCommand: "setCommand",
		slayerCommand: "slayerCommand", preflightCommand: "preflightCommand",
		incomingCommand: "incomingCommand", rashCommand: "rashCommand"} {
		if !strings.Contains(string(source), "case "+identifier+":") ||
			!slices.Contains(slashCommands, name) {
			t.Errorf("%s is not dispatched and listed", name)
		}
	}
	names := slices.Sorted(slices.Values(slashCommands))
	unique := slices.Compact(names)
	if len(slashCommands) != len(unique) {
		t.Errorf("a name is listed twice: %q", slashCommands)
	}
}

// buildersPattern finds the names in turtle's table of programs.
var buildersPattern = regexp.MustCompile(
	`(?m)^\t"([a-z0-9]+)":\s+[a-z0-9]+\.New,`)

// TestTheTurtleProgramsAreTheTurtleModulesOwn is the guard on the list of
// programs: it is the table of the turtle module in use, and the six that
// the interpreter's own commands shadow.
func TestTheTurtleProgramsAreTheTurtleModulesOwn(t *testing.T) {
	command := exec.CommandContext(context.Background(), "go", "list", "-m",
		"-f", "{{.Dir}}", "charm.land/turtle/shcoreutils")
	command.Env = append(os.Environ(), "GOWORK=off")
	dir, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	root := strings.TrimSpace(string(dir))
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
	if !slices.Equal(want, turtlePrograms) {
		t.Errorf("turtle has %d programs and the list has %d:\n%q\n%q",
			len(want), len(turtlePrograms), want, turtlePrograms)
	}
}

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// TestAWordAfterTaxaCompletesFromTheTaxaView
//
//	tests: completer.arguments, taxaView.arguments
//	behaviour: after the word taxa a word completes from the taxon view's own subcommands
//	added: 2026-12-11
func TestAWordAfterTaxaCompletesFromTheTaxaView(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	if got := finish(done, "taxa se"); got != "taxa search " {
		t.Errorf("taxa se became %q", got)
	}
}

// TestAWordAfterAnotherCommandIsNotTheTaxaViews
//
//	tests: completer.arguments
//	behaviour: the same word after another command is a path and gets no taxa subcommand
//	added: 2026-12-11
//	anti-test of: TestAWordAfterTaxaCompletesFromTheTaxaView
func TestAWordAfterAnotherCommandIsNotTheTaxaViews(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	if got := finish(done, "ls se"); got == "ls search " {
		t.Errorf("ls se became %q", got)
	}
	if got := candidates(done, "ls se"); len(got) != 1 ||
		!strings.HasPrefix(got[0].Value, "sets/") {
		t.Errorf("ls se offered %+v", got)
	}
}

// TestAPlainWordBesideAnUnsafeOneIsCompleted
//
//	tests: completer.completions, completer.options
//	behaviour: a plain word completes where the same word with a quote in front is left alone
//	added: 2026-12-11
//	anti-test of: TestUnsafeWordsAreNotCompleted
func TestAPlainWordBesideAnUnsafeOneIsCompleted(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	for line, want := range map[string]string{"cat alphab": "cat alphabet/",
		"cat alpha.": "cat alpha.txt "} {
		if got := finish(done, line); got != want {
			t.Errorf("%q became %q, want %q", line, got, want)
		}
	}
}

// TestTheWordAtTheEndOfTheLineIsTheOneCompleted
//
//	tests: completer.completions
//	behaviour: with the cursor at the end of the line the last word is the one completed
//	added: 2026-12-11
//	anti-test of: TestTheWordBeforeTheCursorIsTheOneCompleted
func TestTheWordAtTheEndOfTheLineIsTheOneCompleted(t *testing.T) {
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	if got := finish(done, "cat alphab"); got != "cat alphabet/" {
		t.Errorf("the last word became %q", got)
	}
	if got := candidates(done, "cat alph foo"); len(got) != 0 {
		t.Errorf("the last word foo offered %+v", got)
	}
}

// TestARunLineDeletesWhatCompletionLeaves
//
//	tests: completer.completions, shell.loop
//	behaviour: the line completion finished does delete the file when it is then run
//	added: 2026-12-11
//	anti-test of: TestCompletionNeverRunsACommand
func TestARunLineDeletesWhatCompletionLeaves(t *testing.T) {
	// A shell whose rm deleted nothing passes the positive, which only
	// completes, and fails here by leaving the file.
	root, _ := completionFixture(t)
	var out strings.Builder
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	line := finish(inside.completer(), "rm alpha.t")
	inside.loop(context.Background(), scripted(strings.NewReader(
		line+"\n"), &out))
	if _, err := os.Stat(filepath.Join(root, "alpha.txt")); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}
}

// TestWordsNothingStartsWithAreNeverOffered
//
//	tests: completer.options, completer.completions
//	behaviour: a word that no command, path or item starts with gets no candidate anywhere
//	added: 2026-12-11
//	anti-test of: TestDrawnWordsOnlyOfferWhatStartsWithThem
func TestWordsNothingStartsWithAreNeverOffered(t *testing.T) {
	// A completer that offered the word itself when nothing matched
	// passes the positive, whose candidates all start with the word, and
	// fails here.
	root, _ := completionFixture(t)
	dirs := []string{root, filepath.Join(root, "plain"), "/taxa",
		"/taxa/vertebrates/mammals/whales"}
	done := completing(t, root, root)
	rapid.Check(t, func(t *rapid.T) {
		dir := rapid.SampledFrom(dirs).Draw(t, "dir")
		done.here = func() string { return dir }
		word := "zq" + rapid.StringMatching(`[a-z]{0,4}`).Draw(t, "rest")
		for _, line := range []string{"cat " + word, word} {
			if got := candidates(done, line); len(got) != 0 {
				t.Fatalf("%q at %s offered %+v", line, dir, got)
			}
		}
	})
}

// TestWhatIsInTheCheckoutIsEverOfferedFromItsPrefix
//
//	tests: fileOptions
//	behaviour: every visible name in a checkout folder is offered for any prefix of it
//	added: 2026-12-11
//	anti-test of: TestNothingOutsideTheCheckoutIsEverOffered
func TestWhatIsInTheCheckoutIsEverOfferedFromItsPrefix(t *testing.T) {
	root, _ := completionFixture(t)
	dirs := []string{root, filepath.Join(root, "plain"),
		filepath.Join(root, "undocumented")}
	done := completing(t, root, root)
	rapid.Check(t, func(t *rapid.T) {
		dir := rapid.SampledFrom(dirs).Draw(t, "dir")
		done.here = func() string { return dir }
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, ".") && !strings.Contains(name, " ") &&
				name != "escape" && name != "dangling" {
				names = append(names, name)
			}
		}
		name := rapid.SampledFrom(names).Draw(t, "name")
		prefix := name[:rapid.IntRange(1, len(name)).Draw(t, "length")]
		found := false
		for _, each := range candidates(done, "cat "+prefix) {
			found = found || strings.HasPrefix(each.Value, name)
		}
		if !found {
			t.Fatalf("%q in %s did not offer %q", prefix, dir, name)
		}
	})
}

// TestNamesTheShellDoesNotRunAreNotInTheCommandList
//
//	tests: shell.commandNames
//	behaviour: names left to turtle are offered once and are not in slash's own command list
//	added: 2026-12-11
//	anti-test of: TestTheShellsCommandNamesAreOneListOfWhatItRuns
func TestNamesTheShellDoesNotRunAreNotInTheCommandList(t *testing.T) {
	// A commandNames that listed turtle's programs twice passes the
	// positive, which only asks that slash's names are offered, and
	// fails here.
	root, _ := completionFixture(t)
	inside, err := open(root, root, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	offered := inside.commandNames()
	for _, name := range []string{"ls", "cat", "grep", "wc", "head"} {
		count := 0
		for _, each := range offered {
			if each == name {
				count++
			}
		}
		if slices.Contains(slashCommands, name) || count != 1 {
			t.Errorf("%s is listed as slash's own or not offered once", name)
		}
	}
}

// TestTheFirstWordIsOfferedNothingElseThanTheLists
//
//	tests: shell.commandNames
//	behaviour: the names a first word may be are slash's list, the views' titles and turtle's own table
//	added: 2026-12-11
//	anti-test of: TestTheTurtleProgramsAreTheTurtleModulesOwn
func TestTheFirstWordIsOfferedNothingElseThanTheLists(t *testing.T) {
	// A commandNames that also offered a program found on PATH passes the
	// positive, which reads only the list, and fails here. The turtle
	// names come from the module's source, not from the package.
	root, _ := completionFixture(t)
	done := completing(t, root, root)
	want := append(append([]string{taxaWord}, slashCommands...), turtleTable(t)...)
	slices.Sort(want)
	want = slices.Compact(want)
	if got := done.names(); !slices.Equal(got, want) {
		t.Errorf("names are %q, want %q", got, want)
	}
}

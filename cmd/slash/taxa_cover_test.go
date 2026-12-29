package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// taxaMockView is a view that says its title is "mock", for the shell
// to mount at /mock.
func taxaMockView(t *testing.T) *Mockview {
	t.Helper()
	shown := NewMockview(gomock.NewController(t))
	shown.EXPECT().title().Return("mock").AnyTimes()
	return shown
}

// taxaFixtureView is the taxon view of the fixture at root, over the
// fixture kinds, with the manufactory found beside them.
func taxaFixtureView(t *testing.T, root string) *taxaView {
	t.Helper()
	return taxaViewOf(root, []string{"orca", "fir", "stray"}, fixtureOwner,
		fixtureLookup(t, root))
}

// TestTaxaUnknownPlaceSaysTheGap
//
//	tests: taxaView.note, taxaView.paragraphOf
//	behaviour: a place that is no taxon says the gap words, and the top says the view
//	added: 2026-12-11
//	anti-test of: TestTaxaSaysWhatATaxonIs
func TestTaxaUnknownPlaceSaysTheGap(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	if got := shown.paragraphOf("nowhere"); got != noDocWords {
		t.Errorf("paragraphOf(nowhere) = %q", got)
	}
	if got := shown.note("nowhere"); got != noDocWords {
		t.Errorf("note(nowhere) = %q", got)
	}
	if got := shown.note(""); got != taxaNote {
		t.Errorf("note of the top = %q", got)
	}
	if _, err := shown.list("nowhere"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("list(nowhere) gave %v", err)
	}
}

// TestFirstSentenceKeepsATextWithNoStopWhole
//
//	tests: firstSentence
//	behaviour: a text with no full stop and a space after it is kept whole
//	added: 2026-12-11
//	anti-test of: TestTaxaHelp
func TestFirstSentenceKeepsATextWithNoStopWhole(t *testing.T) {
	if got := firstSentence("The whale maker"); got != "The whale maker" {
		t.Errorf("firstSentence cut %q", got)
	}
	if got := firstSentence("One.Two. Three"); got != "One.Two." {
		t.Errorf("firstSentence of a dotted word gave %q", got)
	}
}

// TestTaxaWhatIfChangesWithItsOptions
//
//	tests: whatIf
//	behaviour: the same seed with another pose gives another stanza naming that pose
//	added: 2026-12-11
//	anti-test of: TestTaxaWhatIfIsDeterministic
func TestTaxaWhatIfChangesWithItsOptions(t *testing.T) {
	swim, _, _ := runOrca(t, "--seed 3 --pose swim")
	hop, _, _ := runOrca(t, "--seed 3 --pose spy-hop")
	if swim == hop {
		t.Fatal("two poses gave the same text")
	}
	wants(t, swim, "pose: swim")
	wants(t, hop, "pose: spy-hop")
}

// TestTaxaConstructorsDoNotRunOutsideTheView
//
//	tests: shell.guard, shell.viewRun
//	behaviour: a constructor name typed in the checkout is no command and prints no usage
//	added: 2026-12-11
//	anti-test of: TestTaxaWorksInASubstitution
func TestTaxaConstructorsDoNotRunOutsideTheView(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "./orca --help 2>&1\n")
	if strings.Contains(out, "usage: ./orca") {
		t.Errorf("a constructor ran outside the view:\n%s", out)
	}
}

// TestTaxaPaintsItsListingOnATerminalTheme
//
//	tests: shell.painterFor, shell.viewList
//	behaviour: a painted shell colours the view's listing with escape sequences
//	added: 2026-12-11
//	anti-test of: TestTaxaHasNoColourInAPipe
func TestTaxaPaintsItsListingOnATerminalTheme(t *testing.T) {
	out, _ := paintedView(t, "taxa\ncd vertebrates/mammals/whales\nls\n")
	if !strings.Contains(out, "\x1b[") {
		t.Errorf("no colour on a painted shell:\n%q", out)
	}
}

// TestTaxaIgnoresAManufactoryTheCheckoutDoesNotRequire
//
//	tests: taxaView.resolveDir, manufactoryLookup.where
//	behaviour: with no manufactory found the view is empty, though the checkout holds one, and says why once
//	added: 2026-12-11
//	anti-test of: TestTaxaNeverReadsAboveTheRoot
func TestTaxaIgnoresAManufactoryTheCheckoutDoesNotRequire(t *testing.T) {
	// A view that read root/manufactory after the lookup failed passes
	// the positive, where the lookup answers, and fails here.
	root := taxaFixture(t)
	shown := taxaViewOf(root, []string{"orca", "fir"}, fixtureOwner,
		failingLookup(t, root))
	out := inView(t, root, shown, "taxa 2>&1\nls\ncd /\ntaxa 2>&1\nls\n")
	if strings.Contains(out, "conifers/") || strings.Contains(out, "vertebrates/") {
		t.Errorf("the view read a manufactory no one named:\n%s", out)
	}
	if got := strings.Count(out, "slash: the manufactory is not found from "+
		root+": not a known dependency"); got != 1 {
		t.Errorf("the failure was said %d times, want once:\n%s", got, out)
	}
}

// failingLookup is the lookup of a checkout whose go command says it does
// not require the manufactory.
func failingLookup(t *testing.T, root string) *manufactoryLookup {
	t.Helper()
	runner := modelmocks.NewMockRunner(gomock.NewController(t))
	runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		manufactoryCommand, gomock.Any()).Return(nil,
		errors.New("not a known dependency")).AnyTimes()
	tools := loopTools(func() (model.Runner, model.Opener) {
		return runner, nil
	})
	return newManufactoryLookup(root, &tools)
}

// TestTaxaSearchSaysWhenTheManufactoryIsNotFound
//
//	tests: taxaView.paths, manufactoryLookup.tell, shell.taxaOnce
//	behaviour: taxa search says why the manufactory is not found, once, in which-model's words
//	added: 2026-12-11
func TestTaxaSearchSaysWhenTheManufactoryIsNotFound(t *testing.T) {
	root := taxaFixture(t)
	shown := taxaViewOf(root, []string{"orca", "fir"}, fixtureOwner,
		failingLookup(t, root))
	out := inView(t, root, shown, "taxa search orca 2>&1\ntaxa search fir 2>&1\n")
	if got := strings.Count(out, "slash: the manufactory is not found from "+
		root+": not a known dependency"); got != 1 {
		t.Errorf("the failure was said %d times, want once:\n%s", got, out)
	}
	if strings.Contains(out, "slash: slash:") ||
		strings.Count(out, "No constructors match") != 2 {
		t.Errorf("a double prefix, or the search did not answer:\n%s", out)
	}
}

// TestTaxaSearchIsSilentWhenTheManufactoryIsFound
//
//	tests: taxaView.paths, manufactoryLookup.tell, shell.taxaOnce
//	behaviour: taxa search with the manufactory found says nothing of it and lists the match
//	added: 2026-12-11
//	anti-test of: TestTaxaSearchSaysWhenTheManufactoryIsNotFound
func TestTaxaSearchIsSilentWhenTheManufactoryIsFound(t *testing.T) {
	// A tell that spoke on every search passes the positive, whose
	// lookup fails, and fails here.
	root := taxaFixture(t)
	out := inFixture(t, root, "taxa search orca 2>&1\n")
	if strings.Contains(out, "manufactory is not found") ||
		!strings.Contains(out, "orca") {
		t.Errorf("a found manufactory was reported or the match is missing:\n%s", out)
	}
}

// TestTaxaViewFileSystemReadsItsEntries
//
//	tests: viewFS.ReadDir, viewFS.Open, viewFS.Lstat, viewFS.ReadLink, viewFile.ReadDir
//	behaviour: the view as a file system lists, opens and stats its entries and has no links
//	added: 2026-12-11
//	anti-test of: TestTaxaViewIsReadOnly
func TestTaxaViewFileSystemReadsItsEntries(t *testing.T) {
	fsys := viewFS{shown: taxaFixtureView(t, taxaFixture(t))}
	top := "/" + taxaWord
	entries, err := fsys.ReadDir(top)
	if err != nil || len(entries) != 2 || entries[0].Name() != "conifers" {
		t.Fatalf("ReadDir of the top gave %v, %v", entries, err)
	}
	if _, err := fsys.ReadDir("/etc"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadDir of /etc gave %v", err)
	}
	info, err := fsys.Lstat(top + "/vertebrates")
	if err != nil || !info.IsDir() || info.Mode() != directoryMode {
		t.Errorf("Lstat of a taxon gave %v, %v", info, err)
	}
	if _, err := fsys.ReadLink(top); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("ReadLink gave %v", err)
	}
	if _, err := fsys.Open("/etc"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open of /etc gave %v", err)
	}
	taxaReadsTheTopInPieces(t, fsys, top)
	taxaReadsAnItem(t, fsys, top+"/vertebrates/mammals/whales/orca")
}

// taxaReadsTheTopInPieces opens the top and reads its entries one at a
// time, then all that remain.
func taxaReadsTheTopInPieces(t *testing.T, fsys viewFS, top string) {
	t.Helper()
	file, err := fsys.Open(top)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := file.(fs.ReadDirFile).ReadDir(1)
	rest, _ := file.(fs.ReadDirFile).ReadDir(-1)
	if len(first) != 1 || len(rest) != 1 || first[0].Name() != "conifers" ||
		rest[0].Name() != "vertebrates" {
		t.Errorf("ReadDir in pieces gave %v then %v", first, rest)
	}
}

// taxaReadsAnItem opens an item: it has no bytes, and its entry is its
// information.
func taxaReadsAnItem(t *testing.T, fsys viewFS, name string) {
	t.Helper()
	file, err := fsys.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := file.Read(make([]byte, 1)); got != 0 || err != io.EOF {
		t.Errorf("Read gave %d, %v", got, err)
	}
	if info, err := file.Stat(); err != nil || info.Name() != "orca" ||
		info.Size() != 0 || !info.ModTime().IsZero() || info.Sys() != nil {
		t.Errorf("Stat gave %v, %v", info, err)
	}
	if err := file.Close(); err != nil {
		t.Errorf("Close gave %v", err)
	}
	entry := viewEntry{name: "x"}
	if got, err := entry.Info(); err != nil || got != fs.FileInfo(entry) ||
		entry.Type() != 0 || (viewEntry{dir: true}).Type() != fs.ModeDir {
		t.Errorf("entry information is %v, %v", got, err)
	}
}

// TestTaxaSearchFindsNothingAndRefusesBadUsage
//
//	tests: shell.taxaOnce
//	behaviour: taxa search with no match, no term, or help with more words says so
//	added: 2026-12-11
//	anti-test of: TestTaxaSearchPathsOpenFromOutsideTheBrowser
func TestTaxaSearchFindsNothingAndRefusesBadUsage(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa search zzzz\n"+
		"taxa search 2>&1\ntaxa help extra 2>&1\ntaxa help\n"+
		"taxa nowhere/x 2>&1\n")
	wants(t, out, `No constructors match "zzzz".`, "usage: taxa search TERM",
		"usage: taxa help", "taxa search TERM           Find constructors",
		"no taxa item nowhere/x")
}

// TestTaxaCompletesItsArguments
//
//	tests: taxaView.arguments
//	behaviour: the view completes its two words, and a constructor by name or full path
//	added: 2026-12-11
func TestTaxaCompletesItsArguments(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	words := []string{taxaWord}
	for word, want := range map[string]string{"": "help search", "s": "search",
		"orc": "orca"} {
		var got []string
		for _, each := range shown.arguments(words, word) {
			got = append(got, each.text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("arguments(%q) = %v; want %q", word, got, want)
		}
	}
}

// TestTaxaCompletesNothingForAFurtherWord
//
//	tests: taxaView.arguments
//	behaviour: a second word, or a word no constructor starts with, completes to nothing
//	added: 2026-12-11
//	anti-test of: TestTaxaCompletesItsArguments
func TestTaxaCompletesNothingForAFurtherWord(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	if got := shown.arguments([]string{taxaWord, "search"}, "o"); got != nil {
		t.Errorf("a second word completed to %v", got)
	}
	if got := shown.arguments([]string{taxaWord}, "zzz"); len(got) != 0 {
		t.Errorf("an unknown word completed to %v", got)
	}
	if got := shown.arguments([]string{taxaWord}, "vertebrates/m"); len(got) != 0 {
		t.Errorf("a path word completed to %v", got)
	}
}

// TestTaxaFilesAConstructorUnderItsOwnersFolder
//
//	tests: taxaViewOf
//	behaviour: a kind a manufactory package owns is filed under its manufactory folder
//	added: 2026-12-11
func TestTaxaFilesAConstructorUnderItsOwnersFolder(t *testing.T) {
	shown := taxaViewOf("", []string{"a", "d"}, func(kind string) (string, bool) {
		return manufactoryModule + "/manufacture/animals/x", kind == "a"
	}, nil)
	folder := "manufactory/manufacture/animals/x"
	if got := shown.owned[folder]; len(got) != 1 || got[0] != "a" {
		t.Errorf("owned = %v", shown.owned)
	}
}

// TestTaxaFilesASlayerPackageBelowTheCheckout
//
//	tests: taxaViewOf
//	behaviour: a kind of a slayer package is filed at its folder, and others are not filed
//	added: 2026-12-11
//	anti-test of: TestTaxaFilesAConstructorUnderItsOwnersFolder
func TestTaxaFilesASlayerPackageBelowTheCheckout(t *testing.T) {
	shown := taxaViewOf("", []string{"b", "c", "d"},
		func(kind string) (string, bool) {
			return map[string]string{"b": moduleName + "/set/y",
				"c": "example.invalid/other/z"}[kind], kind != "d"
		}, nil)
	if len(shown.owned) != 1 || shown.owned["set/y"][0] != "b" {
		t.Errorf("owned = %v", shown.owned)
	}
}

// TestTaxaResolvesAFolderOfTheCheckoutBelowTheRoot
//
//	tests: taxaView.resolveDir
//	behaviour: a folder that is not the manufactory's is below the checkout root
//	added: 2026-12-11
func TestTaxaResolvesAFolderOfTheCheckoutBelowTheRoot(t *testing.T) {
	root := taxaFixture(t)
	shown := taxaFixtureView(t, root)
	base, place := shown.resolveDir("geometry")
	if base != root || place != filepath.Join(root, "geometry") {
		t.Errorf("resolveDir gave %q, %q", base, place)
	}
}

// TestTaxaResolvesAManufactoryFolderBelowTheModule
//
//	tests: taxaView.resolveDir
//	behaviour: a manufactory folder is below the module folder the lookup names
//	added: 2026-12-11
//	anti-test of: TestTaxaResolvesAFolderOfTheCheckoutBelowTheRoot
func TestTaxaResolvesAManufactoryFolderBelowTheModule(t *testing.T) {
	root := taxaFixture(t)
	shown := taxaFixtureView(t, root)
	base, place := shown.resolveDir("manufactory/manufacture/plants")
	module := filepath.Join(root, "manufactory")
	if base != module || place != filepath.Join(module, "manufacture", "plants") {
		t.Errorf("resolveDir gave %q, %q", base, place)
	}
}

// TestTaxaFolderOfNamesATaxonsFolder
//
//	tests: taxaView.folderOf
//	behaviour: a path below the top names the folder of the taxon it reaches
//	added: 2026-12-11
func TestTaxaFolderOfNamesATaxonsFolder(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	folder, found := shown.folderOf("vertebrates/mammals/whales")
	if !found || folder != whaleFolder {
		t.Errorf("folderOf = %q, %v", folder, found)
	}
}

// TestTaxaFolderOfRefusesAWayOutOfTheTree
//
//	tests: taxaView.folderOf
//	behaviour: the top, dot parts, empty parts and unknown names are no taxon
//	added: 2026-12-11
//	anti-test of: TestTaxaFolderOfNamesATaxonsFolder
func TestTaxaFolderOfRefusesAWayOutOfTheTree(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	for _, dir := range []string{"", "..", "vertebrates/../x", "a//b", ".",
		"nowhere"} {
		if folder, found := shown.folderOf(dir); found {
			t.Errorf("folderOf(%q) = %q", dir, folder)
		}
	}
}

// TestTaxaDetailListsTheParametersOfAnOwnedItem
//
//	tests: taxaView.detail, taxaView.owns
//	behaviour: the taxon that owns a constructor lists its parameters, the seed first
//	added: 2026-12-11
func TestTaxaDetailListsTheParametersOfAnOwnedItem(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	lines, err := shown.detail("vertebrates/mammals/whales", "orca")
	if err != nil || len(lines) == 0 || !strings.HasPrefix(lines[0], "--seed") {
		t.Errorf("detail gave %v, %v", lines, err)
	}
}

// TestTaxaDetailAndRunRefuseAnItemNotOwned
//
//	tests: taxaView.detail, taxaView.run
//	behaviour: a taxon that does not own an item has no detail and refuses to run it
//	added: 2026-12-11
//	anti-test of: TestTaxaDetailListsTheParametersOfAnOwnedItem
func TestTaxaDetailAndRunRefuseAnItemNotOwned(t *testing.T) {
	shown := taxaFixtureView(t, taxaFixture(t))
	if _, err := shown.detail("vertebrates", "orca"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("detail gave %v", err)
	}
	var errs bytes.Buffer
	err := shown.run(interp.HandlerContext{Stderr: &errs}, "vertebrates", "orca", nil)
	if err == nil || !strings.Contains(errs.String(), "no constructor orca") {
		t.Errorf("run gave %v, %q", err, errs.String())
	}
}

// TestSeedNumberReadsAWholeNumber
//
//	tests: seedNumber
//	behaviour: a seed written as a number is read, whole or with a fraction
//	added: 2026-12-11
func TestSeedNumberReadsAWholeNumber(t *testing.T) {
	for text, want := range map[string]uint64{"3": 3, "7.0": 7, "0": 0} {
		if got, err := seedNumber(text); err != nil || got != want {
			t.Errorf("seedNumber(%q) = %d, %v", text, got, err)
		}
	}
}

// TestSeedNumberRefusesWhatIsNotANumber
//
//	tests: seedNumber
//	behaviour: a seed that is words, a hexadecimal integer or negative is refused
//	added: 2026-12-11
//	anti-test of: TestSeedNumberReadsAWholeNumber
func TestSeedNumberRefusesWhatIsNotANumber(t *testing.T) {
	for _, text := range []string{"abc", "0x10", "-1"} {
		if _, err := seedNumber(text); err == nil {
			t.Errorf("seedNumber(%q) was accepted", text)
		}
	}
}

// TestViewLongListsADirectoryAndAnItem
//
//	tests: shell.viewLong, longOf, writeItem
//	behaviour: ls -l names a directory's entries, an item with its detail, and the top
//	added: 2026-12-11
func TestViewLongListsADirectoryAndAnItem(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\nls -l\ncd vertebrates/mammals\n"+
		"ls -l whales\nls -l whales/orca\nls -l\n")
	wants(t, out, "conifers/\nvertebrates/\n", "orca\n  --seed",
		"whales/\n")
}

// TestViewLongRefusesWhatItCannotFind
//
//	tests: shell.viewLong, longOf, writeItem
//	behaviour: ls -l of a missing name fails, and a view's detail or listing error ends it
//	added: 2026-12-11
//	anti-test of: TestViewLongListsADirectoryAndAnItem
func TestViewLongRefusesWhatItCannotFind(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\nls -l nowhere 2>&1\necho status=$?\n")
	wants(t, out, "ls: nowhere:", "status=1")
	boom := errors.New("boom")
	shown := taxaMockView(t)
	shown.EXPECT().list("").Return([]viewEntry{{name: "item"},
		{name: "dir", dir: true}, {name: "two", dir: true}}, nil).AnyTimes()
	shown.EXPECT().detail("", "item").Return(nil, boom).AnyTimes()
	shown.EXPECT().list("dir").Return([]viewEntry{{name: "a", dir: true}},
		boom).AnyTimes()
	shown.EXPECT().list("two").Return([]viewEntry{{name: "it"}}, nil).AnyTimes()
	shown.EXPECT().detail("two", "it").Return(nil, boom).AnyTimes()
	for _, below := range []string{"item", "dir", "two"} {
		var written bytes.Buffer
		if err := longOf(&written, painter{}, shown, below); !errors.Is(err, boom) {
			t.Errorf("longOf(%s) gave %v", below, err)
		}
	}
}

// TestViewRunsAnItemByPath
//
//	tests: shell.viewRun
//	behaviour: ./dir/item runs the item of a directory below the shell's place
//	added: 2026-12-11
func TestViewRunsAnItemByPath(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals\n./whales/orca --help\n")
	wants(t, out, "usage: ./orca")
}

// TestViewRunRefusesAMissingItemAndADirectory
//
//	tests: shell.viewRun
//	behaviour: ./name refuses a name that is no item, and a directory
//	added: 2026-12-11
//	anti-test of: TestViewRunsAnItemByPath
func TestViewRunRefusesAMissingItemAndADirectory(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates\n./nope 2>&1\n./mammals 2>&1\n")
	wants(t, out, "./nope: no such item in taxa", "./mammals is a directory")
}

// TestViewGlobsItsEntries
//
//	tests: shell.readDir
//	behaviour: a glob in a view expands to the view's entries, not to files on disk
//	added: 2026-12-11
func TestViewGlobsItsEntries(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\necho *\n")
	wants(t, out, "\norca\n")
}

// TestViewReadDirOfAFailingViewGivesItsError
//
//	tests: shell.readDir
//	behaviour: reading a view's directory gives the view's error, and a disk one its files
//	added: 2026-12-11
//	anti-test of: TestViewGlobsItsEntries
func TestViewReadDirOfAFailingViewGivesItsError(t *testing.T) {
	boom := errors.New("boom")
	shown := taxaMockView(t)
	shown.EXPECT().list("").Return(nil, boom)
	inside := &shell{views: []view{shown}}
	if _, err := inside.readDir(t.Context(), "/mock"); !errors.Is(err, boom) {
		t.Errorf("readDir of the view gave %v", err)
	}
	folder := t.TempDir()
	put(t, folder, "file.txt", "x\n")
	entries, err := inside.readDir(t.Context(), folder)
	if err != nil || len(entries) != 1 {
		t.Errorf("readDir of the disk gave %v, %v", entries, err)
	}
}

// TestViewNoticeIsTheViewsNoteAsAComment
//
//	tests: shell.noticeOf
//	behaviour: entering a place in a view says its note as a comment, and a disk folder its page
//	added: 2026-12-11
func TestViewNoticeIsTheViewsNoteAsAComment(t *testing.T) {
	shown := taxaMockView(t)
	shown.EXPECT().note("here").Return("Words here.")
	root := t.TempDir()
	put(t, root, "docs/PACKAGE.md", "# docs\n\n**What it is.** Page words.\n")
	inside := &shell{root: root, views: []view{shown}}
	if got := inside.noticeOf("/mock/here"); got != comment("Words here.") {
		t.Errorf("noticeOf the view = %q", got)
	}
	if got := inside.noticeOf(root + "/docs"); got != "# Page words." {
		t.Errorf("noticeOf the disk = %q", got)
	}
}

// TestViewNoticeIsEmptyWhenTheViewSaysNothing
//
//	tests: shell.noticeOf
//	behaviour: a place whose note is empty says nothing at all
//	added: 2026-12-11
//	anti-test of: TestViewNoticeIsTheViewsNoteAsAComment
func TestViewNoticeIsEmptyWhenTheViewSaysNothing(t *testing.T) {
	shown := taxaMockView(t)
	shown.EXPECT().note("quiet").Return("")
	inside := &shell{root: t.TempDir(), views: []view{shown}}
	if got := inside.noticeOf("/mock/quiet"); got != "" {
		t.Errorf("noticeOf = %q", got)
	}
}

// TestViewLookupFindsAnEntryBelowItsTop
//
//	tests: lookup
//	behaviour: the top is a directory named for the view, and an entry is found by its path
//	added: 2026-12-11
func TestViewLookupFindsAnEntryBelowItsTop(t *testing.T) {
	shown := taxaMockView(t)
	shown.EXPECT().list("").Return([]viewEntry{{name: "item"}}, nil)
	top, err := lookup(shown, "")
	if err != nil || top.name != "mock" || !top.dir {
		t.Errorf("lookup of the top gave %v, %v", top, err)
	}
	entry, err := lookup(shown, "item")
	if err != nil || entry.name != "item" || entry.dir {
		t.Errorf("lookup of item gave %v, %v", entry, err)
	}
}

// TestViewLookupGivesTheViewsListError
//
//	tests: lookup
//	behaviour: a failing list is the lookup's error, and a name not listed is not found
//	added: 2026-12-11
//	anti-test of: TestViewLookupFindsAnEntryBelowItsTop
func TestViewLookupGivesTheViewsListError(t *testing.T) {
	boom := errors.New("boom")
	shown := taxaMockView(t)
	shown.EXPECT().list("down").Return(nil, boom)
	shown.EXPECT().list("").Return([]viewEntry{{name: "item"}}, nil)
	if _, err := lookup(shown, "down/item"); !errors.Is(err, boom) {
		t.Errorf("lookup gave %v", err)
	}
	if _, err := lookup(shown, "other"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lookup of an unlisted name gave %v", err)
	}
}

// TestManufactoryLookupAsksTheGoCommandOnce
//
//	tests: manufactoryLookup.where, newManufactoryLookup
//	behaviour: the lookup runs go list in the checkout once and keeps the folder it names
//	added: 2026-12-11
func TestManufactoryLookupAsksTheGoCommandOnce(t *testing.T) {
	runner := modelmocks.NewMockRunner(gomock.NewController(t))
	runner.EXPECT().Run(gomock.Any(), "/checkout", gomock.Any(),
		manufactoryCommand, gomock.Any()).Return(
		[]byte("/cache/manufactory\n"), nil).Times(1)
	tools := loopTools(func() (model.Runner, model.Opener) {
		return runner, nil
	})
	lookup := newManufactoryLookup("/checkout", &tools)
	for range 2 {
		if dir, err := lookup.where(); err != nil || dir != "/cache/manufactory" {
			t.Errorf("where gave %q, %v", dir, err)
		}
	}
}

// TestManufactoryLookupRefusesWhatGoCannotSay
//
//	tests: manufactoryLookup.where
//	behaviour: a go failure, and an answer that names no folder, are each refused and kept
//	added: 2026-12-11
//	anti-test of: TestManufactoryLookupAsksTheGoCommandOnce
func TestManufactoryLookupRefusesWhatGoCannotSay(t *testing.T) {
	boom := errors.New("not a known dependency")
	for answer, want := range map[string]error{"failed": boom,
		"empty": errNoManufactory} {
		runner := modelmocks.NewMockRunner(gomock.NewController(t))
		call := runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
			manufactoryCommand, gomock.Any()).Times(1)
		if answer == "failed" {
			call.Return(nil, boom)
		} else {
			call.Return([]byte(" \n"), nil)
		}
		tools := loopTools(func() (model.Runner, model.Opener) {
			return runner, nil
		})
		lookup := newManufactoryLookup(t.TempDir(), &tools)
		for range 2 {
			if dir, err := lookup.where(); dir != "" || !errors.Is(err, want) {
				t.Errorf("%s: where gave %q, %v", answer, dir, err)
			}
		}
	}
}

// taxaReceipt is a writer that a test may read while a server writes it.
type taxaReceipt struct {
	lock sync.Mutex
	text strings.Builder
}

// Write adds to the receipt.
func (receipt *taxaReceipt) Write(raw []byte) (int, error) {
	receipt.lock.Lock()
	defer receipt.lock.Unlock()
	return receipt.text.Write(raw)
}

// String is what has been written.
func (receipt *taxaReceipt) String() string {
	receipt.lock.Lock()
	defer receipt.lock.Unlock()
	return receipt.text.String()
}

// taxaPatience is how long a test waits for a server to speak.
const taxaPatience = 10 * time.Second // chosen: far longer than a bind takes

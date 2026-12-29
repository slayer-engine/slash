package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

// whaleFolder and coniferFolder are the packages of the fixture's two
// constructors.
const (
	whaleFolder = "manufactory/manufacture/animals/vertebrates/" +
		"mammals/whales"
	coniferFolder = "manufactory/manufacture/plants/conifers"
)

// taxaFixture is a checkout with two trees of taxa: whales below
// vertebrates and mammals, where vertebrates has a PACKAGE.md and no Go,
// and conifers below plants. A folder of fixtures, and a package outside
// the trees, are in it and are no taxa.
func taxaFixture(t *testing.T) string {
	root := smallCheckout(t)
	put(t, root, whaleFolder+"/whales.go", "package whales\n")
	put(t, root, whaleFolder+"/PACKAGE.md",
		"# whales\n\n**What it is.** The whale maker. It holds orca.\n")
	put(t, root, "manufactory/manufacture/animals/vertebrates/PACKAGE.md",
		"# vertebrates\n\n**What it is.** Animals with backbones.\n")
	put(t, root, "manufactory/manufacture/animals/vertebrates/mammals/"+
		"testdata/x.go", "package testdata\n")
	put(t, root, coniferFolder+"/conifers.go", "package conifers\n")
	put(t, root, "manufactory/manufacture/geometry/geometry.go",
		"package geometry\n")
	return root
}

// fixtureOwner says orca is the whale package's and fir the conifers'.
func fixtureOwner(kind string) (string, bool) {
	switch kind {
	case "orca":
		return manufactoryModule + "/" + strings.TrimPrefix(whaleFolder,
			manufactoryPrefix), true
	case "fir":
		return manufactoryModule + "/" + strings.TrimPrefix(coniferFolder,
			manufactoryPrefix), true
	}
	return "", false
}

// fixtureTools is tools whose runner says the go command finds the
// manufactory module in dir, however often it is asked.
func fixtureTools(t *testing.T, dir string) loopTools {
	t.Helper()
	runner := modelmocks.NewMockRunner(gomock.NewController(t))
	runner.EXPECT().Run(gomock.Any(), gomock.Any(), gomock.Any(),
		manufactoryCommand, gomock.Any()).Return([]byte(dir+"\n"),
		nil).AnyTimes()
	return func() (model.Runner, model.Opener) { return runner, nil }
}

// fixtureLookup is the lookup that finds the manufactory fixture of the
// checkout at root: the fixture's own folder, handed through the runner.
func fixtureLookup(t *testing.T, root string) *manufactoryLookup {
	t.Helper()
	tools := fixtureTools(t, filepath.Join(root, "manufactory"))
	return newManufactoryLookup(root, &tools)
}

// inFixture runs a script in a shell at the root whose only view is the
// taxon view over the fixture kinds, and gives the transcript.
func inFixture(t *testing.T, root, script string) string {
	t.Helper()
	return inView(t, root, taxaViewOf(root, []string{"orca", "fir", "stray"},
		fixtureOwner, fixtureLookup(t, root)), script)
}

// inView runs a script in a shell at the root whose only view is this one.
func inView(t *testing.T, root string, shown view, script string) string {
	t.Helper()
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.tools = fixtureTools(t, filepath.Join(root, "manufactory"))
	inside.views = []view{shown}
	inside.loop(context.Background(), scripted(strings.NewReader(script),
		&out))
	return out.String()
}

// realRoot is the slayer module slash's own go.mod requires, as the go
// command finds it. It is read-only: a test that writes writes elsewhere.
func realRoot(t *testing.T) string {
	t.Helper()
	return moduleFolder(t, moduleName)
}

// moduleFolder is the folder the go command gives a module slash requires,
// in the module cache. It is read-only.
func moduleFolder(t *testing.T, module string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "go", "list", "-m", "-f",
		"{{.Dir}}", module)
	command.Env = append(os.Environ(), "GOWORK=off")
	dir, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(dir)) == "" {
		t.Fatalf("go list gave no folder for %s", module)
	}
	return strings.TrimSpace(string(dir))
}

// realLookup is the lookup of the real manufactory, by the real go command
// from the slayer module at root.
func realLookup(root string) *manufactoryLookup {
	tools := loopTools(realTools)
	return newManufactoryLookup(root, &tools)
}

// wants fails for each of the pieces the transcript lacks.
func wants(t *testing.T, out string, pieces ...string) {
	t.Helper()
	for _, piece := range pieces {
		if !strings.Contains(out, piece) {
			t.Errorf("transcript lacks %q:\n%s", piece, out)
		}
	}
}

// TestTaxaEntersAndLeaves
//
//	tests: shell.enter, shell.leaving
//	behaviour: cd .. from the view's top leaves it, to where it was entered
//	added: 2026-12-09
func TestTaxaEntersAndLeaves(t *testing.T) {
	out := inFixture(t, taxaFixture(t), strings.Join([]string{
		"cd manufactory/manufacture",
		"taxa", "cd vertebrates/mammals", "cd ..", "cd ..", "cd ..",
		"pwd"}, "\n"))
	wants(t, out,
		"slash (manufacture rc-v0.1.10) > taxa\n",
		"slash (taxa rc-v0.1.10) > cd vertebrates/mammals\n",
		"slash (taxa/vertebrates/mammals rc-v0.1.10) > cd ..\n",
		"slash (taxa/vertebrates rc-v0.1.10) > cd ..\n",
		"slash (taxa rc-v0.1.10) > cd ..\n",
		"slash (manufacture rc-v0.1.10) > pwd\n")
	if strings.Contains(out, "will not go above") {
		t.Errorf("leaving the view was refused:\n%s", out)
	}
}

// TestTaxaRefusesAProgramOnDiskAndCarriesOn
//
//	tests: shell.diskOnly
//	behaviour: a program on disk is refused inside a view and the shell carries on
//	added: 2026-12-09
func TestTaxaRefusesAProgramOnDiskAndCarriesOn(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\n/usr/bin/true 2>&1\necho still here\n")
	wants(t, out, "/usr/bin/true runs only outside a view", "still here\n")
}

// TestAProgramOnDiskRunsOutsideAView
//
//	tests: shell.diskOnly
//	behaviour: the same program on disk runs in the checkout, outside a view
//	added: 2026-12-09
//	anti-test of: TestTaxaRefusesAProgramOnDiskAndCarriesOn
func TestAProgramOnDiskRunsOutsideAView(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "/usr/bin/true && echo ran\n")
	wants(t, out, "ran\n")
}

// TestTaxaGroupingSaysWhatItHolds
//
//	tests: taxaView.paragraphOf
//	behaviour: a taxon folder with no code and no page names the taxa it holds
//	added: 2026-12-09
func TestTaxaGroupingSaysWhatItHolds(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals\n")
	wants(t, out, "# A grouping of taxa: whales.\n")
	if strings.Contains(out, noDocWords) {
		t.Errorf("a grouping was called a gap:\n%s", out)
	}
}

// TestTaxaPackageWithoutAPageIsAGap
//
//	tests: taxaView.paragraphOf
//	behaviour: a taxon with code and no page is a gap in the docs, and says so
//	added: 2026-12-09
//	anti-test of: TestTaxaGroupingSaysWhatItHolds
func TestTaxaPackageWithoutAPageIsAGap(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd conifers\n")
	wants(t, out, "# "+noDocWords+"\n")
}

// TestBareCdInTaxaGoesToItsTop
//
//	tests: shell.guard
//	behaviour: a bare cd inside the view goes to the view's top and stays in it
//	added: 2026-12-09
func TestBareCdInTaxaGoesToItsTop(t *testing.T) {
	out := inFixture(t, taxaFixture(t), strings.Join([]string{
		"cd manufactory/manufacture",
		"taxa", "cd vertebrates/mammals", "cd", "pwd"}, "\n"))
	wants(t, out,
		"slash (taxa/vertebrates/mammals rc-v0.1.10) > cd\n",
		"slash (taxa rc-v0.1.10) > pwd\n")
}

// TestBareCdOutsideAViewGoesToTheRoot
//
//	tests: shell.guard
//	behaviour: a bare cd outside a view goes to the checkout's root
//	added: 2026-12-09
//	anti-test of: TestBareCdInTaxaGoesToItsTop
func TestBareCdOutsideAViewGoesToTheRoot(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"cd manufactory/manufacture\ncd\npwd\n")
	wants(t, out,
		"slash (manufacture rc-v0.1.10) > cd\n",
		"slash (slayer rc-v0.1.10) > pwd\n")
}

// TestTaxaTopIsNotTheRoot
//
//	tests: shell.leaving
//	behaviour: a cd above the checkout is refused even from the view's top
//	added: 2026-12-09
//	anti-test of: TestTaxaEntersAndLeaves
func TestTaxaTopIsNotTheRoot(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd /etc 2>&1\ncd ..\ncd .. 2>&1\n")
	wants(t, out, "will not go above the checkout root",
		"slash (slayer rc-v0.1.10) > cd .. 2>&1\n")
}

// TestTaxaSaysWhatATaxonIs
//
//	tests: taxaView.note, taxaView.paragraphOf
//	behaviour: entering a taxon says its What it is paragraph, and the top says the view
//	added: 2026-12-09
func TestTaxaSaysWhatATaxonIs(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals/whales\n")
	wants(t, out, "# The taxa: the animals and plants",
		"# The whale maker. It holds orca.\n")
}

// TestTaxaListsTaxaAndConstructors
//
//	tests: taxaView.list, taxaView.taxaIn
//	behaviour: the view lists taxa and the constructors a taxon owns, and no other folders
//	added: 2026-12-09
func TestTaxaListsTaxaAndConstructors(t *testing.T) {
	out := inFixture(t, taxaFixture(t), strings.Join([]string{"taxa", "ls",
		"cd vertebrates", "ls", "cd mammals/whales", "ls", "cd /taxa/plants 2>&1",
		"cd /taxa/conifers", "ls"}, "\n"))
	wants(t, out, "conifers/\nvertebrates/\n", "> ls\nmammals/\n",
		"> ls\norca\n", "> ls\nfir\n")
	for _, absent := range []string{"geometry", "testdata", "stray", "whales/\n"} {
		if strings.Contains(out, "\n"+absent) {
			t.Errorf("the view lists %q:\n%s", absent, out)
		}
	}
}

// TestTaxaRefusesWhatIsNotATaxon
//
//	tests: taxaView.list, taxaView.folderOf
//	behaviour: cd into a folder that is no taxon, or a name nothing has, fails in the view
//	added: 2026-12-09
//	anti-test of: TestTaxaListsTaxaAndConstructors
func TestTaxaRefusesWhatIsNotATaxon(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd geometry 2>&1\ncd nowhere 2>&1\n"+
		"ls nowhere 2>&1\n")
	wants(t, out, `no such file or directory: "/taxa/geometry"`,
		`no such file or directory: "/taxa/nowhere"`)
	if strings.Count(out, "slash (taxa rc-v0.1.10) >") != 3 {
		t.Errorf("the shell left the top:\n%s", out)
	}
}

// TestTaxaLongShowsParameters
//
//	tests: shell.viewLong, taxaView.detail
//	behaviour: ls -l in a taxon shows each parameter an owned constructor takes
//	added: 2026-12-09
func TestTaxaLongShowsParameters(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\nls -l\n")
	wants(t, out, "\norca\n", "--seed", "integer", "--pose", "word",
		"swim|glide|bones", "--count", "0..5000", "--phase",
		"-100000..100000")
}

// TestTaxaPlainListHasNoParameters
//
//	tests: shell.viewList
//	behaviour: ls without -l lists names alone, with no parameters
//	added: 2026-12-09
//	anti-test of: TestTaxaLongShowsParameters
func TestTaxaPlainListHasNoParameters(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\nls\n")
	wants(t, out, "> ls\norca\n")
	if strings.Contains(out, "--pose") {
		t.Errorf("ls without -l gave parameters:\n%s", out)
	}
}

// TestTaxaHelp
//
//	tests: taxaView.help, firstSentence
//	behaviour: help says the taxon's first sentence, the usage and each parameter
//	added: 2026-12-09
func TestTaxaHelp(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\n./orca --help\n")
	wants(t, out, "orca: The whale maker.\n", "usage: ./orca", "--seed",
		"--pose", "range 0..5000")
	_, help, _ := strings.Cut(out, "./orca --help")
	if strings.Contains(help, "It holds orca") {
		t.Errorf("help said more than the first sentence:\n%s", out)
	}
}

// TestTaxaRealOrca
//
//	tests: newTaxaView, taxaView.constructor
//	behaviour: the real whale package lists its species as a constructor that helps and runs
//	added: 2026-12-09
func TestTaxaRealOrca(t *testing.T) {
	out := session(t, realRoot(t), "taxa\ncd vertebrates/mammals/whales\nls\n"+
		"./orca --help\n./orca --seed 3\n")
	wants(t, out, "> ls\norca\n", "orca: The whale maker;", "--pose",
		"species: orca", "# makes, from seed 3\n")
}

// primate is a kind the real manufactory says the primates package owns.
const primate = "adult-chest-dark-high-chroma"

// TestTaxaRealTree
//
//	tests: newTaxaView, taxaView.constructor
//	behaviour: a real kind of the primates package takes its seed alone, no animal options
//	added: 2026-12-09
//	anti-test of: TestTaxaRealOrca
func TestTaxaRealTree(t *testing.T) {
	out := session(t, realRoot(t), "taxa\ncd vertebrates/mammals/primates\n"+
		"ls\nls -l "+primate+"\n./"+primate+" --help\n")
	wants(t, out, "> ls\n"+"adult-chest-dark-high-chroma\n",
		primate+"\n  --seed", primate+": ", "usage: ./"+primate)
	if strings.Contains(out, "--pose") {
		t.Errorf("a plain kind took animal options:\n%s", out)
	}
}

// runOrca runs the constructor in the real view with the arguments, and
// gives what it wrote to stdout, and to stderr, and the status.
func runOrca(t *testing.T, args string) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	stdout, stderr := filepath.Join(dir, "out"), filepath.Join(dir, "err")
	inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals/whales\n./orca "+
		args+" >"+stdout+" 2>"+stderr+"\necho status $? >"+
		filepath.Join(dir, "status")+"\n")
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	return read("out"), read("err"), strings.TrimSpace(read("status"))
}

// TestTaxaWhatIfIsASetTheReaderAccepts
//
//	tests: whatIf, taxaView.run
//	behaviour: a run writes a stanza the set reader accepts, then a sketch as comments
//	added: 2026-12-09
func TestTaxaWhatIfIsASetTheReaderAccepts(t *testing.T) {
	stdout, stderr, status := runOrca(t, "--seed 3 --pose swim")
	if status != "status 0" || stderr != "" {
		t.Fatalf("status %q, stderr %q", status, stderr)
	}
	if _, err := set.Read("whatif.yaml", []byte(stdout)); err != nil {
		t.Fatalf("the reader refused the stanza: %v\n%s", err, stdout)
	}
	wants(t, stdout, "species: orca", "pose: swim", "seed: 3",
		"# makes, from seed 3\n# part count bounds material\n")
}

// TestTaxaWhatIfIsDeterministic
//
//	tests: whatIf
//	behaviour: the same seed gives the same bytes and another seed gives other bytes
//	added: 2026-12-09
func TestTaxaWhatIfIsDeterministic(t *testing.T) {
	first, _, _ := runOrca(t, "--seed 3")
	second, _, _ := runOrca(t, "--seed 3")
	if first != second {
		t.Errorf("two runs of seed 3 differ:\n%s\n%s", first, second)
	}
	other, _, _ := runOrca(t, "--seed 4")
	if first == other {
		t.Errorf("seeds 3 and 4 gave the same text")
	}
}

// TestTaxaWhatIfRefusesAsTheReaderDoes
//
//	tests: whatIf
//	behaviour: an unknown parameter or a value out of range is refused in the reader's words
//	added: 2026-12-09
//	anti-test of: TestTaxaWhatIfIsASetTheReaderAccepts
func TestTaxaWhatIfRefusesAsTheReaderDoes(t *testing.T) {
	for _, bad := range []struct {
		args   string
		option set.Option
	}{
		{"--bogus 1", set.Option{Name: "bogus", Value: "1"}},
		{"--count 99999", set.Option{Name: "count", Value: "99999"}},
		{"--pose cartwheel", set.Option{Name: "pose", Value: "cartwheel"}},
	} {
		stdout, stderr, status := runOrca(t, bad.args)
		_, _, want := set.ConstructorOf("orca").Place("",
			[]set.Option{bad.option})
		if want == nil {
			t.Fatalf("the reader accepted %s", bad.args)
		}
		if !strings.Contains(stderr, want.Error()) {
			t.Errorf("%s: stderr %q lacks the reader's %q", bad.args, stderr,
				want.Error())
		}
		if stdout != "" || status != "status 1" {
			t.Errorf("%s: stdout %q, status %q", bad.args, stdout, status)
		}
	}
}

// TestTaxaOneShotIsASetTheReaderAccepts
//
//	tests: shell.taxaOnce, shell.viewOnce
//	behaviour: taxa NAME with arguments writes only a set, and the shell stays where it was
//	added: 2026-12-09
func TestTaxaOneShotIsASetTheReaderAccepts(t *testing.T) {
	dir := t.TempDir()
	stdout := filepath.Join(dir, "out")
	out := inFixture(t, taxaFixture(t), "taxa orca --seed 3 --pose spy-hop >"+
		stdout+"\ntaxa orca --pose spy-hop | wc -l\npwd\n")
	raw, err := os.ReadFile(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := set.Read("once.yaml", raw); err != nil {
		t.Fatalf("the reader refused the one-shot: %v\n%s", err, raw)
	}
	wants(t, string(raw), "species: orca", "pose: spy-hop", "# makes, from seed 3")
	wants(t, out, "slash (slayer rc-v0.1.10) > pwd\n")
}

// TestTaxaOneShotRefusals
//
//	tests: shell.taxaOnce, shell.viewOnce
//	behaviour: an unknown name and a name in two taxa are refused, with nothing on stdout
//	added: 2026-12-09
//	anti-test of: TestTaxaOneShotIsASetTheReaderAccepts
func TestTaxaOneShotRefusals(t *testing.T) {
	root := taxaFixture(t)
	shown := taxaViewOf(root, []string{"orca", "fir", "stray"}, fixtureOwner,
		fixtureLookup(t, root))
	shown.owned[coniferFolder] = append(shown.owned[coniferFolder], "orca")
	out := inView(t, root, shown, "taxa nothing --seed 1 2>&1\n"+
		"taxa orca --seed 1 2>&1\ntaxa orca --seed 1 2>/dev/null\n")
	wants(t, out, "no taxa item nothing",
		"orca is ambiguous: taxa/conifers/orca, "+
			"taxa/vertebrates/mammals/whales/orca")
	if strings.Contains(out, "$schema") {
		t.Errorf("a refused one-shot wrote a set:\n%s", out)
	}
}

// TestTaxaWhatIfAsksForAValue
//
//	tests: parseArguments
//	behaviour: a flag with no value is refused by slash with a failing status
//	added: 2026-12-09
//	anti-test of: TestParseArguments
func TestTaxaWhatIfAsksForAValue(t *testing.T) {
	_, stderr, status := runOrca(t, "--seed")
	wants(t, stderr, "--seed needs a value")
	if status != "status 1" {
		t.Errorf("status %q", status)
	}
}

// TestTaxaWorksInASubstitution
//
//	tests: shell.viewRun, shell.viewList
//	behaviour: a constructor's output fills a command substitution and ls works in a pipe
//	added: 2026-12-09
func TestTaxaWorksInASubstitution(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals/whales\n"+
		"first=$(./orca --help | head -n 1)\necho \"got: $first\"\n"+
		"ls | wc -l\n")
	wants(t, out, "got: orca: The whale maker.\n", "\n1\n")
}

// TestTaxaHasNoColourInAPipe
//
//	tests: shell.painterFor, shell.viewList
//	behaviour: a coloured theme styles nothing in the view when streams are not terminals
//	added: 2026-12-09
func TestTaxaHasNoColourInAPipe(t *testing.T) {
	t.Chdir(realRoot(t))
	var out, errs bytes.Buffer
	script := "taxa\ncd vertebrates/mammals/primates\nls\nls -l\n./" +
		primate + " --help\n"
	status := tool().RunWith([]string{"shell", "--theme", darkTheme},
		strings.NewReader(script), &out, &errs)
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errs.String())
	}
	if strings.Contains(out.String(), "\x1b[") ||
		strings.Contains(errs.String(), "\x1b[") {
		t.Errorf("colour in a pipe:\n%q", out.String())
	}
}

// TestTaxaNeverReadsAboveTheRoot
//
//	tests: taxaView.resolveDir, manufactoryLookup.where
//	behaviour: the view finds its tree through the lookup, beside the checkout, whatever the working directory
//	added: 2026-12-09
func TestTaxaNeverReadsAboveTheRoot(t *testing.T) {
	// The manufactory is beside the checkout, not in it, so a view that
	// read root/manufactory directly would find nothing and fail here.
	root, beside := t.TempDir(), t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	put(t, beside, strings.TrimPrefix(whaleFolder, manufactoryPrefix)+
		"/whales.go", "package whales\n")
	t.Chdir(t.TempDir())
	tools := fixtureTools(t, beside)
	out := inView(t, root, taxaViewOf(root, []string{"orca"}, fixtureOwner,
		newManufactoryLookup(root, &tools)), "taxa\nls\n")
	wants(t, out, "vertebrates/\n")
}

// TestTaxaViewIsReadOnly
//
//	tests: viewFS.OpenFile, viewFS.Remove, viewFS.Stat
//	behaviour: the view as a file system refuses every write and has nothing above its top
//	added: 2026-12-09
func TestTaxaViewIsReadOnly(t *testing.T) {
	root := taxaFixture(t)
	fsys := viewFS{shown: taxaViewOf(root, []string{"orca"}, fixtureOwner,
		fixtureLookup(t, root))}
	if _, err := fsys.OpenFile("/taxa/x", os.O_CREATE, 0o644); !errors.Is(err,
		fs.ErrPermission) {
		t.Errorf("OpenFile gave %v", err)
	}
	if err := fsys.Remove("/taxa/vertebrates"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Remove gave %v", err)
	}
	refusals := []error{fsys.Chtimes("/taxa/x", time.Time{}, time.Time{}),
		fsys.Chmod("/taxa/x", 0o644), fsys.Mkdir("/taxa/x", 0o755),
		fsys.Rename("/taxa/x", "/taxa/y"), fsys.Link("/taxa/x", "/taxa/y"),
		fsys.Symlink("/taxa/x", "/taxa/y")}
	for place, err := range refusals {
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("write %d gave %v", place, err)
		}
	}
	if _, err := fsys.Stat("/etc"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat of /etc gave %v", err)
	}
	info, err := fsys.Stat("/" + taxaWord + "/vertebrates/mammals/whales/orca")
	if err != nil || info.IsDir() {
		t.Errorf("Stat of orca gave %v, %v", info, err)
	}
}

// TestParseArguments
//
//	tests: parseArguments
//	behaviour: both spellings of an option are read, the seed apart, and a bare word is refused
//	added: 2026-12-09
func TestParseArguments(t *testing.T) {
	seed, options, err := parseArguments([]string{"--seed=7", "--pose",
		"swim", "--count=2"})
	if err != nil || seed != "7" || len(options) != 2 ||
		options[0] != (set.Option{Name: "pose", Value: "swim"}) {
		t.Errorf("got %q %v %v", seed, options, err)
	}
	if _, _, err := parseArguments([]string{"swim"}); err == nil {
		t.Error("a bare word was accepted")
	}
}

// TestTaxaSearchPathsOpenFromOutsideTheBrowser
//
//	tests: shell.taxaOnce, taxaView.paths
//	behaviour: taxa search finds a path that taxa PATH then opens from outside the view
//	added: 2026-12-09
func TestTaxaSearchPathsOpenFromOutsideTheBrowser(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa search WHALES\ntaxa taxa/vertebrates/mammals/whales/orca --help\npwd\n")
	wants(t, out, "\ntaxa/vertebrates/mammals/whales/orca\n", "orca: The whale maker.",
		"slash (slayer rc-v0.1.10) > pwd")
}

package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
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
		return moduleName + "/" + whaleFolder, true
	case "fir":
		return moduleName + "/" + coniferFolder, true
	}
	return "", false
}

// inFixture runs a script in a shell at the root whose only view is the
// taxon view over the fixture kinds, and gives the transcript.
func inFixture(t *testing.T, root, script string) string {
	t.Helper()
	return inView(t, root, taxaViewOf(root, []string{"orca", "fir", "stray"},
		fixtureOwner), script)
}

// inView runs a script in a shell at the root whose only view is this one.
func inView(t *testing.T, root string, shown view, script string) string {
	t.Helper()
	var out bytes.Buffer
	inside, err := open(root, root, nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	inside.views = []view{shown}
	inside.loop(context.Background(), scripted(strings.NewReader(script),
		&out))
	return out.String()
}

// realRoot is the slayer checkout these tests run against: SLAYER_CHECKOUT,
// an enclosing slayer checkout, or a sibling slayer checkout beside slash.
func realRoot(t *testing.T) string {
	t.Helper()
	if chosen := os.Getenv(checkoutEnvironment); chosen != "" {
		if declares(chosen) {
			return chosen
		}
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if root, err := findRoot(here); err == nil {
		return root
	}
	sibling := filepath.Join(here, "..", "..", "..", "slayer")
	if declares(sibling) {
		abs, err := filepath.Abs(sibling)
		if err != nil {
			t.Fatal(err)
		}
		return abs
	}
	t.Fatalf("%v: %s", errNoRoot, here)
	return ""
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

// TestTaxaEntersAndLeaves goes into the view, down to a taxon, and back up
// and out of the top, to the directory it was entered from.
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

// TestTaxaRefusesAProgramOnDiskAndCarriesOn: a program from disk cannot
// run in a view, which has no folder on disk; it is refused, and the
// shell carries on instead of ending.
func TestTaxaRefusesAProgramOnDiskAndCarriesOn(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\n/usr/bin/true 2>&1\necho still here\n")
	wants(t, out, "/usr/bin/true runs only outside a view", "still here\n")
}

// TestAProgramOnDiskRunsOutsideAView is the anti-test of the one above:
// in the checkout, the same program runs.
func TestAProgramOnDiskRunsOutsideAView(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "/usr/bin/true && echo ran\n")
	wants(t, out, "ran\n")
}

// TestTaxaGroupingSaysWhatItHolds: a taxon folder with no code and no
// page is a grouping, and entering it names the taxa it holds; it is not
// a gap in the docs.
func TestTaxaGroupingSaysWhatItHolds(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals\n")
	wants(t, out, "# A grouping of taxa: whales.\n")
	if strings.Contains(out, noDocWords) {
		t.Errorf("a grouping was called a gap:\n%s", out)
	}
}

// TestTaxaPackageWithoutAPageIsAGap is the anti-test of the one above: a
// taxon with code and no page is still a gap, and says so.
func TestTaxaPackageWithoutAPageIsAGap(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd conifers\n")
	wants(t, out, "# "+noDocWords+"\n")
}

// TestBareCdInTaxaGoesToItsTop: a bare cd inside the view goes to the
// view's top, as a bare cd in the checkout goes to the checkout's root;
// it does not leave the view.
func TestBareCdInTaxaGoesToItsTop(t *testing.T) {
	out := inFixture(t, taxaFixture(t), strings.Join([]string{
		"cd manufactory/manufacture",
		"taxa", "cd vertebrates/mammals", "cd", "pwd"}, "\n"))
	wants(t, out,
		"slash (taxa/vertebrates/mammals rc-v0.1.10) > cd\n",
		"slash (taxa rc-v0.1.10) > pwd\n")
}

// TestBareCdOutsideAViewGoesToTheRoot is the anti-test of the one above:
// outside a view, a bare cd still goes to the checkout's root.
func TestBareCdOutsideAViewGoesToTheRoot(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"cd manufactory/manufacture\ncd\npwd\n")
	wants(t, out,
		"slash (manufacture rc-v0.1.10) > cd\n",
		"slash (slayer rc-v0.1.10) > pwd\n")
}

// TestTaxaTopIsNotTheRoot: from the top of the view, cd .. returns to the
// checkout directory, and a cd above the checkout is still refused there.
func TestTaxaTopIsNotTheRoot(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd /etc 2>&1\ncd ..\ncd .. 2>&1\n")
	wants(t, out, "will not go above the checkout root",
		"slash (slayer rc-v0.1.10) > cd .. 2>&1\n")
}

// TestTaxaSaysWhatATaxonIs: entering a taxon says its paragraph.
func TestTaxaSaysWhatATaxonIs(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals/whales\n")
	wants(t, out, "# The taxa: the animals and plants",
		"# The whale maker. It holds orca.\n")
}

// TestTaxaListsTaxaAndConstructors lists the top, a taxon with no Go, and
// the taxon that owns a constructor. Folders that are no taxa are absent.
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

// TestTaxaRefusesWhatIsNotATaxon: cd into a folder of the checkout that is
// no taxon, and into a name nothing has, fails inside the view.
func TestTaxaRefusesWhatIsNotATaxon(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd geometry 2>&1\ncd nowhere 2>&1\n"+
		"ls nowhere 2>&1\n")
	wants(t, out, `no such file or directory: "/taxa/geometry"`,
		`no such file or directory: "/taxa/nowhere"`)
	if strings.Count(out, "slash (taxa rc-v0.1.10) >") != 3 {
		t.Errorf("the shell left the top:\n%s", out)
	}
}

// TestTaxaLongShowsParameters asks the real set reader's declarations what
// an orca takes, the orca being owned by the fixture's whale package.
func TestTaxaLongShowsParameters(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\nls -l\n")
	wants(t, out, "\norca\n", "--seed", "integer", "--pose", "word",
		"swim|glide|bones", "--count", "0..5000", "--phase",
		"-100000..100000")
}

// TestTaxaPlainListHasNoParameters: ls without -l lists names alone.
func TestTaxaPlainListHasNoParameters(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\nls\n")
	wants(t, out, "> ls\norca\n")
	if strings.Contains(out, "--pose") {
		t.Errorf("ls without -l gave parameters:\n%s", out)
	}
}

// TestTaxaHelp says the taxon's one sentence and the parameters.
func TestTaxaHelp(t *testing.T) {
	out := inFixture(t, taxaFixture(t),
		"taxa\ncd vertebrates/mammals/whales\n./orca --help\n")
	wants(t, out, "orca: The whale maker.\n", "usage: ./orca", "--seed",
		"--pose", "range 0..5000")
	if strings.Contains(out, "It holds orca") && strings.Count(out,
		"It holds orca") > 1 {
		t.Errorf("help said more than the first sentence:\n%s", out)
	}
}

// TestTaxaRealOrca: the whale package lists its species as a constructor,
// and it helps and what-ifs in the real tree.
func TestTaxaRealOrca(t *testing.T) {
	out := session(t, realRoot(t), "taxa\ncd vertebrates/mammals/whales\nls\n"+
		"./orca --help\n./orca --seed 3\n")
	wants(t, out, "> ls\norca\n", "orca: The whale maker;", "--pose",
		"species: orca", "# makes, from seed 3\n")
}

// primate is a kind the real manufactory says the primates package owns.
const primate = "adult-chest-dark-high-chroma"

// TestTaxaRealTree lists a real taxon whose kinds the manufactory names by
// their owner, and says what one takes: its seed alone.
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

// TestTaxaWhatIfIsASetTheReaderAccepts: the stanza a run writes is read
// back by the set reader, and the sketch follows it as comments.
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

// TestTaxaWhatIfIsDeterministic: the same seed gives the same bytes, and
// another seed is another run.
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

// TestTaxaWhatIfRefusesAsTheReaderDoes: an unknown parameter, and a value
// out of range, are refused in the reader's own words, with a failing
// status and nothing on stdout.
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

// TestTaxaOneShotIsASetTheReaderAccepts: taxa NAME with arguments, from
// outside the view, writes only a set to stdout, finds the constructor in
// its taxon, and leaves the shell where it was.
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

// TestTaxaOneShotRefusals: an unknown name is refused, and so is a name in
// two taxa, with the matches listed by their taxon paths. Nothing reaches
// stdout.
func TestTaxaOneShotRefusals(t *testing.T) {
	root := taxaFixture(t)
	shown := taxaViewOf(root, []string{"orca", "fir", "stray"}, fixtureOwner)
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

// TestTaxaWhatIfAsksForAValue: a flag with no value is refused by slash.
func TestTaxaWhatIfAsksForAValue(t *testing.T) {
	_, stderr, status := runOrca(t, "--seed")
	wants(t, stderr, "--seed needs a value")
	if status != "status 1" {
		t.Errorf("status %q", status)
	}
}

// TestTaxaWorksInASubstitution: a constructor's output is text a command
// substitution holds, and ls output is the same in a pipe.
func TestTaxaWorksInASubstitution(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa\ncd vertebrates/mammals/whales\n"+
		"first=$(./orca --help | head -n 1)\necho \"got: $first\"\n"+
		"ls | wc -l\n")
	wants(t, out, "got: orca: The whale maker.\n", "\n1\n")
}

// TestTaxaHasNoColourInAPipe: a coloured theme styles nothing when the
// shell's streams are not terminals, in the view as anywhere.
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

// TestTaxaNeverReadsAboveTheRoot: the tree is found from the root, so a
// shell started in the root of a fixture shows the fixture's taxa whatever
// the process's working directory is.
func TestTaxaNeverReadsAboveTheRoot(t *testing.T) {
	root := taxaFixture(t)
	t.Chdir(t.TempDir())
	out := inFixture(t, root, "taxa\nls\n")
	wants(t, out, "conifers/\nvertebrates/\n")
}

// TestTaxaViewIsReadOnly: the view as a file system refuses every write,
// and says there is nothing above its top.
func TestTaxaViewIsReadOnly(t *testing.T) {
	root := taxaFixture(t)
	fsys := viewFS{shown: taxaViewOf(root, []string{"orca"}, fixtureOwner)}
	if _, err := fsys.OpenFile("/taxa/x", os.O_CREATE, 0o644); !errors.Is(err,
		fs.ErrPermission) {
		t.Errorf("OpenFile gave %v", err)
	}
	if err := fsys.Remove("/taxa/vertebrates"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Remove gave %v", err)
	}
	if _, err := fsys.Stat("/etc"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat of /etc gave %v", err)
	}
	info, err := fsys.Stat("/" + taxaWord + "/vertebrates/mammals/whales/orca")
	if err != nil || info.IsDir() {
		t.Errorf("Stat of orca gave %v, %v", info, err)
	}
}

// TestParseArguments reads both spellings of an option, and refuses a bare
// word.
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

func TestTaxaSearchPathsOpenFromOutsideTheBrowser(t *testing.T) {
	out := inFixture(t, taxaFixture(t), "taxa search WHALES\ntaxa taxa/vertebrates/mammals/whales/orca --help\npwd\n")
	wants(t, out, "\ntaxa/vertebrates/mammals/whales/orca\n", "orca: The whale maker.",
		"slash (slayer rc-v0.1.10) > pwd")
}

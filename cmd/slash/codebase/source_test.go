package codebase

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fixtureFiles are the files of a small slayer checkout: a root package,
// alpha with every kind of declaration and test, a package inside alpha,
// and a file that only builds with the special tag.
var fixtureFiles = map[string]string{
	"go.mod":  "module " + Module + "\n\ngo 1.22\n",
	"root.go": "package slayer\n\nfunc Version() string { return \"1\" }\n",
	"alpha/alpha.go": `package alpha

func Add(a, b int) int { return a + b }

type Box struct{}

func (b *Box) Open() {}

func (b Box) Close() {}

func (b (Box)) Paren() {}

type Pair[K comparable, V any] struct{}

func (p *Pair[K, V]) Swap() {}

type Cell[T any] struct{}

func (c Cell[T]) Get() {}

func (x []int) Weird() {}

type (
	Left  int
	Right int
)

var Count = 1
`,
	"alpha/special.go": "//go:build special\n\npackage alpha\n\nfunc Special() {}\n",
	"alpha/alpha_test.go": `package alpha

import "testing"

type helper struct{}

func setup() {}

func TestAdd(t *testing.T) { Add(1, 2) }

func TestBoxOpen(t *testing.T) { (&Box{}).Open() }

func TestMain(m *testing.M) { m.Run() }

func Testlower(t *testing.T) {}

func Tester() {}

func ExampleAdd() {}

func FuzzAdd(f *testing.F) {}

func (helper) TestMethod() {}
`,
	"alpha/alpha_x_test.go": `package alpha_test

import (
	"testing"

	"github.com/slayer-engine/slayer/alpha"
)

func TestExternal(t *testing.T) { alpha.Add(2, 3) }
`,
	"alpha/inner/inner.go": "package inner\n",
}

// codebaseFixture writes fixtureFiles into a new folder and gives it.
func codebaseFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range fixtureFiles {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// symbolNames are the names of the symbols, in order.
func symbolNames(symbols []Symbol) []string {
	names := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		names = append(names, symbol.Name)
	}
	return names
}

// withGoOnPath makes the go command a script that runs body, found first
// on PATH for this test.
func withGoOnPath(t *testing.T, body string) {
	t.Helper()
	folder := t.TempDir()
	script := filepath.Join(folder, "go")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder)
}

// TestPackagePathAcceptsOnePackageInEachSpelling
//
//	tests: PackagePath
//	behaviour: the root, the module path and relative or module spellings name one package
//	added: 2026-12-11
func TestPackagePathAcceptsOnePackageInEachSpelling(t *testing.T) {
	for word, want := range map[string]string{
		".":                         ".",
		Module:                      ".",
		"render/progress":           "render/progress",
		"./render/progress":         "render/progress",
		Module + "/render/progress": "render/progress",
	} {
		if got, err := PackagePath(word); err != nil || got != want {
			t.Errorf("PackagePath(%q) = %q, %v; want %q", word, got, err, want)
		}
	}
}

// TestPackagePathRefusesWhatIsNotOnePackage
//
//	tests: PackagePath
//	behaviour: lists, patterns, parents, escapes and spaces are refused
//	added: 2026-12-11
//	anti-test of: TestPackagePathAcceptsOnePackageInEachSpelling
func TestPackagePathRefusesWhatIsNotOnePackage(t *testing.T) {
	for _, word := range []string{"", "a,b", "../x", "a/...", "a b", "a\tb", `a\b`,
		"a:b", "a@b", "a\nb"} {
		if got, err := PackagePath(word); err == nil {
			t.Errorf("PackagePath(%q) = %q, want a refusal", word, got)
		}
	}
}

// TestPackageArgMakesARelativeSelector
//
//	tests: PackageArg
//	behaviour: a package name gets a dot slash prefix for the Go tool
//	added: 2026-12-11
func TestPackageArgMakesARelativeSelector(t *testing.T) {
	if got := PackageArg("render/progress"); got != "./render/progress" {
		t.Fatalf("PackageArg gave %q", got)
	}
}

// TestPackageArgKeepsTheRootAsADot
//
//	tests: PackageArg
//	behaviour: the root package stays a single dot and gets no prefix
//	added: 2026-12-11
//	anti-test of: TestPackageArgMakesARelativeSelector
func TestPackageArgKeepsTheRootAsADot(t *testing.T) {
	if got := PackageArg("."); got != "." {
		t.Fatalf("PackageArg gave %q", got)
	}
}

// TestGoListIgnoresAnEnclosingWorkspace
//
//	tests: GoList
//	behaviour: a go.work that names a missing module does not stop the listing
//	added: 2026-12-11
func TestGoListIgnoresAnEnclosingWorkspace(t *testing.T) {
	root := codebaseFixture(t)
	work := "go 1.22\n\nuse ./missing\n"
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte(work), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := GoList(t.Context(), root, "-m")
	if err != nil || strings.TrimSpace(string(out)) != Module {
		t.Fatalf("GoList gave %q, %v", out, err)
	}
}

// TestGoListReportsTheToolsOwnComplaint
//
//	tests: GoList
//	behaviour: a failing listing gives the go tool's message and a missing tool gives its error
//	added: 2026-12-11
//	anti-test of: TestGoListIgnoresAnEnclosingWorkspace
func TestGoListReportsTheToolsOwnComplaint(t *testing.T) {
	_, err := GoList(t.Context(), t.TempDir(), "./...")
	if err == nil || !strings.HasPrefix(err.Error(), "go list: ") {
		t.Fatalf("GoList in no module gave %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := GoList(t.Context(), t.TempDir()); err == nil ||
		strings.HasPrefix(err.Error(), "go list: ") {
		t.Fatalf("GoList with no go command gave %v", err)
	}
}

// TestPackageNamesListsMatchingPackagesWithTheirTags
//
//	tests: PackageNames
//	behaviour: names are relative to the module, the root is a dot, and a filter narrows them
//	added: 2026-12-11
func TestPackageNamesListsMatchingPackagesWithTheirTags(t *testing.T) {
	root := codebaseFixture(t)
	all, err := PackageNames(t.Context(), root, "", "")
	if err != nil || !slices.Equal(all, []string{".", "alpha", "alpha/inner"}) {
		t.Fatalf("all packages %v, %v", all, err)
	}
	some, err := PackageNames(t.Context(), root, "special", "inner")
	if err != nil || !slices.Equal(some, []string{"alpha/inner"}) {
		t.Fatalf("filtered packages %v, %v", some, err)
	}
}

// TestPackageNamesGivesNoNamesWhenGoCannotRun
//
//	tests: PackageNames
//	behaviour: when the go command cannot be started there is an error and no names
//	added: 2026-12-11
//	anti-test of: TestPackageNamesListsMatchingPackagesWithTheirTags
func TestPackageNamesGivesNoNamesWhenGoCannotRun(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	names, err := PackageNames(t.Context(), codebaseFixture(t), "", "")
	if err == nil || names != nil {
		t.Fatalf("PackageNames gave %v, %v", names, err)
	}
}

// TestLoadIndexesDeclarationsAndTests
//
//	tests: Load, Package.Select, Package.DirectCandidates
//	behaviour: a package lists its symbols and runnable tests, and tests are tied by mention
//	added: 2026-12-11
func TestLoadIndexesDeclarationsAndTests(t *testing.T) {
	root := codebaseFixture(t)
	pkg, err := Load(t.Context(), root, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	wantSymbols := []string{"?.Weird", "Add", "Box", "Box.Close", "Box.Open",
		"Box.Paren", "Cell", "Cell.Get", "Left", "Pair", "Pair.Swap", "Right"}
	if got := symbolNames(pkg.Symbols); !slices.Equal(got, wantSymbols) {
		t.Errorf("symbols %v, want %v", got, wantSymbols)
	}
	wantTests := []string{"ExampleAdd", "FuzzAdd", "TestAdd", "TestBoxOpen", "TestExternal"}
	if !slices.Equal(pkg.Tests, wantTests) {
		t.Errorf("tests %v, want %v", pkg.Tests, wantTests)
	}
	box, err := pkg.Select("Box")
	if err != nil || !slices.Equal(symbolNames(box), []string{"Box.Close", "Box.Open", "Box.Paren"}) {
		t.Fatalf("Select(Box) = %v, %v", symbolNames(box), err)
	}
	add, err := pkg.Select("Add")
	if err != nil || len(add) != 1 {
		t.Fatalf("Select(Add) = %v, %v", add, err)
	}
	if got := pkg.DirectCandidates("Add", add); !slices.Equal(got, []string{"TestAdd", "TestExternal"}) {
		t.Errorf("candidates for Add %v", got)
	}
	if got := pkg.DirectCandidates("Box", box); !slices.Equal(got, []string{"TestBoxOpen"}) {
		t.Errorf("candidates for Box %v", got)
	}
	if rootPackage, err := Load(t.Context(), root, ".", ""); err != nil || rootPackage.Path != Module {
		t.Errorf("the root package loaded as %+v, %v", rootPackage, err)
	}
}

// TestLoadRefusesWhatIsNotAPackageOfTheCheckout
//
//	tests: Load
//	behaviour: missing, linked-out, unparsable and unreadable listings are refused
//	added: 2026-12-11
//	anti-test of: TestLoadIndexesDeclarationsAndTests
func TestLoadRefusesWhatIsNotAPackageOfTheCheckout(t *testing.T) {
	root := codebaseFixture(t)
	if _, err := Load(t.Context(), root, "absent", ""); err == nil {
		t.Error("a package that is not there was loaded")
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "other.go"), []byte("package other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(t.Context(), root, "linked", ""); err == nil {
		t.Error("a package linked from outside was loaded")
	}
	broken := filepath.Join(root, "alpha", "broken.go")
	if err := os.WriteFile(broken, []byte("package alpha\nfunc {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(t.Context(), root, "alpha", ""); err == nil {
		t.Error("a file that does not parse was loaded")
	}
	withGoOnPath(t, "echo 'not json'")
	if _, err := Load(t.Context(), root, "alpha", ""); err == nil {
		t.Error("a listing that is not JSON was loaded")
	}
}

// TestLoadHonoursBuildTags
//
//	tests: Load
//	behaviour: a file behind a build tag is indexed when the tag is given
//	added: 2026-12-11
func TestLoadHonoursBuildTags(t *testing.T) {
	pkg, err := Load(t.Context(), codebaseFixture(t), "alpha", "special")
	if err != nil || !slices.Contains(symbolNames(pkg.Symbols), "Special") {
		t.Fatalf("symbols %v, %v", symbolNames(pkg.Symbols), err)
	}
}

// TestLoadWithoutTagsLeavesTaggedFilesOut
//
//	tests: Load
//	behaviour: a file behind a build tag is not indexed when the tag is not given
//	added: 2026-12-11
//	anti-test of: TestLoadHonoursBuildTags
func TestLoadWithoutTagsLeavesTaggedFilesOut(t *testing.T) {
	pkg, err := Load(t.Context(), codebaseFixture(t), "alpha", "")
	if err != nil || slices.Contains(symbolNames(pkg.Symbols), "Special") {
		t.Fatalf("symbols %v, %v", symbolNames(pkg.Symbols), err)
	}
}

// TestSelectResolvesExactlyOneSymbol
//
//	tests: Package.Select
//	behaviour: one function gives itself and a type with no methods gives nothing
//	added: 2026-12-11
func TestSelectResolvesExactlyOneSymbol(t *testing.T) {
	pkg := Package{Dir: "pkg", Symbols: []Symbol{
		{Name: "F", Kind: Function},
		{Name: "T", Kind: Type},
	}}
	if got, err := pkg.Select("F"); err != nil || len(got) != 1 {
		t.Fatalf("Select(F) = %v, %v", got, err)
	}
	if got, err := pkg.Select("T"); err != nil || len(got) != 0 {
		t.Fatalf("Select(T) = %v, %v", got, err)
	}
}

// TestSelectRefusesMissingAndAmbiguousNames
//
//	tests: Package.Select
//	behaviour: a name with no symbol, or with two, is refused and the count is said
//	added: 2026-12-11
//	anti-test of: TestSelectResolvesExactlyOneSymbol
func TestSelectRefusesMissingAndAmbiguousNames(t *testing.T) {
	pkg := Package{Dir: "pkg", Symbols: []Symbol{
		{Name: "Twice", File: "a.go"}, {Name: "Twice", File: "b.go"},
	}}
	for word, count := range map[string]string{"Absent": "found 0", "Twice": "found 2"} {
		if _, err := pkg.Select(word); err == nil || !strings.Contains(err.Error(), count) {
			t.Errorf("Select(%q) gave %v, want %q", word, err, count)
		}
	}
}

// TestDirectCandidatesNameTestsThatSpellTheTarget
//
//	tests: Package.DirectCandidates
//	behaviour: a test that spells the target or a selected method name is a candidate
//	added: 2026-12-11
func TestDirectCandidatesNameTestsThatSpellTheTarget(t *testing.T) {
	pkg := Package{Tests: []string{"TestA", "TestB"}, mentions: map[string]map[string]bool{
		"TestA": {"Thing": true},
		"TestB": {"Run": true},
	}}
	methods := []Symbol{{Name: "Thing.Run"}}
	if got := pkg.DirectCandidates("Thing", methods); !slices.Equal(got, []string{"TestA", "TestB"}) {
		t.Fatalf("candidates %v", got)
	}
}

// TestDirectCandidatesLeaveOutTestsThatSpellNothingOfIt
//
//	tests: Package.DirectCandidates
//	behaviour: tests that mention neither the target nor a method give no candidate
//	added: 2026-12-11
//	anti-test of: TestDirectCandidatesNameTestsThatSpellTheTarget
func TestDirectCandidatesLeaveOutTestsThatSpellNothingOfIt(t *testing.T) {
	pkg := Package{Tests: []string{"TestA"}, mentions: map[string]map[string]bool{
		"TestA": {"Other": true},
	}}
	plain := []Symbol{{Name: "Thing"}, {Name: "Thing.Run"}}
	if got := pkg.DirectCandidates("Thing", plain); len(got) != 0 {
		t.Fatalf("candidates %v", got)
	}
}

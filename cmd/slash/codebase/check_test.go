package codebase

import (
	"encoding/json"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestNamesGiveAnchoredLiteralGoTestPatterns
//
//	tests: TestPattern
//	behaviour: several names make one alternation and a subtest path makes anchored parts
//	added: 2026-12-09
func TestNamesGiveAnchoredLiteralGoTestPatterns(t *testing.T) {
	if got := TestPattern([]string{"TestOne", "TestTwo"}); got != "^(TestOne|TestTwo)$" {
		t.Fatalf("pattern %q", got)
	}
	if got := TestPattern([]string{"TestOne/Case [2]"}); got != `^TestOne$/^Case_\[2\]$` {
		t.Fatalf("pattern %q", got)
	}
}

// TestPatternOfANameWithMetacharactersMatchesOnlyThatName
//
//	tests: TestPattern
//	behaviour: a dot in a name is literal, so a name that differs there does not match
//	added: 2026-12-11
//	anti-test of: TestNamesGiveAnchoredLiteralGoTestPatterns
func TestPatternOfANameWithMetacharactersMatchesOnlyThatName(t *testing.T) {
	// A TestPattern that escaped brackets, which the positive's example
	// has, but not dots, which it has not, passes the positive and fails
	// here.
	pattern := regexp.MustCompile(TestPattern([]string{"TestA.B", "TestC"}))
	if !pattern.MatchString("TestA.B") {
		t.Fatal("the name itself does not match")
	}
	for _, other := range []string{"TestAxB", "TestC2", "xTestC"} {
		if pattern.MatchString(other) {
			t.Fatalf("pattern matched %q", other)
		}
	}
}

// TestMutationSelectionRefusesSameFileReceiverCollision
//
//	tests: Package.MutationPattern
//	behaviour: two methods of one bare name in one file cannot be told apart by Game
//	added: 2026-12-09
func TestMutationSelectionRefusesSameFileReceiverCollision(t *testing.T) {
	a := Symbol{Name: "A.Run", File: "pkg/a.go", Kind: Method, Member: "A"}
	b := Symbol{Name: "B.Run", File: "pkg/a.go", Kind: Method, Member: "B"}
	pkg := Package{Symbols: []Symbol{a, b}}
	if _, err := pkg.MutationPattern([]Symbol{a}); err == nil {
		t.Fatal("indistinguishable receiver would mutate both methods")
	}
}

// TestMutationSelectionAcceptsReceiversInSeparateFiles
//
//	tests: Package.MutationPattern
//	behaviour: methods of one bare name in different files give an exact file and name match
//	added: 2026-12-11
//	anti-test of: TestMutationSelectionRefusesSameFileReceiverCollision
func TestMutationSelectionAcceptsReceiversInSeparateFiles(t *testing.T) {
	a := Symbol{Name: "A.Run", File: "pkg/a.go", Kind: Method, Member: "A"}
	b := Symbol{Name: "B.Run", File: "pkg/b.go", Kind: Method, Member: "B"}
	typed := Symbol{Name: "A", File: "pkg/a.go", Kind: Type}
	pkg := Package{Symbols: []Symbol{a, b, typed}}
	got, err := pkg.MutationPattern([]Symbol{a})
	if err != nil || got != `^(pkg/a\.go:Run)$` {
		t.Fatalf("mutation selector %q, %v", got, err)
	}
}

// TestMutationSelectionRefusesNothingToMutate
//
//	tests: Package.MutationPattern
//	behaviour: an empty selection is refused with the package's folder named
//	added: 2026-12-11
func TestMutationSelectionRefusesNothingToMutate(t *testing.T) {
	_, err := Package{Dir: "pkg"}.MutationPattern(nil)
	if err == nil || !strings.Contains(err.Error(), "pkg") {
		t.Fatalf("empty selection gave %v", err)
	}
}

// TestMutationSelectionJoinsEveryChosenMethodInOrder
//
//	tests: Package.MutationPattern
//	behaviour: several chosen methods are alternatives in sorted order
//	added: 2026-12-11
//	anti-test of: TestMutationSelectionRefusesNothingToMutate
func TestMutationSelectionJoinsEveryChosenMethodInOrder(t *testing.T) {
	b := Symbol{Name: "B.Run", File: "pkg/b.go", Kind: Method, Member: "B"}
	a := Symbol{Name: "A.Run", File: "pkg/a.go", Kind: Method, Member: "A"}
	got, err := Package{}.MutationPattern([]Symbol{b, a})
	if err != nil || got != `^(pkg/a\.go:Run|pkg/b\.go:Run)$` {
		t.Fatalf("mutation selector %q, %v", got, err)
	}
}

// TestRelatedUsesObservedReachAndIncludesUnknowns
//
//	tests: Package.Related
//	behaviour: tests that reached the symbol are measured and unrecorded or broken ones unknown
//	added: 2026-12-09
func TestRelatedUsesObservedReachAndIncludesUnknowns(t *testing.T) {
	pkg := Package{Tests: []string{"TestHit", "TestMiss", "TestBroken", "TestNew"}}
	target := []Symbol{{Name: "Thing.F", File: "pkg/f.go"}}
	evidence := Evidence{Tests: []ReachTest{
		{Name: "TestHit", Passed: true, Reached: []string{"pkg/f.go:Thing.F"}},
		{Name: "TestMiss", Passed: true, Reached: []string{"pkg/f.go:Other"}},
		{Name: "TestBroken", Everything: true},
	}}
	got := pkg.Related(evidence, target)
	if !slices.Equal(got.Measured, []string{"TestHit"}) ||
		!slices.Equal(got.Unknown, []string{"TestBroken", "TestNew"}) {
		t.Fatalf("wrong selection %+v", got)
	}
}

// TestRelatedLeavesOutPassingTestsThatMissedTheSymbol
//
//	tests: Package.Related
//	behaviour: passing tests that reached only other code are neither measured nor unknown
//	added: 2026-12-11
//	anti-test of: TestRelatedUsesObservedReachAndIncludesUnknowns
func TestRelatedLeavesOutPassingTestsThatMissedTheSymbol(t *testing.T) {
	pkg := Package{Tests: []string{"TestMiss"}}
	evidence := Evidence{Tests: []ReachTest{
		{Name: "TestMiss", Passed: true, Reached: []string{"pkg/f.go:Other"}},
	}}
	got := pkg.Related(evidence, []Symbol{{Name: "Thing.F", File: "pkg/f.go"}})
	if len(got.Measured) != 0 || len(got.Unknown) != 0 {
		t.Fatalf("wrong selection %+v", got)
	}
}

// TestCoverageJoinsStatementsByFileAndReceiver
//
//	tests: Package.ReadCoverage, Coverage.For
//	behaviour: blocks count to the package and to the symbol and type that contain them
//	added: 2026-12-09
func TestCoverageJoinsStatementsByFileAndReceiver(t *testing.T) {
	coverageFile := filepath.Join(t.TempDir(), "proof.cover")
	raw := "mode: set\n" +
		Module + "/pkg/a.go:5.1,5.5 2 1\n" +
		Module + "/pkg/b.go:5.1,5.5 3 0\n" +
		Module + "/pkg/a.go:1.1,1.5 1 1\n" +
		Module + "/pkg/deeper/c.go:5.1,5.5 7 1\n" +
		Module + "/other/a.go:5.1,5.5 8 1\n"
	if err := os.WriteFile(coverageFile, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Symbol{Name: "A.Run", File: "pkg/a.go", Kind: Method, Member: "A",
		Start: token.Position{Line: 4, Column: 1}, End: token.Position{Line: 6, Column: 1}}
	b := a
	b.Name, b.File, b.Member = "B.Run", "pkg/b.go", "B"
	pkg := Package{Path: Module + "/pkg", Dir: "pkg", Symbols: []Symbol{a, b}}
	cov, err := pkg.ReadCoverage(coverageFile)
	if err != nil || cov.Package != (Count{Hit: 3, Total: 6}) ||
		cov.For(a) != (Count{Hit: 2, Total: 2}) || cov.For(b) != (Count{Total: 3}) ||
		cov.For(Symbol{Kind: Type, Name: "A"}) != (Count{Hit: 2, Total: 2}) {
		t.Fatalf("wrong coverage: %+v, %v", cov, err)
	}
}

// TestCoverageRefusesAProfileWithNoBlocksOfThePackage
//
//	tests: Package.ReadCoverage
//	behaviour: a profile that holds only other packages is refused, a missing file is refused
//	added: 2026-12-11
//	anti-test of: TestCoverageOfAProfileWithNoBlocksIsEmpty
func TestCoverageRefusesAProfileWithNoBlocksOfThePackage(t *testing.T) {
	// A ReadCoverage that accepted any profile with no blocks of this
	// package passes the positive, whose profile is only a mode line,
	// and fails here, where the blocks are another package's.
	folder := t.TempDir()
	profile := filepath.Join(folder, "other.cover")
	raw := "mode: set\n" + Module + "/other/a.go:5.1,5.5 8 1\n"
	if err := os.WriteFile(profile, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	pkg := Package{Path: Module + "/pkg", Dir: "pkg"}
	if _, err := pkg.ReadCoverage(profile); err == nil {
		t.Fatal("a profile of another package was accepted")
	}
	if _, err := pkg.ReadCoverage(filepath.Join(folder, "missing.cover")); err == nil {
		t.Fatal("a missing profile was accepted")
	}
}

// TestCoverageOfAProfileWithNoBlocksIsEmpty
//
//	tests: Package.ReadCoverage
//	behaviour: a profile with only its mode line is accepted and measures nothing
//	added: 2026-12-11
func TestCoverageOfAProfileWithNoBlocksIsEmpty(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "empty.cover")
	if err := os.WriteFile(profile, []byte("mode: set\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cov, err := Package{Path: Module + "/pkg"}.ReadCoverage(profile)
	if err != nil || cov.Package != (Count{}) {
		t.Fatalf("coverage %+v, %v", cov, err)
	}
}

// TestCoverageOfABlockOutsideEverySymbolCountsOnlyForThePackage
//
//	tests: Package.ReadCoverage
//	behaviour: a block outside every symbol is in the package total and in no symbol
//	added: 2026-12-11
//	anti-test of: TestCoverageJoinsStatementsByFileAndReceiver
func TestCoverageOfABlockOutsideEverySymbolCountsOnlyForThePackage(t *testing.T) {
	// A ReadCoverage that gave every block to the nearest symbol passes
	// the positive, whose blocks lie inside symbols, and fails here,
	// where the block lies outside them all.
	profile := filepath.Join(t.TempDir(), "outside.cover")
	raw := "mode: set\n" + Module + "/pkg/a.go:1.1,1.5 4 1\n"
	if err := os.WriteFile(profile, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Symbol{Name: "F", File: "pkg/a.go", Kind: Function,
		Start: token.Position{Line: 5, Column: 1}, End: token.Position{Line: 6, Column: 1}}
	pkg := Package{Path: Module + "/pkg", Dir: "pkg", Symbols: []Symbol{a}}
	cov, err := pkg.ReadCoverage(profile)
	if err != nil || cov.Package != (Count{Hit: 4, Total: 4}) || cov.For(a) != (Count{}) {
		t.Fatalf("coverage %+v, %v", cov, err)
	}
}

// TestCountSaysItsFractionAndStatements
//
//	tests: Count.String, Count.Add
//	behaviour: added counts say a percentage with their covered and total statements
//	added: 2026-12-11
func TestCountSaysItsFractionAndStatements(t *testing.T) {
	var count Count
	count.Add(1, 2)
	count.Add(2, 2)
	if got := count.String(); got != "75.0% (3/4 statements)" {
		t.Fatalf("count says %q", got)
	}
}

// TestCountOfNothingSaysNothingWasMeasured
//
//	tests: Count.String
//	behaviour: a count with no statements says so instead of dividing by zero
//	added: 2026-12-11
//	anti-test of: TestCountSaysItsFractionAndStatements
func TestCountOfNothingSaysNothingWasMeasured(t *testing.T) {
	if got := (Count{}).String(); got != "no measured statements" {
		t.Fatalf("count says %q", got)
	}
}

// recordedEvidence writes a Game reach record for sum into the folders of
// kind below root, as Game files them.
func recordedEvidence(t *testing.T, root, kind, pkg, sum string, record any) {
	t.Helper()
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".game5", "testing", kind, filepath.FromSlash(pkg))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sum+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRecordedSelectsTheNewestCompleteGameEvidence
//
//	tests: Recorded
//	behaviour: the newest record that has its source twin is chosen over unfinished ones
//	added: 2026-12-09
func TestRecordedSelectsTheNewestCompleteGameEvidence(t *testing.T) {
	root := t.TempDir()
	pkg := Module + "/pkg"
	when := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		sum      string
		when     time.Time
		complete bool
	}{
		{"old", when, true},
		{"current", when.Add(time.Minute), true},
		{"unfinished", when.Add(time.Hour), false},
	} {
		record := Evidence{Package: pkg, Sum: row.sum, When: row.when}
		recordedEvidence(t, root, "coverage", pkg, row.sum, record)
		if row.complete {
			recordedEvidence(t, root, "ast", pkg, row.sum, record)
		}
	}
	got, err := Recorded(root, pkg)
	if err != nil || got.Sum != "current" {
		t.Fatalf("recorded %+v, %v", got, err)
	}
}

// TestRecordedFindsNothingWithoutAUsableRecord
//
//	tests: Recorded
//	behaviour: no record folder, or only entries that are no record, gives empty evidence
//	added: 2026-12-11
//	anti-test of: TestRecordedSelectsTheNewestCompleteGameEvidence
func TestRecordedFindsNothingWithoutAUsableRecord(t *testing.T) {
	root := t.TempDir()
	pkg := Module + "/pkg"
	if got, err := Recorded(root, pkg); err != nil || !got.When.IsZero() {
		t.Fatalf("recorded %+v, %v", got, err)
	}
	dir := filepath.Join(root, ".game5", "testing", "coverage", filepath.FromSlash(pkg))
	if err := os.MkdirAll(filepath.Join(dir, "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Recorded(root, pkg); err != nil || !got.When.IsZero() {
		t.Fatalf("recorded %+v, %v", got, err)
	}
}

// TestRecordedRefusesRecordsItCannotTrust
//
//	tests: Recorded
//	behaviour: bad JSON, a wrong identity, an unreadable record and blocked folders are errors
//	added: 2026-12-11
func TestRecordedRefusesRecordsItCannotTrust(t *testing.T) {
	pkg := Module + "/pkg"
	when := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	good := Evidence{Package: pkg, Sum: "one", When: when}
	for name, prepare := range map[string]func(t *testing.T, root string){
		"bad json": func(t *testing.T, root string) {
			recordedEvidence(t, root, "ast", pkg, "one", good)
			recordedEvidence(t, root, "coverage", pkg, "one", "not a record")
		},
		"wrong sum": func(t *testing.T, root string) {
			wrong := good
			wrong.Sum = "other"
			recordedEvidence(t, root, "ast", pkg, "one", good)
			recordedEvidence(t, root, "coverage", pkg, "one", wrong)
		},
		"no time": func(t *testing.T, root string) {
			timeless := good
			timeless.When = time.Time{}
			recordedEvidence(t, root, "ast", pkg, "one", good)
			recordedEvidence(t, root, "coverage", pkg, "one", timeless)
		},
		"unreadable record": func(t *testing.T, root string) {
			recordedEvidence(t, root, "ast", pkg, "one", good)
			recordedEvidence(t, root, "coverage", pkg, "two", good)
			dir := filepath.Join(root, ".game5", "testing", "coverage", filepath.FromSlash(pkg))
			if err := os.Symlink("gone", filepath.Join(dir, "one.json")); err != nil {
				t.Fatal(err)
			}
		},
		"twin folder is a file": func(t *testing.T, root string) {
			recordedEvidence(t, root, "coverage", pkg, "one", good)
			astDir := filepath.Join(root, ".game5", "testing", "ast", "github.com", "slayer-engine", "slayer")
			if err := os.MkdirAll(astDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(astDir, "pkg"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"records folder is a file": func(t *testing.T, root string) {
			dir := filepath.Join(root, ".game5", "testing", "coverage", "github.com", "slayer-engine", "slayer")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "pkg"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"no checkout": func(t *testing.T, root string) {
			if err := os.RemoveAll(root); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			prepare(t, root)
			if _, err := Recorded(root, pkg); err == nil {
				t.Fatal("the record was trusted")
			}
		})
	}
}

// TestRecordedTakesTheLaterOfTwoRecordsMadeAtOnce
//
//	tests: Recorded
//	behaviour: well formed records with one time are accepted and the later name wins
//	added: 2026-12-11
//	anti-test of: TestRecordedRefusesRecordsItCannotTrust
func TestRecordedTakesTheLaterOfTwoRecordsMadeAtOnce(t *testing.T) {
	root := t.TempDir()
	pkg := Module + "/pkg"
	when := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	for _, sum := range []string{"aaa", "bbb"} {
		record := Evidence{Package: pkg, Sum: sum, When: when}
		recordedEvidence(t, root, "coverage", pkg, sum, record)
		recordedEvidence(t, root, "ast", pkg, sum, record)
	}
	got, err := Recorded(root, pkg)
	if err != nil || got.Sum != "bbb" {
		t.Fatalf("recorded %+v, %v", got, err)
	}
}

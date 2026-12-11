package codebase

import (
	"encoding/json"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNamesGiveAnchoredLiteralGoTestPatterns(t *testing.T) {
	if got := TestPattern([]string{"TestOne", "TestTwo"}); got != "^(TestOne|TestTwo)$" {
		t.Fatalf("pattern %q", got)
	}
	if got := TestPattern([]string{"TestOne/Case [2]"}); got != `^TestOne$/^Case_\[2\]$` {
		t.Fatalf("pattern %q", got)
	}
}

func TestMutationSelectionRefusesSameFileReceiverCollision(t *testing.T) {
	a := Symbol{Name: "A.Run", File: "pkg/a.go", Kind: Method, Member: "A"}
	b := Symbol{Name: "B.Run", File: "pkg/a.go", Kind: Method, Member: "B"}
	pkg := Package{Symbols: []Symbol{a, b}}
	if _, err := pkg.MutationPattern([]Symbol{a}); err == nil {
		t.Fatal("indistinguishable receiver would mutate both methods")
	}
	pkg.Symbols[1].File = "pkg/b.go"
	got, err := pkg.MutationPattern([]Symbol{a})
	if err != nil || !strings.Contains(got, `pkg/a\.go:Run`) {
		t.Fatalf("mutation selector %q, %v", got, err)
	}
}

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

func TestCoverageJoinsStatementsByFileAndReceiver(t *testing.T) {
	coverageFile := filepath.Join(t.TempDir(), "proof.cover")
	raw := "mode: set\n" +
		Module + "/pkg/a.go:5.1,5.5 2 1\n" +
		Module + "/pkg/b.go:5.1,5.5 3 0\n" +
		Module + "/pkg/a.go:1.1,1.5 1 1\n" +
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
		raw, err := json.Marshal(Evidence{Package: pkg, Sum: row.sum, When: row.when})
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"coverage", "ast"} {
			if kind == "ast" && !row.complete {
				continue
			}
			dir := filepath.Join(root, ".game5", "testing", kind, filepath.FromSlash(pkg))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, row.sum+".json"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := Recorded(root, pkg)
	if err != nil || got.Sum != "current" {
		t.Fatalf("recorded %+v, %v", got, err)
	}
}

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/cmd/slash/codebase"
	"go.uber.org/mock/gomock"
)

// profiled expects a test run into a coverage profile whose arguments
// carry the run pattern, which is empty for no filter.
func (rig *codeRig) profiled(pattern string) *gomock.Call {
	return rig.mock.EXPECT().Run(gomock.Any(), rig.root, gomock.Any(),
		gomock.Cond(func(args []string) bool {
			hasProfile := slices.ContainsFunc(args, func(arg string) bool {
				return strings.HasPrefix(arg, "-coverprofile=")
			})
			if pattern == "" {
				return hasProfile && !slices.ContainsFunc(args, func(arg string) bool {
					return strings.HasPrefix(arg, "-run=")
				})
			}
			return hasProfile && slices.Contains(args, "-run="+pattern)
		}), gomock.Any(), gomock.Any(), gomock.Any())
}

// recordReach files Game's reach record of alpha at the time, as Game does:
// the record and its source twin.
func recordReach(t *testing.T, root, sum string, when time.Time, tests ...codebase.ReachTest) {
	t.Helper()
	pkg := codebase.Module + "/alpha"
	raw, err := json.Marshal(codebase.Evidence{Package: pkg, Sum: sum, When: when, Tests: tests})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"coverage", "ast"} {
		put(t, root, filepath.Join(".game5", "testing", kind, filepath.FromSlash(pkg), sum+".json"), string(raw))
	}
}

// TestCodeListsPackagesMatchingTheFilter
//
//	tests: codeTask.run
//	behaviour: packages prints the names that hold the filter, one to a line
//	added: 2026-12-11
func TestCodeListsPackagesMatchingTheFilter(t *testing.T) {
	rig := newCodeRig(t)
	put(t, rig.root, "beta/beta.go", "package beta\n")
	status, out, errs := rig.run(t, []string{"--tags=special"}, "packages", "alph")
	if status != 0 || out != "alpha\n" {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodePackagesFailsWhenGoCannotRun
//
//	tests: codeTask.run
//	behaviour: packages says why when the go command cannot start and prints no name
//	added: 2026-12-11
//	anti-test of: TestCodeListsPackagesMatchingTheFilter
func TestCodePackagesFailsWhenGoCannotRun(t *testing.T) {
	rig := newCodeRig(t)
	t.Setenv("PATH", t.TempDir())
	status, out, errs := rig.run(t, nil, "packages")
	if status == 0 || out != "" || !strings.Contains(errs, "go") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeListsSymbolsAndTests
//
//	tests: codeTask.run
//	behaviour: symbols print kind, name and line, and tests print the entry points
//	added: 2026-12-11
func TestCodeListsSymbolsAndTests(t *testing.T) {
	rig := newCodeRig(t)
	_, symbols, errs := rig.run(t, nil, "symbols", "alpha")
	if !strings.Contains(symbols, "alpha/alpha.go:3\n") || !strings.Contains(symbols, "method  Box.Open") {
		t.Errorf("symbols %q, errors %q", symbols, errs)
	}
	_, tests, errs := rig.run(t, nil, "tests", "alpha")
	if tests != "TestAdd\nTestBoxOpen\n" {
		t.Errorf("tests %q, errors %q", tests, errs)
	}
}

// TestCodeSymbolsOfAMissingPackageAreRefused
//
//	tests: codeTask.run
//	behaviour: a package that is not in the checkout is an error and prints no symbol
//	added: 2026-12-11
//	anti-test of: TestCodeListsSymbolsAndTests
func TestCodeSymbolsOfAMissingPackageAreRefused(t *testing.T) {
	rig := newCodeRig(t)
	status, out, _ := rig.run(t, nil, "symbols", "absent")
	if status == 0 || out != "" {
		t.Fatalf("status %d, output %q", status, out)
	}
}

// TestCodeReachAndCollectAskGame
//
//	tests: codeTask.run, codeTask.withWorkers
//	behaviour: reach asks Game about the package and collect adds the worker count
//	added: 2026-12-11
func TestCodeReachAndCollectAskGame(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("reach", "alpha").Return(nil)
	rig.game("reach", "--collect", "alpha", "--workers=3").Return(nil)
	if status, _, errs := rig.run(t, nil, "reach", "alpha"); status != 0 {
		t.Errorf("reach: status %d, errors %q", status, errs)
	}
	if status, _, errs := rig.run(t, []string{"--workers=3"}, "collect", "alpha"); status != 0 {
		t.Errorf("collect: status %d, errors %q", status, errs)
	}
}

// TestCodeCollectWithoutWorkersAddsNoWorkerFlag
//
//	tests: codeTask.run, codeTask.withWorkers, codeTask.gameWithOutput
//	behaviour: collect with no worker count asks plain and says Game's failure
//	added: 2026-12-11
//	anti-test of: TestCodeReachAndCollectAskGame
func TestCodeCollectWithoutWorkersAddsNoWorkerFlag(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("reach", "--collect", "alpha").Return(errors.New("boom"))
	status, _, errs := rig.run(t, nil, "collect", "alpha")
	if status == 0 || !strings.Contains(errs, "game reach alpha: boom") {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeMutateScopesGameToTheSelection
//
//	tests: codeTask.mutate
//	behaviour: mutate asks for the package, one symbol's exact file and name, and the options
//	added: 2026-12-11
func TestCodeMutateScopesGameToTheSelection(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("mutants", "--package=alpha").Return(nil)
	rig.game("mutants", "--package=alpha", `--only=^(alpha/alpha\.go:Add)$`, "--bench").Return(nil)
	rig.game("mutants", "--package=alpha", "--sample", "--budget=5", "--workers=2").Return(nil)
	for _, run := range []struct {
		flags []string
		args  []string
	}{
		{nil, []string{"alpha"}},
		{[]string{"--bench"}, []string{"alpha", "Add"}},
		{[]string{"--budget=5", "--workers=2"}, []string{"alpha"}},
	} {
		if status, _, errs := rig.run(t, run.flags, "mutate", run.args...); status != 0 {
			t.Errorf("%v %v: status %d, errors %q", run.flags, run.args, status, errs)
		}
	}
}

// TestCodeMutateRefusesWhatGameCannotTell
//
//	tests: codeTask.mutate
//	behaviour: an unknown symbol or one Game cannot tell from another method is refused
//	added: 2026-12-11
//	anti-test of: TestCodeMutateScopesGameToTheSelection
func TestCodeMutateRefusesWhatGameCannotTell(t *testing.T) {
	rig := newCodeRig(t)
	for _, target := range []string{"Absent", "Cell"} {
		status, _, errs := rig.run(t, nil, "mutate", "alpha", target)
		if status == 0 || errs == "" {
			t.Errorf("%s: status %d, errors %q", target, status, errs)
		}
	}
}

// TestCodeRelatedPrintsDirectCandidatesWithoutRecordedReach
//
//	tests: codeTask.related
//	behaviour: with no Game record the tests that spell the symbol are offered as candidates
//	added: 2026-12-11
func TestCodeRelatedPrintsDirectCandidatesWithoutRecordedReach(t *testing.T) {
	rig := newCodeRig(t)
	status, out, errs := rig.run(t, nil, "related", "alpha", "Add")
	want := "Add · direct source references. Use code collect alpha to measure test reach.\n  candidate TestAdd\n"
	if status != 0 || out != want {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeRelatedPrintsRecordedReachWhenGameRecordedIt
//
//	tests: codeTask.related
//	behaviour: recorded reach lists reached and unknown tests and says when none match
//	added: 2026-12-11
//	anti-test of: TestCodeRelatedPrintsDirectCandidatesWithoutRecordedReach
func TestCodeRelatedPrintsRecordedReachWhenGameRecordedIt(t *testing.T) {
	rig := newCodeRig(t)
	then := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	recordReach(t, rig.root, "first", then, codebase.ReachTest{Name: "TestAdd", Passed: true,
		Reached: []string{"alpha/alpha.go:Add"}})
	_, out, errs := rig.run(t, nil, "related", "alpha", "Add")
	for _, want := range []string{"Add · recorded reach from ", "  reached TestAdd\n", "  unknown TestBoxOpen\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %q (errors %q)", out, want, errs)
		}
	}
	recordReach(t, rig.root, "second", then.Add(time.Hour),
		codebase.ReachTest{Name: "TestAdd", Passed: true, Reached: []string{"alpha/alpha.go:Other"}},
		codebase.ReachTest{Name: "TestBoxOpen", Passed: true})
	_, out, errs = rig.run(t, nil, "related", "alpha", "Add")
	if !strings.Contains(out, "  no matching tests in the recorded evidence\n") {
		t.Errorf("output %q, errors %q", out, errs)
	}
}

// TestCodeRelatedRefusesWhatItCannotRelate
//
//	tests: codeTask.related
//	behaviour: an unknown symbol, a type with no methods and a damaged record are refused
//	added: 2026-12-11
func TestCodeRelatedRefusesWhatItCannotRelate(t *testing.T) {
	rig := newCodeRig(t)
	for target, said := range map[string]string{"Absent": "expected one symbol",
		"Left": "has no receiver methods"} {
		status, _, errs := rig.run(t, nil, "related", "alpha", target)
		if status == 0 || !strings.Contains(errs, said) {
			t.Errorf("%s: status %d, errors %q", target, status, errs)
		}
	}
	damaged := filepath.Join(".game5", "testing", "coverage", "github.com", "slayer-engine", "slayer", "alpha")
	put(t, rig.root, filepath.Join(damaged, "bad.json"), "{")
	put(t, rig.root, filepath.Join(".game5", "testing", "ast", "github.com", "slayer-engine", "slayer", "alpha", "bad.json"), "{")
	status, _, errs := rig.run(t, nil, "related", "alpha", "Add")
	if status == 0 || !strings.Contains(errs, "cannot parse") {
		t.Errorf("damaged record: status %d, errors %q", status, errs)
	}
}

// TestCodeRelatedAcceptsATypeThroughItsMethods
//
//	tests: codeTask.related
//	behaviour: a type with methods is related through them and its candidates are printed
//	added: 2026-12-11
//	anti-test of: TestCodeRelatedRefusesWhatItCannotRelate
func TestCodeRelatedAcceptsATypeThroughItsMethods(t *testing.T) {
	rig := newCodeRig(t)
	status, out, errs := rig.run(t, nil, "related", "alpha", "Box")
	if status != 0 || !strings.Contains(out, "  candidate TestBoxOpen\n") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeTestRunsAPackageThroughGameWithItsTags
//
//	tests: codeTask.runTests, codeTask.runGoTest
//	behaviour: test with no target runs the package with the tags and no run filter
//	added: 2026-12-11
func TestCodeTestRunsAPackageThroughGameWithItsTags(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("test", "--", "-p=2", "-tags=special", "./alpha").Return(nil)
	if status, _, errs := rig.run(t, []string{"--tags=special"}, "test", "alpha"); status != 0 {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeTestWithoutTagsOrTargetAddsNeitherFlag
//
//	tests: codeTask.runTests, codeTask.runGoTest
//	behaviour: with no tags the Game test command has no tags flag
//	added: 2026-12-11
//	anti-test of: TestCodeTestRunsAPackageThroughGameWithItsTags
func TestCodeTestWithoutTagsOrTargetAddsNeitherFlag(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("test", "--", "-p=2", "./alpha").Return(errors.New("red"))
	status, _, errs := rig.run(t, nil, "test", "alpha")
	if status == 0 || !strings.Contains(errs, "game test alpha: red") {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeTestRunsAnExactTestAndConfirmsItRan
//
//	tests: codeTask.runTests, observedTest.Write
//	behaviour: an exact subtest is run verbosely and accepted once Game prints its run line
//	added: 2026-12-11
func TestCodeTestRunsAnExactTestAndConfirmsItRan(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("test", "--", "-p=2", "-run=^TestAdd$/^some_case$", "-v", "./alpha").
		DoAndReturn(writing("", "=== RUN   TestAdd/some_case\n"))
	status, _, errs := rig.run(t, nil, "test", "alpha", "TestAdd/some case")
	if status != 0 {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeRefusesAnExactTestThatDidNotRun
//
//	tests: codeTask.runTests, observedTest.Write
//	behaviour: a green Game run that never printed the test's run line is an error
//	added: 2026-12-11
//	anti-test of: TestCodeTestRunsAnExactTestAndConfirmsItRan
func TestCodeRefusesAnExactTestThatDidNotRun(t *testing.T) {
	rig := newCodeRig(t)
	rig.game("test", "--", "-p=2", "-run=^TestAdd$", "-v", "./alpha").
		DoAndReturn(writing("", "ok  \talpha\n"))
	status, _, errs := rig.run(t, nil, "test", "alpha", "TestAdd")
	if status == 0 || !strings.Contains(errs, `test "TestAdd" did not run in alpha`) {
		t.Fatalf("status %d, errors %q", status, errs)
	}
}

// TestCodeTestOfASymbolRunsItsSelectedTests
//
//	tests: codeTask.runTests, codeTask.measure, codeTask.printCoverage
//	behaviour: the tests that spell a symbol run with a profile that must reach the symbol
//	added: 2026-12-11
func TestCodeTestOfASymbolRunsItsSelectedTests(t *testing.T) {
	rig := newCodeRig(t)
	rig.profiled("^TestAdd$").DoAndReturn(writing(codeProfileOf("1"), ""))
	status, out, errs := rig.run(t, nil, "test", "alpha", "Add")
	if status != 0 || !strings.Contains(out, "Coverage Add  100.0% (1/1 statements)\n") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeTestOfASymbolIsRefusedWhenNothingExercisesIt
//
//	tests: codeTask.runTests, codeTask.measure
//	behaviour: no symbol, no tests, a missed symbol, a red run or no profile each fail the test
//	added: 2026-12-11
//	anti-test of: TestCodeTestOfASymbolRunsItsSelectedTests
func TestCodeTestOfASymbolIsRefusedWhenNothingExercisesIt(t *testing.T) {
	for _, refusal := range []struct {
		name, target string
		measured     bool
		profile      string
		fail         error
		said         string
	}{
		{name: "no symbol", target: "Absent", said: "expected one symbol"},
		{name: "no tests", target: "Pair", said: "no tests selected for Pair"},
		{name: "a missed one", target: "Add", measured: true,
			profile: codeProfileOf("0"), said: "did not exercise Add"},
		{name: "a red run", target: "Add", measured: true,
			fail: errors.New("red"), said: "red"},
		{name: "no profile", target: "Add", measured: true,
			profile: "garbage", said: "mode"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			rig := newCodeRig(t)
			if refusal.measured {
				call := rig.profiled("^TestAdd$")
				if refusal.fail != nil {
					call.Return(refusal.fail)
				} else {
					call.DoAndReturn(writing(refusal.profile, ""))
				}
			}
			status, _, errs := rig.run(t, nil, "test", "alpha", refusal.target)
			if status == 0 || !strings.Contains(errs, refusal.said) {
				t.Fatalf("status %d, errors %q, want %q", status, errs, refusal.said)
			}
		})
	}
}

// TestCodeCoverMeasuresAPackageAndListsItsSymbols
//
//	tests: codeTask.cover, codeTask.coverageScope, codeTask.printCoverage
//	behaviour: cover with no target measures every test and prints the package and each symbol
//	added: 2026-12-11
func TestCodeCoverMeasuresAPackageAndListsItsSymbols(t *testing.T) {
	rig := newCodeRig(t)
	rig.profiled("").DoAndReturn(writing(codeProfileOf("1"), ""))
	status, out, errs := rig.run(t, nil, "cover", "alpha")
	if status != 0 || !strings.Contains(out, "Coverage alpha  100.0% (1/1 statements)\n") ||
		!strings.Contains(out, "  Add ") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeCoverReadsAnExistingProfile
//
//	tests: codeTask.cover
//	behaviour: cover with a profile file reads it, relative to the folder, and starts no Game
//	added: 2026-12-11
//	anti-test of: TestCodeCoverMeasuresAPackageAndListsItsSymbols
func TestCodeCoverReadsAnExistingProfile(t *testing.T) {
	rig := newCodeRig(t)
	put(t, rig.root, "proof.cover", codeProfileOf("0"))
	status, out, errs := rig.run(t, []string{"--from=proof.cover"}, "cover", "alpha", "Add")
	if status != 0 || !strings.Contains(out, "Coverage Add  0.0% (0/1 statements)\n") {
		t.Fatalf("status %d, output %q, errors %q", status, out, errs)
	}
}

// TestCodeCoverSavesTheProfileWhereAskedForOneNamedTest
//
//	tests: codeTask.cover, codeTask.measure
//	behaviour: one named test is measured and its profile is saved to the file asked for
//	added: 2026-12-11
func TestCodeCoverSavesTheProfileWhereAskedForOneNamedTest(t *testing.T) {
	rig := newCodeRig(t)
	rig.mock.EXPECT().Run(gomock.Any(), rig.root, gomock.Any(), gomock.Cond(func(args []string) bool {
		return slices.Contains(args, "-run=^TestAdd$") && slices.Contains(args, "-v")
	}), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(writing(codeProfileOf("1"), "=== RUN   TestAdd\n"))
	status, out, errs := rig.run(t, []string{"--test-name=TestAdd", "--out=saved.cover"}, "cover", "alpha", "Add")
	saved, err := os.ReadFile(filepath.Join(rig.root, "saved.cover"))
	if status != 0 || err != nil || string(saved) != codeProfileOf("1") ||
		!strings.Contains(out, "Saved coverage "+filepath.Join(rig.root, "saved.cover")) {
		t.Fatalf("status %d, output %q, errors %q, saved %q, %v", status, out, errs, saved, err)
	}
}

// TestCodeCoverRefusesWhatItCannotMeasure
//
//	tests: codeTask.cover, codeTask.measure, saveCoverage
//	behaviour: unknown names, unreadable or missing profiles, a red run and unsavable files fail
//	added: 2026-12-11
//	anti-test of: TestCodeCoverSavesTheProfileWhereAskedForOneNamedTest
func TestCodeCoverRefusesWhatItCannotMeasure(t *testing.T) {
	for _, refusal := range []struct {
		name     string
		flags    []string
		target   []string
		measured bool
		profile  string
		fail     error
		said     string
	}{
		{name: "unknown test", flags: []string{"--test-name=TestNope"},
			said: `no test "TestNope" in alpha`},
		{name: "unknown symbol", target: []string{"Absent"}, said: "expected one symbol"},
		{name: "missing from", flags: []string{"--from=missing.cover"},
			said: "missing.cover"},
		{name: "red run", measured: true, fail: errors.New("red"), said: "red"},
		{name: "no profile", measured: true, profile: "garbage", said: "mode"},
		{name: "unsavable", flags: []string{"--out=gone/x.cover"}, measured: true,
			profile: codeProfileOf("1"), said: "gone"},
		{name: "taken name", flags: []string{"--out=taken.cover"}, measured: true,
			profile: codeProfileOf("1"), said: "taken.cover"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			rig := newCodeRig(t)
			put(t, rig.root, "taken.cover", "mine")
			if refusal.measured {
				call := rig.profiled("")
				if refusal.fail != nil {
					call.Return(refusal.fail)
				} else {
					call.DoAndReturn(writing(refusal.profile, ""))
				}
			}
			status, _, errs := rig.run(t, refusal.flags, "cover", append([]string{"alpha"}, refusal.target...)...)
			if status == 0 || !strings.Contains(errs, refusal.said) {
				t.Fatalf("status %d, errors %q, want %q", status, errs, refusal.said)
			}
		})
	}
	t.Run("no temporary folder", func(t *testing.T) {
		rig := newCodeRig(t)
		realGo, err := exec.LookPath("go")
		if err != nil {
			t.Fatal(err)
		}
		shim := filepath.Join(t.TempDir(), "go")
		script := "#!/bin/sh\nTMPDIR=\"$CODE_TEST_TMPDIR\" exec " + realGo + " \"$@\"\n"
		if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CODE_TEST_TMPDIR", os.TempDir())
		t.Setenv("PATH", filepath.Dir(shim)+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("TMPDIR", filepath.Join(rig.root, "missing"))
		if status, _, _ := rig.run(t, nil, "cover", "alpha"); status == 0 {
			t.Fatal("cover measured with nowhere to put the profile")
		}
	})
}

// TestObservedTestFindsItsRunLineAcrossWrites
//
//	tests: observedTest.Write
//	behaviour: the run line is found when split over two writes and later writes are skipped
//	added: 2026-12-11
func TestObservedTestFindsItsRunLineAcrossWrites(t *testing.T) {
	record := &observedTest{name: "TestAdd"}
	for _, piece := range []string{"=== RUN   Te", "stAdd\nnoise\n", "more"} {
		if n, err := record.Write([]byte(piece)); n != len(piece) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", piece, n, err)
		}
	}
	if !record.found {
		t.Fatal("the run line was not found")
	}
}

// TestObservedTestIgnoresOtherLinesAndBoundsItsTail
//
//	tests: observedTest.Write
//	behaviour: other tests' run lines do not count and an endless line is cut at 64 KiB
//	added: 2026-12-11
//	anti-test of: TestObservedTestFindsItsRunLineAcrossWrites
func TestObservedTestIgnoresOtherLinesAndBoundsItsTail(t *testing.T) {
	record := &observedTest{name: "TestAdd"}
	long := strings.Repeat("x", 100<<10)
	for _, piece := range []string{"=== RUN   TestAddMore\n", "=== RUN   TestOther\n", long} {
		if n, err := record.Write([]byte(piece)); n != len(piece) || err != nil {
			t.Fatalf("Write gave %d, %v", n, err)
		}
	}
	if record.found || len(record.tail) != 1<<16 {
		t.Fatalf("found %v with a tail of %d bytes", record.found, len(record.tail))
	}
}

// TestSaveCoveragePublishesACopyBesideTheDestination
//
//	tests: saveCoverage
//	behaviour: the profile appears at the destination whole and no staging file is left
//	added: 2026-12-11
func TestSaveCoveragePublishesACopyBesideTheDestination(t *testing.T) {
	folder := t.TempDir()
	source := filepath.Join(folder, "source.cover")
	if err := os.WriteFile(source, []byte("profile"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(folder, "kept.cover")
	if err := saveCoverage(source, destination); err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(destination)
	left, _ := filepath.Glob(filepath.Join(folder, ".slash-cover-*"))
	if err != nil || string(kept) != "profile" || len(left) != 0 {
		t.Fatalf("kept %q, %v, staging files %v", kept, err, left)
	}
}

// TestSaveCoverageRefusesWhatItCannotPublish
//
//	tests: saveCoverage, stageCoverage
//	behaviour: a missing source, a missing folder or a taken name fail and nothing is replaced
//	added: 2026-12-11
//	anti-test of: TestSaveCoveragePublishesACopyBesideTheDestination
func TestSaveCoverageRefusesWhatItCannotPublish(t *testing.T) {
	folder := t.TempDir()
	source := filepath.Join(folder, "source.cover")
	if err := os.WriteFile(source, []byte("profile"), 0o600); err != nil {
		t.Fatal(err)
	}
	taken := filepath.Join(folder, "taken.cover")
	if err := os.WriteFile(taken, []byte("other run"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, destination := range map[string]string{
		"missing folder": filepath.Join(folder, "gone", "x.cover"),
		"taken name":     taken,
	} {
		if err := saveCoverage(source, destination); err == nil {
			t.Errorf("%s: the profile was published", name)
		}
	}
	if err := saveCoverage(filepath.Join(folder, "absent.cover"), filepath.Join(folder, "y.cover")); err == nil {
		t.Error("a missing source was published")
	}
	if kept, _ := os.ReadFile(taken); string(kept) != "other run" {
		t.Errorf("another run's file became %q", kept)
	}
	if left, _ := filepath.Glob(filepath.Join(folder, ".slash-cover-*")); len(left) != 0 {
		t.Errorf("staging files left: %v", left)
	}
}

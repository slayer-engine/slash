package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/slayer-engine/slash/cmd/slash/codebase"
)

// runTests runs the selected tests and checks that they exercise a named symbol.
func (task codeTask) runTests(pkg codebase.Package) error {
	if task.target == "" {
		return task.runGoTest(pkg, "", "", "")
	}
	if pkgHasTest(pkg, task.target) {
		name := strings.ReplaceAll(task.target, " ", "_")
		return task.runGoTest(pkg, codebase.TestPattern([]string{name}), name, "")
	}
	selected, symbols, err := task.related(pkg)
	if err != nil {
		return err
	}
	names := slices.Concat(selected.Measured, selected.Unknown)
	if len(names) == 0 {
		return fmt.Errorf("no tests selected for %s; run the package or name a test explicitly", task.target)
	}
	coverage, err := task.measure(pkg, codebase.TestPattern(names), "", "")
	if err != nil {
		return err
	}
	count := task.printCoverage(pkg, coverage, symbols, true)
	if count.Hit == 0 {
		return fmt.Errorf("the selected tests did not exercise %s in this run", task.target)
	}
	return nil
}

// pkgHasTest checks whether the top-level test name is declared.
func pkgHasTest(pkg codebase.Package, name string) bool {
	top, _, _ := strings.Cut(name, "/")
	return slices.Contains(pkg.Tests, top)
}

// cover reads an existing coverage profile or measures a new one.
func (task codeTask) cover(pkg codebase.Package) error {
	symbols, focused, err := task.coverageScope(pkg)
	if err != nil {
		return err
	}
	var coverage codebase.Coverage
	if task.call.Given("from") {
		coverage, err = pkg.ReadCoverage(absolute(task.directory, task.call.Value("from")))
	} else {
		test := strings.ReplaceAll(task.call.Value("test-name"), " ", "_")
		pattern := ""
		if test != "" {
			if !pkgHasTest(pkg, test) {
				return fmt.Errorf("no test %q in %s", test, pkg.Dir)
			}
			pattern = codebase.TestPattern([]string{test})
		}
		out := task.call.Value("out")
		if out != "" {
			out = absolute(task.directory, out)
		}
		coverage, err = task.measure(pkg, pattern, test, out)
	}
	if err != nil {
		return err
	}
	task.printCoverage(pkg, coverage, symbols, focused)
	return nil
}

// coverageScope selects a declaration or the entire package.
func (task codeTask) coverageScope(pkg codebase.Package) ([]codebase.Symbol, bool, error) {
	if task.target != "" {
		symbols, err := pkg.Select(task.target)
		return symbols, true, err
	}
	return pkg.Symbols, false, nil
}

// printCoverage reports totals for the selected scope and its declarations.
func (task codeTask) printCoverage(pkg codebase.Package, coverage codebase.Coverage,
	symbols []codebase.Symbol, focused bool) codebase.Count {
	total, heading := coverage.Package, pkg.Dir
	if focused {
		total, heading = codebase.Count{}, task.target
		for _, symbol := range symbols {
			part := coverage.For(symbol)
			total.Add(part.Hit, part.Total)
		}
	}
	fmt.Fprintf(task.call.Out(), "Coverage %s  %s\n", heading, total)
	for _, symbol := range symbols {
		fmt.Fprintf(task.call.Out(), "  %-34s %s\n", symbol.Name, coverage.For(symbol))
	}
	return total
}

// measure runs tests into a temporary profile and saves it when requested.
func (task codeTask) measure(pkg codebase.Package, pattern, exact, out string) (codebase.Coverage, error) {
	directory, err := os.MkdirTemp(task.scratch, "slash-cover-")
	if err != nil {
		return codebase.Coverage{}, err
	}
	defer os.RemoveAll(directory)
	profile := filepath.Join(directory, "go.cover")
	if err := task.runGoTest(pkg, pattern, exact, profile); err != nil {
		return codebase.Coverage{}, err
	}
	coverage, err := pkg.ReadCoverage(profile)
	if err != nil {
		return codebase.Coverage{}, err
	}
	if out != "" {
		if err := saveCoverage(profile, out); err != nil {
			return codebase.Coverage{}, err
		}
		fmt.Fprintln(task.call.Out(), "Saved coverage", out)
	}
	return coverage, nil
}

// saveCoverage publishes the finished profile without replacing another run's file.
func saveCoverage(source, destination string) error {
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	staged, err := stageCoverage(raw, filepath.Dir(destination))
	defer os.Remove(staged)
	if err != nil {
		return err
	}
	return os.Link(staged, destination)
}

// stageCoverage writes raw to a new file in directory and gives its name,
// which is empty when the file could not be made.
func stageCoverage(raw []byte, directory string) (string, error) {
	file, err := files.CreateTemp(directory, ".slash-cover-")
	if err != nil {
		return "", err
	}
	if _, err := file.Write(raw); err != nil {
		file.Close() //nolint:errcheck // the write failure is the one to say
		return file.Name(), err
	}
	if err := file.Close(); err != nil {
		return file.Name(), err
	}
	return file.Name(), nil
}

// runGoTest runs Go tests through Game and confirms any exact test ran.
func (task codeTask) runGoTest(pkg codebase.Package, pattern, exact, profile string) error {
	args := []string{"test", "--", "-p=2"}
	if tags := task.call.Value("tags"); tags != "" {
		args = append(args, "-tags="+tags)
	}
	if pattern != "" {
		args = append(args, "-run="+pattern)
	}
	if profile != "" {
		args = append(args, "-coverprofile="+profile)
	}
	var observed observedTest
	out := task.call.Out()
	if exact != "" {
		args = append(args, "-v")
		observed.name = exact
		out = io.MultiWriter(out, &observed)
	}
	args = append(args, codebase.PackageArg(pkg.Dir))
	if err := task.gameWithOutput(out, args...); err != nil {
		return err
	}
	if exact != "" && !observed.found {
		return fmt.Errorf("test %q did not run in %s", exact, pkg.Dir)
	}
	return nil
}

// gameWithOutput runs Game in the checkout with the given output stream.
func (task codeTask) gameWithOutput(out io.Writer, args ...string) error {
	progress := startCodeProgress(task.call.Out(), "Game "+args[0]+" "+task.pkg)
	defer progress.close()
	environment := append(rashChildEnvironment(), "GOWORK=off")
	if err := task.starter.Run(task.ctx, task.inside.root, environment, args,
		task.call.In(), progress.writer(out),
		progress.writer(task.stderr)); err != nil {
		return fmt.Errorf("game %s %s: %w", args[0], task.pkg, err)
	}
	return nil
}

type observedTest struct {
	name, tail string
	found      bool
}

// Write looks for Go's verbose event. A successful package exit on its
// own does not prove that a requested subtest existed.
func (record *observedTest) Write(data []byte) (int, error) {
	if record.found {
		return len(data), nil
	}
	parts := strings.Split(record.tail+string(data), "\n")
	for _, line := range parts[:len(parts)-1] {
		if strings.TrimSpace(line) == "=== RUN   "+record.name {
			record.found = true
			break
		}
	}
	record.tail = parts[len(parts)-1]
	if len(record.tail) > 1<<16 {
		record.tail = record.tail[:1<<16]
	}
	return len(data), nil
}

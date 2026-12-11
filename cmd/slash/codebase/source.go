// Package codebase indexes a checkout's active Go source and analyses
// evidence produced by Go and Game.
package codebase

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Module = "github.com/slayer-engine/slayer"

type Kind string

const (
	Type     Kind = "type"
	Function Kind = "func"
	Method   Kind = "method"
)

type Symbol struct {
	Name, File, Member string
	Kind               Kind
	Start, End         token.Position
}

type Package struct {
	Path, Dir string
	Symbols   []Symbol
	Tests     []string
	mentions  map[string]map[string]bool
}

// PackagePath accepts one package in this module.
func PackagePath(word string) (string, error) {
	if word == "." || word == Module {
		return ".", nil
	}
	name := strings.TrimPrefix(strings.TrimPrefix(word, Module+"/"), "./")
	if !fs.ValidPath(name) || strings.ContainsAny(name, ",\\:@") || strings.Contains(name, "...") ||
		strings.ContainsAny(name, " \t\r\n") {
		return "", fmt.Errorf("%q needs to name one Slayer package", word)
	}
	return name, nil
}

// PackageArg makes a relative package selector for the Go tool.
func PackageArg(name string) string {
	if name == "." {
		return "."
	}
	return "./" + name
}

// GoList runs package discovery without an enclosing Go workspace.
func GoList(ctx context.Context, root string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "go", append([]string{"list"}, args...)...)
	command.Dir = root
	command.Env = append(os.Environ(), "GOWORK=off")
	out, err := command.Output()
	if exited, ok := err.(*exec.ExitError); ok && len(exited.Stderr) != 0 {
		return nil, fmt.Errorf("go list: %s", strings.TrimSpace(string(exited.Stderr)))
	}
	return out, err
}

// PackageNames returns repository-relative Go package names matching filter.
func PackageNames(ctx context.Context, root, tags, filter string) ([]string, error) {
	args := []string{"-e"}
	if tags != "" {
		args = append(args, "-tags="+tags)
	}
	raw, err := GoList(ctx, root, append(args, "./...")...)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0)
	for _, name := range strings.Fields(string(raw)) {
		short := strings.TrimPrefix(name, Module+"/")
		if name == Module {
			short = "."
		}
		if strings.Contains(short, filter) {
			names = append(names, short)
		}
	}
	return names, nil
}

// Load honours package file selection, including platform and build tags.
func Load(ctx context.Context, root, name, tags string) (Package, error) {
	args := []string{"-json"}
	if tags != "" {
		args = append(args, "-tags="+tags)
	}
	raw, err := GoList(ctx, root, append(args, PackageArg(name))...)
	if err != nil {
		return Package{}, err
	}
	var listed struct {
		Dir, ImportPath           string
		GoFiles, CgoFiles         []string
		TestGoFiles, XTestGoFiles []string
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return Package{}, err
	}
	expected := Module
	if name != "." {
		expected += "/" + name
	}
	directory := filepath.Join(root, filepath.FromSlash(name))
	local, localErr := filepath.EvalSymlinks(directory)
	selected, selectErr := filepath.EvalSymlinks(listed.Dir)
	rootPath, rootErr := filepath.EvalSymlinks(root)
	if listed.ImportPath != expected || localErr != nil || selectErr != nil || rootErr != nil ||
		local != selected || selected != filepath.Join(rootPath, filepath.FromSlash(name)) {
		return Package{}, fmt.Errorf("%q did not resolve to a package inside the Slayer checkout", name)
	}

	pkg := Package{Path: listed.ImportPath, Dir: name, mentions: make(map[string]map[string]bool)}
	for _, files := range []struct {
		names []string
		tests bool
	}{
		{slices.Concat(listed.GoFiles, listed.CgoFiles), false},
		{slices.Concat(listed.TestGoFiles, listed.XTestGoFiles), true},
	} {
		for _, file := range files.names {
			if err := pkg.addFile(root, file, files.tests); err != nil {
				return Package{}, err
			}
		}
	}
	slices.SortFunc(pkg.Symbols, func(a, b Symbol) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(pkg.Tests)
	pkg.Tests = slices.Compact(pkg.Tests)
	return pkg, nil
}

// addFile indexes the test names or source declarations in a file.
func (pkg *Package) addFile(root, file string, tests bool) error {
	rel := filepath.ToSlash(filepath.Join(pkg.Dir, file))
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)),
		nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, decl := range parsed.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			if tests {
				if node.Recv == nil && runnableTest(node.Name.Name) {
					pkg.Tests = append(pkg.Tests, node.Name.Name)
					pkg.recordMentions(node)
				}
				continue
			}
			name, kind, member := node.Name.Name, Function, ""
			if node.Recv != nil {
				member = receiver(node.Recv.List[0].Type)
				name, kind = member+"."+name, Method
			}
			pkg.add(rel, name, kind, member, node, fset)
		case *ast.GenDecl:
			if tests || node.Tok != token.TYPE {
				continue
			}
			for _, spec := range node.Specs {
				typ := spec.(*ast.TypeSpec)
				pkg.add(rel, typ.Name.Name, Type, "", typ, fset)
			}
		}
	}
	return nil
}

// add records a declaration and its source range.
func (pkg *Package) add(file, name string, kind Kind, member string, node ast.Node, fset *token.FileSet) {
	pkg.Symbols = append(pkg.Symbols, Symbol{
		Name: name, File: file, Kind: kind, Member: member,
		Start: fset.PositionFor(node.Pos(), false), End: fset.PositionFor(node.End(), false),
	})
}

// receiver finds the type name beneath receiver pointers and arguments.
func receiver(expr ast.Expr) string {
	switch node := expr.(type) {
	case *ast.Ident:
		return node.Name
	case *ast.StarExpr:
		return receiver(node.X)
	case *ast.IndexExpr:
		return receiver(node.X)
	case *ast.IndexListExpr:
		return receiver(node.X)
	case *ast.ParenExpr:
		return receiver(node.X)
	}
	return "?"
}

// runnableTest recognizes names that Go can run as tests, examples or fuzz targets.
func runnableTest(name string) bool {
	if name == "TestMain" {
		return false
	}
	for _, prefix := range []string{"Test", "Example", "Fuzz"} {
		if tail, ok := strings.CutPrefix(name, prefix); ok {
			first, _ := utf8.DecodeRuneInString(tail)
			return !unicode.IsLower(first)
		}
	}
	return false
}

// Select resolves exactly one declared symbol or the methods of a type.
func (pkg Package) Select(word string) ([]Symbol, error) {
	var found []Symbol
	for _, symbol := range pkg.Symbols {
		if symbol.Name == word {
			found = append(found, symbol)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("expected one symbol %q in %s, found %d; use code symbols %s",
			word, pkg.Dir, len(found), pkg.Dir)
	}
	if found[0].Kind != Type {
		return found, nil
	}
	return slices.DeleteFunc(slices.Clone(pkg.Symbols), func(symbol Symbol) bool {
		return symbol.Member != word
	}), nil
}

// recordMentions indexes identifiers spelled in a test body.
func (pkg *Package) recordMentions(test *ast.FuncDecl) {
	set := make(map[string]bool)
	ast.Inspect(test.Body, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok {
			set[id.Name] = true
		}
		return true
	})
	pkg.mentions[test.Name.Name] = set
}

// DirectCandidates proposes tests with a spelled reference. A live
// coverage run decides whether that reference exercised the selected code.
func (pkg Package) DirectCandidates(target string, symbols []Symbol) []string {
	var selected []string
	for _, test := range pkg.Tests {
		mentions := pkg.mentions[test]
		if mentions[target] || slices.ContainsFunc(symbols, func(symbol Symbol) bool {
			_, method, ok := strings.Cut(symbol.Name, ".")
			return ok && mentions[method]
		}) {
			selected = append(selected, test)
		}
	}
	return selected
}

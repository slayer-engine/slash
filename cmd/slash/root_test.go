package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// put writes a file below root, making its folders.
func put(t *testing.T, root, relative, text string) {
	t.Helper()
	path := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFindRootWalksUp
//
//	tests: findRoot
//	behaviour: findRoot finds slayer's go.mod from a folder below it
//	added: 2026-12-09
func TestFindRootWalksUp(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n\ngo 1.27\n")
	put(t, root, "a/b/file.go", "package b\n")
	got, err := findRoot(filepath.Join(root, "a", "b"))
	if err != nil || got != root {
		t.Fatalf("findRoot = %q, %v; want %q", got, err, root)
	}
}

// TestFindRootSkipsNestedModule
//
//	tests: findRoot
//	behaviour: a go.mod of another module below the root is not the root and the walk goes on
//	added: 2026-12-09
func TestFindRootSkipsNestedModule(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	put(t, root, "nested/go.mod", "module example.com/nested\n")
	got, err := findRoot(filepath.Join(root, "nested"))
	if err != nil || got != root {
		t.Fatalf("findRoot = %q, %v; want %q", got, err, root)
	}
}

// TestFindRootRefusesOtherModule
//
//	tests: findRoot
//	behaviour: a tree of another module has no root and findRoot says errNoRoot
//	added: 2026-12-09
//	anti-test of: TestFindRootWalksUp
func TestFindRootRefusesOtherModule(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module example.com/other\n")
	if _, err := findRoot(root); !errors.Is(err, errNoRoot) {
		t.Fatalf("findRoot err = %v; want errNoRoot", err)
	}
}

// TestBranch
//
//	tests: branch
//	behaviour: branch reads a branch name, shortens a detached head and names a missing head unknown
//	added: 2026-12-09
func TestBranch(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef01234567"
	for text, want := range map[string]string{
		"ref: refs/heads/topic/shell\n": "topic/shell",
		hash + "\n":                     "0123456",
	} {
		root := t.TempDir()
		put(t, root, ".git/HEAD", text)
		if got := branch(root); got != want {
			t.Errorf("branch of %q = %q; want %q", text, got, want)
		}
	}
	if got := branch(t.TempDir()); got != unknownBranch {
		t.Errorf("branch with no .git = %q; want %q", got, unknownBranch)
	}
}

// TestWithin
//
//	tests: within
//	behaviour: the root and below it are inside by name, and above, beside and a prefix sibling are not
//	added: 2026-12-09
func TestWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "work", "slayer")
	for path, want := range map[string]bool{
		root:                                  true,
		filepath.Join(root, "manufacture"):    true,
		filepath.Join(root, "..", "slayer-x"): false,
		filepath.Dir(root):                    false,
		root + "-other":                       false,
		string(filepath.Separator):            false,
	} {
		if got := within(root, path); got != want {
			t.Errorf("within(%q) = %v; want %v", path, got, want)
		}
	}
}

// TestLocateCheckoutReadsTheSettingsFileAndTheEnvironmentWins
//
//	tests: locateCheckout
//	behaviour: the settings file's checkout is used when the environment names none, and the environment wins
//	added: 2026-12-09
func TestLocateCheckoutReadsTheSettingsFileAndTheEnvironmentWins(t *testing.T) {
	t.Setenv(checkoutEnvironment, "")
	filed := smallCheckout(t)
	other := smallCheckout(t)
	settingsText(t, "checkout "+filed+"\n")
	start := func() (string, error) { return "", errors.New("no binary") }
	if got, err := locateCheckout(t.TempDir(), start); err != nil || got != filed {
		t.Fatalf("file's checkout = %q, %v; want %s", got, err, filed)
	}
	t.Setenv(checkoutEnvironment, other)
	if got, err := locateCheckout(t.TempDir(), start); err != nil || got != other {
		t.Fatalf("environment's checkout = %q, %v; want %s", got, err, other)
	}
	t.Setenv(checkoutEnvironment, "")
	settingsText(t, "team Night_Owls\n")
	if _, err := locateCheckout(t.TempDir(), start); err == nil {
		t.Fatal("a file with no checkout found one")
	}
}

// TestLocateCheckoutUsesTheExecutableAndAllowsAnOverride
//
//	tests: locateCheckout
//	behaviour: a binary inside a checkout locates it, an explicit checkout overrides, a bad one is refused
//	added: 2026-12-09
func TestLocateCheckoutUsesTheExecutableAndAllowsAnOverride(t *testing.T) {
	t.Setenv(checkoutEnvironment, "")
	settingsText(t, "team Night_Owls\n")
	root := smallCheckout(t)
	using := t.TempDir()
	binary := filepath.Join(root, "bin", "slash")
	put(t, root, "bin/slash", "")
	link := filepath.Join(using, "slash")
	if err := os.Symlink(binary, link); err != nil {
		t.Fatal(err)
	}
	start := func() (string, error) { return link, nil }
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := locateCheckout(using, start); err != nil || got != resolved {
		t.Fatalf("locateCheckout = %q, %v; want %s", got, err, resolved)
	}
	other := smallCheckout(t)
	t.Setenv(checkoutEnvironment, other)
	if got, err := locateCheckout(root, start); err != nil || got != other {
		t.Fatalf("explicit checkout = %q, %v; want %s", got, err, other)
	}
	t.Setenv(checkoutEnvironment, using)
	if _, err := locateCheckout(root, start); err == nil {
		t.Fatal("an invalid explicit checkout was silently ignored")
	}
}

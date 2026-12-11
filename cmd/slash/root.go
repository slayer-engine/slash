package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/slayer-engine/scrith/slayerconfig"
)

// moduleName is the module path slayer's own go.mod declares. A go.mod
// of any other module, such as a nested one, is not the checkout's root.
const moduleName = "github.com/slayer-engine/slayer"

// rootName is what the prompt calls the checkout root.
const rootName = "slayer"

// shortHashLength is how many characters of a commit the prompt shows
// when HEAD is detached.
const shortHashLength = 7

// unknownBranch is what the prompt shows when .git/HEAD cannot be read.
const unknownBranch = "no-git"

// The words of .git/HEAD: a branch is "ref: refs/heads/NAME", a detached
// HEAD is a bare hash.
const (
	headRef    = "ref: "
	branchRefs = "refs/heads/"
)

// errNoRoot is the refusal for a start that is not in a slayer checkout.
var errNoRoot = errors.New("slash: not inside a slayer checkout")

// findRoot is the nearest directory at or above start whose go.mod is
// slayer's, or a refusal.
func findRoot(start string) (string, error) {
	for dir := start; ; dir = filepath.Dir(dir) {
		if declares(dir) {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("%w: %s", errNoRoot, start)
		}
	}
}

const checkoutEnvironment = "SLAYER_CHECKOUT"

// chosenCheckout is the checkout the caller named: the environment's, if
// it holds one, else the settings file's checkout. It is empty when
// neither names one.
func chosenCheckout() (string, error) {
	if chosen := os.Getenv(checkoutEnvironment); chosen != "" {
		return chosen, nil
	}
	settings, _, err := slayerconfig.Read()
	return settings.Checkout, err
}

// locateCheckout gives an installed launcher a workspace without changing
// the caller's directory or reading a source from a bare Git repository.
func locateCheckout(start string, executable func() (string, error)) (string, error) {
	chosen, err := chosenCheckout()
	if err != nil {
		return "", err
	}
	if chosen != "" {
		if !filepath.IsAbs(chosen) || !declares(chosen) {
			return "", fmt.Errorf("slash: %s needs the absolute path to a Slayer checkout, got %q",
				checkoutEnvironment, chosen)
		}
		return chosen, nil
	}
	root, err := findRoot(start)
	if err == nil {
		return root, nil
	}
	binary, launchErr := executable()
	if launchErr == nil {
		if target, resolveErr := filepath.EvalSymlinks(binary); resolveErr == nil {
			if root, found := findRoot(filepath.Dir(target)); found == nil {
				return root, nil
			}
		}
	}
	return "", fmt.Errorf("%w; run Slash from a checked-out Slayer tree or set %s",
		err, checkoutEnvironment)
}

// declares is whether dir holds a go.mod for slayer's module.
func declares(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		words := strings.Fields(line)
		if len(words) == 2 && words[0] == "module" &&
			words[1] == moduleName {
			return true
		}
	}
	return false
}

// branch is the checkout's branch, read from .git/HEAD without running
// git: the branch's name, or the short hash of a detached HEAD.
func branch(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, ".git", "HEAD"))
	if err != nil {
		return unknownBranch
	}
	head := strings.TrimSpace(string(raw))
	if ref, found := strings.CutPrefix(head, headRef); found {
		return strings.TrimPrefix(ref, branchRefs)
	}
	return head[:min(len(head), shortHashLength)]
}

// within is whether path is root or below it, by name alone.
func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// withinCheckout checks both the spelling and the resolved location.
// A path that cannot be resolved is left to the caller's normal I/O
// error, so a missing folder still produces its usual diagnostic.
func withinCheckout(root, candidate string) bool {
	if !within(root, candidate) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return true
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	return err == nil && within(resolvedRoot, resolved)
}

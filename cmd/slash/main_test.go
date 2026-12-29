package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps every test off the user's settings: SLAYER_CONFIG names a
// file that does not exist in a folder of its own, and SLAYER_CHECKOUT is
// unset. A test that wants a setting sets it with t.Setenv.
func TestMain(main *testing.M) {
	folder, err := os.MkdirTemp("", "slash-tests-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// A child of a test, started with helperVariable, honours the
	// environment its parent gave it.
	if os.Getenv(helperVariable) == "" {
		os.Setenv("SLAYER_CONFIG", filepath.Join(folder, "config"))
		os.Unsetenv(checkoutEnvironment)
	}
	code := main.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}

// ownSettings gives a test settings of its own and no chosen checkout, so
// it does not depend on what TestMain set.
func ownSettings(t *testing.T) {
	t.Helper()
	t.Setenv("SLAYER_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv(checkoutEnvironment, "")
}

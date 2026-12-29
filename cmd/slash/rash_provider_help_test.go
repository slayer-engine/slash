package main

import (
	"io"
	"testing"
)

// TestAuthorOptionsRefuseWhenHelpLeavesNoProvider
//
//	tests: explicitAuthorOptions
//	behaviour: --help or -h prints usage without choosing a provider, so no options come back
//	added: 2026-12-11
func TestAuthorOptionsRefuseWhenHelpLeavesNoProvider(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		options, err := explicitAuthorOptions([]string{flag}, io.Discard)
		if err == nil {
			t.Fatalf("%s: options %+v came back with no provider and no error", flag, options)
		}
	}
}

// TestAuthorOptionsChooseLocalWhenNoProviderIsNamed
//
//	tests: explicitAuthorOptions
//	behaviour: words with no --provider flag decode, and the provider is local
//	added: 2026-12-11
//	anti-test of: TestAuthorOptionsRefuseWhenHelpLeavesNoProvider
func TestAuthorOptionsChooseLocalWhenNoProviderIsNamed(t *testing.T) {
	// Broken implementation this catches: one that refuses every call whose
	// provider was not named, which passes the help test and fails here.
	options, err := explicitAuthorOptions([]string{"a", "red", "barn"}, io.Discard)
	if err != nil {
		t.Fatalf("plain words refused: %v", err)
	}
	if options.provider != rashLocal {
		t.Fatalf("provider %q, want %q", options.provider, rashLocal)
	}
}

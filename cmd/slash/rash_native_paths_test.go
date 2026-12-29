package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

// useNativePaths installs a resolver for the scene paths the native lane
// copies from and puts the real one back when the test ends. A test that
// does this does not run in parallel.
func useNativePaths(t *testing.T, resolver pathResolver) {
	t.Helper()
	restore := nativePaths
	nativePaths = resolver
	t.Cleanup(func() { nativePaths = restore })
}

// TestNativeEnvironmentRefusesAPathTheSystemCannotResolve
//
//	tests: copyNativeEnvironment
//	behaviour: a scene path that cannot be made absolute is refused with the system's reason
//	added: 2026-12-11
func TestNativeEnvironmentRefusesAPathTheSystemCannotResolve(t *testing.T) {
	resolver := NewMockpathResolver(gomock.NewController(t))
	resolver.EXPECT().Absolute("harbor.yaml").Return("", errors.New("working folder is gone"))
	useNativePaths(t, resolver)
	raw, err := copyNativeEnvironment(t.Context(), "harbor.yaml", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "working folder is gone") || raw != nil {
		t.Fatalf("an unresolvable path was copied: %q, %v", raw, err)
	}
}

// TestNativeEnvironmentCopiesFromThePathTheSystemResolves
//
//	tests: copyNativeEnvironment
//	behaviour: a scene path the system resolves is copied from the path it gave
//	added: 2026-12-11
//	anti-test of: TestNativeEnvironmentRefusesAPathTheSystemCannotResolve
func TestNativeEnvironmentCopiesFromThePathTheSystemResolves(t *testing.T) {
	// A broken implementation that refuses every path passes the
	// positive test and fails here.
	collection := t.TempDir()
	put(t, collection, "civil.yaml", nativeVehicleText)
	put(t, collection, "island/harbor.yaml", nativeLibraryScene)
	scene := filepath.Join(collection, "island", "harbor.yaml")
	resolver := NewMockpathResolver(gomock.NewController(t))
	resolver.EXPECT().Absolute(scene).Return(scene, nil)
	useNativePaths(t, resolver)
	raw, err := copyNativeEnvironment(t.Context(), scene, t.TempDir())
	if err != nil || len(raw) == 0 {
		t.Fatalf("the resolved path was refused: %v", err)
	}
}

// TestOperatingPathsMakeARelativePathAbsolute
//
//	tests: operatingPaths.Absolute
//	behaviour: a relative path is given back absolute and still ends in the same names
//	added: 2026-12-11
func TestOperatingPathsMakeARelativePathAbsolute(t *testing.T) {
	got, err := operatingPaths{}.Absolute(filepath.Join("island", "harbor.yaml"))
	if err != nil || !filepath.IsAbs(got) || !strings.HasSuffix(got, filepath.Join("island", "harbor.yaml")) {
		t.Fatalf("relative path became %q, %v", got, err)
	}
}

// TestOperatingPathsKeepAnAbsolutePath
//
//	tests: operatingPaths.Absolute
//	behaviour: an absolute path is given back as it was
//	added: 2026-12-11
//	anti-test of: TestOperatingPathsMakeARelativePathAbsolute
func TestOperatingPathsKeepAnAbsolutePath(t *testing.T) {
	// A broken implementation that always joins the working folder
	// passes the positive test and fails here.
	folder := t.TempDir()
	got, err := operatingPaths{}.Absolute(folder)
	if err != nil || got != folder {
		t.Fatalf("absolute path became %q, %v", got, err)
	}
}

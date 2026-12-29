package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/mock/gomock"
)

// errReceiptDiskRefused is what a refusing disk answers with.
var errReceiptDiskRefused = errors.New("the disk refused")

// refusingDisk swaps in a mock disk whose nth call of the named method
// refuses. Every other call runs on the real disk. The real one comes
// back when the test ends. A test that uses it does not use t.Parallel.
func refusingDisk(t *testing.T, method string, nth int) {
	t.Helper()
	disk := NewMockReceiptDisk(gomock.NewController(t))
	calls := map[string]int{}
	refuses := func(name string) bool {
		calls[name]++
		return name == method && calls[name] == nth
	}
	actual := osReceiptDisk{}
	disk.EXPECT().MarshalIndent(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
		func(value any, prefix, indent string) ([]byte, error) {
			if refuses("MarshalIndent") {
				return nil, errReceiptDiskRefused
			}
			return actual.MarshalIndent(value, prefix, indent)
		})
	disk.EXPECT().MkdirAll(gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
		func(path string, mode os.FileMode) error {
			if refuses("MkdirAll") {
				return errReceiptDiskRefused
			}
			return actual.MkdirAll(path, mode)
		})
	disk.EXPECT().MkdirTemp(gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
		func(dir, pattern string) (string, error) {
			if refuses("MkdirTemp") {
				return "", errReceiptDiskRefused
			}
			return actual.MkdirTemp(dir, pattern)
		})
	disk.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
		func(name string, data []byte, mode os.FileMode) error {
			if refuses("WriteFile") {
				return errReceiptDiskRefused
			}
			return actual.WriteFile(name, data, mode)
		})
	receiptDisk = disk
	t.Cleanup(func() { receiptDisk = osReceiptDisk{} })
}

// TestTheRealDiskEncodesMakesFoldersAndWritesFiles
//
//	tests: osReceiptDisk.MarshalIndent, osReceiptDisk.MkdirAll, osReceiptDisk.MkdirTemp, osReceiptDisk.WriteFile
//	behaviour: the real disk indents JSON, makes nested and temporary folders and writes a file
//	added: 2026-12-11
func TestTheRealDiskEncodesMakesFoldersAndWritesFiles(t *testing.T) {
	disk := osReceiptDisk{}
	raw, err := disk.MarshalIndent(map[string]int{"a": 1}, "", "  ")
	if err != nil || string(raw) != "{\n  \"a\": 1\n}" {
		t.Fatalf("encoded %q: %v", raw, err)
	}
	root := t.TempDir()
	nested := filepath.Join(root, "one", "two")
	if err := disk.MkdirAll(nested, folderMode); err != nil {
		t.Fatal(err)
	}
	temporary, err := disk.MkdirTemp(root, "made-")
	if err != nil || filepath.Dir(temporary) != root {
		t.Fatalf("temporary folder %q: %v", temporary, err)
	}
	file := filepath.Join(nested, "file.json")
	if err := disk.WriteFile(file, raw, fileMode); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != string(raw) {
		t.Fatalf("wrote %q: %v", got, err)
	}
}

// TestTheRealDiskGivesBackEachRefusal
//
//	tests: osReceiptDisk.MarshalIndent, osReceiptDisk.MkdirAll, osReceiptDisk.MkdirTemp, osReceiptDisk.WriteFile
//	behaviour: a value that cannot be encoded, a folder under a file and a missing folder each refuse
//	added: 2026-12-11
//	anti-test of: TestTheRealDiskEncodesMakesFoldersAndWritesFiles
func TestTheRealDiskGivesBackEachRefusal(t *testing.T) {
	// A disk that swallowed its errors passes the positive test and fails here.
	disk := osReceiptDisk{}
	if _, err := disk.MarshalIndent(make(chan int), "", ""); err == nil {
		t.Error("a channel was encoded")
	}
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := disk.MkdirAll(filepath.Join(file, "under"), folderMode); err == nil {
		t.Error("a folder was made under a file")
	}
	if _, err := disk.MkdirTemp(filepath.Join(root, "missing"), "made-"); err == nil {
		t.Error("a temporary folder was made in a folder that is not there")
	}
	if err := disk.WriteFile(filepath.Join(root, "missing", "file"), nil, fileMode); err == nil {
		t.Error("a file was written in a folder that is not there")
	}
}

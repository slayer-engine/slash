package main

import (
	"context"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// useSetReader installs a reader for every set file the rash commands
// open and puts the real one back when the test ends. A test that does
// this does not run in parallel.
func useSetReader(t *testing.T, reader set.Reader) {
	t.Helper()
	restore := setReader
	setReader = reader
	t.Cleanup(func() { setReader = restore })
}

// cancelledContext is a context that is already cancelled.
func cancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	return ctx
}

// TestNativeSystemReportsTheRunningProgramAndOpensPipes
//
//	tests: operatingSystem.Executable, operatingSystem.Pipe
//	behaviour: the real system names an existing program and opens a working pipe
//	added: 2026-12-11
func TestNativeSystemReportsTheRunningProgramAndOpensPipes(t *testing.T) {
	system := operatingSystem{}
	program, err := system.Executable()
	if err != nil || program == "" {
		t.Fatalf("executable %q, %v", program, err)
	}
	reader, writer, err := system.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if _, err := writer.WriteString("x"); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	buffer := make([]byte, 1)
	if n, err := reader.Read(buffer); err != nil || n != 1 {
		t.Fatalf("pipe read %d, %v", n, err)
	}
}

// TestNativeSystemPipeRefusesAClosedWriteEnd
//
//	tests: operatingSystem.Pipe
//	behaviour: the write end of a pipe the system opened cannot be written after it is closed
//	added: 2026-12-11
//	anti-test of: TestNativeSystemReportsTheRunningProgramAndOpensPipes
func TestNativeSystemPipeRefusesAClosedWriteEnd(t *testing.T) {
	// A broken implementation that hands out an already closed pipe
	// would fail the positive test; one that never closes ends would
	// accept this write.
	reader, writer, err := operatingSystem{}.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	_ = writer.Close()
	if _, err := writer.WriteString("x"); err == nil {
		t.Fatal("a closed pipe accepted a write")
	}
}

package main

import (
	"encoding/json"
	"os"
)

// ReceiptDisk is the encoder and the disk the rash commands write their
// receipts and copied files through. It is an interface so a test makes
// each step refuse in turn with a generated mock.
type ReceiptDisk interface {
	// MarshalIndent encodes a value as indented JSON.
	MarshalIndent(value any, prefix, indent string) ([]byte, error)
	// MkdirAll makes a folder and the folders above it.
	MkdirAll(path string, mode os.FileMode) error
	// MkdirTemp makes a new folder under dir named from the pattern.
	MkdirTemp(dir, pattern string) (string, error)
	// WriteFile writes the bytes to a file.
	WriteFile(name string, data []byte, mode os.FileMode) error
}

// osReceiptDisk is the real encoder and disk.
type osReceiptDisk struct{}

// MarshalIndent encodes the value with encoding/json.
func (osReceiptDisk) MarshalIndent(value any, prefix, indent string) ([]byte, error) {
	return json.MarshalIndent(value, prefix, indent)
}

// MkdirAll makes the folder with os.MkdirAll.
func (osReceiptDisk) MkdirAll(path string, mode os.FileMode) error {
	return os.MkdirAll(path, mode)
}

// MkdirTemp makes the folder with os.MkdirTemp.
func (osReceiptDisk) MkdirTemp(dir, pattern string) (string, error) {
	return os.MkdirTemp(dir, pattern)
}

// WriteFile writes the file with os.WriteFile.
func (osReceiptDisk) WriteFile(name string, data []byte, mode os.FileMode) error {
	return os.WriteFile(name, data, mode)
}

// receiptDisk is the one every rash command writes through. A test swaps
// in a generated mock and puts the real one back when it ends.
var receiptDisk ReceiptDisk = osReceiptDisk{}

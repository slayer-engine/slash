package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/maths"
)

// TestABundledSpecimenIsFramedAndSavedWithItsLibraries
//
//	tests: saveEmbeddedGadget, frameGadgetSpecimen
//	behaviour: the bundled gearbox is framed and saved with its libraries, a receipt and a readable set
//	added: 2026-12-11
func TestABundledSpecimenIsFramedAndSavedWithItsLibraries(t *testing.T) {
	scene, err := frameGadgetSpecimen(gadgetSpecimen{Title: "Test title", file: "a/b.yaml"},
		maths.Box{Min: maths.V(0, 0, 0), Max: maths.V(1, 2, 3)})
	if err != nil || !strings.Contains(string(scene), "a/b.yaml") {
		t.Fatalf("framed %q: %v", scene, err)
	}
	path, err := saveEmbeddedGadget(t.TempDir(), "words", embeddedGearbox)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readRenderSource(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), gadgetSketchReceipt)); err != nil {
		t.Fatal(err)
	}
}

// TestASpecimenWithNoProfileBadBoundsOrAnUnwritableFolderIsRefused
//
//	tests: saveEmbeddedGadget, frameGadgetSpecimen
//	behaviour: a missing profile, inverted bounds, a folder under a file and each disk refusal stop it
//	added: 2026-12-11
//	anti-test of: TestABundledSpecimenIsFramedAndSavedWithItsLibraries
func TestASpecimenWithNoProfileBadBoundsOrAnUnwritableFolderIsRefused(t *testing.T) {
	// A saver that went on past any of these passes the saving test and
	// fails here.
	if _, err := saveEmbeddedGadget(t.TempDir(), "w", gadgetSpecimen{Title: "none", file: "propulsion/absent.yaml"}); err == nil {
		t.Error("a profile that is not bundled was saved")
	}
	if _, err := frameGadgetSpecimen(gadgetSpecimen{Title: "inverted"},
		maths.Box{Min: maths.V(1, 1, 1), Max: maths.V(0, 0, 0)}); err == nil || !strings.Contains(err.Error(), "invalid authored bounds") {
		t.Errorf("inverted bounds gave %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := saveEmbeddedGadget(file, "w", embeddedGearbox); err == nil {
		t.Error("a renders folder under a file was accepted")
	}
	for _, method := range []string{"MkdirAll", "WriteFile", "MarshalIndent"} {
		t.Run(method, func(t *testing.T) {
			refusingDisk(t, method, 1)
			if _, err := saveEmbeddedGadget(t.TempDir(), "w", embeddedGearbox); !errors.Is(err, errReceiptDiskRefused) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

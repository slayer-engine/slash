package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// guardFramingHead opens a space scene whose film is filled in by the test.
const guardFramingHead = "$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json\nscene:\n  name: guard\n  setting: space\n  light: none\n  seed: 1\n"

// guardFramingCamera is one camera, with the lens line the test adds.
const guardFramingCamera = "  cameras:\n    a: {location: {at: [0, 0, 1]}, orientation: {look_at: [0, 10, 1]}%s}\n"

// guardFramingScene is the text of a scene with the given film and lens.
func guardFramingScene(film, lens string) string {
	return guardFramingHead + "  film: " + film + "\n" + strings.Replace(guardFramingCamera, "%s", lens, 1)
}

// TestSetReaderRefusesAFieldOfViewNoRasterCouldProject
//
//	tests: nativeRasterAt
//	behaviour: a camera or film lens of no width, or of a half turn, never becomes a set to project
//	added: 2026-12-11
func TestSetReaderRefusesAFieldOfViewNoRasterCouldProject(t *testing.T) {
	// nativeRasterAt keeps no limit check because the reader gives it no
	// set whose lens is out of range. This is that refusal.
	for name, text := range map[string]string{
		"camera no width":  guardFramingScene("{width: 60, height: 30}", ", wide: 0"),
		"camera half turn": guardFramingScene("{width: 60, height: 30}", ", wide: 180"),
		"film no width":    guardFramingScene("{width: 60, height: 30, wide: 0}", ""),
		"film half turn":   guardFramingScene("{width: 60, height: 30, wide: 180}", ""),
	} {
		if _, err := set.Read("guard.yaml", []byte(text)); err == nil {
			t.Errorf("%s: the reader gave a set", name)
		}
	}
}

// TestNativeRasterKeepsPositiveLimitsAtTheWidestAndNarrowestLens
//
//	tests: nativeRasterAt
//	behaviour: the widest and narrowest lens the reader allows, on thin and tall frames, give positive limits
//	added: 2026-12-11
//	anti-test of: TestSetReaderRefusesAFieldOfViewNoRasterCouldProject
func TestNativeRasterKeepsPositiveLimitsAtTheWidestAndNarrowestLens(t *testing.T) {
	// A broken implementation that refuses every lens passes the refusal
	// test and fails here.
	for name, text := range map[string]string{
		"widest film, thin frame":    guardFramingScene("{width: 100000, height: 1, wide: 179}", ""),
		"narrowest film, tall frame": guardFramingScene("{width: 1, height: 100000, wide: 0.01}", ""),
		"widest camera":              guardFramingScene("{width: 60, height: 30}", ", wide: 179"),
		"widest gate and shortest focal": guardFramingScene("{width: 100000, height: 1}",
			", optics: {projection: rectilinear, gauge: imax, focal_mm: 0.01}"),
	} {
		scene, err := set.Read("guard.yaml", []byte(text))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raster := nativeRasterAt(scene, "")
		if raster == nil || raster.horizontal <= 0 || raster.vertical <= 0 {
			t.Errorf("%s: no positive limits: %+v", name, raster)
		}
	}
}

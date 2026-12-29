package main

import (
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
)

// framingSchema opens every scene the framing tests read.
const framingSchema = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: framing refusals
  setting: space
  light: none
  seed: 1
`

// framingOldScene opens a scene in the first schema version, which, unlike
// the second, does not insist on a film or on cameras.
const framingOldScene = "scene:\n  name: framing refusals\n"

// framingMark is the one thing the framing scenes keep, so that a camera
// can stand off it.
const framingMark = `  set:
    things:
      mark: {kind: log, seed: 3, position: {east: {value: 0, unit: m}, north: {value: 20, unit: m}, up: {value: 1, unit: m}}}
`

// framingNorth is a plain camera that looks north.
const framingNorth = `  cameras:
    north: {location: {at: [0, 0, 1]}, orientation: {look_at: [0, 10, 1]}}
`

// framingPlainFilm is a film that a placement check can use.
const framingPlainFilm = "  film: {width: 600, height: 300, wide: 90}\n"

// framingRigFilm is a film shot through a rig, which a placement check
// cannot use.
const framingRigFilm = `  film:
    width: 600
    rays: 2
    frame: {width: 36, height: 24}
    lens: {focal: 50, stop: 8, focus: mark}
    shutter: 0.01
    glimpses: 1
`

// framingOrbitScene is a pair of stars with a planet that goes round
// them, one camera that stands on the planet and one that does not.
const framingOrbitScene = `$schema: https://github.com/janearc/slayer/schemas/ecosystem-v2.json
scene:
  name: a drop
  film: {width: 64, height: 36, rays: 1, exposure: 1}
  cameras:
    view:
      title: view
      orientation: {look_at: [0, 0, 0]}
      location: {at: [0, -5, 2]}
    orbit:
      orientation: {look_at: [0, 0, 0]}
      location: {body: caprica, at: [0, -5, 2]}
  world:
    unit: 1
    binaries:
      pair:
        generate:
          primary: {mass: 2.45, age: 1.2e7}
          companion: {mass: 0.62, temperature: 25000, radius: 0.0122}
          separation: 9.2
          eccentricity: 0.16
          drop: {mass: 0.1, temperature: 3000, age: 1.0e9, distance: 48, made_up: true}
        drop_at: [-9.3e8, 0, 0]
        time: 4
    bodies:
      caprica:
        generate:
          mass: 1
          makeup: {metal: 0.32, rock: 0.6798, ice: 0.0002, gas: 0}
          tilt: 0
          distance: 0.0062167
          age: 4.5e9
          seed: 1
          locked: true
        circles: pair
        phase: 0
        detail: 5
`

// framingRead reads a scene text, and stops the test if Slayer refuses it.
func framingRead(t *testing.T, text string) set.Set {
	t.Helper()
	scene, err := set.Read("framing.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

// TestNativeRasterRefusesScenesItCannotProject
//
//	tests: nativeRasterAt
//	behaviour: no film, a rigged film, no cameras, an orbiting camera, odd optics each give no raster
//	added: 2026-12-11
func TestNativeRasterRefusesScenesItCannotProject(t *testing.T) {
	standingOff := `  cameras:
    off-mark:
      location: {loc_relative: {object: mark, standoff_x: 0, standoff_y: -5, standoff_z: 1}}
      orientation: {point_to: mark, alpha: 0}
`
	fisheye := `  cameras:
    fisheye:
      location: {at: [0, 0, 1]}
      orientation: {look_at: [0, 10, 1]}
      optics: {projection: equidistant, gauge: imax, focal_mm: 55}
`
	for name, refused := range map[string]struct{ text, camera string }{
		"no film":        {framingOldScene + framingNorth, "north"},
		"rigged film":    {framingSchema + framingRigFilm + framingNorth + framingMark, "north"},
		"no cameras":     {framingOldScene + framingPlainFilm, ""},
		"orbiting body":  {framingOrbitScene, "orbit"},
		"stands off":     {framingSchema + framingPlainFilm + standingOff + framingMark, "off-mark"},
		"unknown camera": {framingSchema + framingPlainFilm + framingNorth + framingMark, "south"},
		"equidistant":    {framingSchema + framingPlainFilm + fisheye + framingMark, "fisheye"},
		"no film height": {framingSchema + "  film: {width: 600}\n" + framingNorth + framingMark, "north"},
	} {
		if raster := nativeRasterAt(framingRead(t, refused.text), refused.camera); raster != nil {
			t.Errorf("%s: gave a raster %+v", name, raster)
		}
	}
}

// TestNativeRasterProjectsPlainRectilinearViews
//
//	tests: nativeRasterAt
//	behaviour: a pinhole camera, a rectilinear lens and a stationary camera in a world each give a raster
//	added: 2026-12-11
//	anti-test of: TestNativeRasterRefusesScenesItCannotProject
func TestNativeRasterProjectsPlainRectilinearViews(t *testing.T) {
	// A broken implementation that gives no raster to a scene with optics
	// or a world passes the refusal test and fails here.
	rectilinear := `  cameras:
    cinema:
      location: {at: [0, 0, 1]}
      orientation: {look_at: [0, 10, 1]}
      optics: {projection: rectilinear, gauge: imax, focal_mm: 55}
`
	for name, found := range map[string]struct{ text, camera string }{
		"pinhole":     {framingSchema + framingPlainFilm + framingNorth + framingMark, "north"},
		"first named": {framingSchema + framingPlainFilm + framingNorth + framingMark, ""},
		"rectilinear": {framingSchema + framingPlainFilm + rectilinear + framingMark, "cinema"},
		"in a world":  {framingOrbitScene, "view"},
	} {
		raster := nativeRasterAt(framingRead(t, found.text), found.camera)
		if raster == nil || raster.horizontal <= 0 || raster.vertical <= 0 {
			t.Errorf("%s: no usable raster: %+v", name, raster)
		}
	}
	wide := nativeRasterAt(framingRead(t, framingSchema+framingPlainFilm+framingNorth+framingMark), "north")
	narrow := nativeRasterAt(framingRead(t, strings.Replace(
		framingSchema+framingPlainFilm+framingNorth+framingMark, "wide: 90", "wide: 30", 1)), "north")
	if wide == nil || narrow == nil || narrow.horizontal >= wide.horizontal {
		t.Errorf("a narrower lens did not narrow the field: %+v, %+v", narrow, wide)
	}
}

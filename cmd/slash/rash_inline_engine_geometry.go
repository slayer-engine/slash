package main

import (
	"fmt"

	"github.com/slayer-engine/manufactory/gadgets/assembly"
)

type generatedMechanism struct {
	Version string                    `yaml:"version"`
	Name    string                    `yaml:"name"`
	Title   string                    `yaml:"title"`
	Sources []string                  `yaml:"sources"`
	Notes   string                    `yaml:"geometry-notes"`
	Drives  map[string]assembly.Drive `yaml:"drives"`
	Parts   []enginePart              `yaml:"parts"`
}

type enginePart struct {
	ID     string       `yaml:"id"`
	At     [3]float64   `yaml:"at,omitempty"`
	Rotate [3]float64   `yaml:"rotate-deg,omitempty"`
	Joint  *engineJoint `yaml:"joint,omitempty"`
	Solid  *engineSolid `yaml:"solid,omitempty"`
	Parts  []enginePart `yaml:"parts,omitempty"`
}

type engineJoint struct {
	Kind  string  `yaml:"kind"`
	Drive string  `yaml:"drive"`
	Throw float64 `yaml:"throw-m,omitempty"`
	Rod   float64 `yaml:"rod-m,omitempty"`
	Phase int     `yaml:"phase-deg,omitempty"`
}

type engineSolid struct {
	Kind   string     `yaml:"kind"`
	Finish string     `yaml:"finish"`
	Radius float64    `yaml:"radius,omitempty"`
	Bore   float64    `yaml:"bore,omitempty"`
	Length float64    `yaml:"length,omitempty"`
	Sweep  float64    `yaml:"sweep-deg,omitempty"`
	Size   [3]float64 `yaml:"size,omitempty"`
}

const engineDrive = "display-crank"

// engineMillimetres converts an authored integer dimension in millimetres to metres.
func engineMillimetres(value int) float64 { return float64(value) / 1000 }

// engineStation places a cylinder station on the longitudinal centreline.
func engineStation(design inlineEngineDesign, index int) float64 {
	center := float64(design.Cylinders-1) / 2
	return (float64(index) - center) * engineMillimetres(design.Pitch)
}

// engineCylinder encodes a solid circular component at an engine-local position.
func engineCylinder(id, finish string, at [3]float64, radius, length float64) enginePart {
	return enginePart{ID: id, At: at, Solid: &engineSolid{
		Kind: "cylinder", Finish: finish, Radius: radius, Length: length,
	}}
}

// engineRing encodes an annular component with an explicit bore.
func engineRing(id, finish string, at [3]float64, radius, bore, length float64) enginePart {
	return enginePart{ID: id, At: at, Solid: &engineSolid{
		Kind: "ring", Finish: finish, Radius: radius, Bore: bore, Length: length,
	}}
}

// engineBox encodes a box with its finish, position and dimensions.
func engineBox(id, finish string, at, size [3]float64) enginePart {
	return enginePart{ID: id, At: at, Solid: &engineSolid{Kind: "box", Finish: finish, Size: size}}
}

// inlineEngineAssembly assembles the designed crank train, cylinder row and display hardware.
func inlineEngineAssembly(design inlineEngineDesign) generatedMechanism {
	bore := engineMillimetres(design.Bore)
	throw := engineMillimetres(design.Stroke) / 2
	span := float64(design.Cylinders-1)*engineMillimetres(design.Pitch) + bore*.9
	mainRadius := min(.018, throw*.42, bore*.16)
	pinRadius := min(.012, throw*.28, bore*.14)
	shaft := enginePart{ID: "crankshaft", Joint: &engineJoint{Kind: "spin", Drive: engineDrive},
		Parts: []enginePart{engineCylinder("shaft", "dark", [3]float64{}, mainRadius, span)}}
	var cylinders []enginePart
	for index, phase := range design.Phases {
		name := fmt.Sprintf("cylinder-%d", index+1)
		station := engineStation(design, index)
		shaft.Parts = append(shaft.Parts, inlineCrankThrow(name, station, phase, bore, throw, pinRadius))
		cylinders = append(cylinders, inlineCylinder(name, station, phase, design, pinRadius))
	}
	shaft.Parts = append(shaft.Parts, engineCylinder("flywheel", "steel",
		[3]float64{0, 0, span * .53}, bore*.70, bore*.16))
	cylinders = append([]enginePart{shaft}, cylinders...)
	return generatedMechanism{
		Version: "gadget-assembly/v1", Name: "generated-inline-study", Title: "Generated inline piston engine",
		Sources: []string{"https://github.com/janearc/slayer/blob/main/gadgets/assembly/drive.go"},
		Notes:   "New model-chosen display dimensions and phase angles. Native slider-crank joints drive open sleeves, each connecting rod and piston. Sampled kinematics only. No combustion, clearance, balance or operating claim.",
		Drives:  map[string]assembly.Drive{engineDrive: {Hertz: 1}},
		Parts:   []enginePart{{ID: "engine", Rotate: [3]float64{0, 90, 0}, Parts: cylinders}},
	}
}

// inlineCrankThrow places a phase-indexed crank throw at one cylinder station.
func inlineCrankThrow(name string, station float64, phase int, bore, throw, pinRadius float64) enginePart {
	pinLength := bore * .34
	webOffset := pinLength/2 + bore*.035
	return enginePart{ID: name, At: [3]float64{0, 0, station}, Rotate: [3]float64{0, 0, float64(phase)},
		Parts: []enginePart{
			engineCylinder("crankpin", "brass", [3]float64{0, throw, 0}, pinRadius, pinLength),
			engineBox("forward-web", "casting", [3]float64{0, throw / 2, webOffset},
				[3]float64{pinRadius * 3, throw + pinRadius*2, bore * .075}),
			engineBox("rear-web", "casting", [3]float64{0, throw / 2, -webOffset},
				[3]float64{pinRadius * 3, throw + pinRadius*2, bore * .075}),
		}}
}

// inlineCylinder constructs the cylinder, piston and rod components for one station.
func inlineCylinder(name string, station float64, phase int, design inlineEngineDesign, pinRadius float64) enginePart {
	bore := engineMillimetres(design.Bore)
	throw := engineMillimetres(design.Stroke) / 2
	length := engineMillimetres(design.Rod)
	wristRadius := bore * .095
	axial := [3]float64{0, 90, 0}
	big := engineRing("big-eye", "steel", [3]float64{}, pinRadius*1.58, pinRadius+.0004, bore*.26)
	small := engineRing("wrist-eye", "steel", [3]float64{0, 0, length}, wristRadius*1.55, wristRadius+.0003, bore*.24)
	pin := engineCylinder("wrist-pin", "brass", [3]float64{}, wristRadius, bore*.55)
	big.Rotate, small.Rotate, pin.Rotate = axial, axial, axial
	rod := enginePart{ID: "rod", Joint: &engineJoint{Kind: "rod", Drive: engineDrive, Throw: throw, Rod: length, Phase: phase},
		Parts: []enginePart{big, small, engineBox("beam", "steel", [3]float64{0, 0, length / 2},
			[3]float64{bore * .15, bore * .20, length - pinRadius - wristRadius})}}
	piston := enginePart{ID: "piston", Joint: &engineJoint{Kind: "piston", Drive: engineDrive, Throw: throw, Rod: length, Phase: phase},
		Parts: []enginePart{pin,
			engineCylinder("crown", "steel", [3]float64{0, 0, bore * .20}, bore*.46, bore*.12),
			engineRing("skirt", "steel", [3]float64{0, 0, bore * .055}, bore*.44, bore*.36, bore*.23)}}
	linerLength := 2*throw + bore*.63
	liner := engineRing("liner", design.Finish, [3]float64{0, length + bore*.135, 0}, bore*.5+.004, bore*.5, linerLength)
	liner.Rotate, liner.Solid.Sweep = [3]float64{-90, 0, 0}, 215
	parts := []enginePart{liner, rod, piston}
	for index := range 3 {
		fin := engineRing(fmt.Sprintf("fin-%d", index+1), "fin",
			[3]float64{0, liner.At[1] + float64(index-1)*linerLength*.28, 0}, bore*.5+.006, bore*.5+.003, .0025)
		fin.Rotate, fin.Solid.Sweep = liner.Rotate, liner.Solid.Sweep
		parts = append(parts, fin)
	}
	return enginePart{ID: name, At: [3]float64{0, 0, station}, Parts: parts}
}

package main

import (
	"fmt"
	"math"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
)

// rotaryManufacturer builds the native axial assembly and measures it. It
// is an interface so a test can have manufactory refuse after it built.
type rotaryManufacturer interface {
	// Build is the assembly of count rotors.
	Build(count int) ([]byte, error)
	// Bounds checks the assembly of count rotors and measures it.
	Bounds(raw []byte, count int) (maths.Box, error)
}

// manufactoryRotary is the manufacturer of the real assembly.
type manufactoryRotary struct{}

// Build is manufactory's rotary study.
func (manufactoryRotary) Build(count int) ([]byte, error) {
	return manufacture.BuildRotaryStudy(count)
}

// Bounds is manufactory's measure of the rotary study.
func (manufactoryRotary) Bounds(raw []byte, count int) (maths.Box, error) {
	return manufacture.RotaryStudyBounds(raw, count)
}

// rotaryManufacture builds every rotary study. A test swaps in a generated
// mock and puts this one back when it ends.
var rotaryManufacture rotaryManufacturer = manufactoryRotary{}

// buildRotaryStudy verifies the native axial assembly before framing it.
func buildRotaryStudy(count int) (mechanism, scene []byte, err error) {
	mechanism, err = rotaryManufacture.Build(count)
	if err != nil {
		return nil, nil, err
	}
	bounds, err := checkRotaryStudy(mechanism, count)
	if err != nil {
		return nil, nil, err
	}
	camera, target := rotaryStudyCamera(bounds)
	scene, err = engineScenes.Scene(fmt.Sprintf("%d-rotor axial Wankel cutaway concept", count), "rotary-study", camera, target)
	if err != nil {
		return nil, nil, err
	}
	return mechanism, scene, nil
}

// checkRotaryStudy checks the rotary assembly and measures its full displayed bounds.
func checkRotaryStudy(raw []byte, count int) (maths.Box, error) {
	return rotaryManufacture.Bounds(raw, count)
}

// rotaryStudyCamera places an inspection camera around the assembled rotary display.
func rotaryStudyCamera(bounds maths.Box) (camera, target [3]float64) {
	center := bounds.Min.Add(bounds.Max).Scale(.5)
	// A side-biased camera looks into the openings along the length of the stack.
	outward := maths.V(.91, .56, .45).Unit()
	right := maths.YAxis.Cross(outward).Unit()
	up := outward.Cross(right).Unit()
	const filmWidth, filmHeight, wide = 680, 480, 40
	tanH := math.Tan(wide * maths.Degree / 2)
	tanV := tanH * filmHeight / filmWidth
	distance := .18
	for _, x := range [...]float64{bounds.Min.X, bounds.Max.X} {
		for _, y := range [...]float64{bounds.Min.Y, bounds.Max.Y} {
			for _, z := range [...]float64{bounds.Min.Z, bounds.Max.Z} {
				offset := maths.V(x, y, z).Sub(center)
				edge := max(math.Abs(offset.Dot(right))/tanH, math.Abs(offset.Dot(up))/tanV)
				distance = max(distance, offset.Dot(outward)+1.13*edge)
			}
		}
	}
	position := center.Add(outward.Scale(distance))
	return [3]float64{position.X, -position.Z, position.Y}, [3]float64{center.X, -center.Z, center.Y}
}

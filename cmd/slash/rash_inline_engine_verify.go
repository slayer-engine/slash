package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
)

type inlineEngineChecks struct {
	Cylinders         int       `json:"cylinders"`
	Samples           int       `json:"sampled_crank_positions"`
	LeafParts         int       `json:"leaf_parts"`
	MaxSeatErrorM     float64   `json:"max_pin_center_error_m"`
	ObservedStrokesMM []float64 `json:"observed_strokes_mm"`
}

type inlineEngineTravel struct {
	low, high float64
}

// verifyInlineEngine reads the emitted assembly using the same native
// provider as drawing. This witnesses affine poses and connections at
// sampled times. It makes no contact, collision or operating claim.
func verifyInlineEngine(raw []byte, design inlineEngineDesign) (inlineEngineChecks, error) {
	const samples = 24
	const seatTolerance = 1e-8
	var report inlineEngineChecks
	kind, err := manufacture.ReadGadgetAssembly(generatedMechanismFile, raw, "assembled")
	if err != nil {
		return report, fmt.Errorf("read the generated native assembly: %w", err)
	}
	provider, err := manufacture.GadgetAssemblyProvider(kind)
	if err != nil {
		return report, err
	}
	travel := make([]inlineEngineTravel, design.Cylinders)
	for index := range travel {
		travel[index] = inlineEngineTravel{low: math.Inf(1), high: math.Inf(-1)}
	}
	for sample := range samples {
		at := time.Duration(sample) * time.Second / samples
		pose, err := provider.PoseAt(at)
		if err != nil {
			return report, err
		}
		parts := make(map[string]maths.Subspace, len(pose.Parts))
		cylinders := 0
		for _, part := range pose.Parts {
			parts[part.MeshID] = part.Pose
			if strings.HasSuffix(part.MeshID, "/liner") {
				cylinders++
			}
		}
		if cylinders != design.Cylinders {
			return report, fmt.Errorf("native assembly contains %d sleeves, wanted %d", cylinders, design.Cylinders)
		}
		report.Cylinders, report.LeafParts = cylinders, len(pose.Parts)
		for index, phase := range design.Phases {
			wrist, mismatch, err := inlineEngineWitness(parts, design, index, phase, at, seatTolerance)
			if err != nil {
				return report, err
			}
			travel[index].low = min(travel[index].low, wrist)
			travel[index].high = max(travel[index].high, wrist)
			report.MaxSeatErrorM = max(report.MaxSeatErrorM, mismatch)
		}
	}
	for index, rangeMM := range travel {
		reach := (rangeMM.high - rangeMM.low) * 1000
		// With 24 uniform samples the nearest extremum is within 7.5 degrees.
		const samplingTolerance = .012
		if math.Abs(reach-float64(design.Stroke)) > samplingTolerance*float64(design.Stroke) {
			return report, fmt.Errorf("cylinder %d did not show the selected piston stroke", index+1)
		}
		report.ObservedStrokesMM = append(report.ObservedStrokesMM, reach)
	}
	report.Samples = samples
	return report, nil
}

// inlineEngineWitness records the measured part alignment at a sampled crank phase.
func inlineEngineWitness(parts map[string]maths.Subspace, design inlineEngineDesign,
	index, phase int, at time.Duration, tolerance float64) (float64, float64, error) {
	cylinder := fmt.Sprintf("cylinder-%d", index+1)
	prefix := "engine/" + cylinder + "/"
	paths := []string{"engine/crankshaft/" + cylinder + "/crankpin",
		prefix + "rod/big-eye", prefix + "rod/wrist-eye", prefix + "piston/wrist-pin", prefix + "liner"}
	var frames [5]maths.Subspace
	for index, path := range paths {
		frame, present := parts[path]
		if !present {
			return 0, 0, fmt.Errorf("native pose lacks %s", path)
		}
		frames[index] = frame
	}
	pin, big, small, wrist, liner := frames[0], frames[1], frames[2], frames[3], frames[4]
	mismatch := max(pin.Origin.Sub(big.Origin).Len(), small.Origin.Sub(wrist.Origin).Len())
	if mismatch > tolerance ||
		math.Abs(math.Abs(pin.Orientation.Z.Dot(big.Orientation.Z))-1) > tolerance ||
		math.Abs(math.Abs(wrist.Orientation.Z.Dot(small.Orientation.Z))-1) > tolerance {
		return 0, 0, fmt.Errorf("%s has an open crankpin or wrist-pin connection at %s", cylinder, at)
	}
	station := engineStation(design, index)
	throw := engineMillimetres(design.Stroke) / 2
	sin, cos := math.Sincos(2*math.Pi*at.Seconds() + float64(phase)*math.Pi/180)
	// The emitted study turns the local crank axis from +Z to world +X.
	expectedPin := maths.V(station, throw*cos, throw*sin)
	if pin.Origin.Sub(expectedPin).Len() > tolerance ||
		math.Abs(liner.Origin.X-station) > tolerance || math.Abs(liner.Origin.Z) > tolerance ||
		math.Abs(math.Abs(liner.Orientation.Z.Dot(maths.YAxis))-1) > tolerance ||
		math.Abs(wrist.Origin.X-station) > tolerance || math.Abs(wrist.Origin.Z) > tolerance ||
		math.Abs(big.Origin.Sub(small.Origin).Len()-engineMillimetres(design.Rod)) > tolerance {
		return 0, 0, fmt.Errorf("%s did not keep its selected phase, bore axis or rod length at %s", cylinder, at)
	}
	return wrist.Origin.Y, mismatch, nil
}

// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's hydro2 ameru routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1685-L1767

// Package hydrogen calculates hydrogen line profiles from model atmospheres.
package hydrogen

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/internal/numerics"
)

// BroadenedLine supplies the coefficients entering hydro2's ameru stage.
// Absorption is the pre-population coefficient including line strength and
// broadening, in PFANT's convention. It is stored layer-major with wavelength
// varying fastest. OffsetsAngstrom are the increasing, nonnegative offsets
// from CenterAngstrom for the red half of the profile.
type BroadenedLine struct {
	CenterAngstrom  float64
	LowerLevel      int
	ExcitationEV    float64
	OffsetsAngstrom []float64
	Absorption      []float64
}

// OpticalDepthProfile holds the line contribution to optical depth, indexed
// layer-major with wavelength varying fastest. Depth is dimensionless.
type OpticalDepthProfile struct {
	WavelengthsAngstrom []float64
	Layers              int
	Depth               []float64
}

// IntegrateOpticalDepth applies the hydrogen population and stimulated
// emission factors and integrates the line absorption down the atmosphere.
// The model must have at least four layers with increasing PFANT hydrogen
// column coordinates. The inputs are read-only and the result owns its data.
func IntegrateOpticalDepth(model atmosphere.Model, line BroadenedLine) (OpticalDepthProfile, error) {
	n, waves := len(model.Layers), len(line.OffsetsAngstrom)
	if n < 4 || waves == 0 || len(line.Absorption)%n != 0 || len(line.Absorption)/n != waves {
		return OpticalDepthProfile{}, fmt.Errorf("expected at least four model layers and one absorption value per layer and offset")
	}
	if !finite(line.CenterAngstrom) || line.CenterAngstrom <= 0 ||
		line.LowerLevel < 1 || !finite(line.ExcitationEV) || line.ExcitationEV < 0 {
		return OpticalDepthProfile{}, fmt.Errorf("invalid hydrogen line center, lower level, or excitation energy")
	}

	result := OpticalDepthProfile{
		WavelengthsAngstrom: make([]float64, waves),
		Layers:              n,
		Depth:               make([]float64, len(line.Absorption)),
	}
	for j, offset := range line.OffsetsAngstrom {
		wavelength := line.CenterAngstrom + offset
		if !finite(wavelength) || offset < 0 || (j > 0 && wavelength <= result.WavelengthsAngstrom[j-1]) {
			return OpticalDepthProfile{}, fmt.Errorf("wavelength offset %d must be finite, nonnegative and strictly increasing", j)
		}
		result.WavelengthsAngstrom[j] = wavelength
	}

	column := make([]float64, n)
	population := make([]float64, n)
	for i, layer := range model.Layers {
		column[i] = layer.HydrogenColumn
		if !finite(column[i]) || column[i] <= 0 || (i > 0 && column[i] <= column[i-1]) {
			return OpticalDepthProfile{}, fmt.Errorf("hydrogen column must be finite, positive and strictly increasing at layer %d", i)
		}
		factor, err := linePopulation(layer, line)
		if err != nil {
			return OpticalDepthProfile{}, fmt.Errorf("hydrogen population at layer %d: %w", i, err)
		}
		population[i] = factor
	}

	y := make([]float64, n)
	integral := make([]float64, n)
	const scale = float64(float32(1e-24))
	for j := range waves {
		for i := range y {
			y[i] = population[i] * line.Absorption[i*waves+j]
		}
		slope := (y[1] - y[0]) / (column[1] - column[0])
		surface := column[0] * (y[0] - float64(slope*column[0])/2)
		if err := numerics.IntegrateSimpsonCubic(integral, column, y, surface); err != nil {
			return OpticalDepthProfile{}, fmt.Errorf("integrate hydrogen depth at wavelength index %d: %w", j, err)
		}
		for i, depth := range integral {
			if !finite(depth) {
				return OpticalDepthProfile{}, fmt.Errorf("non-finite hydrogen depth at layer %d, wavelength index %d", i, j)
			}
			result.Depth[i*waves+j] = depth * scale
		}
	}
	return result, nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

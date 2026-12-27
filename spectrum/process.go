// SPDX-License-Identifier: GPL-3.0-or-later

// Package spectrum resamples and broadens stellar spectra.
package spectrum

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/internal/numerics"
)

// Uniform describes values sampled at StartAngstrom+i*StepAngstrom.
type Uniform struct {
	StartAngstrom, StepAngstrom float64
	Values                      []float64
}

// Options controls the nulbad processing sequence.
type Options struct {
	// Workers limits concurrent convolution ranges. Zero selects one worker.
	Workers int
	// StepAngstrom sets the output spacing. Zero keeps the input spacing.
	StepAngstrom float64
	// FWHMAngstrom sets the Gaussian full width at half maximum.
	// Zero skips broadening.
	FWHMAngstrom float64
	// ConvertScaledFNuToFLambda converts PFANT absolute flux values, which
	// are stored as 1e5 times flux per hertz, to flux per angstrom.
	// Leave it false for normalized flux.
	ConvertScaledFNuToFLambda bool
	// ConvertFNuToFLambda converts unscaled flux or intensity per hertz to
	// per angstrom. Leave it false for normalized flux and PFANT file values.
	ConvertFNuToFLambda bool
}

// Result contains the fully supported output wavelengths and their values.
// StepAngstrom and FWHMAngstrom record the effective processing options.
type Result struct {
	WavelengthsAngstrom        []float64
	Values                     []float64
	StepAngstrom, FWHMAngstrom float64
}

// Process follows nulbad's order: quadratic resampling, optional flux
// conversion, then Gaussian broadening. It trims one kernel radius from
// each edge and leaves the input unchanged.
func Process(input Uniform, options Options) (Result, error) {
	if options.Workers < 0 {
		return Result{}, fmt.Errorf("spectrum worker limit must be nonnegative")
	}
	if options.ConvertScaledFNuToFLambda && options.ConvertFNuToFLambda {
		return Result{}, fmt.Errorf("select one input flux scale for conversion to per angstrom")
	}
	convertFlux := options.ConvertScaledFNuToFLambda || options.ConvertFNuToFLambda
	start, spacing := input.StartAngstrom, input.StepAngstrom
	if len(input.Values) == 0 || !positive(start) || !positive(spacing) {
		return Result{}, fmt.Errorf("spectrum requires a finite positive start and step and at least one sample")
	}
	at := func(index int, step float64) float64 {
		return start + float64(float64(index)*step)
	}
	last := at(len(input.Values)-1, spacing)
	if !positive(last) || (len(input.Values) > 1 && (at(1, spacing) <= start || last <= at(len(input.Values)-2, spacing))) {
		return Result{}, fmt.Errorf("input spectrum grid is not representable")
	}

	step := options.StepAngstrom
	if step == 0 {
		step = spacing
	}
	kernel, err := numerics.GaussianKernel(options.FWHMAngstrom, step)
	if err != nil {
		return Result{}, err
	}

	values := input.Values
	gridStep := spacing
	// The comparison literal in Fortran is default real (binary32).
	if math.Abs(spacing-step) >= float64(float32(1e-10)) {
		count := float64(float64(len(values))*spacing) / step
		if count < 1 || count >= float64(int(^uint(0)>>1)) {
			return Result{}, fmt.Errorf("invalid resampled spectrum size %g", count)
		}
		n := int(count)
		end := at(n-1, step)
		if end > last {
			return Result{}, fmt.Errorf("resampled wavelength %g Å exceeds input endpoint %g Å", end, last)
		}
		if n > 1 && (at(1, step) <= start || end <= at(n-2, step)) {
			return Result{}, fmt.Errorf("resampled spectrum grid is not representable")
		}
		if len(values) < 3 {
			return Result{}, fmt.Errorf("resampling requires at least three input samples")
		}
		if len(kernel) > n {
			return Result{}, fmt.Errorf("Gaussian kernel requires %d samples, resampled spectrum has %d", len(kernel), n)
		}
		targets := make([]float64, n)
		if err := numerics.ResampleUniformQuadratic(targets, values, start, spacing, step); err != nil {
			return Result{}, err
		}
		values, gridStep = targets, step
	} else if convertFlux {
		values = append([]float64(nil), values...)
	}

	if len(kernel) > len(values) {
		return Result{}, fmt.Errorf("Gaussian kernel requires %d samples, spectrum has %d", len(kernel), len(values))
	}
	if convertFlux {
		const speedOfLightCGS = float64(float32(2.997929e10))
		// Preserve nulbad's binary32 conversion factor. Undo the file
		// scale in the coefficient when the values came from synthesis.
		conversion := float64(float32(1e11))
		if options.ConvertFNuToFLambda {
			conversion *= 1e5
		}
		for i, value := range values {
			wavelength := at(i, gridStep)
			ca := conversion / (wavelength * wavelength)
			values[i] = value * float64(ca*speedOfLightCGS)
		}
	}
	processed := make([]float64, len(values)-len(kernel)+1)
	if err := numerics.ConvolveCenteredValid(processed, values, kernel, options.Workers); err != nil {
		return Result{}, err
	}
	wavelengths := make([]float64, len(processed))
	radius := len(kernel) / 2
	for i := range wavelengths {
		wavelengths[i] = at(i+radius, gridStep)
	}
	return Result{WavelengthsAngstrom: wavelengths, Values: processed, StepAngstrom: step, FWHMAngstrom: options.FWHMAngstrom}, nil
}

func positive(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

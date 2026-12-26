// SPDX-License-Identifier: GPL-3.0-or-later

// Package gofant runs stellar spectral synthesis from a prepared atmosphere
// grid and line catalogs.
package gofant

import (
	"context"
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/molecular"
	"github.com/mssr87/gofant/spectrum"
	"github.com/mssr87/gofant/synthesis"
)

// Inputs holds the prepared data shared across targets. Treat the tables and
// catalogs as read-only while using them. For concurrent runs, LoadOpacity
// must support concurrent calls. The caller owns any resources used by it.
type Inputs struct {
	Grid             atmosphere.Grid
	LoadOpacity      func(gridIndex int) (atmosphere.Opacity, error)
	Ionization       equilibrium.IonizationTable
	HydrogenLines    []hydrogen.Transition
	AtomicLines      []atomic.Transition
	AtomicPartitions map[string]atomic.PartitionTable
	MolecularSpecies []molecular.Species
}

// Composition supplies the target's atomic abundances and molecular
// equilibrium table. The same offset is applied to both. It is independent
// of the metallicity used to select an atmosphere.
type Composition struct {
	// AbundancesPerHydrogen contains unshifted number ratios keyed by
	// uppercase element symbol. For PFANT files, read abonds.dat with offset 0.
	AbundancesPerHydrogen map[string]float64
	Dissociation          *equilibrium.DissociationTable
	AbundanceOffsetDex    float64
}

// RunOptions specifies one target and its wavelength sampling.
type RunOptions struct {
	Target     atmosphere.Parameters
	Atmosphere atmosphere.Options
	Span       synthesis.Interval
	// IntervalWidthAngstrom is a positive multiple of Span.StepAngstrom.
	IntervalWidthAngstrom float64
	Composition           Composition
	Flux                  synthesis.FluxOptions
	// MicroturbulenceKMS is one uniform velocity or one velocity per
	// interpolated layer. With MicroturbulenceLogTau set, it gives velocities
	// at those optical depths, sampled by linear interpolation.
	MicroturbulenceKMS    []float64
	MicroturbulenceLogTau []float64
	HydrogenBroadening    hydrogen.BroadeningOptions
	// Broadening optionally resamples and broadens the emergent spectrum.
	Broadening *Broadening
	// Workers bounds parallel work within each stage. Zero selects one worker.
	Workers int
}

// Broadening controls post-processing of the three synthesized columns.
type Broadening struct {
	// StepAngstrom is the output sample spacing. Zero keeps the input spacing.
	StepAngstrom float64
	// FWHMAngstrom is the Gaussian full width at half maximum. Zero skips convolution.
	FWHMAngstrom float64
}

// BroadenedSpectrum holds the three independently processed columns on one
// wavelength grid. Absolute values retain the synthesis units.
type BroadenedSpectrum struct {
	WavelengthsAngstrom []float64
	Flux                []float64
	Continuum           []float64
	Normalized          []float64
}

// Result contains the atmosphere selection and synthesized spectra.
// Broadened is nil when no post-processing was requested.
type Result struct {
	Selection atmosphere.Selection
	Spectrum  synthesis.Spectrum
	Broadened *BroadenedSpectrum
}

// Run interpolates the atmosphere and opacity, calculates hydrogen profiles
// for lines near the requested span, and synthesizes the spectrum with the
// supplied catalogs. An empty catalog disables that source. Results own their
// slices. Stages exchange full-precision values in memory.
//
// Cancellation is checked between stages and opacity reads, and during
// synthesis. An opacity read, hydrogen calculation, or post-processing
// operation already in progress may finish before Run returns.
func (inputs Inputs) Run(ctx context.Context, options RunOptions) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if options.Workers < 0 {
		return Result{}, fmt.Errorf("worker limit must be nonnegative")
	}
	if inputs.LoadOpacity == nil {
		return Result{}, fmt.Errorf("opacity loader is required")
	}

	model, opacity, selection, err := inputs.Grid.InterpolateWithOpacity(options.Target, options.Atmosphere,
		func(index int) (atmosphere.Opacity, error) {
			if err := ctx.Err(); err != nil {
				return atmosphere.Opacity{}, err
			}
			return inputs.LoadOpacity(index)
		})
	if err != nil {
		return Result{}, fmt.Errorf("interpolate atmosphere: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	velocities := options.MicroturbulenceKMS
	if len(options.MicroturbulenceLogTau) != 0 {
		velocities, err = hydrogen.SampleMicroturbulence(model, options.MicroturbulenceLogTau, velocities, false)
		if err != nil {
			return Result{}, fmt.Errorf("sample microturbulence: %w", err)
		}
	}
	synthesisOptions, err := inputs.synthesisOptions(options, velocities)
	if err != nil {
		return Result{}, err
	}

	var transitions []hydrogen.Transition
	for _, line := range inputs.HydrogenLines {
		// Use the same line selection window as PFANT synthesis.
		const wingsAngstrom = 35
		if line.CenterAngstrom+wingsAngstrom >= options.Span.StartAngstrom &&
			line.CenterAngstrom-wingsAngstrom <= options.Span.EndAngstrom {
			transitions = append(transitions, line)
		}
	}
	synthesisOptions.HydrogenProfiles, err = hydrogen.CalculateProfiles(model, inputs.Ionization, transitions,
		hydrogen.ProfileOptions{MicroturbulenceKMS: velocities, Workers: options.Workers, Broadening: options.HydrogenBroadening})
	if err != nil {
		return Result{}, fmt.Errorf("calculate hydrogen profiles: %w", err)
	}

	raw, err := synthesis.CalculateSpectrumRangeContext(ctx, model, opacity, inputs.Ionization,
		options.Span, options.IntervalWidthAngstrom, synthesisOptions, synthesis.BlockOptions{Workers: options.Workers})
	if err != nil {
		return Result{}, fmt.Errorf("synthesize spectrum: %w", err)
	}
	result := Result{Selection: selection, Spectrum: raw}
	if options.Broadening != nil {
		result.Broadened, err = broaden(ctx, raw, options.Span, *options.Broadening, options.Workers)
		if err != nil {
			return Result{}, fmt.Errorf("broaden spectrum: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return result, nil
}

func (inputs Inputs) synthesisOptions(options RunOptions, velocities []float64) (synthesis.SpectrumOptions, error) {
	composition := options.Composition
	scale := math.Pow(10, composition.AbundanceOffsetDex)
	if math.IsNaN(scale) || math.IsInf(scale, 0) || math.IsInf(composition.AbundanceOffsetDex, 0) {
		return synthesis.SpectrumOptions{}, fmt.Errorf("invalid abundance offset %g dex", composition.AbundanceOffsetDex)
	}
	result := synthesis.SpectrumOptions{Flux: options.Flux}
	if len(inputs.AtomicLines) != 0 {
		abundances := make(map[string]float64, len(composition.AbundancesPerHydrogen))
		for symbol, abundance := range composition.AbundancesPerHydrogen {
			abundances[symbol] = abundance * scale
		}
		result.Atomic = &synthesis.AtomicOptions{
			Transitions: inputs.AtomicLines, Partitions: inputs.AtomicPartitions, AbundancesPerHydrogen: abundances,
			MicroturbulenceKMS: velocities, Dissociation: composition.Dissociation, AbundanceOffsetDex: composition.AbundanceOffsetDex,
		}
	}
	if len(inputs.MolecularSpecies) != 0 {
		result.Molecular = &synthesis.MolecularOptions{
			Species: inputs.MolecularSpecies, MicroturbulenceKMS: velocities,
			Dissociation: composition.Dissociation, AbundanceOffsetDex: composition.AbundanceOffsetDex,
		}
	}
	return result, nil
}

func broaden(ctx context.Context, raw synthesis.Spectrum, span synthesis.Interval, options Broadening, workers int) (*BroadenedSpectrum, error) {
	var result BroadenedSpectrum
	columns := []struct {
		name   string
		values []float64
		output *[]float64
	}{
		{"flux", raw.Flux, &result.Flux},
		{"continuum", raw.Continuum, &result.Continuum},
		{"normalized flux", raw.Normalized, &result.Normalized},
	}
	for _, column := range columns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		processed, err := spectrum.Process(spectrum.Uniform{
			StartAngstrom: span.StartAngstrom, StepAngstrom: span.StepAngstrom, Values: column.values,
		}, spectrum.Options{StepAngstrom: options.StepAngstrom, FWHMAngstrom: options.FWHMAngstrom, Workers: workers})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", column.name, err)
		}
		result.WavelengthsAngstrom = processed.WavelengthsAngstrom
		*column.output = processed.Values
	}
	return &result, nil
}

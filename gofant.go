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
	"github.com/mssr87/gofant/internal/hydrogenlines"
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
	// Prepared supplies an existing atmosphere and optionally saved profiles.
	// With a prepared atmosphere, Target still supplies the PFANT output
	// header. A zero Target uses the prepared model's parameters.
	Prepared *PreparedAtmosphere
	Span     synthesis.Interval
	// IntervalWidthAngstrom is a positive multiple of Span.StepAngstrom.
	IntervalWidthAngstrom float64
	Composition           Composition
	Flux                  synthesis.FluxOptions
	Continuum             synthesis.ContinuumOptions
	// MicroturbulenceKMS is one uniform velocity or one velocity per
	// interpolated layer. With MicroturbulenceLogTau set, it gives velocities
	// at those optical depths, sampled by linear interpolation by default.
	MicroturbulenceKMS    []float64
	MicroturbulenceLogTau []float64
	// QuadraticMicroturbulence uses PFANT's parabolic interpolation for
	// depth-dependent velocities, equivalent to --interp 2.
	QuadraticMicroturbulence bool
	HydrogenBroadening       hydrogen.BroadeningOptions
	// HydrogenAbundanceDivisor overrides hydro2's abundance scale (--zph).
	// Zero keeps the PFANT default of 12. It only affects hydrogen profiles.
	HydrogenAbundanceDivisor float64
	// HydrogenMetallicityDex sets the metallicity used to generate hydrogen
	// profiles. Nil uses the model's metallicity.
	HydrogenMetallicityDex *float64
	// AtomicWingRadiusOverrideAngstrom replaces the catalog wing radii,
	// equivalent to PFANT --zinf. Nil uses the catalog radii.
	AtomicWingRadiusOverrideAngstrom *float64
	// PFANTOutput contains legacy output metadata, including the file prefix.
	PFANTOutput PFANTOutputMetadata
	// Broadening optionally resamples and broadens the emergent spectrum.
	Broadening *Broadening
	// Workers bounds parallel work within each stage. Zero selects one worker.
	Workers int
	// Progress reports completed synthesis intervals in order, starting at
	// zero. Returning an error stops the run. See synthesis.BlockOptions.
	Progress func(completed, total int) error
}

// PreparedAtmosphere contains caller-owned, read-only synthesis inputs. A
// nil HydrogenProfiles slice generates profiles from Inputs.HydrogenLines.
// A non-nil slice uses the supplied profiles in order, including an empty
// slice to disable hydrogen. The model and profiles must use the same layers.
// Profiles selected by ReadPFANTPreparedAtmosphere are valid within the
// wavelength span supplied at load time.
type PreparedAtmosphere struct {
	Model            atmosphere.Model
	Opacity          atmosphere.Opacity
	HydrogenProfiles []hydrogen.OpticalDepthProfile

	hydrogenModel *atmosphere.Model
	hydrogenSpan  *synthesis.Interval
}

// Broadening controls post-processing of the three synthesized columns.
type Broadening struct {
	// StepAngstrom is the output sample spacing. Zero keeps the input spacing.
	StepAngstrom float64
	// FWHMAngstrom is the Gaussian full width at half maximum. Zero skips convolution.
	FWHMAngstrom float64
	// FluxPerAngstrom converts the absolute columns after resampling and
	// before convolution. Normalized flux remains dimensionless.
	FluxPerAngstrom bool
}

// BroadenedSpectrum holds the three independently processed columns on one
// wavelength grid. The absolute columns are unscaled cgs values per hertz,
// or per angstrom when FluxPerAngstrom is true.
type BroadenedSpectrum struct {
	WavelengthsAngstrom []float64
	Flux                []float64
	Continuum           []float64
	Normalized          []float64
	FluxPerAngstrom     bool
}

// Result contains the atmosphere selection and synthesized spectra.
// Selection is zero when the atmosphere was provided directly.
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
	prepared, err := inputs.prepareRun(ctx, options)
	if err != nil {
		return Result{}, err
	}
	raw, err := synthesis.CalculateSpectrumRangeContext(ctx, prepared.model, prepared.opacity, inputs.Ionization,
		options.Span, options.IntervalWidthAngstrom, prepared.synthesis,
		synthesis.BlockOptions{Workers: options.Workers, Progress: options.Progress})
	if err != nil {
		return Result{}, fmt.Errorf("synthesize spectrum: %w", err)
	}
	result := Result{Selection: prepared.selection, Spectrum: raw}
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

type preparedRun struct {
	model     atmosphere.Model
	opacity   atmosphere.Opacity
	selection atmosphere.Selection
	synthesis synthesis.SpectrumOptions
}

func (inputs Inputs) prepareRun(ctx context.Context, options RunOptions) (preparedRun, error) {
	if err := ctx.Err(); err != nil {
		return preparedRun{}, err
	}
	if options.Workers < 0 {
		return preparedRun{}, fmt.Errorf("worker limit must be nonnegative")
	}
	if prepared := options.Prepared; prepared != nil && prepared.HydrogenProfiles != nil && prepared.hydrogenSpan != nil {
		loaded := prepared.hydrogenSpan
		if options.Span.StartAngstrom < loaded.StartAngstrom || options.Span.EndAngstrom > loaded.EndAngstrom {
			return preparedRun{}, fmt.Errorf("requested synthesis span [%g, %g] Å exceeds saved hydrogen profile coverage [%g, %g] Å; reload profiles for the requested span",
				options.Span.StartAngstrom, options.Span.EndAngstrom, loaded.StartAngstrom, loaded.EndAngstrom)
		}
	}
	var (
		model     atmosphere.Model
		opacity   atmosphere.Opacity
		selection atmosphere.Selection
		err       error
	)
	if options.Prepared != nil {
		model, opacity = options.Prepared.Model, options.Prepared.Opacity
	} else if options.Continuum.UsesMARCS() {
		if inputs.LoadOpacity == nil {
			return preparedRun{}, fmt.Errorf("opacity loader is required for MARCS continuum opacity")
		}
		model, opacity, selection, err = inputs.Grid.InterpolateWithOpacity(options.Target, options.Atmosphere,
			func(index int) (atmosphere.Opacity, error) {
				if err := ctx.Err(); err != nil {
					return atmosphere.Opacity{}, err
				}
				return inputs.LoadOpacity(index)
			})
	} else {
		model, selection, err = inputs.Grid.Interpolate(options.Target, options.Atmosphere)
	}
	if err != nil {
		return preparedRun{}, fmt.Errorf("interpolate atmosphere: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return preparedRun{}, err
	}

	velocities := options.MicroturbulenceKMS
	if len(options.MicroturbulenceLogTau) != 0 {
		velocities, err = hydrogen.SampleMicroturbulence(model, options.MicroturbulenceLogTau, velocities, options.QuadraticMicroturbulence)
		if err != nil {
			return preparedRun{}, fmt.Errorf("sample microturbulence: %w", err)
		}
	}
	synthesisOptions, err := inputs.synthesisOptions(options, velocities)
	if err != nil {
		return preparedRun{}, err
	}
	if options.Prepared != nil && options.Prepared.HydrogenProfiles != nil {
		synthesisOptions.HydrogenProfiles = options.Prepared.HydrogenProfiles
		return preparedRun{model: model, opacity: opacity, synthesis: synthesisOptions}, nil
	}

	var transitions []hydrogen.Transition
	for _, line := range inputs.HydrogenLines {
		if hydrogenlines.Overlaps(line.CenterAngstrom, options.Span.StartAngstrom, options.Span.EndAngstrom) {
			transitions = append(transitions, line)
		}
	}
	hydrogenModel := model
	if options.Prepared != nil && options.Prepared.hydrogenModel != nil {
		hydrogenModel = *options.Prepared.hydrogenModel
	}
	synthesisOptions.HydrogenProfiles, err = hydrogen.CalculateProfiles(hydrogenModel, inputs.Ionization, transitions,
		hydrogen.ProfileOptions{
			MicroturbulenceKMS: velocities, Workers: options.Workers, Broadening: options.HydrogenBroadening,
			AbundanceDivisor: options.HydrogenAbundanceDivisor,
			MetallicityDex:   options.HydrogenMetallicityDex,
		})
	if err != nil {
		return preparedRun{}, fmt.Errorf("calculate hydrogen profiles: %w", err)
	}
	return preparedRun{model: model, opacity: opacity, selection: selection, synthesis: synthesisOptions}, nil
}

func (inputs Inputs) synthesisOptions(options RunOptions, velocities []float64) (synthesis.SpectrumOptions, error) {
	composition := options.Composition
	scale := math.Pow(10, composition.AbundanceOffsetDex)
	if math.IsNaN(scale) || math.IsInf(scale, 0) || math.IsInf(composition.AbundanceOffsetDex, 0) {
		return synthesis.SpectrumOptions{}, fmt.Errorf("invalid abundance offset %g dex", composition.AbundanceOffsetDex)
	}
	result := synthesis.SpectrumOptions{Flux: options.Flux, Continuum: options.Continuum}
	if len(inputs.AtomicLines) != 0 {
		abundances := make(map[string]float64, len(composition.AbundancesPerHydrogen))
		for symbol, abundance := range composition.AbundancesPerHydrogen {
			abundances[symbol] = abundance * scale
		}
		result.Atomic = &synthesis.AtomicOptions{
			Transitions: inputs.AtomicLines, Partitions: inputs.AtomicPartitions, AbundancesPerHydrogen: abundances,
			MicroturbulenceKMS: velocities, Dissociation: composition.Dissociation, AbundanceOffsetDex: composition.AbundanceOffsetDex,
			WingRadiusOverrideAngstrom: options.AtomicWingRadiusOverrideAngstrom,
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
	result := BroadenedSpectrum{FluxPerAngstrom: options.FluxPerAngstrom}
	columns := []struct {
		name        string
		values      []float64
		output      *[]float64
		convertFlux bool
	}{
		{"flux", raw.Flux, &result.Flux, options.FluxPerAngstrom},
		{"continuum", raw.Continuum, &result.Continuum, options.FluxPerAngstrom},
		{"normalized flux", raw.Normalized, &result.Normalized, false},
	}
	for _, column := range columns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		processed, err := spectrum.Process(spectrum.Uniform{
			StartAngstrom: span.StartAngstrom, StepAngstrom: span.StepAngstrom, Values: column.values,
		}, spectrum.Options{
			StepAngstrom: options.StepAngstrom, FWHMAngstrom: options.FWHMAngstrom, Workers: workers,
			ConvertFNuToFLambda: column.convertFlux,
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", column.name, err)
		}
		result.WavelengthsAngstrom = processed.WavelengthsAngstrom
		*column.output = processed.Values
	}
	return &result, nil
}

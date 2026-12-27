// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's synthesis_, calc_opa, selekfh, and bk.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90

// Package synthesis computes emergent spectra from a stellar atmosphere.
package synthesis

import (
	"fmt"
	"math"
	"sync"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/continuum"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/internal/numerics"
)

// Interval defines one final PFANT synthesis interval in angstroms.
// EndAngstrom is the requested upper wavelength, inclusive on the sample grid.
type Interval struct {
	StartAngstrom, EndAngstrom, StepAngstrom float64
}

// FluxOptions selects the integration geometry. The zero value uses the
// six-point disk-integrated quadrature. UseDiskPosition selects a direction
// cosine Mu in [0, 1]. ExtendedQuadrature selects the 26-point disk integral.
type FluxOptions struct {
	UseDiskPosition    bool
	Mu                 float64
	ExtendedQuadrature bool
}

// ContinuumSpectrum contains unscaled emergent values per unit frequency
// in cgs (specific intensity for a selected disk position).
type ContinuumSpectrum struct {
	WavelengthsAngstrom []float64
	Flux                []float64
}

// CalculateContinuum computes one interval with PFANT's standard continuum
// sources enabled: calculated continuum opacity and MARCS scattering.
func CalculateContinuum(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable, interval Interval, options FluxOptions) (ContinuumSpectrum, error) {
	result, err := calculateSpectrum(model, opacity, ionization, interval, SpectrumOptions{Flux: options}, nil)
	return ContinuumSpectrum{WavelengthsAngstrom: result.WavelengthsAngstrom, Flux: result.Continuum}, err
}

// Spectrum contains the continuum and emergent spectrum for one interval.
// Flux and Continuum are unscaled cgs values per unit frequency, or specific
// intensity at a selected disk position. Normalized is Flux / Continuum.
type Spectrum struct {
	WavelengthsAngstrom []float64
	Flux                []float64
	Continuum           []float64
	Normalized          []float64
}

// ContinuumOptions selects PFANT's continuum opacity sources. The zero
// value uses calculated opacity and MARCS scattering, as PFANT does by default.
type ContinuumOptions struct {
	IncludeMARCSAbsorption   bool
	DisableMARCSScattering   bool
	DisableCalculatedOpacity bool
}

// UsesMARCS reports whether synthesis needs the MARCS opacity tables.
func (options ContinuumOptions) UsesMARCS() bool {
	return options.IncludeMARCSAbsorption || !options.DisableMARCSScattering
}

// SpectrumOptions selects the flux geometry and optional absorption sources.
// Hydrogen is one supplied profile. HydrogenProfiles adds profiles in caller
// order after Hydrogen. Atomic and Molecular accept catalog lines.
// When both use chemical equilibrium, pass the same table and abundance offset
// to share the solve. One source may omit the table and use the other's.
type SpectrumOptions struct {
	Flux             FluxOptions
	Continuum        ContinuumOptions
	Hydrogen         *hydrogen.OpticalDepthProfile
	HydrogenProfiles []hydrogen.OpticalDepthProfile
	Atomic           *AtomicOptions
	Molecular        *MolecularOptions
}

// CalculateSpectrum synthesizes one interval with the selected continuum
// and line sources. All inputs are read-only.
func CalculateSpectrum(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	interval Interval, options SpectrumOptions,
) (Spectrum, error) {
	result, err := calculateSpectrum(model, opacity, ionization, interval, options, nil)
	if err == nil {
		fillContinuumOnly(&result)
	}
	return result, err
}

func fillContinuumOnly(result *Spectrum) {
	if result.Flux != nil {
		return
	}
	result.Flux = append([]float64(nil), result.Continuum...)
	result.Normalized = make([]float64, len(result.Flux))
	for i := range result.Normalized {
		result.Normalized[i] = 1
	}
}

// The observer borrows the per-sample vectors until the next sample.
type spectrumSample struct {
	wavelength, massFactor                         float64
	calculated, marcs, opacity, source             []float64
	hydrogenDepth, atomicOpacity, molecularOpacity []float64
	useHydrogen                                    bool
	continuum, flux, normalized                    float64
}

func calculateSpectrum(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	interval Interval, options SpectrumOptions, observe func(spectrumSample) error,
) (Spectrum, error) {
	if !validSynthesisInterval(interval) {
		return Spectrum{}, fmt.Errorf("invalid continuum interval: %+v", interval)
	}
	prepared, err := prepareSpectrum(model, opacity, ionization, options)
	if err != nil {
		return Spectrum{}, err
	}
	return prepared.calculateBlock(interval.StartAngstrom, interval.EndAngstrom+interval.StepAngstrom,
		interval.StepAngstrom, true, options, observe)
}

// spectrumPreparation holds quantities shared by all blocks of one spectrum.
type spectrumPreparation struct {
	model        atmosphere.Model
	opacity      atmosphere.Opacity
	populations  []equilibrium.HydrogenPopulation
	massFactor   float64
	column       []float64
	surfaceTheta float64
	dissociation func() (equilibrium.DissociationResult, error)
}

func prepareSpectrum(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	options SpectrumOptions,
) (spectrumPreparation, error) {
	n := len(model.Layers)
	if n < 4 {
		return spectrumPreparation{}, fmt.Errorf("synthesis requires at least four atmospheric layers")
	}
	if options.Continuum.DisableCalculatedOpacity && !options.Continuum.UsesMARCS() {
		return spectrumPreparation{}, fmt.Errorf("synthesis requires at least one continuum opacity source")
	}
	populations, err := equilibrium.SynthesisPopulations(model, ionization)
	if err != nil {
		return spectrumPreparation{}, err
	}
	var massFactor float64
	if options.Continuum.UsesMARCS() {
		waves := len(opacity.WavelengthsAngstrom)
		if waves < 2 {
			return spectrumPreparation{}, fmt.Errorf("MARCS opacity requires at least two wavelengths")
		}
		if options.Continuum.IncludeMARCSAbsorption && len(opacity.Absorption) != n*waves {
			return spectrumPreparation{}, fmt.Errorf("invalid MARCS absorption dimensions")
		}
		if !options.Continuum.DisableMARCSScattering && len(opacity.Scattering) != n*waves {
			return spectrumPreparation{}, fmt.Errorf("invalid MARCS scattering dimensions")
		}
		massFactor = marcsMassFactor(opacity.Abundances)
		if opacity.Abundances[0] == 0 || !finite(massFactor) || massFactor <= 0 {
			return spectrumPreparation{}, fmt.Errorf("invalid MARCS opacity mass factor")
		}
	}
	column := make([]float64, n)
	for i, layer := range model.Layers {
		column[i] = layer.HydrogenColumn
	}
	first, second := model.Layers[0], model.Layers[1]
	surfaceTheta := first.Theta - first.GasPressure*(first.Theta-second.Theta)/(first.GasPressure-second.GasPressure)
	if !finite(surfaceTheta) || surfaceTheta <= 0 {
		return spectrumPreparation{}, fmt.Errorf("invalid extrapolated surface temperature")
	}
	pressures, err := intervalDissociation(model, options.Atomic, options.Molecular)
	if err != nil {
		return spectrumPreparation{}, err
	}
	return spectrumPreparation{
		model: model, opacity: opacity, populations: populations, massFactor: massFactor,
		column: column, surfaceTheta: surfaceTheta, dissociation: pressures,
	}, nil
}

func validSynthesisInterval(interval Interval) bool {
	start, end, step := interval.StartAngstrom, interval.EndAngstrom, interval.StepAngstrom
	guard := end + step
	return start > 0 && end >= start && step > 0 && finite(guard) && guard > end
}

// calculateBlock takes PFANT's actual calculation endpoints. Only the final
// block extends beyond the requested upper wavelength and drops that sample.
func (prepared spectrumPreparation) calculateBlock(start, guard, step float64, final bool, options SpectrumOptions,
	observe func(spectrumSample) error,
) (Spectrum, error) {
	points := math.Trunc((guard-start)/step + float64(float32(1.0005)))
	if !finite(points) || points < 2 || points > 100000 {
		return Spectrum{}, fmt.Errorf("invalid synthesis block [%g, %g] with step %g", start, guard, step)
	}
	model, opacity, populations := prepared.model, prepared.opacity, prepared.populations
	n, samples := len(model.Layers), int(points)
	var left, right []float64
	if !options.Continuum.DisableCalculatedOpacity {
		var err error
		left, err = continuum.SynthesisOpacity(model, populations, start)
		if err != nil {
			return Spectrum{}, err
		}
		right, err = continuum.SynthesisOpacity(model, populations, guard)
		if err != nil {
			return Spectrum{}, err
		}
	}
	massFactor, column := prepared.massFactor, prepared.column

	wavelengths := make([]float64, samples)
	for i := range wavelengths {
		wavelengths[i] = start + float64(step*float64(i))
	}
	marcs, err := resampleMARCSOpacity(opacity, options.Continuum, n, wavelengths)
	if err != nil {
		return Spectrum{}, err
	}

	sourceLeft, sourceRight := make([]float64, n+1), make([]float64, n+1)
	sourceLeft[0], sourceRight[0] = planck(start, prepared.surfaceTheta), planck(guard, prepared.surfaceTheta)
	for i, layer := range model.Layers {
		sourceLeft[i+1], sourceRight[i+1] = planck(start, layer.Theta), planck(guard, layer.Theta)
	}

	// PFANT uses offsets from a multiple of 100 Å for the endpoint opacity
	// interpolation. At the end of the range, the last sample is a guard
	// point. Earlier blocks retain their shared boundary in the block output.
	base := math.Floor(start/100) * 100
	origin := start - base
	last := origin + float64(step*float64(samples-1))
	if last <= origin {
		return Spectrum{}, fmt.Errorf("continuum step cannot resolve wavelength offsets")
	}
	outputSamples := samples
	if final {
		outputSamples--
	}
	result := Spectrum{
		WavelengthsAngstrom: wavelengths[:outputSamples:outputSamples],
		Continuum:           make([]float64, outputSamples),
	}
	atomicLines, err := prepareAtomicLines(model, populations, start, guard, step, options.Atomic, prepared.dissociation)
	if err != nil {
		return Spectrum{}, err
	}
	molecularLines, err := prepareMolecularLines(model, start, guard, step, options.Molecular, prepared.dissociation)
	if err != nil {
		return Spectrum{}, err
	}
	var atomicOpacity, molecularOpacity, lineOpacity []float64
	if len(atomicLines) != 0 || len(molecularLines) != 0 {
		atomicOpacity, molecularOpacity, lineOpacity = make([]float64, n), make([]float64, n), make([]float64, n)
	}
	profiles := hydrogenProfiles(options)
	withLines := len(profiles) > 0 || options.Atomic != nil || options.Molecular != nil
	if withLines {
		result.Flux = make([]float64, outputSamples)
		result.Normalized = make([]float64, outputSamples)
	}
	var lineDepth []float64
	var lineStart, lineEnd int
	if len(profiles) > 0 {
		offsets := make([]float64, samples)
		for i := range offsets {
			offsets[i] = origin + float64(step*float64(i))
		}
		lineDepth, lineStart, lineEnd, err = resampleHydrogenProfiles(profiles, n, base, offsets)
		if err != nil {
			return Spectrum{}, err
		}
	}
	source, depth := make([]float64, n+1), make([]float64, n+1)
	calculated, scaledMARCS, total := make([]float64, n), make([]float64, n), make([]float64, n)
	for sample, wavelength := range wavelengths {
		offset := origin + float64(step*float64(sample))
		fraction := (offset - origin) / (last - origin)
		for layer := range n {
			if left != nil {
				value := left[layer]
				switch sample {
				case samples - 1:
					value = right[layer]
				case 0:
				default:
					value += float64((right[layer] - value) * fraction)
				}
				calculated[layer] = value
			}
			if marcs != nil {
				scaledMARCS[layer] = marcs[layer*samples+sample] * massFactor
			}
			total[layer] = calculated[layer] + scaledMARCS[layer]
		}
		for i, low := range sourceLeft {
			source[i] = float64((sourceRight[i]-low)*float64(float32(sample)))/float64(float32(samples-1)) + low
		}
		value, err := numerics.SynthesisFlux(depth, column, total, source, nil, numerics.SynthesisFluxOptions(options.Flux))
		if err != nil {
			return Spectrum{}, fmt.Errorf("continuum at %g Å: %w", wavelength, err)
		}
		lineFlux := value
		var normalized float64
		var sampleLineDepth []float64
		useHydrogen := sample >= lineStart && sample < lineEnd
		if len(profiles) > 0 {
			sampleLineDepth = lineDepth[sample*n : (sample+1)*n]
		}
		opacityWithLines := total
		useAtomic := advanceAtomicOpacity(atomicOpacity, atomicLines, step)
		useMolecular := advanceMolecularOpacity(molecularOpacity, molecularLines, step)
		if useAtomic || useMolecular {
			for i, value := range total {
				lineOpacity[i] = (atomicOpacity[i] + molecularOpacity[i]) + value
			}
			opacityWithLines = lineOpacity
		}
		if useAtomic || useMolecular || useHydrogen {
			var hydrogenContribution []float64
			if useHydrogen {
				hydrogenContribution = sampleLineDepth
			}
			lineFlux, err = numerics.SynthesisFlux(depth, column, opacityWithLines, source, hydrogenContribution, numerics.SynthesisFluxOptions(options.Flux))
			if err != nil {
				return Spectrum{}, fmt.Errorf("line flux at %g Å: %w", wavelength, err)
			}
		}
		if withLines {
			// PFANT normalizes after scaling both columns for its output format.
			const outputScale = 1e5
			normalized = (lineFlux * outputScale) / (value * outputScale)
			if !finite(normalized) {
				return Spectrum{}, fmt.Errorf("cannot normalize line flux at %g Å", wavelength)
			}
		}
		if sample < len(result.Continuum) {
			result.Continuum[sample] = value
			if withLines {
				result.Flux[sample], result.Normalized[sample] = lineFlux, normalized
			}
		}
		if observe != nil {
			err := observe(spectrumSample{
				wavelength: wavelength, massFactor: massFactor, calculated: calculated, marcs: scaledMARCS,
				opacity: total, source: source, hydrogenDepth: sampleLineDepth, atomicOpacity: atomicOpacity, molecularOpacity: molecularOpacity, useHydrogen: useHydrogen,
				continuum: value, flux: lineFlux, normalized: normalized,
			})
			if err != nil {
				return Spectrum{}, err
			}
		}
	}
	return result, nil
}

// intervalDissociation shares the equilibrium solve across atomic and
// molecular absorption. Intervals without selected lines never invoke it.
func intervalDissociation(model atmosphere.Model, atoms *AtomicOptions, molecules *MolecularOptions) (func() (equilibrium.DissociationResult, error), error) {
	var table *equilibrium.DissociationTable
	var abundance float64
	if atoms != nil {
		table, abundance = atoms.Dissociation, atoms.AbundanceOffsetDex
	}
	if molecules != nil && molecules.Dissociation != nil {
		if table != nil && (table != molecules.Dissociation || abundance != molecules.AbundanceOffsetDex) {
			return nil, fmt.Errorf("atomic and molecular lines must use the same dissociation inputs")
		}
		table, abundance = molecules.Dissociation, molecules.AbundanceOffsetDex
	}
	return sync.OnceValues(func() (equilibrium.DissociationResult, error) {
		if table == nil {
			return equilibrium.DissociationResult{}, fmt.Errorf("selected lines require a molecular-equilibrium table")
		}
		return equilibrium.SolveDissociation(model, *table, abundance)
	}), nil
}

func planck(wavelength, theta float64) float64 {
	const (
		h = float64(float32(6.6252e-27))
		c = float64(float32(2.997929e10))
		k = float64(float32(1.38046e-16))
	)
	frequency := (c * 1e8) / wavelength
	photonEnergy := h * frequency
	ratio := frequency / c
	scale := (2 * photonEnergy) * (ratio * ratio)
	temperature := 5040 / theta
	exponent := math.Exp(-photonEnergy / (k * temperature))
	return scale * (exponent / (1 - exponent))
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func resampleMARCSOpacity(opacity atmosphere.Opacity, options ContinuumOptions, layers int, wavelengths []float64) ([]float64, error) {
	if !options.UsesMARCS() {
		return nil, nil
	}
	name, primary := "scattering", opacity.Scattering
	if options.IncludeMARCSAbsorption {
		name, primary = "absorption", opacity.Absorption
	}
	samples, waves := len(wavelengths), len(opacity.WavelengthsAngstrom)
	result := make([]float64, layers*samples)
	var scattering []float64
	if options.IncludeMARCSAbsorption && !options.DisableMARCSScattering {
		scattering = make([]float64, samples)
	}
	for layer := range layers {
		out := result[layer*samples : (layer+1)*samples]
		start, end := layer*waves, (layer+1)*waves
		if err := numerics.ResampleLinear(out, opacity.WavelengthsAngstrom, primary[start:end], wavelengths); err != nil {
			return nil, fmt.Errorf("resample MARCS %s at layer %d: %w", name, layer, err)
		}
		if scattering != nil {
			if err := numerics.ResampleLinear(scattering, opacity.WavelengthsAngstrom, opacity.Scattering[start:end], wavelengths); err != nil {
				return nil, fmt.Errorf("resample MARCS scattering at layer %d: %w", layer, err)
			}
			// PFANT sums the two MARCS terms before applying the mass factor.
			for i, value := range scattering {
				out[i] += value
			}
		}
	}
	return result, nil
}

func marcsMassFactor(abundances [92]float64) float64 {
	// PFANT stores the atomic weights in atomic-number order, rounded as
	// default-real literals before promoting them to double precision.
	weights := [92]float32{
		1.0079, 4.0026, 6.941, 9.0122, 10.811, 12.0107,
		14.0067, 15.9994, 18.9984, 20.1797, 22.9897, 24.305, 26.9815, 28.0855, 30.9738,
		32.065, 35.453, 39.948, 39.0983, 40.078, 44.9559, 47.867, 50.9415, 51.9961, 54.938,
		55.845, 58.9332, 58.6934, 63.546, 65.39, 69.723, 72.64, 74.9216, 78.96, 79.904,
		83.8, 85.4678, 87.62, 88.9059, 91.224, 92.9064, 95.94, 98., 101.07, 102.9055, 106.42,
		107.8682, 112.411, 114.818, 118.71, 121.76, 127.6, 126.9045, 131.293, 132.9055,
		137.327, 138.9055, 140.116, 140.9077, 144.24, 145., 150.36, 151.964, 157.25,
		158.9253, 162.5, 164.9303, 167.259, 168.9342, 173.04, 174.967, 178.49, 180.9479,
		183.84, 186.207, 190.23, 192.217, 195.078, 196.9665, 200.59, 204.3833, 207.2,
		208.9804, 209., 210., 222., 223., 226., 227., 232.0381, 231.0359, 238.0289,
	}
	hydrogen := math.Pow(10, abundances[0])
	sum := 0.0
	for i, weight := range weights {
		mass := float64(weight) * (math.Pow(10, abundances[i]) / hydrogen)
		sum += float64(mass)
	}
	return sum * float64(float32(1.6606e-24))
}

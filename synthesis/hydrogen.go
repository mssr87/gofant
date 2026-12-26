// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's calc_tauhi and selekfh.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90

package synthesis

import (
	"fmt"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/internal/numerics"
)

// HydrogenSpectrum is a spectrum with a hydrogen line contribution.
type HydrogenSpectrum = Spectrum

// CalculateHydrogenSpectrum computes a single interval with a supplied
// hydrogen profile and PFANT's standard continuum. The profile must belong
// to the supplied atmosphere. Its first wavelength is the reflection point
// used by PFANT. The caller selects the profile explicitly.
func CalculateHydrogenSpectrum(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	interval Interval, options FluxOptions, profile hydrogen.OpticalDepthProfile,
) (HydrogenSpectrum, error) {
	return CalculateSpectrum(model, opacity, ionization, interval, SpectrumOptions{Flux: options, Hydrogen: &profile})
}

func hydrogenProfiles(options SpectrumOptions) []hydrogen.OpticalDepthProfile {
	if options.Hydrogen == nil {
		return options.HydrogenProfiles
	}
	return append([]hydrogen.OpticalDepthProfile{*options.Hydrogen}, options.HydrogenProfiles...)
}

// PFANT sums every selected line's depth in catalog order, then uses the
// earliest start and latest end across the lines to choose its integrator.
func resampleHydrogenProfiles(profiles []hydrogen.OpticalDepthProfile, layers int, base float64, offsets []float64) ([]float64, int, int, error) {
	var total []float64
	start, end := len(offsets)+1, 0
	for i, profile := range profiles {
		depth, first, last, err := resampleHydrogen(profile, layers, base, offsets)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("hydrogen profile %d: %w", i+1, err)
		}
		start, end = min(start, first), max(end, last)
		if total == nil {
			total = depth
			continue
		}
		for j, value := range depth {
			total[j] += value
		}
	}
	return total, start, end, nil
}

func resampleHydrogen(profile hydrogen.OpticalDepthProfile, layers int, base float64, offsets []float64) ([]float64, int, int, error) {
	waves := len(profile.WavelengthsAngstrom)
	if profile.Layers != layers || waves == 0 || len(profile.Depth)%layers != 0 || len(profile.Depth)/layers != waves {
		return nil, 0, 0, fmt.Errorf("invalid hydrogen profile dimensions for %d atmosphere layers", layers)
	}

	// Hydro2 supplies one side of the line. PFANT reflects it around the
	// first tabulated wavelength before interpolating in offset coordinates.
	fullWaves := make([]float64, 2*waves-1)
	center := profile.WavelengthsAngstrom[0]
	if center <= 0 {
		return nil, 0, 0, fmt.Errorf("invalid first hydrogen wavelength: %g", center)
	}
	for j, wave := range profile.WavelengthsAngstrom {
		delta := wave - center
		fullWaves[waves-1-j] = (wave - float64(2*delta)) - base
		fullWaves[waves-1+j] = wave - base
	}

	fullDepth := make([]float64, len(fullWaves))
	resampled := make([]float64, len(offsets))
	depth := make([]float64, layers*len(offsets))
	var start, end int
	for layer := range layers {
		for j, value := range profile.Depth[layer*waves : (layer+1)*waves] {
			fullDepth[waves-1-j], fullDepth[waves-1+j] = value, value
		}
		var err error
		start, end, err = numerics.ResampleHydrogenDepth(resampled, fullWaves, fullDepth, offsets)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("resample hydrogen depth at layer %d: %w", layer, err)
		}
		for sample, value := range resampled {
			depth[sample*layers+layer] = value
		}
	}
	// PFANT keeps the bounds found on the final (deepest) layer.
	return depth, start, end, nil
}

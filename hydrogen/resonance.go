// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's ft2_hydro2 and the resonance branch of raiehu (conv4).
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90

package hydrogen

import (
	"fmt"
	"math"
	"sort"

	"github.com/mssr87/gofant/internal/numerics"
)

const resonanceSamples = 211

type resonanceKernel struct {
	grid  [resonanceSamples]float64
	ends  [6]int
	steps [6]float32
	voigt voigtTable
}

func newResonanceKernel() resonanceKernel {
	kernel := resonanceKernel{
		ends:  [6]int{11, 21, 23, 171, 191, resonanceSamples},
		steps: [6]float32{0.001, 0.01, 0.045, 0.1, 0.25, 0.5},
		voigt: newVoigtTable(),
	}
	first := 1
	for section, end := range kernel.ends {
		for i := first; i < end; i++ {
			kernel.grid[i] = kernel.grid[i-1] + float64(kernel.steps[section])
		}
		first = end
	}
	return kernel
}

// convolveResonance combines the normalized Stark coefficients of one layer
// with PFANT's thermal Doppler and resonance profile. Offsets and width are
// in ångströms. Output and input slices must not overlap.
func (kernel *resonanceKernel) convolveResonance(dst, offsets, stark []float64, damping, width float64) error {
	if len(offsets) < 3 || len(stark) != len(offsets) || len(dst) != len(offsets) {
		return fmt.Errorf("resonance convolution requires equal slice lengths of at least three")
	}
	if !finite(width) || width <= 0 || !finite(damping) || damping < 0 {
		return fmt.Errorf("invalid resonance damping or Doppler width")
	}
	for i, offset := range offsets {
		if !finite(offset) || offset < 0 || (i > 0 && offset <= offsets[i-1]) || !finite(stark[i]) {
			return fmt.Errorf("invalid Stark profile sample %d", i)
		}
	}

	grid := kernel.grid[:]
	var normalized [resonanceSamples]float64
	if err := resonanceInterpolate(normalized[:], offsets, stark, grid); err != nil {
		return fmt.Errorf("resample Stark profile: %w", err)
	}
	lo := sort.SearchFloat64s(grid, width/2) - 1
	hi := sort.SearchFloat64s(grid, 2*width)
	if lo < 0 || hi >= len(grid) || hi <= lo {
		return fmt.Errorf("Doppler width %g outside resonance quadrature grid", width)
	}

	// Refine the Doppler grid between the last point before width/2 and the
	// first point at or above 2*width. The final point covers the far wing.
	var refined [4*resonanceSamples + 2]float64
	scale := 2 / width
	for i := 0; i <= lo; i++ {
		refined[i] = grid[i] * scale
	}
	subdivisions := 4 * (hi - lo)
	step := (grid[hi] - grid[lo]) / float64(subdivisions) * scale
	for i := 1; i <= subdivisions; i++ {
		refined[lo+i] = refined[lo] + float64(step*float64(i))
	}
	count := lo + subdivisions + 1
	for _, offset := range grid[hi+1:] {
		refined[count] = scale * offset
		count++
	}
	refined[count] = refined[count-1] + float64(5*scale)

	var phi [len(refined)]float64
	for i, v := range refined[:count+1] {
		phi[i] = kernel.voigt.profile(damping, v, width)
	}
	x, y := refined[:count+1], phi[:count+1]
	lower, upper := resonanceBounds(x)

	for i, offset := range offsets {
		center := offset / width
		integrate := func(direction float64) (float64, error) {
			inverseWidth := direction / width
			// The absolute query reaches its maximum at one of the grid
			// endpoints. Check even the samples convergence may skip.
			farthest := max(center, math.Abs(center-float64(inverseWidth*grid[len(grid)-1])))
			if !finite(farthest) || farthest > upper {
				return 0, fmt.Errorf("interpolation target %g outside [%g, %g]", farthest, lower, upper)
			}
			cursor := 0
			sample := func(j int) float64 {
				at := math.Abs(center - float64(inverseWidth*grid[j]))
				return resonanceSample(x, y, at, &cursor)
			}

			result, previous := 0.0, 1.0
			sum := normalized[0] * sample(0)
			start := 1
			for section, end := range kernel.ends {
				for j := start; j < end-2; j += 2 {
					odd := float64(float64(4*normalized[j]) * sample(j))
					even := float64(float64(2*normalized[j+1]) * sample(j+1))
					sum = sum + odd + even
				}
				odd := float64(float64(4*normalized[end-2]) * sample(end-2))
				last := float64(normalized[end-1] * sample(end-1))
				sum = sum + odd + last
				result += float64(sum*float64(kernel.steps[section])) / 3
				if math.Abs(1-result/previous) < float64(float32(1e-6)) {
					break
				}
				sum, previous, start = last, result, end
			}
			return result, nil
		}

		positive, err := integrate(1)
		if err != nil {
			return fmt.Errorf("convolve wavelength offset %g: %w", offset, err)
		}
		negative := positive
		if offset != 0 {
			negative, err = integrate(-1)
			if err != nil {
				return fmt.Errorf("convolve wavelength offset %g: %w", offset, err)
			}
		}
		dst[i] = positive + negative
		if !finite(dst[i]) {
			return fmt.Errorf("non-finite convolved profile at wavelength offset %g", offset)
		}
	}
	return nil
}

// resonanceInterpolate implements ft2_hydro2 for the increasing grids used
// by raiehu. The extrapolation allowance is one tenth of the local end step.
func resonanceInterpolate(dst, x, y, targets []float64) error {
	lower, upper := resonanceBounds(x)
	index := 0
	for i, at := range targets {
		if !finite(at) || at < lower || at > upper {
			return fmt.Errorf("interpolation target %g outside [%g, %g]", at, lower, upper)
		}
		dst[i] = resonanceSample(x, y, at, &index)
	}
	return nil
}

func resonanceBounds(x []float64) (lower, upper float64) {
	last := len(x) - 1
	return x[0] - (x[1]-x[0])/10, x[last] + (x[last]-x[last-1])/10
}

func resonanceSample(x, y []float64, at float64, cursor *int) float64 {
	// Retain the first index at or above the target as the queries turn.
	index := *cursor
	for index > 0 && x[index-1] >= at {
		index--
	}
	for index < len(x) && x[index] < at {
		index++
	}
	*cursor = index
	return numerics.QuadraticSampleAt(x, y, at, index)
}

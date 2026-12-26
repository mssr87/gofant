// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's cafconvh and volut.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/nulbad.f90#L327-L440

package numerics

import (
	"fmt"
	"math"
	"sync"
)

// GaussianKernel samples the PFANT instrumental Gaussian at spacing step,
// using the full width at half maximum fwhm in the same units. The weights
// are ordered from negative to positive offset and normalized to sum to one
// up to rounding. A zero width gives the identity kernel.
func GaussianKernel(fwhm, step float64) ([]float64, error) {
	if !finiteFloat(fwhm) || fwhm < 0 || !finiteFloat(step) || step <= 0 {
		return nil, fmt.Errorf("Gaussian kernel requires a finite nonnegative FWHM and a finite positive step")
	}

	// PFANT's default-real constants are rounded to binary32 before promotion.
	sigma := fwhm / float64(float32(2.35482))
	halfWidth := float64(float32(math.Sqrt2)) * sigma
	extent := 3 * halfWidth

	// PFANT searches through offset 750 for the first point strictly outside
	// the support. That point is excluded, so 749 is the largest valid radius.
	const maxRadius = 749
	radius := 0
	for step*float64(radius+1) <= extent {
		if radius == maxRadius {
			return nil, fmt.Errorf("Gaussian kernel exceeds %d taps; increase the sample step", 2*maxRadius+1)
		}
		radius++
	}
	if radius == 0 {
		return []float64{1}, nil
	}

	weights := make([]float64, 2*radius+1)
	scale := math.Sqrt(float64(float32(math.Pi))) * halfWidth
	sum := 0.0
	for i := range weights {
		offset := (step * float64(i-radius)) / halfWidth
		weights[i] = math.Exp(-(offset * offset)) / scale
		sum += weights[i]
	}
	if !finiteFloat(sum) || sum <= 0 {
		return nil, fmt.Errorf("Gaussian kernel normalization is not representable")
	}
	for i := range weights {
		weights[i] /= sum
	}
	return weights, nil
}

// ConvolveCenteredValid applies the supplied odd-length kernel left to right
// at every position with full support. dst must have length
// len(samples)-len(kernel)+1 and must not overlap either input. Its first
// value is centered on samples[len(kernel)/2]. Workers limits concurrent
// output ranges. Zero or one selects serial execution.
func ConvolveCenteredValid(dst, samples, kernel []float64, workers int) error {
	if workers < 0 {
		return fmt.Errorf("convolution worker limit must be nonnegative")
	}
	if len(kernel)%2 != 1 || len(kernel) > len(samples) || len(dst) != len(samples)-len(kernel)+1 {
		return fmt.Errorf("convolution requires an odd kernel that fits the input and a matching output length")
	}
	for i, sample := range samples {
		if !finiteFloat(sample) {
			return fmt.Errorf("non-finite convolution sample at index %d", i)
		}
	}
	for i, weight := range kernel {
		if !finiteFloat(weight) {
			return fmt.Errorf("non-finite convolution weight at index %d", i)
		}
	}

	// Avoid scheduling goroutines for narrow spectra or kernels.
	const minProductsPerWorker = 1 << 18
	minOutputs := max(1, minProductsPerWorker/len(kernel))
	workers = min(max(1, workers), max(1, len(dst)/minOutputs))
	if workers == 1 {
		convolveCentered(dst, samples, kernel)
		return nil
	}
	var group sync.WaitGroup
	chunk := len(dst) / workers
	for i := range workers - 1 {
		start := i * chunk
		end := start + chunk
		group.Go(func() {
			convolveCentered(dst[start:end], samples[start:end+len(kernel)-1], kernel)
		})
	}
	start := (workers - 1) * chunk
	convolveCentered(dst[start:], samples[start:], kernel)
	group.Wait()
	return nil
}

func convolveCentered(dst, samples, kernel []float64) {
	for i := range dst {
		sum := 0.0
		window := samples[i : i+len(kernel)]
		for j, weight := range kernel {
			sum += float64(window[j] * weight)
		}
		dst[i] = sum
	}
}

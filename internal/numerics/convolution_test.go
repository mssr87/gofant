// SPDX-License-Identifier: GPL-3.0-or-later

package numerics

import (
	"math"
	"slices"
	"testing"
)

func TestGaussianKernelLimits(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fwhm, step float64
		taps       int
	}{
		{"zero_width", 0, .02, 1},
		{"largest_supported", 1, .002405, 1499},
		{"requires_more_taps", 1, .0024, 0},
		{"negative_width", -1, .02, 0},
		{"non_finite_width", math.NaN(), .02, 0},
		{"zero_step", 1, 0, 0},
		{"non_finite_step", 1, math.Inf(1), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kernel, err := GaussianKernel(tc.fwhm, tc.step)
			if tc.taps == 0 {
				if err == nil {
					t.Fatal("expected invalid kernel to be rejected")
				}
				return
			}
			if err != nil || len(kernel) != tc.taps {
				t.Fatalf("got %d taps and error %v, want %d taps", len(kernel), err, tc.taps)
			}
			if tc.taps == 1 && !slices.Equal(kernel, []float64{1}) {
				t.Fatalf("zero-width kernel = %v, want [1]", kernel)
			}
		})
	}
}

func TestConvolveCenteredValidRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name            string
		samples, kernel []float64
		size            int
	}{
		{"empty_kernel", []float64{1, 2, 3}, nil, 4},
		{"even_kernel", []float64{1, 2, 3}, []float64{.5, .5}, 2},
		{"short_input", []float64{1, 2}, []float64{.25, .5, .25}, 0},
		{"wrong_output_size", []float64{1, 2, 3}, []float64{1}, 2},
		{"non_finite_input", []float64{1, math.NaN()}, []float64{1}, 2},
		{"non_finite_weight", []float64{1, 2}, []float64{math.Inf(1)}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ConvolveCenteredValid(make([]float64, tc.size), tc.samples, tc.kernel, 1); err == nil {
				t.Fatal("expected invalid convolution to be rejected")
			}
		})
	}
}

func TestResampleQuadraticRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name       string
		x, targets []float64
	}{
		{"too_few_knots", []float64{1, 2}, []float64{1.5}},
		{"repeated_knot", []float64{1, 1, 3}, []float64{2}},
		{"below_grid", []float64{1, 2, 3}, []float64{.5}},
		{"past_grid", []float64{1, 2, 3}, []float64{3.5}},
		{"unsorted_targets", []float64{1, 2, 3}, []float64{2.5, 1.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ResampleQuadratic(make([]float64, len(tc.targets)), tc.x, make([]float64, len(tc.x)), tc.targets); err == nil {
				t.Fatal("expected invalid resampling to be rejected")
			}
		})
	}
}

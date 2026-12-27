// SPDX-License-Identifier: GPL-3.0-or-later

package spectrum

import (
	"math"
	"slices"
	"testing"
)

func TestProcessResamplesBeforeTrimming(t *testing.T) {
	input := Uniform{StartAngstrom: 4000, StepAngstrom: .1, Values: make([]float64, 12)}
	for i := range input.Values {
		input.Values[i] = 2
	}
	result, err := Process(input, Options{StepAngstrom: .2, FWHMAngstrom: .3})
	if err != nil {
		t.Fatal(err)
	}
	// Six resampled points and two trimmed samples at each end.
	if !slices.Equal(result.WavelengthsAngstrom, []float64{4000.4, 4000.6}) {
		t.Fatalf("wavelengths = %v, want [4000.4 4000.6]", result.WavelengthsAngstrom)
	}
	for _, value := range result.Values {
		if math.Abs(value-2) > 1e-15 {
			t.Errorf("broadened constant = %.17g, want 2", value)
		}
	}
	if input.Values[0] != 2 || len(input.Values) != 12 {
		t.Fatal("input samples changed")
	}
}

func TestProcessPreservesGridWithinPFANTStepTolerance(t *testing.T) {
	input := Uniform{StartAngstrom: 4000, StepAngstrom: .1, Values: []float64{1, 2, 3}}
	result, err := Process(input, Options{StepAngstrom: .1 + 5e-11})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.Values, input.Values) || !slices.Equal(result.WavelengthsAngstrom, []float64{4000, 4000.1, 4000.2}) {
		t.Fatalf("unexpected identity result: %+v", result)
	}
	result.Values[0] = 5
	if input.Values[0] != 1 {
		t.Fatal("output aliases the input")
	}
}

func TestProcessRejectsUnsupportedGrid(t *testing.T) {
	input := Uniform{StartAngstrom: 4000, StepAngstrom: .1, Values: []float64{1, 2, 3, 4}}
	for _, tc := range []struct {
		name string
		opts Options
	}{
		{"resampling_beyond_last_wavelength", Options{StepAngstrom: .05}},
		{"resampling_to_empty_spectrum", Options{StepAngstrom: 10}},
		{"kernel_longer_than_spectrum", Options{FWHMAngstrom: .5}},
		{"invalid_step", Options{StepAngstrom: -1}},
		{"conflicting_flux_scales", Options{ConvertFNuToFLambda: true, ConvertScaledFNuToFLambda: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Process(input, tc.opts); err == nil {
				t.Fatal("expected processing to fail")
			}
		})
	}
}

func TestProcessParallelMatchesSerial(t *testing.T) {
	input := Uniform{StartAngstrom: 4500, StepAngstrom: .02, Values: make([]float64, 8192)}
	for i := range input.Values {
		input.Values[i] = math.Sin(float64(i) * .285)
	}
	options := Options{FWHMAngstrom: 2}
	serial, err := Process(input, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Workers = 4
	parallel, err := Process(input, options)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(serial.WavelengthsAngstrom, parallel.WavelengthsAngstrom) {
		t.Fatal("worker count changed the wavelength grid")
	}
	for i, value := range serial.Values {
		if math.Float64bits(value) != math.Float64bits(parallel.Values[i]) {
			t.Fatalf("worker count changed sample %d", i)
		}
	}
}

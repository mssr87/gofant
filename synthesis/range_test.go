// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/synthesis"
)

func TestCalculateSpectrumRangeJoinsIntervals(t *testing.T) {
	model, opacity, ionization := testAtmosphere()
	for i := range model.Layers {
		model.Layers[i].Theta = 1.2 - .1*float64(i)
	}
	h := &hydrogen.OpticalDepthProfile{
		WavelengthsAngstrom: []float64{6554, 6556, 6557},
		Layers:              len(model.Layers), Depth: make([]float64, 3*len(model.Layers)),
	}
	for i := range model.Layers {
		h.Depth[3*i], h.Depth[3*i+1] = 5*float64(i+1), 2*float64(i+1)
	}
	opts := synthesis.SpectrumOptions{Flux: synthesis.FluxOptions{UseDiskPosition: true, Mu: 1}, Hydrogen: h}
	span := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6558, StepAngstrom: .5}

	joined, err := synthesis.CalculateSpectrumRange(model, opacity, ionization, span, 3, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(joined.WavelengthsAngstrom) != 17 {
		t.Fatalf("expected 17 unique samples, got %d", len(joined.WavelengthsAngstrom))
	}
	for i, wavelength := range joined.WavelengthsAngstrom {
		if wavelength != 6550+.5*float64(i) {
			t.Fatalf("sample %d wavelength is %g", i, wavelength)
		}
	}
	for _, index := range []int{6, 12} {
		start := joined.WavelengthsAngstrom[index]
		next := synthesis.Interval{StartAngstrom: start, EndAngstrom: start + 1, StepAngstrom: .5}
		block, err := synthesis.CalculateSpectrum(model, opacity, ionization, next, opts)
		if err != nil {
			t.Fatal(err)
		}
		if joined.Flux[index] != block.Flux[0] || joined.Normalized[index] >= 1 {
			t.Errorf("boundary at %g Å must keep the next interval's absorption", start)
		}
	}

	single, err := synthesis.CalculateSpectrum(model, opacity, ionization, span, opts)
	if err != nil {
		t.Fatal(err)
	}
	wide, err := synthesis.CalculateSpectrumRange(model, opacity, ionization, span, 8, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(single.WavelengthsAngstrom, wide.WavelengthsAngstrom) || !slices.Equal(single.Flux, wide.Flux) {
		t.Fatal("an unsplit range must match the single interval")
	}
	wantBlocks, err := synthesis.CalculateSpectrumBlocks(model, opacity, ionization, span, 3, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{0, 2, 8} {
		seen := 0
		err := synthesis.StreamSpectrumBlocks(t.Context(), model, opacity, ionization, span, 3, opts,
			synthesis.BlockOptions{Workers: workers}, func(index, count int, block synthesis.Spectrum) error {
				if index != seen || count != len(wantBlocks) || !reflect.DeepEqual(block, wantBlocks[index]) {
					t.Fatalf("workers %d: unexpected block %d of %d", workers, index, count)
				}
				seen++
				return nil
			})
		if err != nil || seen != len(wantBlocks) {
			t.Fatalf("workers %d: got %d blocks, error %v", workers, seen, err)
		}
	}

	if _, err := synthesis.CalculateSpectrumRange(model, opacity, ionization, span, 2.2, opts); err == nil {
		t.Fatal("expected non-integral interval width to be rejected")
	}
}

func TestStreamSpectrumBlocksStopsDelivery(t *testing.T) {
	model, opacity, ionization := testAtmosphere()
	span := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6558, StepAngstrom: .5}
	wantErr := errors.New("output failed")
	for _, stop := range []error{context.Canceled, wantErr} {
		ctx, cancel := context.WithCancel(t.Context())
		seen := 0
		err := synthesis.StreamSpectrumBlocks(ctx, model, opacity, ionization, span, 2, synthesis.SpectrumOptions{},
			synthesis.BlockOptions{Workers: 2}, func(_ int, _ int, _ synthesis.Spectrum) error {
				seen++
				if stop == context.Canceled {
					cancel()
					return nil
				}
				return stop
			})
		cancel()
		if !errors.Is(err, stop) || seen != 1 {
			t.Fatalf("stop %v: got %d blocks and error %v", stop, seen, err)
		}
	}
}

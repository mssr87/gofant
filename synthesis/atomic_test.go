// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis_test

import (
	"math"
	"slices"
	"testing"

	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/synthesis"
)

func TestCalculateSpectrumOverlappingAtomicLines(t *testing.T) {
	model, opacity, ionization := testAtmosphere()
	for i := range model.Layers {
		model.Layers[i].Theta = 1.2 - .1*float64(i)
	}
	interval := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6554, StepAngstrom: .0625}
	neutral := atomic.Transition{
		Element: "FE", IonizationStage: 1, WavelengthAngstrom: 6552,
		ExcitationEV: 1, LogGF: -1, HydrogenBroadening: 1e-31,
	}
	ion := atomic.Transition{
		Element: "TI", IonizationStage: 2, WavelengthAngstrom: 6552,
		ExcitationEV: .6, LogGF: -1, ElectronBroadening: 1e-8,
	}
	table := atomic.PartitionTable{
		AtomicMass: 56, IonizationEV: [2]float64{7.9, 16.2}, StartTheta: .5, StepTheta: .3,
		LogPartition: [3][]float64{{1, .9, .8, .7}, {1.1, 1, .9, .8}, {.3, .2, .1, 0}},
	}
	options := synthesis.SpectrumOptions{
		Flux: synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
		Atomic: &synthesis.AtomicOptions{
			Partitions:            map[string]atomic.PartitionTable{"FE": table, "TI": table},
			AbundancesPerHydrogen: map[string]float64{"FE": 1e-6, "TI": 1e-6},
			MicroturbulenceKMS:    []float64{1},
		},
	}
	calculate := func(lines ...atomic.Transition) synthesis.Spectrum {
		t.Helper()
		options.Atomic.Transitions = lines
		result, err := synthesis.CalculateSpectrum(model, opacity, ionization, interval, options)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first, second, blend := calculate(neutral), calculate(ion), calculate(neutral, ion)
	center := slices.Index(blend.WavelengthsAngstrom, 6552)
	if center < 0 {
		t.Fatal("line center is missing")
	}
	f1, f2, both := first.Normalized[center], second.Normalized[center], blend.Normalized[center]
	if !(both > 0 && both < 1 && f1 < 1 && f2 < 1 && both != f1 && both != f2) {
		t.Fatalf("expected separate and blended absorption: first %g, second %g, blend %g", f1, f2, both)
	}
	doubled := neutral
	doubled.LogGF += math.Log10(2)
	single, pair := calculate(doubled), calculate(neutral, neutral)
	for i, flux := range pair.Normalized {
		if math.Abs(flux-single.Normalized[i]) > 1e-13 {
			t.Fatalf("sample %d: identical lines did not add, got %g instead of %g", i, flux, single.Normalized[i])
		}
	}
	if !slices.Equal(first.Continuum, second.Continuum) || !slices.Equal(first.Continuum, blend.Continuum) ||
		blend.Normalized[0] != 1 || blend.Normalized[len(blend.Normalized)-1] != 1 {
		t.Fatal("summing atomic lines changed the continuum outside their wings")
	}
	override := 0.0
	options.Atomic.WingRadiusOverrideAngstrom = &override
	narrow := calculate(neutral)
	if narrow.Normalized[center] != first.Normalized[center] || narrow.Normalized[center+1] != 1 || first.Normalized[center+1] == 1 {
		t.Fatal("explicit zero radius did not preserve the center and remove the wings")
	}
	options.Atomic.Transitions = []atomic.Transition{{Element: "O", IonizationStage: 1, WavelengthAngstrom: 6552}}
	if _, err := synthesis.CalculateSpectrum(model, opacity, ionization, interval, options); err == nil {
		t.Fatal("expected an error without the data needed for oxygen")
	}
}

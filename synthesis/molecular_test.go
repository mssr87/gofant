// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis_test

import (
	"slices"
	"testing"

	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/molecular"
	"github.com/mssr87/gofant/synthesis"
)

func TestCalculateSpectrumMolecularAbsorption(t *testing.T) {
	model, opacity, ionization := testAtmosphere()
	for i := range model.Layers {
		model.Layers[i].Theta = 1.2 - .1*float64(i)
		model.Layers[i].GasPressure *= 1000
	}
	table := equilibrium.DissociationTable{
		MaxIterations: 100, Tolerance: .005,
		Elements: []equilibrium.DissociationElement{
			{Symbol: "H", AtomicNumber: 1, IonizationEV: 13.6, NeutralWeight: 2, IonWeight: 1},
			{Symbol: "HE", AtomicNumber: 2, IonizationEV: 24.6, NeutralWeight: 1, IonWeight: 2},
			{Symbol: "C", AtomicNumber: 6, IonizationEV: 11.3, NeutralWeight: 9, IonWeight: 6, LogAbundanceRelativeToHydrogen: -3.6},
			{Symbol: "O", AtomicNumber: 8, IonizationEV: 13.6, NeutralWeight: 9, IonWeight: 4, LogAbundanceRelativeToHydrogen: -3.3},
			{Symbol: "MG", AtomicNumber: 12, IonizationEV: 7.65, NeutralWeight: 1, IonWeight: 2, LogAbundanceRelativeToHydrogen: -4.4},
		},
	}
	line := molecular.Transition{WavelengthAngstrom: 6552, HonlLondon: .15, J: .5}
	options := synthesis.SpectrumOptions{
		Flux: synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
		Molecular: &synthesis.MolecularOptions{
			Dissociation: &table, MicroturbulenceKMS: []float64{1},
			Species: []molecular.Species{{
				Name: "MgH", Elements: [2]string{"MG", "H"},
				OscillatorStrength: .28, DissociationEV: 1.27, MassAMU: 25.31,
				ComponentMassAMU: [2]float64{24.3, 1.01}, ComponentPartition: [2]float64{1.26, 2},
				Bands: []molecular.Band{{FranckCondon: .96, Scale: 1, RotationalPerCM: 5.73, Lines: []molecular.Transition{line}}},
			}},
		},
	}
	interval := synthesis.Interval{StartAngstrom: 6551.5, EndAngstrom: 6552.5, StepAngstrom: .0625}
	spectrum, err := synthesis.CalculateSpectrum(model, opacity, ionization, interval, options)
	if err != nil {
		t.Fatal(err)
	}
	center := slices.Index(spectrum.WavelengthsAngstrom, 6552)
	if center < 0 || !(spectrum.Normalized[center] > 0 && spectrum.Normalized[center] < 1) ||
		spectrum.Normalized[0] != 1 || spectrum.Normalized[len(spectrum.Normalized)-1] != 1 {
		t.Fatalf("unexpected molecular spectrum: %v", spectrum.Normalized)
	}
	options.Molecular.Dissociation = nil
	if _, err := synthesis.CalculateSpectrum(model, opacity, ionization, interval, options); err == nil {
		t.Fatal("expected an equilibrium input error for a selected molecule")
	}
}

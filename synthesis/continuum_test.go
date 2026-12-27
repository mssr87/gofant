// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/synthesis"
)

func TestContinuumOpacitySources(t *testing.T) {
	model, opacity, table := testAtmosphere()
	for i := range model.Layers {
		model.Layers[i].Theta = 1.2 - .1*float64(i)
	}
	opacity.Absorption = make([]float64, len(opacity.Scattering))
	summed := make([]float64, len(opacity.Scattering))
	for i := range opacity.Absorption {
		opacity.Absorption[i] = 2 + float64(i)/4
		summed[i] = opacity.Absorption[i] + opacity.Scattering[i]
	}

	span := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6556, StepAngstrom: .5}
	calculate := func(opacity atmosphere.Opacity, modes synthesis.ContinuumOptions) synthesis.Spectrum {
		t.Helper()
		got, err := synthesis.CalculateSpectrumRange(model, opacity, table, span, 2, synthesis.SpectrumOptions{Continuum: modes})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	tabulated := calculate(opacity, synthesis.ContinuumOptions{IncludeMARCSAbsorption: true, DisableCalculatedOpacity: true})
	combined := opacity
	combined.Scattering = summed
	combined.Absorption = nil
	scatteringOnly := synthesis.ContinuumOptions{DisableCalculatedOpacity: true}
	if expected := calculate(combined, scatteringOnly); !reflect.DeepEqual(tabulated, expected) {
		t.Fatal("combined MARCS terms did not produce the same result as the summed table")
	}
	absorption := opacity
	absorption.Scattering = nil
	absOnly := calculate(absorption, synthesis.ContinuumOptions{
		IncludeMARCSAbsorption: true, DisableMARCSScattering: true, DisableCalculatedOpacity: true,
	})
	if slices.Equal(tabulated.Flux, absOnly.Flux) {
		t.Fatal("enabling scattering did not change the absorption-only spectrum")
	}
	calculated := calculate(atmosphere.Opacity{}, synthesis.ContinuumOptions{DisableMARCSScattering: true})
	if slices.Equal(calculate(opacity, synthesis.ContinuumOptions{}).Flux, calculated.Flux) {
		t.Fatal("enabling scattering did not change the calculated-only spectrum")
	}

	for _, mode := range []synthesis.ContinuumOptions{
		{IncludeMARCSAbsorption: true, DisableMARCSScattering: true},
		{DisableCalculatedOpacity: true, DisableMARCSScattering: true},
	} {
		if _, err := synthesis.CalculateSpectrum(model, atmosphere.Opacity{}, table, span, synthesis.SpectrumOptions{Continuum: mode}); err == nil {
			t.Fatalf("accepted missing continuum opacity for %+v", mode)
		}
	}
}

func testAtmosphere() (atmosphere.Model, atmosphere.Opacity, equilibrium.IonizationTable) {
	model := atmosphere.Model{HeliumAbundance: .085, Layers: make([]atmosphere.Layer, 5)}
	opacity := atmosphere.Opacity{
		WavelengthsAngstrom: []float64{6500, 6600},
		Scattering:          make([]float64, 10),
		Abundances:          [92]float64{12, 10.93},
	}
	for i := range model.Layers {
		model.Layers[i] = atmosphere.Layer{
			HydrogenColumn:   float64(i+1) * 1e25,
			Theta:            1,
			ElectronPressure: 1,
			GasPressure:      float64(i + 1),
		}
		opacity.Scattering[2*i], opacity.Scattering[2*i+1] = 1, 1
	}
	table := equilibrium.IonizationTable{
		MetalsPerHydrogen: .003,
		Metals: []equilibrium.Metal{{
			AtomicMass: 24, LogAbundance: -4, Ionization: []equilibrium.IonizationStage{{EnergyEV: 7.6}},
		}},
	}
	return model, opacity, table
}

func TestCalculateContinuumSingleInterval(t *testing.T) {
	model, opacity, table := testAtmosphere()
	interval := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6552, StepAngstrom: 1}
	got, err := synthesis.CalculateContinuum(model, opacity, table, interval, synthesis.FluxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.WavelengthsAngstrom, []float64{6550, 6551, 6552}) || len(got.Flux) != 3 {
		t.Fatalf("invalid continuum output: %+v", got)
	}
	// An isothermal atmosphere has a constant source across layers. The
	// quadrature reduces to the Planck source times the sum of its weights.
	const weightSum = float64(float32(.1615)) + float64(float32(.1346)) + float64(float32(.2973)) +
		float64(float32(.1872)) + float64(float32(.1906)) + float64(float32(.0288))
	planck := func(angstrom float64) float64 {
		h, c, kb := float64(float32(6.6252e-27)), float64(float32(2.997929e10)), float64(float32(1.38046e-16))
		nu := c * 1e8 / angstrom
		return 2 * h * nu * nu * nu / (c * c * math.Expm1(h*nu/(kb*5040)))
	}
	low, high := planck(6550), planck(6553)
	for i, value := range got.Flux {
		want := weightSum * (low + float64(i)*(high-low)/3)
		if math.Abs(value/want-1) > 2e-14 || math.IsNaN(value) {
			t.Errorf("sample %d flux: got %.17g, want %.17g", i, value, want)
		}
	}
}

func TestCalculateHydrogenSpectrumSingleInterval(t *testing.T) {
	model, opacity, table := testAtmosphere()
	for i := range model.Layers {
		model.Layers[i].Theta = 1.2 - .1*float64(i)
	}
	interval := synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6560, StepAngstrom: 1}
	profile := hydrogen.OpticalDepthProfile{
		WavelengthsAngstrom: []float64{6555, 6557, 6558},
		Layers:              len(model.Layers),
		Depth:               make([]float64, 3*len(model.Layers)),
	}
	for i := range model.Layers {
		scale := float64(i + 1)
		profile.Depth[3*i], profile.Depth[3*i+1] = 5*scale, 2*scale
	}
	options := synthesis.FluxOptions{UseDiskPosition: true, Mu: 1}
	line, err := synthesis.CalculateHydrogenSpectrum(model, opacity, table, interval, options, profile)
	if err != nil {
		t.Fatal(err)
	}
	continuum, err := synthesis.CalculateContinuum(model, opacity, table, interval, options)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(line.WavelengthsAngstrom, continuum.WavelengthsAngstrom) || !slices.Equal(line.Continuum, continuum.Flux) {
		t.Fatal("adding a hydrogen profile changed the continuum")
	}
	for i, wave := range line.WavelengthsAngstrom {
		if wave <= 6552 || wave >= 6558 {
			if line.Normalized[i] != 1 || line.Flux[i] != line.Continuum[i] {
				t.Errorf("outside the line at %g Å: normalized flux = %g", wave, line.Normalized[i])
			}
		} else if !(line.Normalized[i] > 0 && line.Normalized[i] < 1) {
			t.Errorf("expected absorption at %g Å, got %g", wave, line.Normalized[i])
		}
	}
	if line.Normalized[5] >= line.Normalized[4] || line.Normalized[5] >= line.Normalized[6] {
		t.Errorf("line minimum not at the center: %v", line.Normalized)
	}
	profile.Layers--
	if _, err := synthesis.CalculateHydrogenSpectrum(model, opacity, table, interval, options, profile); err == nil {
		t.Fatal("expected a mismatched layer count error")
	}
}

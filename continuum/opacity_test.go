// SPDX-License-Identifier: GPL-3.0-or-later

package continuum

import (
	"math"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
)

func TestMolecularHydrogenScattering(t *testing.T) {
	// Isolate Rayleigh scattering from a population of molecular hydrogen.
	const wavelength = 6550.0
	model := atmosphere.Model{Layers: []atmosphere.Layer{{Theta: 1.2}}}
	populations := []equilibrium.HydrogenPopulation{{MolecularHydrogen: 1, HydrogenNuclei: 2}}
	wavelengthSquared := wavelength * wavelength
	want := (single(8.14e-13) + single(1.28e-6)/wavelengthSquared +
		single(1.61)/(wavelengthSquared*wavelengthSquared)) / (2 * wavelengthSquared * wavelengthSquared)
	for _, calculate := range []func(atmosphere.Model, []equilibrium.HydrogenPopulation, float64) ([]float64, error){
		Hydro2Opacity, SynthesisOpacity,
	} {
		got, err := calculate(model, populations, wavelength)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(got[0]/want-1) > 1e-15 {
			t.Errorf("molecular hydrogen scattering: got %.17g, want %.17g", got[0], want)
		}
	}
}

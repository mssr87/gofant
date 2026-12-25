package equilibrium

import (
	"slices"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestNeutralHydrogenUsesIndependentComposition(t *testing.T) {
	table := IonizationTable{
		HeliumPerHydrogen: 0.1,
		Metals: []Metal{
			{LogAbundance: 8.66, AtomicMass: 16, Ionization: []IonizationStage{{EnergyEV: 13.61, LogPartitionFactor: -0.0512}}},
			{LogAbundance: 7.5, AtomicMass: 56, Ionization: []IonizationStage{{EnergyEV: 7.9, LogPartitionFactor: 0.1}}},
		},
	}
	model := atmosphere.Model{
		Parameters: atmosphere.Parameters{FeH: -2},
		AlphaFe:    0.4,
		Layers:     []atmosphere.Layer{{Theta: 1, ElectronPressure: 100}, {Theta: 0.9, ElectronPressure: 120}},
	}
	solve := func(model atmosphere.Model) []float64 {
		t.Helper()
		result, err := NeutralHydrogen(model, table, PFANTAbundanceDivisor)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := solve(model)
	unenhanced := model
	unenhanced.AlphaFe = 0
	if slices.Equal(first, solve(unenhanced)) {
		t.Fatal("expected alpha enhancement to affect equilibrium")
	}
	if !slices.Equal(first, solve(model)) {
		t.Fatal("reusing the table changed the result")
	}
}

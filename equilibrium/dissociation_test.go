// SPDX-License-Identifier: GPL-3.0-or-later

package equilibrium

import (
	"slices"
	"strings"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestDissociationPressuresCarbonMonoxide(t *testing.T) {
	model := atmosphere.Model{Layers: []atmosphere.Layer{
		{Theta: 1.3, GasPressure: 1e3},
		{Theta: 1.1, GasPressure: 1e4},
	}}
	table := DissociationTable{
		MaxIterations: 150,
		Tolerance:     .005,
		DampUpdates:   true,
		Elements: []DissociationElement{
			{Symbol: "H", AtomicNumber: 1, IonizationEV: 13.6, NeutralWeight: 2, IonWeight: 1},
			{Symbol: "HE", AtomicNumber: 2, IonizationEV: 24.6, NeutralWeight: 1, IonWeight: 2},
			{Symbol: "C", AtomicNumber: 6, IonizationEV: 11.3, NeutralWeight: 9, IonWeight: 6, LogAbundanceRelativeToHydrogen: -3.6},
			{Symbol: "O", AtomicNumber: 8, IonizationEV: 13.6, NeutralWeight: 9, IonWeight: 4, LogAbundanceRelativeToHydrogen: -3.3},
		},
	}
	free, err := DissociationPressures(model, table, 0)
	if err != nil {
		t.Fatal(err)
	}
	table.Molecules = []DissociationMolecule{{
		Name:         "CO",
		Constituents: []DissociationConstituent{{AtomicNumber: 6, Count: 1}, {AtomicNumber: 8, Count: 1}},
	}}
	combined, err := DissociationPressures(model, table, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, layer := range combined {
		if !(layer.Carbon > 0 && layer.Carbon < .85*free[i].Carbon &&
			layer.Oxygen > 0 && layer.Oxygen < .95*free[i].Oxygen &&
			layer.Hydrogen > 0 && layer.Electron > 0) {
			t.Errorf("CO should lower free carbon and oxygen at layer %d: before %+v, after %+v", i, free[i], layer)
		}
	}
	repeated, err := DissociationPressures(model, table, 0)
	if err != nil || !slices.Equal(combined, repeated) {
		t.Fatalf("repeated solve returned %v, %v", repeated, err)
	}

	table.MaxIterations, table.Tolerance = 1, 1e-10
	if _, err := DissociationPressures(model, table, 0); err == nil || !strings.Contains(err.Error(), "did not converge") {
		t.Fatalf("expected a convergence error, got %v", err)
	}
}

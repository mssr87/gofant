package hydrogen

import (
	"slices"
	"strings"
	"testing"

	"github.com/mssr87/gofant/equilibrium"
)

func TestCalculateProfiles(t *testing.T) {
	model, _ := uniformLine()
	table := equilibrium.IonizationTable{
		HeliumPerHydrogen: 0.1,
		Metals: []equilibrium.Metal{{
			LogAbundance: 8.66, AtomicMass: 16,
			Ionization: []equilibrium.IonizationStage{{EnergyEV: 13.61, LogPartitionFactor: -0.0512}},
		}},
	}
	lines := []Transition{
		{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326},
		{LowerLevel: 2, UpperLevel: 5, CenterAngstrom: 4340.475, ExcitationEV: 10.199, C1: 74.4776},
	}

	batch, err := CalculateProfiles(model, table, lines, ProfileOptions{MicroturbulenceKMS: []float64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(batch) != len(lines) {
		t.Fatalf("got %d profiles, want %d", len(batch), len(lines))
	}
	parallel, err := CalculateProfiles(model, table, lines, ProfileOptions{MicroturbulenceKMS: []float64{1}, Workers: 8})
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range lines {
		profiles, err := CalculateProfiles(model, table, []Transition{line},
			ProfileOptions{MicroturbulenceKMS: []float64{1, 1, 1, 1}})
		if err != nil {
			t.Fatal(err)
		}
		if batch[i].WavelengthsAngstrom[0] != line.CenterAngstrom || batch[i].Layers != len(model.Layers) ||
			!slices.Equal(batch[i].Depth, profiles[0].Depth) {
			t.Errorf("profile %d differs from the per-layer velocity calculation", i)
		}
		if parallel[i].Layers != batch[i].Layers || !slices.Equal(parallel[i].WavelengthsAngstrom, batch[i].WavelengthsAngstrom) ||
			!slices.Equal(parallel[i].Depth, batch[i].Depth) {
			t.Errorf("profile %d differs from the serial calculation", i)
		}
	}
	lines = append(lines, Transition{}, Transition{})
	lines[1].C1 = 0
	if profiles, err := CalculateProfiles(model, table, lines, ProfileOptions{MicroturbulenceKMS: []float64{1}, Workers: 2}); profiles != nil ||
		err == nil || !strings.Contains(err.Error(), "transition 1") {
		t.Fatalf("expected the first transition error, got %v", err)
	}
	if _, err := CalculateProfiles(model, table, lines, ProfileOptions{Workers: -1}); err == nil {
		t.Fatal("expected a negative worker count to fail")
	}
}

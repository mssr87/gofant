package hydrogen

import (
	"fmt"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
)

func benchmarkAtmosphere() atmosphere.Model {
	model := atmosphere.Model{Layers: make([]atmosphere.Layer, 56)}
	for i := range model.Layers {
		model.Layers[i] = atmosphere.Layer{
			Theta: 1.1 - float64(i)*0.01, ElectronPressure: 0.5 + float64(i)*2,
			HydrogenColumn: float64(i+1) * 1e22,
		}
	}
	return model
}

func BenchmarkHydrogenProfile(b *testing.B) {
	model := benchmarkAtmosphere()
	inputs := make([]BroadeningLayer, len(model.Layers))
	for i := range inputs {
		inputs[i] = BroadeningLayer{NeutralHydrogenPerCM3: 1e15, MicroturbulenceKMS: 1}
	}
	transition := Transition{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326}
	line, err := BroadenLine(model, transition, inputs)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("broaden", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := BroadenLine(model, transition, inputs); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("depth", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := IntegrateOpticalDepth(model, line); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkCalculateProfilesWorkers(b *testing.B) {
	model := benchmarkAtmosphere()
	table := equilibrium.IonizationTable{
		HeliumPerHydrogen: 0.1,
		Metals: []equilibrium.Metal{{
			LogAbundance: 8.66, AtomicMass: 16,
			Ionization: []equilibrium.IonizationStage{{EnergyEV: 13.61, LogPartitionFactor: -0.0512}},
		}},
	}
	transitions := make([]Transition, 12)
	for i := 0; i < len(transitions); i += 2 {
		transitions[i] = Transition{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326}
		transitions[i+1] = Transition{LowerLevel: 2, UpperLevel: 5, CenterAngstrom: 4340.475, ExcitationEV: 10.199, C1: 74.4776}
	}
	for _, workers := range []int{1, 2, 4} {
		b.Run(fmt.Sprintf("workers-%d", workers), func(b *testing.B) {
			options := ProfileOptions{MicroturbulenceKMS: []float64{1}, Workers: workers}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := CalculateProfiles(model, table, transitions, options); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

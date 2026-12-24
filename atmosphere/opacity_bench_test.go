package atmosphere

import "testing"

func BenchmarkInterpolateWithOpacity(b *testing.B) {
	const depthCount, waveCount = 56, 1071
	depths := make([]float64, depthCount)
	for i := range depths {
		depths[i] = -5 + float64(i)*0.125
	}
	wavelengths := make([]float64, waveCount)
	for i := range wavelengths {
		wavelengths[i] = 900 + float64(i)*5
	}

	models := make([]Model, 0, 8)
	tables := make([]Opacity, 0, 8)
	for _, feh := range []float64{-1, 0} {
		for _, temperature := range []float64{5000, 6000} {
			for _, gravity := range []float64{2, 4} {
				model := depthModel(gravity, depths...)
				model.TemperatureK = temperature
				model.FeH = feh
				models = append(models, model)

				table := Opacity{
					StandardWavelengthAngstrom: 5000,
					WavelengthsAngstrom:        wavelengths,
					StandardOpacity:            make([]float64, depthCount),
					Absorption:                 make([]float64, depthCount*waveCount),
					Scattering:                 make([]float64, depthCount*waveCount),
				}
				for i := range table.StandardOpacity {
					table.StandardOpacity[i] = gravity + float64(i)
				}
				for i := range table.Absorption {
					table.Absorption[i] = temperature/1000 + float64(i)*0.001
					table.Scattering[i] = (2 + feh + float64(i)*0.001) / 10
				}
				tables = append(tables, table)
			}
		}
	}
	grid, err := NewGrid(models)
	if err != nil {
		b.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		target Parameters
		loads  int
	}{
		{"exact-one-model", models[0].Parameters, 1},
		{"off-grid-eight-models", Parameters{TemperatureK: 5500, LogGravityCGS: 3, FeH: -0.5}, 8},
	} {
		b.Run(tc.name, func(b *testing.B) {
			loads := 0
			_, _, _, err := grid.InterpolateWithOpacity(tc.target, Options{}, func(index int) (Opacity, error) {
				loads++
				return tables[index], nil
			})
			if err != nil || loads != tc.loads {
				b.Fatalf("expected %d distinct models, loaded %d, error %v", tc.loads, loads, err)
			}

			load := func(index int) (Opacity, error) { return tables[index], nil }
			b.ReportAllocs()
			for b.Loop() {
				if _, _, _, err := grid.InterpolateWithOpacity(tc.target, Options{}, load); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

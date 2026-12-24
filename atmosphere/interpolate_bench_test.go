package atmosphere

import "testing"

func BenchmarkInterpolateRepeated(b *testing.B) {
	models, targets := benchmarkGrid()
	grid, err := NewGrid(models)
	if err != nil {
		b.Fatal(err)
	}
	cases := []struct {
		name string
		run  func(Parameters, Options) (Model, Selection, error)
	}{
		{"validate-each-query", func(target Parameters, options Options) (Model, Selection, error) {
			return Interpolate(models, target, options)
		}},
		{"prepared-grid", grid.Interpolate},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if _, _, err := tc.run(targets[i%len(targets)], Options{}); err != nil {
					b.Fatal(err)
				}
				i++
			}
		})
	}
}

func benchmarkGrid() ([]Model, []Parameters) {
	layers := make([]Layer, 56)
	for i := range layers {
		layers[i] = Layer{
			HydrogenDensity:  1e10 + float64(i)*1e9,
			Theta:            1.2 - float64(i)*0.01,
			ElectronPressure: 1 + float64(i)*0.1,
			GasPressure:      100 + float64(i)*10,
			LogTauRoss:       -5 + float64(i)*0.125,
		}
	}
	grid := make([]Model, 0, 12*28*9)
	for z := range 12 {
		for y := range 28 {
			for x := range 9 {
				grid = append(grid, Model{
					Parameters: Parameters{
						FeH:           -3 + float64(z)*0.25,
						TemperatureK:  3000 + float64(y)*100,
						LogGravityCGS: 1 + float64(x)*0.5,
					},
					Layers: layers,
				})
			}
		}
	}
	targets := []Parameters{
		{FeH: -2.625, TemperatureK: 3150, LogGravityCGS: 1.25},
		{FeH: -1.875, TemperatureK: 4050, LogGravityCGS: 2.75},
		{FeH: -1.125, TemperatureK: 4950, LogGravityCGS: 3.25},
		{FeH: -0.375, TemperatureK: 5550, LogGravityCGS: 4.75},
	}
	return grid, targets
}

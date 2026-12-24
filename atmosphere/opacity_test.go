package atmosphere

import (
	"slices"
	"testing"
)

func TestExactOpacityMatchOwnsItsTable(t *testing.T) {
	model := depthModel(2, -2, -1.8)
	grid, err := NewGrid([]Model{model})
	if err != nil {
		t.Fatal(err)
	}
	input := Opacity{
		StandardWavelengthAngstrom: 5000,
		WavelengthsAngstrom:        []float64{4000, 6000},
		StandardOpacity:            []float64{2, 3},
		Absorption:                 []float64{1, 2, 3, 4},
		Scattering:                 []float64{5, 6, 7, 8},
	}
	input.Abundances[0] = 12
	calls := 0
	_, got, selection, err := grid.InterpolateWithOpacity(model.Parameters, Options{}, func(i int) (Opacity, error) {
		calls++
		if i != 0 {
			t.Fatalf("loaded model %d, want 0", i)
		}
		return input, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || selection != (Selection{}) {
		t.Fatalf("loaded %d tables for selection %+v, want one table and model index 0", calls, selection)
	}
	if got.StandardWavelengthAngstrom != input.StandardWavelengthAngstrom || got.Abundances != input.Abundances {
		t.Fatal("exact match changed the opacity header")
	}
	for _, column := range []struct {
		name      string
		got, want []float64
	}{
		{"wavelength", got.WavelengthsAngstrom, input.WavelengthsAngstrom},
		{"standard opacity", got.StandardOpacity, input.StandardOpacity},
		{"absorption", got.Absorption, input.Absorption},
		{"scattering", got.Scattering, input.Scattering},
	} {
		if !slices.Equal(column.got, column.want) {
			t.Fatalf("%s = %v, want %v", column.name, column.got, column.want)
		}
		first := column.want[0]
		column.got[0] = -1
		if column.want[0] != first {
			t.Errorf("changing result %s also changed the input", column.name)
		}
	}
}

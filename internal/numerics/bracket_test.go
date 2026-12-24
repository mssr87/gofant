package numerics

import (
	"math"
	"testing"
)

func TestBracket(t *testing.T) {
	const tolerance = 0.125
	grid := []float64{4000, 4500, 5000}
	tests := []struct {
		name    string
		x       float64
		lo, hi  int
		outside bool
	}{
		{"interior", 4700, 1, 2, false},
		{"first point", 4000, 0, 0, false},
		{"exact match", 4500, 1, 1, false},
		{"last point", 5000, 2, 2, false},
		{"within tolerance below a point", math.Nextafter(4500-tolerance, 4500), 1, 1, false},
		{"within tolerance above a point", math.Nextafter(4500+tolerance, 4500), 1, 1, false},
		{"at tolerance below a point", 4500 - tolerance, 0, 1, false},
		{"at tolerance above a point", 4500 + tolerance, 1, 2, false},
		{"at tolerance below grid", 4000 - tolerance, 0, 0, false},
		{"at tolerance above grid", 5000 + tolerance, 2, 2, false},
		{"outside below grid", math.Nextafter(4000-tolerance, 0), 0, 0, true},
		{"outside above grid", math.Nextafter(5000+tolerance, 6000), 2, 2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lo, hi, outside, err := Bracket(grid, tt.x, tolerance)
			if err != nil {
				t.Fatal(err)
			}
			if lo != tt.lo || hi != tt.hi || outside != tt.outside {
				t.Errorf("got (%d, %d, %t), want (%d, %d, %t)", lo, hi, outside, tt.lo, tt.hi, tt.outside)
			}
		})
	}
}

func TestBracketSelectsFirstMatch(t *testing.T) {
	grid := []float64{1, 1, 1.0625, 2}
	lo, hi, outside, err := Bracket(grid, 1.0625, 0.125)
	if err != nil {
		t.Fatal(err)
	}
	if lo != 0 || hi != 0 || outside {
		t.Errorf("got (%d, %d, %t), want (0, 0, false)", lo, hi, outside)
	}
}

func TestBracketSinglePoint(t *testing.T) {
	grid := []float64{4}
	for _, x := range []float64{3, 3.875, 4, 4.125, 5} {
		lo, hi, outside, err := Bracket(grid, x, 0.125)
		if err != nil {
			t.Fatal(err)
		}
		wantOutside := x == 3 || x == 5
		if lo != 0 || hi != 0 || outside != wantOutside {
			t.Errorf("target %g: got (%d, %d, %t), want (0, 0, %t)", x, lo, hi, outside, wantOutside)
		}
	}
}

func TestBracketRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name         string
		grid         []float64
		x, tolerance float64
	}{
		{"empty grid", nil, 1, 0.125},
		{"decreasing grid", []float64{1, 3, 2}, 1, 0.125},
		{"NaN grid value", []float64{1, math.NaN()}, 1, 0.125},
		{"infinite grid value", []float64{1, math.Inf(1)}, 1, 0.125},
		{"NaN target", []float64{1}, math.NaN(), 0.125},
		{"infinite target", []float64{1}, math.Inf(1), 0.125},
		{"zero tolerance", []float64{1}, 1, 0},
		{"negative tolerance", []float64{1}, 1, -1},
		{"NaN tolerance", []float64{1}, 1, math.NaN()},
		{"infinite tolerance", []float64{1}, 1, math.Inf(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, _, err := Bracket(tt.grid, tt.x, tt.tolerance); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

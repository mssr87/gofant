package numerics

import (
	"math"
	"slices"
	"testing"
)

func TestLinearWeight(t *testing.T) {
	const tolerance = 0.125
	tests := []struct {
		name          string
		a, b, x, want float64
	}{
		{"first endpoint", 2, 6, 2, 1},
		{"second endpoint", 2, 6, 6, 0},
		{"interior", 2, 6, 3, 0.75},
		{"descending", 6, 2, 3, 0.25},
		{"extrapolate below", 2, 6, 1, 1.25},
		{"extrapolate above", 2, 6, 7, -0.25},
		{"coincident", 2, 2, 3, 1},
		{"within tolerance", 2, 2.0625, 2.0625, 1},
		{"exactly at tolerance", 2, 2.125, 2.125, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LinearWeight(tt.a, tt.b, tt.x, tolerance); got != tt.want {
				t.Errorf("weight = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestBlendLinear(t *testing.T) {
	a := []float64{2, 8}
	b := []float64{6, -4}
	dst := make([]float64, len(a))
	weight := LinearWeight(2, 6, 3, 0.125)
	if err := BlendLinear(dst, a, b, weight); err != nil {
		t.Fatal(err)
	}
	if want := []float64{3, 5}; !slices.Equal(dst, want) {
		t.Errorf("blend = %v, want %v", dst, want)
	}
}

func TestBlendLinearComplement(t *testing.T) {
	dst := make([]float64, 1)
	weight := LinearWeight(0, 3, 1, 0.125)
	if err := BlendLinear(dst, []float64{0}, []float64{1}, weight); err != nil {
		t.Fatal(err)
	}
	// Subtracting the rounded first weight from one gives the next float
	// above the rounded value of 1/3.
	if want := math.Nextafter(1.0/3, 1); dst[0] != want {
		t.Errorf("second weight = %.17g, want %.17g", dst[0], want)
	}
}

func TestBlendLinearCopiesFirstInput(t *testing.T) {
	a := []float64{math.Copysign(0, -1), 42}
	b := []float64{math.NaN(), math.Inf(1)}
	if err := BlendLinear(b, a, b, 1); err != nil {
		t.Fatal(err)
	}
	for i, want := range a {
		if math.Float64bits(b[i]) != math.Float64bits(want) {
			t.Errorf("sample %d = %g, want %g", i, b[i], want)
		}
	}
}

func TestBlendLinearRejectsUnequalLengths(t *testing.T) {
	dst := []float64{42}
	if err := BlendLinear(dst, []float64{1}, nil, 1); err == nil {
		t.Fatal("expected an error for unequal lengths")
	}
	if dst[0] != 42 {
		t.Errorf("destination changed to %v", dst)
	}
}

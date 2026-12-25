package numerics

import (
	"math"
	"testing"
)

func TestIntegrateSimpsonCubicNonuniformSamples(t *testing.T) {
	x := []float64{0, 1, 3, 4, 7}
	y := make([]float64, len(x))
	for i, v := range x {
		y[i] = v*v*v - 2*v + 1
	}
	for n := 4; n <= len(x); n++ {
		got := make([]float64, n)
		if err := IntegrateSimpsonCubic(got, x[:n], y[:n], 2); err != nil {
			t.Fatal(err)
		}
		for i, v := range x[:n] {
			want := 2 + v*v*v*v/4 - v*v + v
			if math.Abs(got[i]-want) > 1e-12 {
				t.Errorf("%d samples, x=%g: integral = %g, want %g", n, v, got[i], want)
			}
		}
	}
}

func TestIntegrateSimpsonCubicRejectsRepeatedCoordinate(t *testing.T) {
	x := []float64{0, 1, 1, 2}
	y := make([]float64, len(x))
	dst := make([]float64, len(x))
	if err := IntegrateSimpsonCubic(dst, x, y, 1); err == nil {
		t.Fatal("expected an error for a repeated coordinate")
	}
	if dst[0] != 0 {
		t.Fatal("destination changed before the coordinates were validated")
	}
}

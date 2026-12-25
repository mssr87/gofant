package hydrogen

import (
	"math"
	"testing"
)

func TestResonanceInterpolateEndpointAllowance(t *testing.T) {
	x := []float64{1, 2, 4, 9}
	y := []float64{1, 4, 16, 81}
	targets := []float64{0.9, 2, 3, 9.5, 4, 0.9, 2}
	got := make([]float64, len(targets))
	if err := resonanceInterpolate(got, x, y, targets); err != nil {
		t.Fatal(err)
	}
	for i, target := range targets {
		if math.Abs(got[i]-target*target) > 1e-13 {
			t.Errorf("quadratic at %g = %.17g, want %.17g", target, got[i], target*target)
		}
	}
	targets[0] = math.Nextafter(targets[0], 0)
	if err := resonanceInterpolate(got, x, y, targets); err == nil {
		t.Fatal("expected the target below the endpoint allowance to fail")
	}
}

func TestConvolveResonanceScalesStarkCoefficients(t *testing.T) {
	offsets := []float64{0, 0.02, 0.1, 1, 10, 30}
	stark := []float64{6, 5.7, 3, 0.3, 0.05, 0.02}
	base := make([]float64, len(stark))
	kernel := newResonanceKernel()
	if err := kernel.convolveResonance(base, offsets, stark, 0.02, 0.2); err != nil {
		t.Fatal(err)
	}

	for i := range stark {
		stark[i] *= 2
	}
	scaled := make([]float64, len(stark))
	if err := kernel.convolveResonance(scaled, offsets, stark, 0.02, 0.2); err != nil {
		t.Fatal(err)
	}
	for i, value := range base {
		if value <= 0 || math.Abs(scaled[i]-2*value) > 1e-12*value {
			t.Errorf("offset %g: base %g, doubled %g", offsets[i], value, scaled[i])
		}
	}
}

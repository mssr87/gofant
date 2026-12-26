package numerics

import (
	"math"
	"strings"
	"testing"
)

func TestResampleLinearRejectsUnsupportedGrids(t *testing.T) {
	for _, tc := range []struct {
		name       string
		x, targets []float64
	}{
		{"below first knot", []float64{1, 2}, []float64{math.Nextafter(1, 0)}},
		{"above last knot", []float64{1, 2}, []float64{math.Nextafter(2, 3)}},
		{"duplicate knot", []float64{1, 1}, []float64{1}},
		{"decreasing targets", []float64{1, 2}, []float64{2, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ResampleLinear(make([]float64, len(tc.targets)), tc.x, []float64{1, 2}, tc.targets); err == nil {
				t.Fatal("expected interpolation to reject the grid or targets")
			}
		})
	}
}

func TestSynthesisFluxChecksTotalDepth(t *testing.T) {
	column := []float64{0.25, 1, 2, 3}
	opacity := []float64{1, 1, 1, 1}
	source := []float64{4, 4, 4, 4, 4}
	depth := make([]float64, len(column)+1)
	options := SynthesisFluxOptions{UseDiskPosition: true, Mu: 0.25}
	if _, err := SynthesisFlux(depth, column, opacity, source, nil, options); err == nil || !strings.Contains(err.Error(), "quadrature limit 4") {
		t.Fatalf("expected PFANT's disk-position depth limit even at mu = 0.25, got %v", err)
	}
	// The flinh branch adds hydrogen optical depth before checking the limit.
	if _, err := SynthesisFlux(depth, column, opacity, source, []float64{0, 0, 0, 1}, options); err != nil {
		t.Fatal(err)
	}
	options.ExtendedQuadrature = true
	if _, err := SynthesisFlux(depth, column, opacity, source, nil, options); err == nil {
		t.Fatal("expected the extended quadrature to reject disk-position intensity")
	}
}

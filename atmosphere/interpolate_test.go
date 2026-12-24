package atmosphere

import (
	"math"
	"strings"
	"testing"
)

func TestInterpolateAlignsByOpticalDepth(t *testing.T) {
	tests := []struct {
		name       string
		left       []float64
		right      []float64
		wantLayers int
		wantError  string
	}{
		{"shared irregular depths", []float64{-2, -1.75, -1.6, -1.2}, []float64{-1.75, -1.6, -1.2}, 3, ""},
		{"binary32 rounding", []float64{-2, -1.25}, []float64{float64(math.Nextafter32(-1.25, 0))}, 1, ""},
		{"bundled grid rounding", []float64{-2, -1.4999998807907104, -9.685754776000977e-8}, []float64{-2, -1.5000001192092896, 9.685754776000977e-8}, 3, ""},
		{"different inner depth near zero", []float64{-0.1, 0}, []float64{-0.1, 0.00001}, 0, "at aligned layer 1"},
		{"different starting depth", []float64{-2}, []float64{-1.96}, 0, "no layer at the common starting"},
		{"different inner depth", []float64{-2, -1.9, -1.8}, []float64{-2, -1.85, -1.8}, 0, "at aligned layer 1"},
		{"repeated depth", []float64{-2, -1.9, -1.9}, []float64{-2, -1.9, -1.9}, 0, "non-increasing"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			models := []Model{depthModel(2, tc.left...), depthModel(4, tc.right...)}
			target := Parameters{TemperatureK: 4500, LogGravityCGS: 3}
			result, _, err := Interpolate(models, target, Options{})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got %v, want an error containing %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Layers) != tc.wantLayers {
				t.Fatalf("got %d layers, want %d", len(result.Layers), tc.wantLayers)
			}
			for i, layer := range result.Layers {
				if !sameDepth(layer.LogTauRoss, tc.right[i]) {
					t.Errorf("layer %d depth = %g, want %g", i, layer.LogTauRoss, tc.right[i])
				}
			}
		})
	}
}

func TestGridOwnsItsModels(t *testing.T) {
	input := []Model{depthModel(2, -2, -1.8)}
	grid, err := NewGrid(input)
	if err != nil {
		t.Fatal(err)
	}
	target := input[0].Parameters
	input[0].LogGravityCGS = 4
	input[0].Layers[0].Theta = 3

	result, _, err := grid.Interpolate(target, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Layers) != 2 || result.Layers[0].Theta != 1 {
		t.Fatalf("prepared grid changed after modifying the input, got %+v", result.Layers)
	}
}

func depthModel(gravity float64, depths ...float64) Model {
	model := Model{
		Parameters: Parameters{TemperatureK: 4500, LogGravityCGS: gravity},
		Layers:     make([]Layer, len(depths)),
	}
	for i, depth := range depths {
		model.Layers[i] = Layer{HydrogenDensity: 10, Theta: 1, ElectronPressure: 1, GasPressure: 1, LogTauRoss: depth}
	}
	return model
}

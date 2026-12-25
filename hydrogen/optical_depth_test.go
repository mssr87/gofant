package hydrogen

import (
	"math"
	"strings"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestIntegrateOpticalDepthConstantAbsorption(t *testing.T) {
	model, line := uniformLine()
	result, err := IntegrateOpticalDepth(model, line)
	if err != nil {
		t.Fatal(err)
	}
	if result.Layers != 4 || result.WavelengthsAngstrom[1] != 6563.817 {
		t.Fatalf("unexpected output dimensions or wavelengths: %+v", result)
	}
	// A constant coefficient integrates in proportion to the column.
	first := result.Depth[0]
	if first <= 0 || !finite(first) {
		t.Fatalf("invalid first depth %g", first)
	}
	for i := range model.Layers {
		for j := range line.OffsetsAngstrom {
			wantRatio := float64((i + 1) * (j + 1))
			if ratio := result.Depth[i*2+j] / first; math.Abs(ratio-wantRatio) > 1e-12 {
				t.Errorf("layer %d, wavelength %d: depth ratio %g, want %g", i, j, ratio, wantRatio)
			}
		}
	}
}

func TestIntegrateOpticalDepthRejectsInvalidColumns(t *testing.T) {
	model, line := uniformLine()
	model.Layers[1].HydrogenColumn = model.Layers[0].HydrogenColumn
	_, err := IntegrateOpticalDepth(model, line)
	if err == nil || !strings.Contains(err.Error(), "hydrogen column") {
		t.Fatalf("expected a column ordering error, got %v", err)
	}
}

func TestHotPartitionAtTableBoundary(t *testing.T) {
	// At this exact pressure knot the original stencil would run past the
	// table. The final valid stencil still evaluates to the recorded knot.
	value, err := hotPartition(float64(float32(0.5)), -2)
	if err != nil {
		t.Fatal(err)
	}
	if want := float64(float32(0.32)); value != want {
		t.Errorf("partition table value = %g, want %g", value, want)
	}
}

func uniformLine() (atmosphere.Model, BroadenedLine) {
	model := atmosphere.Model{Layers: make([]atmosphere.Layer, 4)}
	for i := range model.Layers {
		model.Layers[i] = atmosphere.Layer{
			HydrogenColumn: float64(i+1) * 1e22, Theta: 1, ElectronPressure: 2,
		}
	}
	line := BroadenedLine{
		CenterAngstrom:  6562.817,
		LowerLevel:      2,
		ExcitationEV:    10.199,
		OffsetsAngstrom: []float64{0, 1},
		Absorption:      []float64{1, 2, 1, 2, 1, 2, 1, 2},
	}
	return model, line
}

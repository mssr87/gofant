package pfantio

import (
	"bytes"
	"math"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestWriteHydrogenProfile(t *testing.T) {
	model := atmosphere.Model{
		Parameters:      atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44},
		HeliumAbundance: 0.0851,
		Title:           "Sun",
		Layers:          make([]atmosphere.Layer, 2),
	}
	wavelengths := []float64{6562.817, 6562.827, 6562.837}
	depth := []float64{-0.001234, 0, 9.9999, 1.234e100, -1.234e-101, math.Copysign(0, -1)}
	var out bytes.Buffer
	if err := WriteHydrogenProfile(&out, model, wavelengths, depth); err != nil {
		t.Fatal(err)
	}
	want := " Sun                    5777.   4.44   0.00   0.09\n" +
		"     2   0.0   0.0    1.0000  0.0001\n" +
		"   3\n" +
		"      6562.817      6562.827      6562.837\n" +
		" -0.1234E-02  0.0000E+00  0.1000E+02  0.1234+101 -0.1234-100\n" +
		" -0.0000E+00\n"
	if out.String() != want {
		t.Fatalf("Go output:\n%s\nwant:\n%s", &out, want)
	}
}

func TestWriteHydrogenProfileRejectsCollapsedWavelengths(t *testing.T) {
	model := atmosphere.Model{Layers: make([]atmosphere.Layer, 1)}
	var out bytes.Buffer
	if err := WriteHydrogenProfile(&out, model, []float64{6562.817, 6562.8171}, []float64{1, 2}); err == nil {
		t.Fatal("expected an error for wavelengths that round to the same sample")
	}
	if out.Len() != 0 {
		t.Fatal("wrote part of an invalid .th profile")
	}
}

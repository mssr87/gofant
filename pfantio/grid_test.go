package pfantio_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
)

func TestReadModelGrid(t *testing.T) {
	file, err := os.Open("testdata/innewmarcs/grid.mod")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	models, err := pfantio.ReadModelGrid(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 8 {
		t.Fatalf("loaded %d models, want 8", len(models))
	}
}

func TestReadMOOGridInterpolatesWithLazyOpacity(t *testing.T) {
	const layers, waves, modSize = 56, 1071, 1200
	model := atmosphere.Model{
		Parameters: atmosphere.Parameters{TemperatureK: 4500, LogGravityCGS: 3},
		Layers:     make([]atmosphere.Layer, layers),
	}
	for i := range model.Layers {
		model.Layers[i] = atmosphere.Layer{
			HydrogenDensity: 10, Theta: 1, ElectronPressure: 2,
			GasPressure: 4, LogTauRoss: -5 + float64(i)/8,
		}
	}
	var encoded bytes.Buffer
	if err := pfantio.WriteModel(&encoded, model); err != nil {
		t.Fatal(err)
	}
	record := make([]byte, 485892)
	copy(record, encoded.Bytes()[:modSize])
	put := func(pos int, v float32) {
		binary.LittleEndian.PutUint32(record[pos:], math.Float32bits(v))
	}
	put(modSize, 5000)
	binary.LittleEndian.PutUint32(record[modSize+4:], waves)
	for i := range layers {
		put(modSize+8+4*i, 2)
	}
	waveStart := modSize + 8 + 4*layers
	for i := range waves {
		put(waveStart+4*i, float32(1000+i))
	}
	put(waveStart+4*waves, 3)
	put(waveStart+4*waves+4*layers*waves, 4)

	moo, err := pfantio.ReadMOOGrid(bytes.NewReader(record), int64(len(record)))
	if err != nil {
		t.Fatal(err)
	}
	got, opacity, selection, err := moo.Grid().InterpolateWithOpacity(model.Parameters, atmosphere.Options{}, moo.ReadOpacity)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Layers) != layers || selection != (atmosphere.Selection{}) {
		t.Fatalf("got %d layers and selection %+v", len(got.Layers), selection)
	}
	if len(opacity.WavelengthsAngstrom) != waves || opacity.StandardOpacity[0] != 2 ||
		opacity.Absorption[0] != 3 || opacity.Scattering[0] != 4 {
		t.Fatal("unexpected opacity fields from selected .moo model")
	}
}

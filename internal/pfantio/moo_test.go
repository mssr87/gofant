package pfantio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestMOOOpacityInterpolation(t *testing.T) {
	data := makeOpacityTestGrid(t)
	reader := &countingReaderAt{Reader: bytes.NewReader(data)}
	moo, err := ReadMOOGrid(reader, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	const headerBytes = 3 * (modRecordSize + mooHeaderSize)
	if reader.bytes != headerBytes {
		t.Fatalf("header scan read %d bytes, want %d", reader.bytes, headerBytes)
	}
	grid, err := atmosphere.NewGrid(moo.Models)
	if err != nil {
		t.Fatal(err)
	}
	model, opacity, sel, err := grid.InterpolateWithOpacity(
		atmosphere.Parameters{TemperatureK: 4500, LogGravityCGS: 3}, atmosphere.Options{}, moo.ReadOpacity)
	if err != nil {
		t.Fatal(err)
	}
	if want := [8]int{0, 1, 0, 1, 0, 1, 0, 1}; sel.Indices != want {
		t.Errorf("selected %v, want %v", sel.Indices, want)
	}
	if got, want := reader.bytes-headerBytes, 2*(mooRecordSize-modRecordSize); got != want {
		t.Errorf("loaded %d opacity bytes, want %d for two distinct models", got, want)
	}
	if len(model.Layers) != mooLayers-1 || model.Layers[0].LogTauRoss != -2 {
		t.Fatalf("unexpected model depth alignment: %d layers, first %+v", len(model.Layers), model.Layers[0])
	}
	for i, layer := range model.Layers {
		// Both source models have the same pressure at each shared depth.
		// Dropping an extra row from either pressure column changes the result.
		want := float32(2 * (i + 2))
		if float32(layer.ElectronPressure) != want || float32(layer.GasPressure) != 2*want {
			t.Errorf("aligned layer %d: pressures = %g, %g, want %g, %g", i, layer.ElectronPressure, layer.GasPressure, want, 2*want)
		}
	}
	if opacity.StandardOpacity[0] != 3 || opacity.Absorption[0] != 13 || opacity.Absorption[mooWaves] != 15 ||
		opacity.Scattering[0] != 22 || opacity.Scattering[1] != 23 || opacity.Abundances[0] != 12 {
		t.Fatal("opacity values did not preserve alignment, wavelength order, or first-model abundances")
	}

	var output bytes.Buffer
	if err := WriteOpacity(&output, model, opacity); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(output.String(), "\n")
	if lines[0] != " MRXF   55   5000.00" || lines[1] != "  1071" {
		t.Fatalf("unexpected .opa header %q", lines[:2])
	}
	firstLayer := 2 + (mooWaves+9)/10
	if got := lines[firstLayer]; got != "  0.0000E+00 0.0000E+00 0.0000E+00 4.0000E+00 8.0000E+00 0.0000E+00 0.0000E+00 3.0000E+00" {
		t.Errorf("unexpected first layer: %q", got)
	}
	if got := strings.Fields(lines[firstLayer+1]); len(got) != 6 || got[0] != "4.3333E+00" || got[1] != "7.3333E+00" {
		t.Errorf("unexpected normalized ratios: %v", got)
	}
}

func TestMOORejectsTruncatedRecord(t *testing.T) {
	data := makeOpacityTestGrid(t)[:mooRecordSize-1]
	t.Run("known file size", func(t *testing.T) {
		_, err := ReadMOOGrid(bytes.NewReader(data), int64(len(data)))
		if err == nil || !strings.Contains(err.Error(), "expected whole") {
			t.Fatalf("expected an incomplete record size error, got %v", err)
		}
	})
	t.Run("short payload after reading headers", func(t *testing.T) {
		// The reported size can become stale if the file is truncated
		// between measuring it and reading a selected payload.
		moo, err := ReadMOOGrid(bytes.NewReader(data), mooRecordSize)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := moo.ReadOpacity(0); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("expected an incomplete payload error, got %v", err)
		}
	})
}

func TestMOORejectsIncompatibleWavelengthGrid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		value  float64
	}{
		{"standard wavelength", modRecordSize, 5100},
		{"sample wavelength", modRecordSize + mooHeaderSize + 4*mooLayers, 1000.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeOpacityTestGrid(t)
			// Only the second selected model differs. Its wavelengths
			// remain increasing so the grids themselves are tested.
			putModFloat(data[mooRecordSize+tc.offset:], tc.value)
			moo, err := ReadMOOGrid(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			grid, err := atmosphere.NewGrid(moo.Models)
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, err = grid.InterpolateWithOpacity(
				atmosphere.Parameters{TemperatureK: 4500, LogGravityCGS: 3}, atmosphere.Options{}, moo.ReadOpacity)
			if err == nil || !strings.Contains(err.Error(), "grid model 1 has a different opacity wavelength grid") {
				t.Fatalf("expected a wavelength mismatch for the selected model, got %v", err)
			}
		})
	}
}

func makeOpacityTestGrid(t *testing.T) []byte {
	t.Helper()
	data := make([]byte, 3*mooRecordSize)
	for i := range 3 {
		record := data[i*mooRecordSize : (i+1)*mooRecordSize]
		model := atmosphere.Model{
			Parameters: atmosphere.Parameters{TemperatureK: 4500, LogGravityCGS: float64(2 + 2*i)},
			Layers:     make([]atmosphere.Layer, mooLayers),
		}
		for j := range model.Layers {
			// Model 0 starts one 0.1 depth step shallower than models 1 and 2.
			depth := -2 + float64(j+min(i, 1)-1)/10
			pressure := float64(2 * (j + 1 + min(i, 1)))
			model.Layers[j] = atmosphere.Layer{
				HydrogenDensity: 10, Theta: 1, ElectronPressure: pressure, GasPressure: 2 * pressure, LogTauRoss: depth,
			}
		}
		var header bytes.Buffer
		if err := WriteModel(&header, model); err != nil {
			t.Fatal(err)
		}
		copy(record[:modRecordSize], header.Bytes()[:modRecordSize])
		putModFloat(record[modRecordSize:], 5000)
		binary.LittleEndian.PutUint32(record[modRecordSize+4:], mooWaves)
		standardStart := modRecordSize + mooHeaderSize
		waveStart := standardStart + 4*mooLayers
		absorptionStart := waveStart + 4*mooWaves
		scatteringStart := absorptionStart + 4*mooLayerWaves
		for j := range mooLayers {
			putModFloat(record[standardStart+4*j:], float64(2+2*i))
		}
		for j := range mooWaves {
			putModFloat(record[waveStart+4*j:], float64(1000+j))
		}
		for j := range mooLayerWaves {
			layer, wave := j/mooWaves, j%mooWaves
			putModFloat(record[absorptionStart+4*j:], float64(10+4*i+2*layer+wave))
			putModFloat(record[scatteringStart+4*j:], float64(20+2*i+2*layer+wave))
		}
		putModFloat(record[scatteringStart+4*mooLayerWaves:], float64(12-i))
	}

	return data
}

type countingReaderAt struct {
	*bytes.Reader
	bytes int
}

func (r *countingReaderAt) ReadAt(p []byte, offset int64) (int, error) {
	n, err := r.Reader.ReadAt(p, offset)
	r.bytes += n
	return n, err
}

// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's read_mod_record and write_mod_record routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4386-L4699

// Package pfantio implements PFANT file formats used by GoFANT.
package pfantio

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
)

const (
	modRecordSize = 1200
	modEnd        = 9999
	modMaxLayers  = 56
	modHeaderSize = 64
	modLayerSize  = 20
	modTitleSize  = 20
)

// ReadModelGrid reads the little-endian PFANT grid.mod format. This format
// stores the atmospheric parameters and layers without the opacity table.
func ReadModelGrid(r io.Reader) ([]atmosphere.Model, error) {
	var grid []atmosphere.Model
	var record [modRecordSize]byte
	for {
		if _, err := io.ReadFull(r, record[:]); err != nil {
			return nil, fmt.Errorf("read .mod record %d: %w", len(grid)+1, err)
		}
		count := binary.LittleEndian.Uint32(record[:4])
		if count == modEnd {
			if len(grid) == 0 {
				return nil, fmt.Errorf(".mod file contains no models")
			}
			return grid, nil
		}
		if count == 0 || count > modMaxLayers {
			return nil, fmt.Errorf(".mod record %d has invalid layer count %d", len(grid)+1, count)
		}
		grid = append(grid, decodeModelRecord(record[:], int(count)))
	}
}

func decodeModelRecord(record []byte, count int) atmosphere.Model {
	model := atmosphere.Model{
		Parameters: atmosphere.Parameters{
			TemperatureK:  modFloat(record[4:]),
			LogGravityCGS: modFloat(record[8:]),
			FeH:           modFloat(record[12:]),
		},
		AlphaFe:         modFloat(record[16:]),
		HeliumAbundance: modFloat(record[20:]),
		Title:           modTitle(record[24:44]),
		AbundanceTitle:  modTitle(record[44:64]),
		Layers:          make([]atmosphere.Layer, count),
	}
	for i := range model.Layers {
		data := record[modHeaderSize+i*modLayerSize:]
		model.Layers[i] = atmosphere.Layer{
			HydrogenDensity:  modFloat(data),
			Theta:            modFloat(data[4:]),
			ElectronPressure: modFloat(data[8:]),
			GasPressure:      modFloat(data[12:]),
			LogTauRoss:       modFloat(data[16:]),
		}
	}
	return model
}

// WriteModel writes a little-endian PFANT modeles.mod file with one model
// followed by its end marker. PFANT stores model values in binary32.
func WriteModel(w io.Writer, model atmosphere.Model) error {
	if len(model.Layers) == 0 || len(model.Layers) > modMaxLayers {
		return fmt.Errorf("invalid .mod layer count %d", len(model.Layers))
	}
	if len(model.Title) > modTitleSize || len(model.AbundanceTitle) > modTitleSize {
		return fmt.Errorf(".mod titles must fit in %d bytes", modTitleSize)
	}
	var output [2 * modRecordSize]byte
	record := output[:modRecordSize]
	binary.LittleEndian.PutUint32(record, uint32(len(model.Layers)))
	for i, value := range [...]float64{model.TemperatureK, model.LogGravityCGS, model.FeH, model.AlphaFe, model.HeliumAbundance} {
		putModFloat(record[4+i*4:], value)
	}
	for i := 24; i < modHeaderSize; i++ {
		record[i] = ' '
	}
	copy(record[24:44], model.Title)
	copy(record[44:64], model.AbundanceTitle)
	for i, layer := range model.Layers {
		data := record[modHeaderSize+i*modLayerSize:]
		for j, value := range [...]float64{layer.HydrogenDensity, layer.Theta, layer.ElectronPressure, layer.GasPressure, layer.LogTauRoss} {
			putModFloat(data[j*4:], value)
		}
	}
	binary.LittleEndian.PutUint32(output[modRecordSize:], modEnd)
	n, err := w.Write(output[:])
	if err != nil {
		return fmt.Errorf("write .mod file: %w", err)
	}
	if n != len(output) {
		return io.ErrShortWrite
	}
	return nil
}

func modFloat(data []byte) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(data)))
}

func putModFloat(dst []byte, value float64) {
	binary.LittleEndian.PutUint32(dst, math.Float32bits(float32(value)))
}

func modTitle(data []byte) string {
	return strings.TrimRight(strings.ReplaceAll(string(data), "\x00", " "), " ")
}

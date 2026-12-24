// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's read_moo routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4708-L4819

package pfantio

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/mssr87/gofant/atmosphere"
)

const (
	mooLayers     = 56
	mooWaves      = 1071
	mooHeaderSize = 8
	mooLayerWaves = mooLayers * mooWaves
	mooRecordSize = modRecordSize + mooHeaderSize + 4*(mooLayers+mooWaves+2*mooLayerWaves+92)
)

// MOOGrid holds the model headers from a little-endian PFANT .moo grid.
// The source must remain readable and unchanged while loading opacity tables.
type MOOGrid struct {
	Models []atmosphere.Model
	r      io.ReaderAt
	count  int
}

// ReadMOOGrid reads only the model and opacity headers. Opacity payloads can
// be loaded separately by selected model index using ReadOpacity.
func ReadMOOGrid(r io.ReaderAt, size int64) (*MOOGrid, error) {
	if size <= 0 || size%mooRecordSize != 0 {
		return nil, fmt.Errorf("invalid .moo grid size %d, expected whole %d-byte records", size, mooRecordSize)
	}
	n := size / mooRecordSize
	if int64(int(n)) != n {
		return nil, fmt.Errorf(".moo record count %d exceeds int range", n)
	}
	grid := &MOOGrid{Models: make([]atmosphere.Model, int(n)), r: r, count: int(n)}
	var header [modRecordSize + mooHeaderSize]byte
	for i := range grid.Models {
		if _, err := io.ReadFull(io.NewSectionReader(r, int64(i)*mooRecordSize, int64(len(header))), header[:]); err != nil {
			return nil, fmt.Errorf("read .moo header %d: %w", i, err)
		}
		layers := binary.LittleEndian.Uint32(header[:4])
		waves := binary.LittleEndian.Uint32(header[modRecordSize+4:])
		if layers != mooLayers || waves != mooWaves {
			return nil, fmt.Errorf(".moo record %d: got %d layers and %d wavelengths, want %d and %d", i, layers, waves, mooLayers, mooWaves)
		}
		grid.Models[i] = decodeModelRecord(header[:], mooLayers)
	}
	return grid, nil
}

// ReadOpacity loads one opacity payload using the zero-based model index.
func (g *MOOGrid) ReadOpacity(index int) (atmosphere.Opacity, error) {
	if index < 0 || index >= g.count {
		return atmosphere.Opacity{}, fmt.Errorf(".moo model index %d outside [0, %d)", index, g.count)
	}
	data := make([]byte, mooRecordSize-modRecordSize)
	if _, err := io.ReadFull(io.NewSectionReader(g.r, int64(index)*mooRecordSize+modRecordSize, int64(len(data))), data); err != nil {
		return atmosphere.Opacity{}, fmt.Errorf("read .moo opacity %d: %w", index, err)
	}
	result := atmosphere.Opacity{
		StandardWavelengthAngstrom: modFloat(data),
		StandardOpacity:            make([]float64, mooLayers),
		WavelengthsAngstrom:        make([]float64, mooWaves),
		Absorption:                 make([]float64, mooLayerWaves),
		Scattering:                 make([]float64, mooLayerWaves),
	}
	offset := mooHeaderSize
	for _, values := range [][]float64{result.StandardOpacity, result.WavelengthsAngstrom, result.Absorption, result.Scattering, result.Abundances[:]} {
		for i := range values {
			values[i] = modFloat(data[offset:])
			offset += 4
		}
	}
	return result, nil
}

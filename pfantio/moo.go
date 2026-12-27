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
	mooLayers            = 56
	mooWaves             = 1071
	mooHeaderSize        = 8
	mooLayerWaves        = mooLayers * mooWaves
	mooOpacityRecordSize = mooHeaderSize + 4*(mooLayers+mooWaves+2*mooLayerWaves+92)
	mooRecordSize        = modRecordSize + mooOpacityRecordSize
)

// MOOGrid pairs a prepared PFANT atmosphere grid with its source of
// opacity tables. Obtain it with ReadMOOGrid or ReadMOOGridWithIndex.
type MOOGrid struct {
	grid  atmosphere.Grid
	r     io.ReaderAt
	count int
}

// ReadMOOGrid reads model headers from a little-endian PFANT .moo source
// of the given size in bytes and prepares them for interpolation. The .moo
// source supplies everything this loader needs. Opacity tables are loaded
// on demand. The caller owns r and must keep its
// contents unchanged and readable while loading opacity tables.
func ReadMOOGrid(r io.ReaderAt, size int64) (*MOOGrid, error) {
	return readMOOGrid(r, size, func(header []byte, record int) error {
		return readMOOHeader(r, header, record)
	})
}

const mooIndexedHeaderSize = modRecordSize + mooHeaderSize

func mooRecordCount(size int64) (int, error) {
	if size <= 0 || size%mooRecordSize != 0 {
		return 0, fmt.Errorf("invalid .moo grid size %d, expected whole %d-byte records", size, mooRecordSize)
	}
	n := size / mooRecordSize
	if int64(int(n)) != n {
		return 0, fmt.Errorf(".moo record count %d exceeds int range", n)
	}
	return int(n), nil
}

func readMOOHeader(r io.ReaderAt, header []byte, record int) error {
	_, err := io.ReadFull(io.NewSectionReader(r, int64(record)*mooRecordSize, int64(len(header))), header)
	return err
}

func validateMOOHeader(header []byte, record int) error {
	layers := binary.LittleEndian.Uint32(header[:4])
	waves := binary.LittleEndian.Uint32(header[modRecordSize+4:])
	if layers != mooLayers || waves != mooWaves {
		return fmt.Errorf(".moo record %d: got %d layers and %d wavelengths, want %d and %d", record, layers, waves, mooLayers, mooWaves)
	}
	return nil
}

func readMOOGrid(r io.ReaderAt, size int64, readHeader func([]byte, int) error) (*MOOGrid, error) {
	count, err := mooRecordCount(size)
	if err != nil {
		return nil, err
	}
	models := make([]atmosphere.Model, 0, min(count, 1024))
	var header [mooIndexedHeaderSize]byte
	for i := range count {
		if err := readHeader(header[:], i); err != nil {
			return nil, fmt.Errorf("read .moo header %d: %w", i, err)
		}
		if err := validateMOOHeader(header[:], i); err != nil {
			return nil, err
		}
		models = append(models, decodeModelRecord(header[:], mooLayers))
	}
	grid, err := atmosphere.NewGrid(models)
	if err != nil {
		return nil, fmt.Errorf("prepare .moo atmosphere grid: %w", err)
	}
	return &MOOGrid{grid: grid, r: r, count: count}, nil
}

// Grid returns the prepared atmosphere grid. Its selection indices match
// the source records and can be passed to ReadOpacity.
func (g *MOOGrid) Grid() atmosphere.Grid {
	return g.grid
}

// ReadOpacity loads one opacity table by zero-based model index. It can be
// used as the loader for [atmosphere.Grid.InterpolateWithOpacity] or
// [atmosphere.Grid.InterpolateOpacityBatch].
func (g *MOOGrid) ReadOpacity(index int) (atmosphere.Opacity, error) {
	data, err := g.readOpacityRecord(index)
	if err != nil {
		return atmosphere.Opacity{}, err
	}
	return decodeMOOOpacity(data), nil
}

func (g *MOOGrid) readOpacityRecord(index int) ([]byte, error) {
	if g.r == nil {
		return nil, fmt.Errorf("PFANT .moo grid is not initialized")
	}
	if index < 0 || index >= g.count {
		return nil, fmt.Errorf(".moo model index %d outside [0, %d)", index, g.count)
	}
	data := make([]byte, mooOpacityRecordSize)
	if _, err := io.ReadFull(io.NewSectionReader(g.r, int64(index)*mooRecordSize+modRecordSize, int64(len(data))), data); err != nil {
		return nil, fmt.Errorf("read .moo opacity %d: %w", index, err)
	}
	return data, nil
}

func decodeMOOOpacity(data []byte) atmosphere.Opacity {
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
	return result
}

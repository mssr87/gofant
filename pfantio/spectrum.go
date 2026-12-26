// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's write_spec_item.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90#L474-L507

package pfantio

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// SpectrumFileHeader supplies the metadata shared by PFANT's three flux files.
// TemperatureK, LogGravityCGS, and AbundanceOffsetDex are the run parameters,
// whereas Title and HeliumAbundance come from the interpolated model.
type SpectrumFileHeader struct {
	Title                                    string
	TemperatureK, LogGravityCGS              float64
	AbundanceOffsetDex, HeliumAbundance      float64
	StartAngstrom, EndAngstrom, StepAngstrom float64
	PlotScaleX, PlotScaleY, FWHMAngstrom     float64
}

// SpectrumBlock contains the unscaled output of one synthesis interval in
// the same layout as synthesis.Spectrum. Consecutive blocks share an endpoint.
type SpectrumBlock struct {
	WavelengthsAngstrom []float64
	Flux                []float64
	Continuum           []float64
	Normalized          []float64
}

// SpectrumFileWriters receives the line, continuum, and normalized spectrum
// files, respectively. Each writer may be nil to omit that file.
type SpectrumFileWriters struct {
	Line, Continuum, Normalized io.Writer
}

// WriteSpectrumFiles writes PFANT-compatible flux.spec, flux.cont, and
// flux.norm. Pass original synthesis blocks to preserve both samples at
// a shared boundary. Absolute fluxes are scaled by 10⁵ on output.
func WriteSpectrumFiles(writers SpectrumFileWriters, header SpectrumFileHeader, blocks []SpectrumBlock) error {
	writer, err := NewSpectrumFileWriter(writers, header, len(blocks))
	if err != nil {
		return err
	}
	// Validate the complete wavelength grid before writing any records.
	previous := header.StartAngstrom
	for i, block := range blocks {
		previous, err = writer.validateBlock(block, i, previous)
		if err != nil {
			return err
		}
	}
	for i, block := range blocks {
		if err := writer.writeBlock(block, i); err != nil {
			return err
		}
	}
	return nil
}

// SpectrumFileWriter writes PFANT spectrum files one interval at a time.
// Create it with NewSpectrumFileWriter and call Finish after the final block.
// It retains only the formatting buffer and never closes the underlying writers.
type SpectrumFileWriter struct {
	writers  SpectrumFileWriters
	header   SpectrumFileHeader
	count    int
	next     int
	previous float64
	row      []byte
	err      error
}

// NewSpectrumFileWriter prepares an ordered stream of blockCount intervals.
// PFANT includes the total block count in every header.
func NewSpectrumFileWriter(writers SpectrumFileWriters, header SpectrumFileHeader, blockCount int) (*SpectrumFileWriter, error) {
	if blockCount < 1 || blockCount > maxSpectrumBlocks || !(header.TemperatureK > 0) || math.IsInf(header.TemperatureK, 0) ||
		!(header.StartAngstrom > 0) || !(header.EndAngstrom >= header.StartAngstrom) ||
		!(header.StepAngstrom > 0) || math.IsInf(header.StepAngstrom, 0) {
		return nil, fmt.Errorf("invalid PFANT spectrum metadata or block count")
	}
	if len(header.Title) > modTitleSize || strings.ContainsAny(header.Title, "\r\n") {
		return nil, fmt.Errorf("PFANT spectrum title must fit on one line in %d bytes", modTitleSize)
	}
	return &SpectrumFileWriter{writers: writers, header: header, count: blockCount, previous: header.StartAngstrom}, nil
}

// WriteBlock writes the next interval. An output or formatting error is
// terminal and may leave partial files. A rejected wavelength grid can be
// corrected and retried because validation happens before any writes.
func (w *SpectrumFileWriter) WriteBlock(block SpectrumBlock) error {
	if w.err != nil {
		return w.err
	}
	if w.next >= w.count {
		return fmt.Errorf("too many PFANT spectrum blocks")
	}
	previous, err := w.validateBlock(block, w.next, w.previous)
	if err != nil {
		return err
	}
	if err := w.writeBlock(block, w.next); err != nil {
		w.err = err
		return err
	}
	w.next++
	w.previous = previous
	return nil
}

// Finish reports whether all promised blocks were written.
func (w *SpectrumFileWriter) Finish() error {
	if w.err != nil {
		return w.err
	}
	if w.next != w.count || w.count == 0 {
		return fmt.Errorf("wrote %d of %d PFANT spectrum blocks", w.next, w.count)
	}
	return nil
}

func (w *SpectrumFileWriter) validateBlock(block SpectrumBlock, index int, start float64) (float64, error) {
	waves := block.WavelengthsAngstrom
	n := len(waves)
	final := index+1 == w.count
	if n == 0 || n > maxSpectrumBlockSamples || (!final && n < 2) ||
		len(block.Flux) != n || len(block.Continuum) != n || len(block.Normalized) != n {
		return 0, fmt.Errorf("invalid PFANT spectrum dimensions in block %d", index+1)
	}
	step := w.header.StepAngstrom
	for j, wave := range waves {
		want := start + float64(step*float64(j))
		if math.IsNaN(wave) || math.IsInf(wave, 0) || math.Abs(wave-want) > step*1e-6 ||
			(j > 0 && wave <= waves[j-1]) {
			return 0, fmt.Errorf("invalid wavelength in PFANT spectrum block %d at sample %d", index+1, j)
		}
	}
	end := waves[n-1]
	if final && (end > w.header.EndAngstrom+step*0.0005 || w.header.EndAngstrom-end >= step) {
		return 0, fmt.Errorf("PFANT spectrum blocks do not cover the requested end wavelength")
	}
	return end, nil
}

func (w *SpectrumFileWriter) writeBlock(block SpectrumBlock, index int) error {
	record, err := spectrumHeader(w.header, block.WavelengthsAngstrom, w.count)
	if err != nil {
		return err
	}
	for _, output := range []struct {
		writer io.Writer
		values []float64
		scale  float64
	}{{w.writers.Line, block.Flux, 1e5}, {w.writers.Continuum, block.Continuum, 1e5}, {w.writers.Normalized, block.Normalized, 1}} {
		if output.writer == nil {
			continue
		}
		w.row = w.row[:0]
		for j, value := range output.values {
			w.row, err = appendSpectrumFixed(w.row, value*output.scale, 15, 5, true)
			if err != nil {
				return fmt.Errorf("PFANT spectrum block %d sample %d: %w", index+1, j, err)
			}
		}
		w.row = append(w.row, '\n')
		if err := writeSpectrumRecord(output.writer, record); err != nil {
			return err
		}
		if err := writeSpectrumRecord(output.writer, w.row); err != nil {
			return err
		}
	}
	return nil
}

func spectrumHeader(header SpectrumFileHeader, wavelengths []float64, blockCount int) ([]byte, error) {
	var err error
	record := fmt.Appendf(nil, "%5d%-20s", blockCount, header.Title)
	stellar := [...]float64{5040 / header.TemperatureK, header.LogGravityCGS, header.AbundanceOffsetDex, header.HeliumAbundance, 0}
	for _, field := range stellar {
		record, err = appendSpectrumFixed(record, field, 15, 5, false)
		if err != nil {
			return nil, err
		}
	}
	bounds := [...]float64{header.StartAngstrom, header.EndAngstrom, wavelengths[0], wavelengths[len(wavelengths)-1]}
	for _, field := range bounds {
		record, err = appendSpectrumFixed(record, field, 10, 1, false)
		if err != nil {
			return nil, err
		}
	}
	record = fmt.Appendf(record, "%10d", len(wavelengths))
	for _, field := range [...]float64{header.StepAngstrom, header.PlotScaleX, header.PlotScaleY, header.FWHMAngstrom} {
		record, err = appendSpectrumFixed(record, field, 15, 5, false)
		if err != nil {
			return nil, err
		}
	}
	return append(record, '\n'), nil
}

func appendSpectrumFixed(dst []byte, value float64, width, digits int, requireSeparator bool) ([]byte, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) >= 1e15 {
		return nil, fmt.Errorf("invalid PFANT spectrum field %g", value)
	}
	var scratch [32]byte
	field := strconv.AppendFloat(scratch[:0], value, 'f', digits, 64)
	if len(field) > width || (requireSeparator && len(field) == width) {
		return nil, fmt.Errorf("PFANT spectrum value %g does not fit in width %d", value, width)
	}
	const spaces = "               "
	dst = append(dst, spaces[:width-len(field)]...)
	return append(dst, field...), nil
}

func writeSpectrumRecord(w io.Writer, record []byte) error {
	n, err := w.Write(record)
	if err == nil && n != len(record) {
		return io.ErrShortWrite
	}
	return err
}

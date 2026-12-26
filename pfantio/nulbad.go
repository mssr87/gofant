// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's nulbad spectrum reader and writer.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/nulbad.f90#L129-L198
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/nulbad.f90#L292-L305

package pfantio

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/spectrum"
)

const (
	maxSpectrumBlocks       = 25000
	maxSpectrumBlockSamples = 100000
)

// LegacySpectrum is one PFANT flux column and its nulbad header metadata.
// ThetaEffective is 5040 divided by the effective temperature in kelvins.
// Spectrum.Values retains the numeric scale stored in the input file.
type LegacySpectrum struct {
	Title                                             string
	ThetaEffective, LogGravityCGS, AbundanceOffsetDex float64
	EndAngstrom                                       float64
	Spectrum                                          spectrum.Uniform
}

// ReadLegacySpectrum reads one flux.spec, flux.cont, or flux.norm stream.
// PFANT stores each shared endpoint twice. The later block supplies the
// kept value. Wavelengths follow the original start, sample count and step.
func ReadLegacySpectrum(r io.Reader) (LegacySpectrum, error) {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, maxSpectrumBlockSamples*15+2)
	var file LegacySpectrum
	var count int
	for index := 0; index == 0 || index < count; index++ {
		header, blocks, samples, err := readLegacySpectrumHeader(scan)
		if err != nil {
			return LegacySpectrum{}, fmt.Errorf("spectrum block %d header: %w", index+1, err)
		}
		if index == 0 {
			count, file = blocks, header
		} else if blocks != count || header.Title != file.Title ||
			header.ThetaEffective != file.ThetaEffective || header.LogGravityCGS != file.LogGravityCGS ||
			header.AbundanceOffsetDex != file.AbundanceOffsetDex || header.EndAngstrom != file.EndAngstrom ||
			header.Spectrum.StartAngstrom != file.Spectrum.StartAngstrom || header.Spectrum.StepAngstrom != file.Spectrum.StepAngstrom {
			return LegacySpectrum{}, fmt.Errorf("inconsistent metadata in spectrum block %d", index+1)
		}
		if index+1 < count && samples < 2 {
			return LegacySpectrum{}, fmt.Errorf("spectrum block %d needs at least two samples", index+1)
		}
		keep := samples
		if index+1 < count {
			keep--
		}
		values, err := readLegacySpectrumValues(scan, file.Spectrum.Values, samples, keep)
		if err != nil {
			return LegacySpectrum{}, fmt.Errorf("spectrum block %d: %w", index+1, err)
		}
		file.Spectrum.Values = values
	}
	return file, nil
}

func readLegacySpectrumHeader(scan *bufio.Scanner) (LegacySpectrum, int, int, error) {
	if !scan.Scan() {
		return LegacySpectrum{}, 0, 0, spectrumScanError(scan)
	}
	row := scan.Text()
	if len(row) < 210 {
		return LegacySpectrum{}, 0, 0, fmt.Errorf("short fixed-width record")
	}
	blocks, err := strconv.Atoi(strings.TrimSpace(row[:5]))
	if err != nil || blocks < 1 || blocks > maxSpectrumBlocks {
		return LegacySpectrum{}, 0, 0, fmt.Errorf("invalid block count %q", row[:5])
	}
	samples, err := strconv.Atoi(strings.TrimSpace(row[140:150]))
	if err != nil || samples < 1 || samples > maxSpectrumBlockSamples {
		return LegacySpectrum{}, 0, 0, fmt.Errorf("invalid sample count %q", row[140:150])
	}
	file := LegacySpectrum{Title: strings.TrimRight(strings.ReplaceAll(row[5:25], "\x00", " "), " ")}
	for _, field := range []struct {
		text   string
		digits int
		value  *float64
	}{
		{row[25:40], 5, &file.ThetaEffective},
		{row[40:55], 5, &file.LogGravityCGS},
		{row[55:70], 5, &file.AbundanceOffsetDex},
		{row[100:110], 1, &file.Spectrum.StartAngstrom},
		{row[110:120], 1, &file.EndAngstrom},
		{row[150:165], 5, &file.Spectrum.StepAngstrom},
	} {
		*field.value, err = absoruNumber(field.text, field.digits)
		if err != nil {
			return LegacySpectrum{}, 0, 0, err
		}
	}
	if file.Spectrum.StartAngstrom <= 0 || file.Spectrum.StepAngstrom <= 0 || file.EndAngstrom < file.Spectrum.StartAngstrom {
		return LegacySpectrum{}, 0, 0, fmt.Errorf("invalid wavelength bounds or step")
	}
	return file, blocks, samples, nil
}

func readLegacySpectrumValues(scan *bufio.Scanner, dst []float64, samples, keep int) ([]float64, error) {
	for index := 0; index < samples; {
		if !scan.Scan() {
			return nil, spectrumScanError(scan)
		}
		row, _, _ := bytes.Cut(scan.Bytes(), []byte("!"))
		for field := range bytes.FieldsFuncSeq(row, catalogSeparator) {
			value, err := absoruNumber(string(field), 0)
			if err != nil {
				return nil, fmt.Errorf("sample %d: %w", index+1, err)
			}
			if index < keep {
				dst = append(dst, value)
			}
			index++
			if index == samples {
				break
			}
		}
	}
	return dst, nil
}

func spectrumScanError(scan *bufio.Scanner) error {
	if err := scan.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

// WriteNulbadSpectrum writes nulbad's two legacy headers followed by
// wavelength and value columns in round-trip decimal text.
func WriteNulbadSpectrum(w io.Writer, source LegacySpectrum, result spectrum.Result) error {
	n := len(result.Values)
	if n == 0 || n > 999999 || n != len(result.WavelengthsAngstrom) ||
		len(source.Title) > modTitleSize || strings.ContainsAny(source.Title, "\r\n\x00") {
		return fmt.Errorf("invalid nulbad spectrum dimensions or title")
	}
	if source.Spectrum.StartAngstrom <= 0 || source.EndAngstrom < source.Spectrum.StartAngstrom ||
		result.StepAngstrom <= 0 || result.FWHMAngstrom < 0 {
		return fmt.Errorf("invalid nulbad wavelength bounds, step, or width")
	}
	header := fmt.Appendf(nil, "#%-20sTef=", source.Title)
	var err error
	for _, field := range []struct {
		value         float64
		width, digits int
		suffix        string
	}{
		{source.ThetaEffective, 6, 3, " log g="},
		{source.LogGravityCGS, 4, 1, " [M/H]="},
		{source.AbundanceOffsetDex, 5, 2, "\n"},
	} {
		header, err = appendSpectrumFixed(header, field.value, field.width, field.digits, false)
		if err != nil {
			return err
		}
		header = append(header, field.suffix...)
	}
	header = fmt.Appendf(header, "#%6d  0. 0. 1. 1. Lzero =", n)
	for _, field := range []struct {
		value  float64
		width  int
		suffix string
	}{
		{source.Spectrum.StartAngstrom, 10, "  Lfin ="},
		{source.EndAngstrom, 10, "  PAS ="},
		{result.StepAngstrom, 5, "  FWHM ="},
		{result.FWHMAngstrom, 5, "\n"},
	} {
		header, err = appendSpectrumFixed(header, field.value, field.width, 2, false)
		if err != nil {
			return err
		}
		header = append(header, field.suffix...)
	}
	for i, wavelength := range result.WavelengthsAngstrom {
		if wavelength <= 0 || (i > 0 && wavelength <= result.WavelengthsAngstrom[i-1]) ||
			!finiteSpectrumNumber(wavelength) || !finiteSpectrumNumber(result.Values[i]) {
			return fmt.Errorf("invalid nulbad output sample %d", i+1)
		}
	}

	buffer := bufio.NewWriter(w)
	if _, err := buffer.Write(header); err != nil {
		return err
	}
	var storage [64]byte
	for i, wavelength := range result.WavelengthsAngstrom {
		row := strconv.AppendFloat(storage[:0], wavelength, 'g', -1, 64)
		row = append(row, ' ')
		row = strconv.AppendFloat(row, result.Values[i], 'g', -1, 64)
		row = append(row, '\n')
		if _, err := buffer.Write(row); err != nil {
			return err
		}
	}
	return buffer.Flush()
}

func finiteSpectrumNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

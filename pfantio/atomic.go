// SPDX-License-Identifier: GPL-3.0-or-later
//
// Formats derived from PFANT's read_atoms, read_partit, and read_abonds.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90

package pfantio

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/mssr87/gofant/atomic"
)

// ReadAtomicTransitions reads the PFANT atoms.dat records in catalog order.
func ReadAtomicTransitions(r io.Reader) ([]atomic.Transition, error) {
	lines := atomicRecords{scan: bufio.NewScanner(r), kind: "atoms"}
	var result []atomic.Transition
	symbols := make(map[string]string)
	for {
		header, err := lines.readBytes(14)
		if err != nil {
			return nil, err
		}
		symbol, known := symbols[string(header[:2])]
		if !known {
			symbol = strings.ToUpper(string(bytes.TrimSpace(header[:2])))
			symbols[string(header[:2])] = symbol
		}
		stage := int(header[2]) - '0'
		if (stage != 1 && stage != 2) || symbol == "" {
			return nil, fmt.Errorf("atoms line %d: invalid element or ionization stage", lines.line)
		}
		wavelength, err := absoruNumber(string(header[4:14]), 3)
		if err != nil || wavelength <= 0 {
			return nil, fmt.Errorf("atoms line %d: invalid wavelength", lines.line)
		}
		row, err := lines.readBytes(1)
		if err != nil {
			return nil, err
		}
		var fields [8][]byte
		count := 0
		for field := range bytes.FieldsFuncSeq(row, catalogSeparator) {
			fields[count] = field
			count++
			if count == len(fields) {
				break
			}
		}
		if count < len(fields) {
			return nil, fmt.Errorf("atoms line %d: expected eight fields", lines.line)
		}
		var values [6]float64
		for i := range values {
			values[i], err = absoruNumber(string(fields[i]), 0)
			if err != nil {
				return nil, fmt.Errorf("atoms line %d: %w", lines.line, err)
			}
		}
		last, err := strconv.Atoi(string(fields[7]))
		if err != nil || (last != 0 && last != 1) {
			return nil, fmt.Errorf("atoms line %d: invalid end flag", lines.line)
		}
		result = append(result, atomic.Transition{
			Element: symbol, IonizationStage: stage, WavelengthAngstrom: wavelength,
			ExcitationEV: values[0], LogGF: values[1], HydrogenBroadening: values[2],
			RadiativeDamping: values[3], ElectronBroadening: values[4], WingRadiusAngstrom: values[5],
		})
		if last == 1 {
			return result, nil
		}
	}
}

// ReadAtomicPartitions reads PFANT partit.dat tables keyed by uppercase
// element symbol.
func ReadAtomicPartitions(r io.Reader) (map[string]atomic.PartitionTable, error) {
	lines := atomicRecords{scan: bufio.NewScanner(r), kind: "partit"}
	result := make(map[string]atomic.PartitionTable)
	for {
		row, err := lines.read(45)
		if err != nil {
			return nil, err
		}
		if len(row) >= 80 && row[79] == '1' {
			return result, nil
		}
		symbol := strings.ToUpper(strings.TrimSpace(row[:2]))
		count, err := strconv.Atoi(strings.TrimSpace(row[12:15]))
		if err != nil || count < 3 || count > 63 || symbol == "" {
			return nil, fmt.Errorf("partit line %d: invalid element or theta count", lines.line)
		}
		var fields [5]float64
		for i, field := range []string{row[2:7], row[7:12], row[15:25], row[25:35], row[35:45]} {
			fields[i], err = absoruNumber(field, 2)
			if err != nil {
				return nil, fmt.Errorf("partit line %d: %w", lines.line, err)
			}
		}
		table := atomic.PartitionTable{
			StartTheta: fields[0], StepTheta: fields[1], AtomicMass: fields[2],
			IonizationEV: [2]float64{fields[3], fields[4]},
		}
		for i := range table.LogPartition {
			table.LogPartition[i] = make([]float64, count)
		}
		for first := 0; first < 3*count; first += 13 {
			width := min(13, 3*count-first)
			record, err := lines.read(width * 6)
			if err != nil {
				return nil, err
			}
			for j := range width {
				value, err := absoruNumber(record[j*6:j*6+6], 4)
				if err != nil {
					return nil, fmt.Errorf("partit line %d: %w", lines.line, err)
				}
				k := first + j
				table.LogPartition[k%3][k/3] = value
			}
		}
		if _, exists := result[symbol]; exists {
			return nil, fmt.Errorf("duplicate partition table for %s", symbol)
		}
		result[symbol] = table
	}
}

// ReadAtomicAbundances reads PFANT abonds.dat as number ratios to hydrogen.
// The abundance offset in dex corresponds to PFANT's main_afstar.
func ReadAtomicAbundances(r io.Reader, offsetDex float64) (map[string]float64, error) {
	scale := math.Pow(10, offsetDex)
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("invalid atomic abundance offset")
	}
	return readAtomicAbundances(r, scale, nil)
}

func readAtomicAbundances(r io.Reader, scale float64, logarithmic map[string]float64) (map[string]float64, error) {
	lines := atomicRecords{scan: bufio.NewScanner(r), kind: "abonds"}
	result := make(map[string]float64)
	for {
		row, err := lines.read(1)
		if err != nil {
			return nil, err
		}
		if row[0] == '1' {
			return result, nil
		}
		if len(row) < 9 {
			return nil, fmt.Errorf("abonds line %d: short abundance record", lines.line)
		}
		symbol := strings.ToUpper(strings.TrimSpace(row[1:3]))
		value, err := absoruNumber(row[3:9], 3)
		if err != nil || symbol == "" {
			return nil, fmt.Errorf("abonds line %d: invalid element or abundance", lines.line)
		}
		abundance := math.Pow(10, value-12) * scale
		if _, exists := result[symbol]; exists || math.IsInf(abundance, 0) || math.IsNaN(abundance) {
			return nil, fmt.Errorf("abonds line %d: duplicate element or invalid abundance", lines.line)
		}
		result[symbol] = abundance
		if logarithmic != nil {
			logarithmic[symbol] = value
		}
	}
}

type atomicRecords struct {
	scan *bufio.Scanner
	kind string
	line int
}

func (records *atomicRecords) read(width int) (string, error) {
	row, err := records.readBytes(width)
	return string(row), err
}

// readBytes borrows the scanner buffer until the next read.
func (records *atomicRecords) readBytes(width int) ([]byte, error) {
	records.line++
	if !records.scan.Scan() {
		err := records.scan.Err()
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("%s line %d: %w", records.kind, records.line, err)
	}
	row := records.scan.Bytes()
	if len(row) < width {
		return nil, fmt.Errorf("%s line %d: short record", records.kind, records.line)
	}
	return row, nil
}

func catalogSeparator(r rune) bool {
	return r == ',' || unicode.IsSpace(r)
}

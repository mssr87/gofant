// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's read_molecules routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L5759-L6050

package pfantio

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/molecular"
)

const maxMolecularSpecies = 80

// ReadMolecularCatalog reads one PFANT molecular line file in catalog order.
// A caller can concatenate the results of multiple files in mollist order.
func ReadMolecularCatalog(r io.Reader) ([]molecular.Species, error) {
	records := atomicRecords{scan: bufio.NewScanner(r), kind: "molecules"}
	counts, err := molecularList(&records, 1)
	if err != nil {
		return nil, err
	}
	count, err := strconv.Atoi(counts[0])
	if err != nil || count < 1 || count > maxMolecularSpecies {
		return nil, fmt.Errorf("invalid molecule count %q", counts[0])
	}
	if _, err := records.read(0); err != nil {
		return nil, err
	}
	bands, err := molecularList(&records, count)
	if err != nil {
		return nil, err
	}
	result := make([]molecular.Species, count)
	for i := range result {
		n, err := strconv.Atoi(bands[i])
		if err != nil || n < 1 || n > 2000 {
			return nil, fmt.Errorf("invalid molecular band count %q", bands[i])
		}
		result[i], err = readMolecularSpecies(&records, n)
		if err != nil {
			return nil, fmt.Errorf("molecule %d: %w", i+1, err)
		}
	}
	return result, nil
}

func readMolecularSpecies(records *atomicRecords, bandCount int) (molecular.Species, error) {
	title, err := records.read(1)
	if err != nil {
		return molecular.Species{}, err
	}
	sections := strings.Split(title, "#")
	if len(sections) > 3 {
		return molecular.Species{}, fmt.Errorf("invalid molecular title %q", title)
	}
	elements, err := moleculeElements(sections)
	if err != nil {
		return molecular.Species{}, err
	}
	properties, err := molecularNumbers(records, 9)
	if err != nil {
		return molecular.Species{}, err
	}
	if _, err := records.read(0); err != nil { // unused legacy coefficient record
		return molecular.Species{}, err
	}
	if _, err := molecularList(records, 1); err != nil { // spin belongs to the input file metadata
		return molecular.Species{}, err
	}
	spec := molecular.Species{
		Name: strings.TrimSpace(sections[0]), Elements: elements,
		OscillatorStrength: properties[0], DissociationEV: properties[1], MassAMU: properties[2],
		ComponentMassAMU: [2]float64{properties[3], properties[4]}, ComponentPartition: [2]float64{properties[5], properties[6]},
		ElectronicTermPerCM: properties[7], Symmetry: properties[8], Bands: make([]molecular.Band, bandCount),
	}
	var columns [5][]float64
	for i := range columns {
		columns[i], err = molecularNumbers(records, bandCount)
		if err != nil {
			return molecular.Species{}, err
		}
	}
	for i := range spec.Bands {
		band := &spec.Bands[i]
		band.FranckCondon, band.VibrationalTermPerCM, band.RotationalPerCM = columns[0][i], columns[1][i], columns[2][i]
		band.CentrifugalDistortionPerCM, band.Scale = columns[3][i]*float64(float32(1e-6)), columns[4][i]
		for {
			line, flag, err := readMolecularTransition(records, i == bandCount-1)
			if err != nil {
				return molecular.Species{}, err
			}
			band.Lines = append(band.Lines, line)
			if flag != 0 {
				break
			}
		}
	}
	return spec, nil
}

// A transition can span multiple records. Consume tokens before advancing the
// scanner so the common single-record case needs no field slice or string copy.
func readMolecularTransition(records *atomicRecords, finalBand bool) (molecular.Transition, int, error) {
	var values [3]float64
	var fieldIndex, flag int
	valid := true
	for fieldIndex < 5 {
		row, err := records.readBytes(0)
		if err != nil {
			return molecular.Transition{}, 0, err
		}
		data, _, _ := bytes.Cut(row, []byte("!"))
		for field := range bytes.FieldsFuncSeq(data, catalogSeparator) {
			switch fieldIndex {
			case 0, 1, 2:
				values[fieldIndex], err = absoruNumber(string(field), 0)
			case 4:
				flag, err = strconv.Atoi(string(field))
			}
			valid = valid && err == nil
			fieldIndex++
			if fieldIndex == 5 {
				break
			}
		}
	}
	if !valid || values[0] <= 0 || (flag != 0 && flag != 1 && flag != 9) ||
		(flag != 0 && (flag == 9) != finalBand) {
		return molecular.Transition{}, 0, fmt.Errorf("invalid molecular line or band marker at line %d", records.line)
	}
	return molecular.Transition{WavelengthAngstrom: values[0], HonlLondon: values[1], J: values[2]}, flag, nil
}

func molecularList(records *atomicRecords, count int) ([]string, error) {
	values := make([]string, 0, count)
	for len(values) < count {
		row, err := records.read(0)
		if err != nil {
			return nil, err
		}
		data, _, _ := strings.Cut(row, "!")
		fields := strings.Fields(strings.ReplaceAll(data, ",", " "))
		values = append(values, fields[:min(len(fields), count-len(values))]...)
	}
	return values, nil
}

func molecularNumbers(records *atomicRecords, count int) ([]float64, error) {
	fields, err := molecularList(records, count)
	if err != nil {
		return nil, err
	}
	values := make([]float64, count)
	for i, field := range fields {
		values[i], err = absoruNumber(field, 0)
		if err != nil {
			return nil, fmt.Errorf("molecules line %d: %w", records.line, err)
		}
	}
	return values, nil
}

func moleculeElements(sections []string) ([2]string, error) {
	if len(sections) >= 2 {
		fields := strings.FieldsFunc(strings.ToUpper(sections[1]), func(r rune) bool {
			return r < 'A' || r > 'Z'
		})
		if len(fields) == 2 && len(fields[0]) <= 2 && len(fields[1]) <= 2 {
			return [2]string{fields[0], fields[1]}, nil
		}
		if len(fields) != 0 {
			return [2]string{}, fmt.Errorf("expected two molecular element symbols in %q", sections[1])
		}
	}
	// PFANT accepts these formula prefixes in older titles without symbols.
	formulae := [...]struct {
		formula  string
		elements [2]string
	}{
		{"MGH", [2]string{"MG", "H"}}, {"C2", [2]string{"C", "C"}}, {"CN", [2]string{"C", "N"}},
		{"CH", [2]string{"C", "H"}}, {"13CH", [2]string{"A", "H"}}, {"12C16O", [2]string{"C", "O"}},
		{"NH", [2]string{"N", "H"}}, {"OH", [2]string{"O", "H"}}, {"FEH", [2]string{"FE", "H"}},
		{"TIO", [2]string{"TI", "O"}},
	}
	title := strings.ToUpper(strings.TrimSpace(sections[0]))
	var result [2]string
	for _, candidate := range formulae {
		index := strings.Index(title, candidate.formula)
		if index == 0 || (index > 0 && (title[index-1] == ' ' || title[index-1] == '\t')) {
			if result[0] != "" {
				return [2]string{}, fmt.Errorf("ambiguous molecular formula in %q", sections[0])
			}
			result = candidate.elements
		}
	}
	if result[0] == "" {
		return [2]string{}, fmt.Errorf("missing molecular element symbols in %q", sections[0])
	}
	return result, nil
}

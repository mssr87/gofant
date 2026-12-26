// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's internal_read_dissoc.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4150-L4279

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/equilibrium"
)

// ReadDissociationTable reads PFANT dissoc.dat, including its solver controls.
func ReadDissociationTable(r io.Reader) (equilibrium.DissociationTable, error) {
	lines := atomicRecords{scan: bufio.NewScanner(r), kind: "dissoc"}
	readWords := func(count int) ([]string, error) {
		row, err := lines.read(1)
		if err != nil {
			return nil, err
		}
		fields := strings.Fields(row)
		if len(fields) < count {
			return nil, fmt.Errorf("dissoc line %d: expected %d fields", lines.line, count)
		}
		return fields, nil
	}
	row, err := readWords(4)
	if err != nil {
		return equilibrium.DissociationTable{}, err
	}
	count, errCount := strconv.Atoi(row[0])
	iterations, errIterations := strconv.Atoi(row[1])
	tolerance, errTolerance := absoruNumber(row[2], 0)
	damp, errDamp := absoruNumber(row[3], 0)
	if errCount != nil || errIterations != nil || errTolerance != nil || errDamp != nil ||
		count < 2 || count > 50 || iterations < 1 || tolerance <= 0 {
		return equilibrium.DissociationTable{}, fmt.Errorf("invalid dissoc header")
	}
	table := equilibrium.DissociationTable{
		MaxIterations: iterations, Tolerance: tolerance, DampUpdates: damp > 0,
		Elements: make([]equilibrium.DissociationElement, count),
	}
	for i := range table.Elements {
		fields, err := readWords(6)
		if err != nil {
			return equilibrium.DissociationTable{}, err
		}
		number, errNumber := strconv.Atoi(fields[1])
		ionization, errIonization := absoruNumber(fields[2], 0)
		neutral, errNeutral := strconv.Atoi(fields[3])
		ion, errIon := strconv.Atoi(fields[4])
		abundance, errAbundance := absoruNumber(fields[5], 0)
		if errNumber != nil || errIonization != nil || errNeutral != nil || errIon != nil || errAbundance != nil {
			return equilibrium.DissociationTable{}, fmt.Errorf("invalid dissoc element at line %d", lines.line)
		}
		table.Elements[i] = equilibrium.DissociationElement{
			Symbol: strings.ToUpper(fields[0]), AtomicNumber: number, IonizationEV: ionization,
			NeutralWeight: neutral, IonWeight: ion, LogAbundanceRelativeToHydrogen: abundance,
		}
	}
	for {
		row, err := lines.read(0)
		if err != nil {
			return equilibrium.DissociationTable{}, err
		}
		if len(row) <= 67 || row[67] == ' ' || row[67] == '0' {
			if len(row) < 68 && strings.TrimSpace(row) != "" {
				return equilibrium.DissociationTable{}, fmt.Errorf("short dissoc molecule at line %d", lines.line)
			}
			return table, nil
		}
		count, err := strconv.Atoi(row[67:68])
		if err != nil || count < 1 || count > 4 || len(row) < 68+3*count || len(table.Molecules) == 600 {
			return equilibrium.DissociationTable{}, fmt.Errorf("invalid dissoc molecule at line %d", lines.line)
		}
		molecule := equilibrium.DissociationMolecule{
			Name: strings.TrimSpace(row[:3]), Constituents: make([]equilibrium.DissociationConstituent, count),
		}
		left, right := 8, 19
		for i := range molecule.Coefficients {
			value, err := absoruNumber(row[left:right], 5)
			if err != nil {
				return equilibrium.DissociationTable{}, fmt.Errorf("dissoc molecule %s: %w", molecule.Name, err)
			}
			molecule.Coefficients[i] = value
			left, right = right, right+12
		}
		for i := range molecule.Constituents {
			start := 68 + 3*i
			number, errNumber := strconv.Atoi(strings.TrimSpace(row[start : start+2]))
			count, errCount := strconv.Atoi(row[start+2 : start+3])
			if errNumber != nil || errCount != nil || count < 1 {
				return equilibrium.DissociationTable{}, fmt.Errorf("invalid constituent of dissoc molecule %s", molecule.Name)
			}
			molecule.Constituents[i] = equilibrium.DissociationConstituent{AtomicNumber: number, Count: count}
		}
		table.Molecules = append(table.Molecules, molecule)
	}
}

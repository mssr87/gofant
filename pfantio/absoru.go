// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's read_absoru2 routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L5202-L5271

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/equilibrium"
)

// ReadIonizationTable reads the composition and ionization records at the
// beginning of a PFANT absoru2 file. The following records hold continuum
// opacity data.
func ReadIonizationTable(r io.Reader) (equilibrium.IonizationTable, error) {
	scan := bufio.NewScanner(r)
	lineNumber := 0
	read := func(width int) (string, error) {
		if !scan.Scan() {
			if err := scan.Err(); err != nil {
				return "", err
			}
			return "", fmt.Errorf("absoru2 line %d: %w", lineNumber+1, io.ErrUnexpectedEOF)
		}
		lineNumber++
		line := scan.Text()
		if len(line) < width {
			line += strings.Repeat(" ", width-len(line))
		}
		return line, nil
	}
	number := func(field string, digits int) (float64, error) {
		value, err := absoruNumber(field, digits)
		if err != nil {
			return 0, fmt.Errorf("absoru2 line %d: %w", lineNumber, err)
		}
		return value, nil
	}

	header, err := read(30)
	if err != nil {
		return equilibrium.IonizationTable{}, err
	}
	metals, err := number(header[:15], 7)
	if err != nil {
		return equilibrium.IonizationTable{}, err
	}
	helium, err := number(header[15:30], 7)
	if err != nil {
		return equilibrium.IonizationTable{}, err
	}
	counts, err := read(4)
	if err != nil {
		return equilibrium.IonizationTable{}, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(counts[:2]))
	if err != nil || count < 1 || count > 30 {
		return equilibrium.IonizationTable{}, fmt.Errorf("absoru2 line %d: invalid metal count %q", lineNumber, counts[:2])
	}

	table := equilibrium.IonizationTable{HeliumPerHydrogen: helium, MetalsPerHydrogen: metals, Metals: make([]equilibrium.Metal, count)}
	for i := range table.Metals {
		row, err := read(38)
		if err != nil {
			return equilibrium.IonizationTable{}, err
		}
		stages, err := strconv.Atoi(strings.TrimSpace(row[3:6]))
		if err != nil || stages < 0 || stages > 9 {
			return equilibrium.IonizationTable{}, fmt.Errorf("absoru2 line %d: invalid ionization stage count %q", lineNumber, row[3:6])
		}
		abundance, err := number(row[6:22], 5)
		if err != nil {
			return equilibrium.IonizationTable{}, err
		}
		mass, err := number(row[22:38], 5)
		if err != nil {
			return equilibrium.IonizationTable{}, err
		}
		metal := &table.Metals[i]
		metal.LogAbundance, metal.AtomicMass = abundance, mass
		metal.Ionization = make([]equilibrium.IonizationStage, stages)
		for j := range metal.Ionization {
			row, err := read(38)
			if err != nil {
				return equilibrium.IonizationTable{}, err
			}
			energy, err := number(row[6:22], 5)
			if err != nil {
				return equilibrium.IonizationTable{}, err
			}
			partition, err := number(row[22:38], 5)
			if err != nil {
				return equilibrium.IonizationTable{}, err
			}
			metal.Ionization[j] = equilibrium.IonizationStage{EnergyEV: energy, LogPartitionFactor: partition}
		}
	}
	return table, nil
}

func absoruNumber(field string, digits int) (float64, error) {
	// Ordinary list-directed decimals need no Fortran normalization.
	if digits == 0 && field != "" {
		decimal := true
		for i := range len(field) {
			c := field[i]
			if c != '.' && (c < '0' || c > '9') && !(i == 0 && (c == '+' || c == '-')) {
				decimal = false
				break
			}
		}
		if decimal {
			value, err := strconv.ParseFloat(field, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid number %q", field)
			}
			return value, nil
		}
	}
	// Fortran's formatted reads ignore blanks and supply the implied decimal
	// when the field lacks a point. An exponent may omit its letter.
	s := strings.ToLower(strings.ReplaceAll(field, " ", ""))
	s = strings.ReplaceAll(s, "d", "e")
	if s == "" {
		return 0, nil
	}
	i := strings.IndexByte(s, 'e')
	if i < 0 {
		if sign := strings.IndexAny(s[1:], "+-"); sign >= 0 {
			i = sign + 1
			s = s[:i] + "e" + s[i:]
		}
	}
	mantissa, exponent := s, 0
	if i >= 0 {
		mantissa = s[:i]
		var err error
		exponent, err = strconv.Atoi(s[i+1:])
		if err != nil {
			return 0, fmt.Errorf("invalid exponent in %q", field)
		}
	}
	if !strings.Contains(mantissa, ".") {
		exponent -= digits
	}
	value, err := strconv.ParseFloat(mantissa+"e"+strconv.Itoa(exponent), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("invalid number %q", field)
	}
	return value, nil
}

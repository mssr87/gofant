// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	_ "embed"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/equilibrium"
)

// The built-in template comes from the pinned PFANT auto_dissoc buffer, with
// zeros in the abundance column and without the original trailing padding.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L3996-L4102
//
//go:embed templates/dissociation.txt
var autoDissociationTemplate string

// ReadAbundancesAndDissociation reads unshifted atomic abundances from
// abonds.dat and the chemical equilibrium table from dissoc.dat. Pass nil
// for dissoc when the file is absent to fill PFANT's built-in template
// from abonds.dat. Apply any synthesis abundance offset later.
func ReadAbundancesAndDissociation(abonds, dissoc io.Reader) (map[string]float64, equilibrium.DissociationTable, error) {
	return ReadAbundancesAndDissociationWithAudit(abonds, dissoc, nil)
}

// ReadAbundancesAndDissociationWithAudit optionally writes PFANT's
// auto-dissoc.dat when dissoc is nil. Audit is ignored for an explicit table.
func ReadAbundancesAndDissociationWithAudit(abonds, dissoc io.Reader, audit io.Writer) (map[string]float64, equilibrium.DissociationTable, error) {
	var logarithmic map[string]float64
	if dissoc == nil {
		logarithmic = make(map[string]float64)
	}
	abundances, err := readAtomicAbundances(abonds, 1, logarithmic)
	if err != nil {
		return nil, equilibrium.DissociationTable{}, err
	}
	var table equilibrium.DissociationTable
	if dissoc == nil {
		var generated string
		generated, err = autoDissociation(logarithmic)
		if err == nil {
			table, err = ReadDissociationTable(strings.NewReader(generated))
		}
		if err == nil && audit != nil {
			err = writeSpectrumRecord(audit, []byte(generated))
		}
	} else {
		table, err = ReadDissociationTable(dissoc)
	}
	if err != nil {
		return nil, equilibrium.DissociationTable{}, err
	}
	return abundances, table, nil
}

func autoDissociation(abundances map[string]float64) (string, error) {
	records := strings.Split(autoDissociationTemplate, "\n")
	count, err := strconv.Atoi(strings.Fields(records[0])[0])
	if err != nil {
		return "", fmt.Errorf("parse PFANT dissociation template: %w", err)
	}
	for i := 1; i <= count; i++ {
		record := records[i]
		symbol := strings.TrimSpace(record[:2])
		if symbol == "H" {
			continue
		}
		abundance, ok := abundances[symbol]
		if !ok {
			return "", fmt.Errorf("PFANT dissociation fallback requires %s in abonds.dat", symbol)
		}
		// PFANT clamps the logarithm and writes it as F10.5 before reading
		// the generated table. Keep that rounding before applying any offset.
		field := strconv.FormatFloat(max(abundance-12, -99.99), 'f', 5, 64)
		if len(field) > 10 {
			return "", fmt.Errorf("PFANT dissociation abundance for %s does not fit F10.5", symbol)
		}
		records[i] = record[:30] + strings.Repeat(" ", 10-len(field)) + field + record[40:]
	}
	// PFANT writes 59 records of width 74, ending with two blank records.
	var output strings.Builder
	for _, record := range append(records, "") {
		fmt.Fprintf(&output, "%-74s\n", record)
	}
	return output.String(), nil
}

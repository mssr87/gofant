// SPDX-License-Identifier: GPL-3.0-or-later
//
// Formats derived from the pinned innewmarcs explanation and log_progress.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L153-L162
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L356-L381

package pfantio

import (
	"fmt"
	"io"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
)

// WriteInnewmarcsExplanation writes innewmarcs_explain.txt for a successful
// grid interpolation. Names label the grid and model files in the report.
// The selection's zero-based indices are written as one-based indices.
func WriteInnewmarcsExplanation(w io.Writer, selection atmosphere.Selection, gridName, modelName string) error {
	if w == nil || strings.ContainsAny(gridName+modelName, "\x00\r\n") {
		return fmt.Errorf("invalid innewmarcs explanation destination or filenames")
	}
	record := fmt.Appendf(nil, " innewmarcs grid file: '%s'\n innewmarcs output file: '%s'\n innewmarcs indexes: '",
		strings.TrimRight(gridName, " "), strings.TrimRight(modelName, " "))
	for _, index := range selection.Indices {
		if index < 0 {
			return fmt.Errorf("negative grid index %d", index)
		}
		record = appendDiagnosticI4(record, min(index, 9999)+1)
	}
	record = append(record, '\'', '\n')
	return writeSpectrumRecord(w, record)
}

// WriteProgress writes one PFANT progress.txt snapshot. Start with a fresh
// or truncated destination for each snapshot, as PFANT replaces the file.
// Counts that exceed the legacy field width are written as four asterisks.
func WriteProgress(w io.Writer, completed, total int) error {
	if w == nil || total < 1 || total > 999999 || completed < 0 || completed > total {
		return fmt.Errorf("invalid PFANT progress destination or counts (%d/%d)", completed, total)
	}
	var storage [10]byte
	record := appendDiagnosticI4(storage[:0], completed)
	record = append(record, '/')
	record = appendDiagnosticI4(record, total)
	record = append(record, '\n')
	return writeSpectrumRecord(w, record)
}

func appendDiagnosticI4(dst []byte, value int) []byte {
	if value > 9999 {
		return append(dst, "****"...)
	}
	return fmt.Appendf(dst, "%4d", value)
}

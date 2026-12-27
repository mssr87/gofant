// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/mssr87/gofant/molecular"
)

// WriteMolecularCatalog writes the synthesis data for a PFANT molecules.dat
// catalog. The caller owns the writer. An error can leave partial output.
func WriteMolecularCatalog(w io.Writer, species []molecular.Species) error {
	if len(species) == 0 || len(species) > maxMolecularSpecies {
		return fmt.Errorf("invalid molecular catalog species count %d", len(species))
	}
	out := bufio.NewWriter(w)
	if _, err := fmt.Fprintf(out, "%d\nGoFANT molecular catalog\n", len(species)); err != nil {
		return err
	}
	for _, entry := range species {
		if len(entry.Bands) == 0 || len(entry.Bands) > 2000 {
			return fmt.Errorf("invalid number of molecular bands for %q", entry.Name)
		}
		if _, err := fmt.Fprintf(out, " %d", len(entry.Bands)); err != nil {
			return err
		}
	}
	if err := out.WriteByte('\n'); err != nil {
		return err
	}
	for _, entry := range species {
		if strings.ContainsAny(entry.Name, "#\r\n") {
			return fmt.Errorf("invalid molecular name %q", entry.Name)
		}
		elements, err := moleculeElements([]string{entry.Name, strings.Join(entry.Elements[:], " ")})
		if err != nil || elements != entry.Elements {
			return fmt.Errorf("invalid molecular elements for %q", entry.Name)
		}
		if _, err := fmt.Fprintf(out, "%s # %s %s\n", entry.Name, elements[0], elements[1]); err != nil {
			return err
		}
		if err := writeMolecularNumbers(out, []float64{
			entry.OscillatorStrength, entry.DissociationEV, entry.MassAMU,
			entry.ComponentMassAMU[0], entry.ComponentMassAMU[1],
			entry.ComponentPartition[0], entry.ComponentPartition[1],
			entry.ElectronicTermPerCM, entry.Symmetry,
		}); err != nil {
			return err
		}
		// The synthesis reader consumes but does not use these legacy records.
		if _, err := out.WriteString("\n0\n"); err != nil {
			return err
		}
		for _, field := range [...]func(molecular.Band) float64{
			func(b molecular.Band) float64 { return b.FranckCondon },
			func(b molecular.Band) float64 { return b.VibrationalTermPerCM },
			func(b molecular.Band) float64 { return b.RotationalPerCM },
			func(b molecular.Band) float64 { return b.CentrifugalDistortionPerCM / float64(float32(1e-6)) },
			func(b molecular.Band) float64 { return b.Scale },
		} {
			values := make([]float64, len(entry.Bands))
			for i, band := range entry.Bands {
				values[i] = field(band)
			}
			if err := writeMolecularNumbers(out, values); err != nil {
				return err
			}
		}
		for i, band := range entry.Bands {
			if len(band.Lines) == 0 {
				return fmt.Errorf("molecular band %d in %q has no lines", i+1, entry.Name)
			}
			for j, line := range band.Lines {
				if !(line.WavelengthAngstrom > 0) || !molecularFinite(line.WavelengthAngstrom) ||
					!molecularFinite(line.HonlLondon) || !molecularFinite(line.J) || line.HonlLondon < 0 || line.J < 0 {
					return fmt.Errorf("invalid molecular transition in %q at band %d line %d", entry.Name, i+1, j+1)
				}
				flag := 0
				if j+1 == len(band.Lines) {
					flag = 1
					if i+1 == len(entry.Bands) {
						flag = 9
					}
				}
				if _, err := fmt.Fprintf(out, "%.17g %.17g %.17g - %d\n", line.WavelengthAngstrom, line.HonlLondon, line.J, flag); err != nil {
					return err
				}
			}
		}
	}
	return out.Flush()
}

func writeMolecularNumbers(out *bufio.Writer, values []float64) error {
	// Wrap long band tables into list-directed continuation records.
	const fieldsPerRecord = 12
	for i, value := range values {
		if !molecularFinite(value) {
			return fmt.Errorf("non-finite molecular catalog coefficient")
		}
		if _, err := fmt.Fprintf(out, " %.17g", value); err != nil {
			return err
		}
		if (i+1)%fieldsPerRecord == 0 || i+1 == len(values) {
			if err := out.WriteByte('\n'); err != nil {
				return err
			}
		}
	}
	return nil
}

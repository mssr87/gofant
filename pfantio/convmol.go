// SPDX-License-Identifier: GPL-3.0-or-later
//
// Output derived from the pinned PFANT convmol program.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/_convmol.f90

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/molecular"
)

// ConvmolFormat is one of the two output formats of PFANT's Fortran convmol.
type ConvmolFormat uint8

const (
	// ConvmolVALD3 writes PFANT's VALD3-shaped extended output, including
	// its placeholder oscillator strengths, energies and damping values.
	ConvmolVALD3 ConvmolFormat = iota
	// ConvmolLogGF writes the four diagnostic log(gf) columns.
	ConvmolLogGF
)

const valdHeader = "                                                                   Lande factors      Damping parameters\n" +
	"Elm Ion      WL_air(A)   log gf* E_low(eV) J lo  E_up(eV) J up  lower  upper   mean   Rad.  Stark  Waals\n"
const logGFHeader = "# gf_1 = qv'v'' * fel * sj'' * 8.8525E-13 * (Wavelength(in cm))**2\n" +
	"# gf_2 = gf_1 / (2*J'' + 1)\n# gf_3 = gf_2 * csc\n# gf_4 = gf_1 * csc\n#\n" +
	"# Wavelength(A)  log(gf_1)  log(gf_2)  log(gf_3)  log(gf_4)       SJ''       JJ''     qv'v''        fel        csc        gfm\n"

// WriteConvmol writes the selected transitions in catalog order using PFANT's
// molecular wing cutoff and inclusive wavelength bounds. The diagnostic
// format uses the outermost layer's temperature. Errors can leave partial output.
func WriteConvmol(w io.Writer, model atmosphere.Model, species []molecular.Species, startAngstrom, endAngstrom float64, format ConvmolFormat) error {
	if w == nil || !molecularFinite(startAngstrom) || !molecularFinite(endAngstrom) || startAngstrom <= 0 || startAngstrom >= endAngstrom {
		return fmt.Errorf("convmol requires a writer and an increasing positive wavelength range")
	}
	var header string
	switch format {
	case ConvmolVALD3:
		header = valdHeader
	case ConvmolLogGF:
		if len(model.Layers) == 0 || !molecularFinite(model.Layers[0].Theta) || model.Layers[0].Theta <= 0 {
			return fmt.Errorf("convmol log(gf) requires the outermost atmosphere layer temperature")
		}
		header = logGFHeader
	default:
		return fmt.Errorf("invalid convmol format %d", format)
	}

	out := bufio.NewWriter(w)
	if _, err := out.WriteString(header); err != nil {
		return err
	}
	for _, system := range species {
		var formula, isotopeFormula string
		for _, band := range system.Bands {
			for _, line := range band.Lines {
				wave := line.WavelengthAngstrom
				if !molecularFinite(wave) || wave <= 0 || !molecularFinite(line.J) || line.J < 0 {
					return fmt.Errorf("invalid rotational line in %q", system.Name)
				}
				radius := line.WingRadius()
				if wave < startAngstrom-radius || wave > endAngstrom+radius {
					continue
				}
				if format == ConvmolVALD3 {
					if formula == "" {
						var err error
						formula, isotopeFormula, err = convmolFormula(system.Elements)
						if err != nil {
							return err
						}
					}
					if err := writeConvmolVALD3(out, formula, isotopeFormula, line); err != nil {
						return err
					}
				} else if err := writeConvmolLogGF(out, model.Layers[0].Theta, system, band, line); err != nil {
					return err
				}
			}
		}
	}
	return out.Flush()
}

func convmolFormula(elements [2]string) (string, string, error) {
	isotopes := map[string]string{
		"MG": "(24)Mg", "H": "(1)H", "C": "(12)C", "N": "(14)N",
		"A": "(13)C", "FE": "(56)Fe", "TI": "(48)Ti", "O": "(16)O",
	}
	a, b := strings.ToUpper(elements[0]), strings.ToUpper(elements[1])
	if isotopes[a] == "" || isotopes[b] == "" {
		return "", "", fmt.Errorf("unsupported convmol elements %q", elements)
	}
	formula := a[:1] + strings.ToLower(a[1:])
	if a == b {
		formula += "2"
	} else {
		formula += b[:1] + strings.ToLower(b[1:])
	}
	return formula, isotopes[a] + isotopes[b], nil
}

func writeConvmolVALD3(out *bufio.Writer, formula, isotopes string, line molecular.Transition) error {
	// The pinned executable writes literal placeholder values here, even
	// though it computes log(gfm) before writing.
	blankTerm := "'" + strings.Repeat(" ", 90) + "'"
	_, err := fmt.Fprintf(out, "%-11s%s,  -2.000,  1.0000,%s, 99.0000,%s,99.000,99.000,99.000,10.000,99.000,  99.000,\n%s\n%s\n'%s%-14s'\n",
		"'"+formula+" 1',", convmolFixed(line.WavelengthAngstrom, 12, 3),
		convmolFixed(line.J-100, 5, 1), convmolFixed(line.J+100, 5, 1),
		blankTerm, blankTerm, strings.Repeat(" ", 143), isotopes)
	return err
}

func writeConvmolLogGF(out *bufio.Writer, theta float64, system molecular.Species, band molecular.Band, line molecular.Transition) error {
	gfm, csc, err := system.LineStrengthFactors(band, line, theta)
	if err != nil {
		return fmt.Errorf("%s: %w", system.Name, err)
	}
	gf2 := gfm / (2*line.J + 1)
	exponentField := func(value float64) string {
		field := asciiExponent(value, 5)
		if len(field) > 10 {
			field = strings.TrimPrefix(field, "0")
		}
		return convmolField(field, 10)
	}
	_, err = fmt.Fprintf(out, "  %s %s %s %s %s %s %s %s %s %s %s\n",
		convmolFixed(line.WavelengthAngstrom, 13, 3),
		convmolFixed(math.Log10(gfm), 10, 3), convmolFixed(math.Log10(gf2), 10, 3),
		convmolFixed(math.Log10(gf2*csc), 10, 3), convmolFixed(math.Log10(gfm*csc), 10, 3),
		convmolFixed(line.HonlLondon, 10, 3), convmolFixed(line.J, 10, 3),
		convmolFixed(band.FranckCondon, 10, 3), exponentField(system.OscillatorStrength),
		convmolFixed(csc, 10, 3), exponentField(gfm))
	return err
}

func convmolFixed(value float64, width, digits int) string {
	field := strconv.FormatFloat(value, 'f', digits, 64)
	if math.IsInf(value, -1) {
		field = "-Infinity"
	}
	return convmolField(field, width)
}

func convmolField(field string, width int) string {
	if len(field) > width {
		return strings.Repeat("*", width)
	}
	return strings.Repeat(" ", width-len(field)) + field
}

func molecularFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

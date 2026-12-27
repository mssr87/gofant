// SPDX-License-Identifier: GPL-3.0-or-later
//
// Conversion rules follow PyFANT's companion catalog converters.
// https://github.com/trevisanj/pyfant/tree/3670c73ca732dea263ca2ca25610a8cfdfa14c1a/pyfant/convmol

package pfantio

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/molecular"
)

// VibrationalBand identifies upper and lower vibrational levels.
type VibrationalBand struct{ Upper, Lower int }

// MolecularImportOptions supplies the molecular constants and selection for
// importing one molecular system. Species.Bands are built from the input.
// Bands supplies the PFANT constants for each imported vibrational band.
type MolecularImportOptions struct {
	Species      molecular.Species
	Bands        map[VibrationalBand]molecular.Band
	LowerSpin    float64 // Spin quantum number of the lower electronic state.
	SigmaToSigma bool    // Both electronic states have zero Lambda.

	// Nonzero IDs and nonempty labels select the requested system when
	// the source format supplies those fields.
	MoleculeID, Isotope    int
	UpperState, LowerState string
	TurboSpectrumSpecies   string
	TurboSpectrumLayout    TurboSpectrumQuantumLayout

	// LineStrength optionally supplies a normalized PFANT line strength
	// in place of converting a source oscillator strength or Einstein A.
	LineStrength func(MolecularImportLine) (float64, error)
}

// TurboSpectrumQuantumLayout selects how to read the quoted Plez line data.
// The weights mode assigns lines to the 0–0 band using statistical weights.
type TurboSpectrumQuantumLayout uint8

const (
	TurboSpectrumNH TurboSpectrumQuantumLayout = iota
	TurboSpectrumCO
	TurboSpectrumC2
	TurboSpectrumWeights
)

// MolecularImportLine describes an input transition for a custom line-strength calculation.
type MolecularImportLine struct {
	Band                           VibrationalBand
	WavelengthAngstrom             float64
	UpperJ, LowerJ                 float64
	UpperSpinLabel, LowerSpinLabel string
	Branch                         string
}

type molecularSourceLine struct {
	MolecularImportLine
	molecule, isotope int
	upper, lower      string
	gf                float64
}

type molecularLineParser func(string) (molecularSourceLine, bool, error)

// ImportKuruczMolecularCatalog converts modern Kurucz records with oscillator
// strengths, or older records with a supplied LineStrength function. Modern
// records use nm and the older layouts use angstroms.
func ImportKuruczMolecularCatalog(r io.Reader, options MolecularImportOptions) (molecular.Species, error) {
	return importMolecularCatalog(r, options, parseKuruczMolecularLine)
}

// ImportHITRANMolecularCatalog converts 160-column HITRAN files. Use
// statisticalWeights for the Li et al. CO layout. Otherwise the upper J
// is derived from the lower J and the OH-style PP, QQ, or RR branch.
func ImportHITRANMolecularCatalog(r io.Reader, options MolecularImportOptions, statisticalWeights bool) (molecular.Species, error) {
	if options.Isotope == 0 {
		options.Isotope = 1
	}
	return importMolecularCatalog(r, options, func(row string) (molecularSourceLine, bool, error) {
		return parseHITRANMolecularLine(row, statisticalWeights)
	})
}

// ImportTurboSpectrumMolecularCatalog converts Plez blocks using the
// selected quantum layout. The default layout is NH-style comments.
func ImportTurboSpectrumMolecularCatalog(r io.Reader, options MolecularImportOptions) (molecular.Species, error) {
	var name, selected string
	expectName := false
	return importMolecularCatalog(r, options, func(row string) (molecularSourceLine, bool, error) {
		if strings.HasPrefix(row, "'") {
			value, rest, valid := strings.Cut(row[1:], "'")
			if !valid {
				return molecularSourceLine{}, false, fmt.Errorf("unterminated species record")
			}
			if expectName {
				name = strings.TrimSpace(value)
			}
			expectName = strings.TrimSpace(rest) != ""
			return molecularSourceLine{}, false, nil
		}
		if name == "" || expectName {
			return molecularSourceLine{}, false, fmt.Errorf("missing species header")
		}
		if options.TurboSpectrumSpecies != "" && options.TurboSpectrumSpecies != name {
			return molecularSourceLine{}, false, nil
		}
		if selected != "" && selected != name {
			return molecularSourceLine{}, false, fmt.Errorf("multiple TurboSpectrum species; select one by name")
		}
		selected = name
		return parseTurboSpectrumMolecularLine(row, options.TurboSpectrumLayout)
	})
}

func importMolecularCatalog(r io.Reader, options MolecularImportOptions, parse molecularLineParser) (molecular.Species, error) {
	if r == nil || !molecularFinite(options.LowerSpin) || options.LowerSpin < 0 {
		return molecular.Species{}, fmt.Errorf("invalid molecular input or lower-state spin")
	}
	scanner := bufio.NewScanner(r)
	bands := make(map[VibrationalBand]molecular.Band)
	for lineno := 1; scanner.Scan(); lineno++ {
		// Fixed-width formats retain leading blanks.
		row := scanner.Text()
		trimmed := strings.TrimSpace(row)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "'") {
			row = trimmed
		}
		line, include, err := parse(row)
		if err != nil {
			return molecular.Species{}, fmt.Errorf("molecular input line %d: %w", lineno, err)
		}
		if !include || (options.MoleculeID != 0 && options.MoleculeID != line.molecule) ||
			(options.Isotope != 0 && options.Isotope != line.isotope) ||
			(options.UpperState != "" && options.UpperState != line.upper) ||
			(options.LowerState != "" && options.LowerState != line.lower) {
			continue
		}
		if !(line.WavelengthAngstrom > 0) || !molecularFinite(line.WavelengthAngstrom) ||
			line.LowerJ < 0 || line.UpperJ < 0 || !molecularFinite(line.LowerJ) || !molecularFinite(line.UpperJ) {
			return molecular.Species{}, fmt.Errorf("molecular input line %d has invalid wavelength or angular momentum", lineno)
		}
		band, exists := bands[line.Band]
		if !exists {
			band, exists = options.Bands[line.Band]
			if !exists {
				return molecular.Species{}, fmt.Errorf("molecular input line %d: missing constants for band %+v", lineno, line.Band)
			}
			band.Lines = nil
		}

		lambdaDegeneracy := 2.0
		if options.SigmaToSigma {
			lambdaDegeneracy = 1
		}
		strength := line.gf / ((2*options.LowerSpin + 1) * (2*line.LowerJ + 1) * lambdaDegeneracy)
		if options.LineStrength != nil {
			strength, err = options.LineStrength(line.MolecularImportLine)
			if err != nil {
				return molecular.Species{}, fmt.Errorf("molecular input line %d: %w", lineno, err)
			}
		} else if math.IsNaN(line.gf) {
			return molecular.Species{}, fmt.Errorf("molecular input line %d has no oscillator strength; supply LineStrength", lineno)
		}
		if strength < 0 || !molecularFinite(strength) {
			return molecular.Species{}, fmt.Errorf("molecular input line %d has invalid line strength", lineno)
		}
		band.Lines = append(band.Lines, molecular.Transition{WavelengthAngstrom: line.WavelengthAngstrom, J: line.LowerJ, HonlLondon: strength})
		bands[line.Band] = band
	}
	if err := scanner.Err(); err != nil {
		return molecular.Species{}, err
	}
	if len(bands) == 0 || len(bands) > 2000 {
		return molecular.Species{}, fmt.Errorf("invalid number of selected molecular bands %d", len(bands))
	}
	keys := make([]VibrationalBand, 0, len(bands))
	for key := range bands {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b VibrationalBand) int {
		if n := cmp.Compare(a.Upper, b.Upper); n != 0 {
			return n
		}
		return cmp.Compare(a.Lower, b.Lower)
	})
	result := options.Species
	result.Bands = make([]molecular.Band, len(keys))
	for i, key := range keys {
		result.Bands[i] = bands[key]
	}
	return result, nil
}

func molecularImportNumbers(wave, logGF, upperJ, lowerJ string) (molecularSourceLine, error) {
	if strings.TrimSpace(wave) == "" || strings.TrimSpace(logGF) == "" ||
		strings.TrimSpace(upperJ) == "" || strings.TrimSpace(lowerJ) == "" {
		return molecularSourceLine{}, fmt.Errorf("missing wavelength, oscillator strength, or angular momentum")
	}
	wavelength, waveErr := absoruNumber(wave, 0)
	logarithm, gfErr := absoruNumber(logGF, 0)
	ju, upperErr := absoruNumber(upperJ, 0)
	jl, lowerErr := absoruNumber(lowerJ, 0)
	if waveErr != nil || gfErr != nil || upperErr != nil || lowerErr != nil {
		return molecularSourceLine{}, fmt.Errorf("invalid wavelength, oscillator strength, or angular momentum")
	}
	return molecularSourceLine{
		MolecularImportLine: MolecularImportLine{WavelengthAngstrom: wavelength, UpperJ: ju, LowerJ: jl},
		gf:                  math.Pow(10, logarithm),
	}, nil
}

func molecularImportBand(line *molecularSourceLine, upper, lower string) error {
	u, uerr := strconv.Atoi(strings.TrimSpace(upper))
	l, lerr := strconv.Atoi(strings.TrimSpace(lower))
	if uerr != nil || lerr != nil || u < 0 || l < 0 {
		return fmt.Errorf("invalid upper or lower vibrational level")
	}
	line.Band = VibrationalBand{Upper: u, Lower: l}
	return nil
}

// SPDX-License-Identifier: GPL-3.0-or-later
//
// Record layouts follow the PyFANT companion molecular file readers.
// https://github.com/trevisanj/pyfant/tree/3670c73ca732dea263ca2ca25610a8cfdfa14c1a/pyfant/filetypes

package pfantio

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func parseKuruczMolecularLine(row string) (molecularSourceLine, bool, error) {
	if len(row) < 70 {
		return parseOldKuruczMolecularLine(row)
	}
	line, err := molecularImportNumbers(row[:10], row[10:17], row[32:37], row[17:22])
	if err != nil {
		return line, false, err
	}
	line.WavelengthAngstrom *= 10
	line.molecule, err = strconv.Atoi(strings.ReplaceAll(row[48:52], " ", ""))
	if err != nil {
		return line, false, fmt.Errorf("invalid Kurucz molecule code: %w", err)
	}
	// The alternate modern layout places the quantum fields one byte later.
	shift := 0
	if err := molecularImportBand(&line, row[61:63], row[53:55]); err != nil {
		shift = 1
		if err := molecularImportBand(&line, row[62:64], row[54:56]); err != nil {
			return line, false, err
		}
	}
	line.lower, line.upper = row[52+shift:53+shift], row[60+shift:61+shift]
	line.LowerSpinLabel, line.UpperSpinLabel = row[56+shift:57+shift], row[64+shift:65+shift]
	line.isotope, err = strconv.Atoi(strings.TrimSpace(row[68:70]))
	if err != nil {
		return line, false, fmt.Errorf("invalid Kurucz isotope: %w", err)
	}
	line.Branch = molecularBranch(line.UpperJ, line.LowerJ)
	return line, true, nil
}

func parseOldKuruczMolecularLine(row string) (molecularSourceLine, bool, error) {
	// The legacy formats lack log(gf), so the caller must supply LineStrength.
	var line molecularSourceLine
	var err error
	switch {
	case len(row) >= 37:
		line, err = molecularImportNumbers(row[:10], "0", row[15:20], row[10:15])
		if err == nil {
			err = molecularImportBand(&line, row[33:35], row[25:27])
		}
		if err == nil {
			line.molecule, err = strconv.Atoi(strings.ReplaceAll(row[20:24], " ", ""))
		}
		line.lower, line.upper = row[24:25], row[32:33]
		line.LowerSpinLabel, line.UpperSpinLabel = row[28:29], row[36:37]
	case len(row) >= 33:
		line, err = molecularImportNumbers(row[:9], "0", row[15:21], row[9:15])
		if err == nil {
			err = molecularImportBand(&line, row[29:31], row[23:25])
		}
		line.lower, line.upper = row[22:23], row[28:29]
		line.LowerSpinLabel, line.UpperSpinLabel = row[26:27], row[32:33]
	default:
		return line, false, fmt.Errorf("short Kurucz molecular record")
	}
	line.gf = math.NaN()
	line.Branch = molecularBranch(line.UpperJ, line.LowerJ)
	return line, err == nil, err
}

func parseHITRANMolecularLine(row string, statisticalWeights bool) (molecularSourceLine, bool, error) {
	var line molecularSourceLine
	if len(row) < 160 {
		return line, false, fmt.Errorf("short HITRAN molecular record")
	}
	var err error
	line.molecule, err = strconv.Atoi(strings.TrimSpace(row[:2]))
	if err != nil {
		return line, false, fmt.Errorf("invalid HITRAN molecule ID")
	}
	line.isotope, err = strconv.Atoi(row[2:3])
	if err != nil {
		return line, false, fmt.Errorf("invalid HITRAN isotope")
	}
	if err := molecularImportBand(&line, row[78:82], row[93:97]); err != nil {
		return line, false, err
	}
	nu, nuErr := absoruNumber(row[3:15], 0)
	einstein, einsteinErr := absoruNumber(row[25:35], 0)
	if nuErr != nil || einsteinErr != nil || !(nu > 0) || einstein < 0 || !molecularFinite(nu) || !molecularFinite(einstein) {
		return line, false, fmt.Errorf("invalid HITRAN wavenumber or Einstein A")
	}
	if statisticalWeights {
		upper, upErr := absoruNumber(row[145:153], 0)
		lower, loErr := absoruNumber(row[153:160], 0)
		if upErr != nil || loErr != nil {
			return line, false, fmt.Errorf("invalid HITRAN statistical weights")
		}
		line.UpperJ, line.LowerJ = (upper-1)/2, (lower-1)/2
		line.Branch = row[117:118]
	} else {
		line.upper, line.lower = row[74:75], row[89:90]
		line.Branch = row[113:115]
		switch line.Branch {
		case "PP", "QQ", "RR":
		default:
			return line, false, nil
		}
		line.LowerJ, err = absoruNumber(row[115:120], 0)
		if err != nil {
			return line, false, fmt.Errorf("invalid HITRAN lower angular momentum")
		}
		line.UpperJ = line.LowerJ
		switch line.Branch {
		case "PP":
			line.UpperJ--
		case "RR":
			line.UpperJ++
		}
	}
	vacuum := 1e8 / nu
	// VALD vacuum-to-air conversion used by the PyFANT importer.
	s := 1e4 / vacuum
	n := 1 + .0000834254 + .02406147/(130-s*s) + .00015998/(38.9-s*s)
	line.WavelengthAngstrom = vacuum / n
	line.gf = einstein * 1.499 * (2*line.UpperJ + 1) / (nu * nu)
	return line, true, nil
}

func parseTurboSpectrumMolecularLine(row string, layout TurboSpectrumQuantumLayout) (molecularSourceLine, bool, error) {
	parts := strings.Split(row, "'")
	fields := strings.Fields(parts[0])
	if len(fields) < 6 {
		return molecularSourceLine{}, false, fmt.Errorf("short TurboSpectrum line")
	}
	if layout == TurboSpectrumWeights {
		weight, err := absoruNumber(fields[4], 0)
		if err != nil || !molecularFinite(weight) {
			return molecularSourceLine{}, false, fmt.Errorf("invalid TurboSpectrum statistical weight")
		}
		j := strconv.FormatFloat(max(0, (weight-1)/2), 'g', -1, 64)
		line, err := molecularImportNumbers(fields[0], fields[2], j, j)
		return line, err == nil, err
	}
	var upperV, lowerV, upperJ, lowerJ, upperState, lowerState, branch string
	switch layout {
	case TurboSpectrumNH:
		if len(parts) < 2 {
			return molecularSourceLine{}, false, fmt.Errorf("missing NH-style TurboSpectrum quantum numbers")
		}
		quantum := strings.Fields(parts[1])
		if len(quantum) < 8 {
			return molecularSourceLine{}, false, fmt.Errorf("short NH-style TurboSpectrum quantum record")
		}
		branch, upperV, upperJ, lowerV, lowerJ = quantum[0], quantum[1], quantum[2], quantum[6], quantum[7]
	case TurboSpectrumCO:
		if len(parts) < 6 || len(parts[5]) < 49 {
			return molecularSourceLine{}, false, fmt.Errorf("short CO-style TurboSpectrum quantum record")
		}
		comment := parts[5]
		branch, upperV, upperJ, lowerV, lowerJ = comment[:6], comment[9:16], comment[16:22], comment[40:43], comment[43:49]
	case TurboSpectrumC2:
		if len(parts) < 6 {
			return molecularSourceLine{}, false, fmt.Errorf("missing C2-style TurboSpectrum quantum numbers")
		}
		quantum := strings.Fields(parts[5])
		if len(quantum) < 11 {
			return molecularSourceLine{}, false, fmt.Errorf("short C2-style TurboSpectrum quantum record")
		}
		upperV, upperJ, lowerV, lowerJ = quantum[0], quantum[1], quantum[6], quantum[7]
		upperState, lowerState = quantum[4][:1], quantum[10][:1]
	default:
		return molecularSourceLine{}, false, fmt.Errorf("unknown TurboSpectrum quantum layout")
	}
	line, err := molecularImportNumbers(fields[0], fields[2], upperJ, lowerJ)
	if err != nil {
		return line, false, err
	}
	if err := molecularImportBand(&line, upperV, lowerV); err != nil {
		return line, false, err
	}
	if i := strings.IndexAny(branch, "PQRS"); i >= 0 {
		branch = branch[i:]
		if n := strings.IndexAny(branch, "(["); n >= 0 {
			branch = branch[:n]
		}
	}
	line.Branch = strings.TrimSpace(branch)
	line.upper, line.lower = upperState, lowerState
	return line, true, nil
}

func molecularBranch(upper, lower float64) string {
	switch {
	case upper < lower:
		return "P"
	case upper > lower:
		return "R"
	default:
		return "Q"
	}
}

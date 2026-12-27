// SPDX-License-Identifier: GPL-3.0-or-later
//
// Formats derived from PFANT's read_main and read_hmap routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/internal/hydrogenlines"
)

// HydrogenConfig contains the inputs hydro2 reads from PFANT's main.dat.
type HydrogenConfig struct {
	Parameters            atmosphere.Parameters
	MicroturbulenceKMS    []float64
	MicroturbulenceLogTau []float64
	UseDiskPosition       bool
	Mu                    float64
	LowerAngstrom         float64
	UpperAngstrom         float64
}

// MainConfig contains the main.dat settings supported by the in-memory pipeline.
type MainConfig struct {
	HydrogenConfig
	StepAngstrom          float64
	IntervalWidthAngstrom float64
	AbundanceOffsetDex    float64
	FWHMAngstrom          float64
}

// ReadMainConfig reads the stellar, synthesis, and broadening settings
// from PFANT's main.dat. Like PFANT, it rounds the lower wavelength down,
// the upper wavelength up, and the interval width down to whole angstroms.
func ReadMainConfig(r io.Reader) (MainConfig, error) {
	return readMainConfig(r, true)
}

// ReadHydrogenConfig reads the part of main.dat used by hydro2. A uniform
// velocity has one value and no depth coordinates.
func ReadHydrogenConfig(r io.Reader) (HydrogenConfig, error) {
	config, err := readMainConfig(r, false)
	return config.HydrogenConfig, err
}

func readMainConfig(r io.Reader, full bool) (MainConfig, error) {
	scanner := bufio.NewScanner(r)
	line := 0
	read := func(minimum int) ([]string, error) {
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("main.dat record %d: %w", line+1, io.ErrUnexpectedEOF)
		}
		line++
		data, _, _ := strings.Cut(scanner.Text(), "!")
		fields := strings.Fields(strings.ReplaceAll(data, ",", " "))
		if len(fields) < minimum {
			return nil, fmt.Errorf("main.dat record %d: expected at least %d fields", line, minimum)
		}
		return fields, nil
	}
	readFloats := func(n int) ([]float64, error) {
		values := make([]float64, n)
		for i := 0; i < n; {
			fields, err := read(1)
			if err != nil {
				return nil, err
			}
			for _, field := range fields {
				if i == n {
					break
				}
				values[i], err = legacyFloat(field)
				if err != nil {
					return nil, fmt.Errorf("main.dat record %d: %w", line, err)
				}
				i++
			}
		}
		return values, nil
	}

	if _, err := read(0); err != nil { // Title
		return MainConfig{}, err
	}
	sampling, err := read(0)
	if err != nil {
		return MainConfig{}, err
	}
	config := MainConfig{}
	if full {
		if len(sampling) < 5 {
			return MainConfig{}, fmt.Errorf("main.dat record %d: expected at least 5 fields", line)
		}
		config.StepAngstrom, err = legacyFloat(sampling[1])
		if err != nil || config.StepAngstrom <= 0 {
			return MainConfig{}, fmt.Errorf("main.dat record %d: invalid synthesis step %q", line, sampling[1])
		}
		config.FWHMAngstrom, err = legacyFloat(sampling[4])
		if err != nil || config.FWHMAngstrom < 0 {
			return MainConfig{}, fmt.Errorf("main.dat record %d: invalid broadening FWHM %q", line, sampling[4])
		}
	}
	velocity, err := readFloats(1)
	if err != nil {
		return MainConfig{}, err
	}
	config.MicroturbulenceKMS = velocity
	if velocity[0] > 900 {
		fields, err := read(1)
		if err != nil {
			return MainConfig{}, err
		}
		count, err := strconv.Atoi(fields[0])
		if err != nil || count < 1 || count > modMaxLayers {
			return MainConfig{}, fmt.Errorf("main.dat record %d: invalid microturbulence sample count", line)
		}
		config.MicroturbulenceLogTau, err = readFloats(count)
		if err != nil {
			return MainConfig{}, err
		}
		if count == 1 {
			config.MicroturbulenceLogTau = nil
		}
		config.MicroturbulenceKMS, err = readFloats(count)
		if err != nil {
			return MainConfig{}, err
		}
	}
	stellar, err := readFloats(5)
	if err != nil {
		return MainConfig{}, err
	}
	config.Parameters = atmosphere.Parameters{TemperatureK: stellar[0], LogGravityCGS: stellar[1], FeH: stellar[2]}
	disk, err := read(2)
	if err != nil {
		return MainConfig{}, err
	}
	switch strings.ToUpper(strings.Trim(disk[0], ".")) {
	case "T", "TRUE":
		config.UseDiskPosition = true
	case "F", "FALSE":
	default:
		return MainConfig{}, fmt.Errorf("main.dat record %d: invalid disk-position flag %q", line, disk[0])
	}
	config.Mu, err = legacyFloat(disk[1])
	if err != nil {
		return MainConfig{}, fmt.Errorf("main.dat record %d: %w", line, err)
	}
	if full {
		offset, err := readFloats(1)
		if err != nil {
			return MainConfig{}, err
		}
		config.AbundanceOffsetDex = offset[0]
	} else if _, err := read(0); err != nil {
		return MainConfig{}, err
	}
	for range 2 { // Obsolete abundance corrections and output filename prefix.
		if _, err := read(0); err != nil {
			return MainConfig{}, err
		}
	}
	interval, err := readFloats(3)
	if err != nil {
		return MainConfig{}, err
	}
	config.LowerAngstrom, config.UpperAngstrom = math.Floor(interval[0]), math.Ceil(interval[1])
	if config.LowerAngstrom >= config.UpperAngstrom {
		return MainConfig{}, fmt.Errorf("main.dat: invalid wavelength interval")
	}
	if full {
		config.IntervalWidthAngstrom = math.Floor(interval[2])
		if config.IntervalWidthAngstrom <= 0 {
			return MainConfig{}, fmt.Errorf("main.dat: invalid interval width %g Å", interval[2])
		}
	}
	return config, nil
}

// HydrogenMapEntry names an output profile and describes its transition.
type HydrogenMapEntry struct {
	Filename               string
	LowerLevel, UpperLevel int
	CenterAngstrom         float64
	ExcitationEV           float64
	C1                     float64
}

// HydrogenLines selects lines whose 35 Å wings overlap the configured
// wavelength interval, preserving map order.
func (config HydrogenConfig) HydrogenLines(entries []HydrogenMapEntry) []HydrogenMapEntry {
	var selected []HydrogenMapEntry
	for _, entry := range entries {
		if hydrogenlines.Overlaps(entry.CenterAngstrom, config.LowerAngstrom, config.UpperAngstrom) {
			selected = append(selected, entry)
		}
	}
	return selected
}

// ReadHydrogenMap reads PFANT's hmap.dat in record order.
func ReadHydrogenMap(r io.Reader) ([]HydrogenMapEntry, error) {
	scanner := bufio.NewScanner(r)
	var entries []HydrogenMapEntry
	for line := 1; scanner.Scan(); line++ {
		data, _, _ := strings.Cut(scanner.Text(), "!")
		data, _, _ = strings.Cut(data, "#")
		fields := strings.Fields(strings.ReplaceAll(data, ",", " "))
		if len(fields) == 0 {
			continue
		}
		// PFANT's distributed catalog splits the H58 filename across two
		// tokens. Its lower and upper levels are still given separately.
		if len(fields) == 7 && fields[0] == "H5" && fields[1] == "8" && fields[2] == "5" && fields[3] == "8" {
			fields = fields[1:]
			fields[0] = "H58"
		}
		if len(fields) < 6 || len(fields[0]) > 64 {
			return nil, fmt.Errorf("hmap.dat record %d: invalid transition record", line)
		}
		lower, lowerErr := strconv.Atoi(fields[1])
		upper, upperErr := strconv.Atoi(fields[2])
		center, centerErr := legacyFloat(fields[3])
		excitation, excitationErr := legacyFloat(fields[4])
		strength, strengthErr := legacyFloat(fields[5])
		if lowerErr != nil || upperErr != nil || centerErr != nil || excitationErr != nil || strengthErr != nil ||
			lower <= 0 || upper <= lower || center <= 0 || excitation < 0 || strength <= 0 {
			return nil, fmt.Errorf("hmap.dat record %d: invalid transition values", line)
		}
		entries = append(entries, HydrogenMapEntry{fields[0], lower, upper, center, excitation, strength})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func legacyFloat(field string) (float64, error) {
	value, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(field, "D", "E"), "d", "e"), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("invalid number %q", field)
	}
	return value, nil
}

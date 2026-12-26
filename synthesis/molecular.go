// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/molecular"
)

// MolecularOptions supplies diatomic species in PFANT catalog order and
// microturbulence in km/s, either one value or one per layer.
type MolecularOptions struct {
	Species            []molecular.Species
	MicroturbulenceKMS []float64
	Dissociation       *equilibrium.DissociationTable
	AbundanceOffsetDex float64
}

type molecularIntervalLine struct {
	profile        molecular.PreparedLine
	offset, radius float64
}

func prepareMolecularLines(model atmosphere.Model, start, guard, step float64, options *MolecularOptions,
	pressures func() (equilibrium.DissociationResult, error),
) ([]molecularIntervalLine, error) {
	if options == nil {
		return nil, nil
	}
	var result []molecularIntervalLine
	for _, species := range options.Species {
		var prepared *molecular.PreparedSpecies
		for _, band := range species.Bands {
			for _, line := range band.Lines {
				wavelength := line.WavelengthAngstrom
				if !finite(wavelength) || wavelength <= 0 {
					return nil, fmt.Errorf("invalid wavelength %g in %s", wavelength, species.Name)
				}
				radius := line.WingRadius()
				if wavelength < start-radius || wavelength > guard+radius {
					continue
				}
				if prepared == nil {
					partial, err := pressures()
					if err != nil {
						return nil, err
					}
					system, err := molecular.PrepareSpecies(model, species, partial, options.MicroturbulenceKMS)
					if err != nil {
						return nil, err
					}
					prepared = &system
				}
				profile, err := prepared.PrepareLine(band, line)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", species.Name, err)
				}
				result = append(result, molecularIntervalLine{profile: profile, offset: wavelength - start + step, radius: radius})
			}
		}
	}
	return result, nil
}

func advanceMolecularOpacity(dst []float64, lines []molecularIntervalLine, step float64) (active bool) {
	clear(dst)
	for i := range lines {
		line := &lines[i]
		line.offset -= step
		if math.Abs(line.offset) <= line.radius {
			line.profile.AddOpacity(dst, line.offset)
			active = true
		}
	}
	return active
}
